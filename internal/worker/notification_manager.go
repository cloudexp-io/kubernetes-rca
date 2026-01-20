// Package worker provides notification management for incidents.
package worker

import (
	"context"
	"fmt"
	"os"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/config"
	"github.com/aimarjs/kubernetes-rca/internal/integrations/slack"
	"github.com/aimarjs/kubernetes-rca/internal/notify"
)

// NotificationManager manages notification delivery for incidents.
type NotificationManager struct {
	client    client.Client // Cached client for reconciler operations
	apiReader client.Reader // Non-cached reader for secret access
	notifiers map[string]notify.Notifier
	router    *notify.Router
	config    *config.Config
}

// NewNotificationManager creates a new notification manager.
func NewNotificationManager(
	k8sClient client.Client,
	apiReader client.Reader,
	cfg *config.Config,
	scheme *runtime.Scheme,
) (*NotificationManager, error) {
	nm := &NotificationManager{
		client:    k8sClient,
		apiReader: apiReader,
		notifiers: make(map[string]notify.Notifier),
		config:    cfg,
	}

	// Initialize notifiers
	if err := nm.initializeNotifiers(cfg); err != nil {
		return nil, fmt.Errorf("failed to initialize notifiers: %w", err)
	}

	// Initialize router
	// Use APIReader (non-cached) to avoid requiring list/watch permissions for workload resources
	routingConfig := notify.RoutingConfig{
		DefaultNotifiers: cfg.Notifiers,
		DefaultTarget:    "default",              // Default target (e.g., channel name)
		Rules:            []notify.RoutingRule{}, // No custom rules for now
	}
	nm.router = notify.NewRouter(routingConfig, apiReader, scheme)

	return nm, nil
}

// initializeNotifiers initializes notifiers based on configuration.
func (nm *NotificationManager) initializeNotifiers(cfg *config.Config) error {
	for _, notifierType := range cfg.Notifiers {
		switch notifierType {
		case "slack":
			notifier, err := nm.initializeSlackNotifier(cfg)
			if err != nil {
				return fmt.Errorf("failed to initialize Slack notifier: %w", err)
			}
			if notifier != nil {
				nm.notifiers["slack"] = notifier
			}
		case "pagerduty":
			// TODO: Initialize PagerDuty notifier
		case "alertmanager":
			// TODO: Initialize Alertmanager notifier
		default:
			return fmt.Errorf("unknown notifier type: %s", notifierType)
		}
	}
	return nil
}

// initializeSlackNotifier initializes the Slack notifier by loading the webhook URL from a secret.
func (nm *NotificationManager) initializeSlackNotifier(cfg *config.Config) (notify.Notifier, error) {
	// Check if Slack is enabled
	if !nm.isSlackEnabled() {
		return nil, nil
	}

	// Determine secret namespace
	secretNamespace := cfg.SlackWebhookSecretNamespace
	if secretNamespace == "" {
		// Try to get from POD_NAMESPACE env var, or default to "default"
		if podNamespace := os.Getenv("POD_NAMESPACE"); podNamespace != "" {
			secretNamespace = podNamespace
		} else {
			secretNamespace = "default"
		}
	}

	// Load webhook URL from secret
	webhookURL, err := nm.loadWebhookURLFromSecret(secretNamespace, cfg.SlackWebhookSecretName, cfg.SlackWebhookSecretKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load Slack webhook URL: %w", err)
	}

	if webhookURL == "" {
		return nil, fmt.Errorf("slack webhook URL is empty")
	}

	return slack.NewNotifier(webhookURL), nil
}

// isSlackEnabled checks if Slack is enabled via environment variable.
func (nm *NotificationManager) isSlackEnabled() bool {
	// Check if slack is in the notifiers list
	for _, n := range nm.config.Notifiers {
		if n == "slack" {
			return true
		}
	}
	return false
}

// loadWebhookURLFromSecret loads the webhook URL from a Kubernetes Secret.
func (nm *NotificationManager) loadWebhookURLFromSecret(namespace, secretName, key string) (string, error) {
	if secretName == "" {
		return "", fmt.Errorf("secret name is required")
	}

	secret := &corev1.Secret{}
	secretKey := client.ObjectKey{
		Namespace: namespace,
		Name:      secretName,
	}

	if err := nm.apiReader.Get(context.Background(), secretKey, secret); err != nil {
		if apierrors.IsNotFound(err) {
			return "", fmt.Errorf("secret %s/%s not found", namespace, secretName)
		}
		return "", fmt.Errorf("failed to get secret %s/%s: %w", namespace, secretName, err)
	}

	webhookURLBytes, ok := secret.Data[key]
	if !ok {
		return "", fmt.Errorf("key %s not found in secret %s/%s", key, namespace, secretName)
	}

	return string(webhookURLBytes), nil
}

// SendNotifications sends notifications for an analyzed incident.
func (nm *NotificationManager) SendNotifications(ctx context.Context, incident *v1alpha1.Incident) error {
	logger := log.FromContext(ctx)

	logger.Info("SendNotifications called", "incident", incident.Name, "state", incident.Status.Summary.State)

	// Only send notifications for analyzed incidents
	if incident.Status.Summary.State != v1alpha1.IncidentStateAnalyzed {
		logger.V(1).Info("skipping notification: incident not in Analyzed state",
			"incident", incident.Name,
			"state", incident.Status.Summary.State)
		return nil
	}

	// Check if classification exists
	if incident.Status.Classification == nil {
		logger.Info("skipping notification: incident has no classification", "incident", incident.Name)
		return nil
	}

	// Check severity threshold
	severity := incident.Status.Classification.Severity
	if !nm.meetsSeverityThreshold(severity) {
		logger.Info("skipping notification: severity below threshold",
			"incident", incident.Name,
			"severity", severity,
			"threshold", nm.config.SeverityThreshold)
		return nil
	}

	// Route notifications
	decisions, err := nm.router.Route(ctx, incident)
	if err != nil {
		return fmt.Errorf("failed to route notifications: %w", err)
	}

	logger.Info("routing decisions", "incident", incident.Name, "count", len(decisions), "decisions", decisions)

	if len(decisions) == 0 {
		logger.Info("no notification routing decisions for incident", "incident", incident.Name)
		return nil
	}

	// Send notifications for each routing decision
	for _, decision := range decisions {
		if err := nm.sendNotification(ctx, incident, decision); err != nil {
			logger.Error(err, "failed to send notification",
				"incident", incident.Name,
				"notifier", decision.NotifierType,
				"target", decision.Target)
			// Continue with other notifiers - don't fail all notifications if one fails
		}
	}

	return nil
}

// sendNotification sends a notification using the specified notifier.
func (nm *NotificationManager) sendNotification(
	ctx context.Context,
	incident *v1alpha1.Incident,
	decision notify.RoutingDecision,
) error {
	logger := log.FromContext(ctx)

	notifier, ok := nm.notifiers[decision.NotifierType]
	if !ok {
		return fmt.Errorf("notifier %s not initialized", decision.NotifierType)
	}

	// Compute fingerprint for deduplication
	fingerprint := NotificationFingerprint(incident)

	// Check if notification already sent for this fingerprint
	if HasNotificationForFingerprint(incident, decision.NotifierType, decision.Target, fingerprint) {
		logger.V(1).Info("notification already sent for this fingerprint",
			"incident", incident.Name,
			"notifier", decision.NotifierType,
			"fingerprint", fingerprint)
		return nil
	}

	// Find existing delivery if any
	var existingDelivery *v1alpha1.NotificationDelivery
	if incident.Status.Notifications != nil {
		for i := range incident.Status.Notifications {
			delivery := &incident.Status.Notifications[i]
			if delivery.NotifierType == decision.NotifierType && delivery.Target == decision.Target {
				existingDelivery = delivery
				break
			}
		}
	}

	// Send notification
	deliveryContext := &notify.DeliveryContext{
		ExistingDelivery: existingDelivery,
		Target:           decision.Target,
	}

	result, err := notifier.Notify(ctx, incident, deliveryContext)
	if err != nil {
		// Record failure
		notify.RecordDelivery(incident, decision.NotifierType, decision.Target, result)
		return fmt.Errorf("notification delivery failed: %w", err)
	}

	// Record success with fingerprint
	notify.RecordDeliveryWithFingerprint(incident, decision.NotifierType, decision.Target, result, fingerprint)

	logger.Info("notification sent successfully",
		"incident", incident.Name,
		"notifier", decision.NotifierType,
		"target", decision.Target,
		"fingerprint", fingerprint)

	return nil
}

// meetsSeverityThreshold checks if the incident severity meets the configured threshold.
func (nm *NotificationManager) meetsSeverityThreshold(severity string) bool {
	threshold := nm.config.SeverityThreshold
	if threshold == "" {
		threshold = "Warning" // Default
	}

	severityLevels := map[string]int{
		"Info":     1,
		"Warning":  2,
		"Critical": 3,
	}

	severityLevel, ok := severityLevels[severity]
	if !ok {
		// Unknown severity - default to not meeting threshold
		return false
	}

	thresholdLevel, ok := severityLevels[threshold]
	if !ok {
		// Invalid threshold - default to Warning
		thresholdLevel = 2
	}

	return severityLevel >= thresholdLevel
}
