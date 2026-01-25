// Package main provides a test utility for testing notification sending locally.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/config"
	"github.com/cloudexp-io/kubernetes-rca/internal/worker"
)

//nolint:gocyclo,funlen // Test script with complex setup logic
func main() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "Usage: %s <namespace> <incident-name> [webhook-url]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Example: %s demo-oom oom-demo-workload-xxx webhook-url\n", os.Args[0])
		os.Exit(1)
	}

	namespace := os.Args[1]
	incidentName := os.Args[2]
	webhookURL := ""
	if len(os.Args) >= 4 {
		webhookURL = os.Args[3]
	}

	// Load kubeconfig
	var kubeconfig *rest.Config
	var err error

	// Try in-cluster first, then kubeconfig
	kubeconfig, err = rest.InClusterConfig()
	if err != nil {
		kubeconfigPath := os.Getenv("KUBECONFIG")
		if kubeconfigPath == "" {
			kubeconfigPath = clientcmd.RecommendedHomeFile
		}
		kubeconfig, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading kubeconfig: %v\n", err)
			os.Exit(1)
		}
	}

	// Create scheme
	s := runtime.NewScheme()
	if err = corev1.AddToScheme(s); err != nil {
		fmt.Fprintf(os.Stderr, "Error adding corev1 to scheme: %v\n", err)
		os.Exit(1)
	}
	if err = v1alpha1.AddToScheme(s); err != nil {
		fmt.Fprintf(os.Stderr, "Error adding v1alpha1 to scheme: %v\n", err)
		os.Exit(1)
	}
	if err = scheme.AddToScheme(s); err != nil {
		fmt.Fprintf(os.Stderr, "Error adding kubernetes scheme: %v\n", err)
		os.Exit(1)
	}

	// Create client
	k8sClient, err := client.New(kubeconfig, client.Options{Scheme: s})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating client: %v\n", err)
		os.Exit(1)
	}

	// Get incident
	fmt.Printf("Fetching incident: %s/%s\n", namespace, incidentName)
	var incident v1alpha1.Incident
	key := client.ObjectKey{Namespace: namespace, Name: incidentName}
	if err = k8sClient.Get(context.Background(), key, &incident); err != nil {
		fmt.Fprintf(os.Stderr, "Error getting incident: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Incident State: %s\n", incident.Status.Summary.State)
	if incident.Status.Classification != nil {
		fmt.Printf("Severity: %s, Category: %s\n",
			incident.Status.Classification.Severity,
			incident.Status.Classification.Category)
	}

	// Create config
	cfg := &config.Config{
		Notifiers:                   []string{"slack"},
		SlackWebhookSecretName:      "slack-webhook-test",
		SlackWebhookSecretNamespace: "default",
		SlackWebhookSecretKey:       "webhook-url",
		SeverityThreshold:           "Warning",
	}

	// If webhook URL provided, create/update secret
	if webhookURL != "" {
		fmt.Printf("\nCreating/updating secret with webhook URL...\n")
		fmt.Printf("Webhook URL: %s\n", webhookURL)

		// Delete existing secret first to ensure clean update
		existingSecret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "slack-webhook-test",
				Namespace: "default",
			},
		}
		if deleteErr := k8sClient.Delete(context.Background(), existingSecret); deleteErr != nil {
			// Ignore not found errors, but log others
			if !apierrors.IsNotFound(deleteErr) {
				fmt.Printf("Warning: Error deleting existing secret: %v\n", deleteErr)
			}
		}

		// Wait a moment for deletion
		time.Sleep(1 * time.Second)

		secret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "slack-webhook-test",
				Namespace: "default",
			},
			StringData: map[string]string{
				"webhook-url": webhookURL,
			},
		}

		// Create the secret
		err = k8sClient.Create(context.Background(), secret)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating secret: %v\n", err)
			os.Exit(1)
		}

		// Verify it was created correctly
		verifySecret := &corev1.Secret{}
		verifyKey := client.ObjectKey{Name: "slack-webhook-test", Namespace: "default"}
		if err = k8sClient.Get(context.Background(), verifyKey, verifySecret); err == nil {
			storedURL := string(verifySecret.Data["webhook-url"])
			fmt.Printf("Secret verified - stored URL: %s\n", storedURL)
			if storedURL != webhookURL {
				fmt.Fprintf(os.Stderr, "ERROR: Secret contains wrong URL! Expected: %s, Got: %s\n", webhookURL, storedURL)
				os.Exit(1)
			}
		}
		fmt.Printf("Secret created successfully\n")
	}

	// Create notification manager
	fmt.Printf("\nCreating notification manager...\n")
	nm, err := worker.NewNotificationManager(k8sClient, k8sClient, cfg, s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating notification manager: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Notification manager created successfully\n")

	// Send notifications
	fmt.Printf("\nSending notifications...\n")
	if err := nm.SendNotifications(context.Background(), &incident); err != nil {
		fmt.Fprintf(os.Stderr, "Error sending notifications: %v\n", err)
		os.Exit(1)
	}

	// Update incident status
	fmt.Printf("Updating incident status...\n")
	if err := k8sClient.Status().Update(context.Background(), &incident); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Error updating incident status: %v\n", err)
		fmt.Printf("Notifications were sent but status update failed\n")
	}

	// Show results
	fmt.Printf("\n=== Results ===\n")
	if len(incident.Status.Notifications) > 0 {
		fmt.Printf("Notifications sent successfully:\n")
		notificationsJSON, err := json.MarshalIndent(incident.Status.Notifications, "", "  ")
		if err != nil {
			fmt.Printf("Error marshaling notifications: %v\n", err)
		} else {
			fmt.Println(string(notificationsJSON))
		}
	} else {
		fmt.Printf("No notifications were sent or recorded\n")
		fmt.Printf("Check logs above for reasons (severity threshold, routing, etc.)\n")
	}
}
