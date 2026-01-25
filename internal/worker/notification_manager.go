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

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/config"
	"github.com/cloudexp-io/kubernetes-rca/internal/integrations/slack"
	"github.com/cloudexp-io/kubernetes-rca/internal/notify"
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

// HasNotificationForCurrentFingerprint checks if a notification has already been sent
// for the current incident fingerprint (state + category + severity).
// This provides proper deduplication to prevent sending duplicate notifications.
func (nm *NotificationManager) HasNotificationForCurrentFingerprint(
	ctx context.Context,
	incident *v1alpha1.Incident,
) bool {
	// Compute current fingerprint
	fingerprint := NotificationFingerprint(incident)

	// Route to get all notification targets
	decisions, err := nm.router.Route(ctx, incident)
	if err != nil {
		// If routing fails, return false to allow notification attempt
		return false
	}

	// Check if notification has been sent for current fingerprint for any routing decision
	// If at least one target has a notification for this fingerprint, we've already notified
	for _, decision := range decisions {
		if HasNotificationForFingerprint(incident, decision.NotifierType, decision.Target, fingerprint) {
			return true
		}
	}

	return false
}

// SendNotifications sends notifications for an analyzed incident.
func (nm *NotificationManager) SendNotifications(ctx context.Context, incident *v1alpha1.Incident) error {
	logger := log.FromContext(ctx)

	logger.Info("SendNotifications called", "incident", incident.Name, "state", incident.Status.Summary.State)

	// Only send notifications for analyzed incidents
	if incident.Status.Summary.State != v1alpha1.IncidentStateAnalyzed {
		logger.Info("skipping notification: incident not in Analyzed state",
			"incident", incident.Name,
			"state", incident.Status.Summary.State,
			"reason", "state_not_analyzed")
		return nil
	}

	// Check if classification exists
	if incident.Status.Classification == nil {
		logger.Info("skipping notification: incident has no classification",
			"incident", incident.Name,
			"reason", "no_classification")
		return nil
	}

	// Check severity threshold
	severity := incident.Status.Classification.Severity
	if !nm.meetsSeverityThreshold(severity) {
		logger.Info("skipping notification: severity below threshold",
			"incident", incident.Name,
			"severity", severity,
			"threshold", nm.config.SeverityThreshold,
			"reason", "severity_below_threshold")
		return nil
	}

	// Route notifications
	decisions, err := nm.router.Route(ctx, incident)
	if err != nil {
		logger.Error(err, "failed to route notifications",
			"incident", incident.Name,
			"reason", "routing_error")
		return fmt.Errorf("failed to route notifications: %w", err)
	}

	logger.Info("routing decisions", "incident", incident.Name, "count", len(decisions), "decisions", decisions)

	if len(decisions) == 0 {
		logger.Info("no notification routing decisions for incident",
			"incident", incident.Name,
			"reason", "no_routing_decisions",
			"defaultNotifiers", nm.config.Notifiers)
		return nil
	}

	// Send notifications for each routing decision
	// Track if at least one notification was successfully sent
	successCount := 0
	failureCount := 0

	for _, decision := range decisions {
		if err := nm.sendNotification(ctx, incident, decision); err != nil {
			failureCount++
			logger.Error(err, "failed to send notification",
				"incident", incident.Name,
				"notifier", decision.NotifierType,
				"target", decision.Target)
			// Continue with other notifiers - don't fail all notifications if one fails
		} else {
			successCount++
		}
	}

	logger.Info("notification sending completed",
		"incident", incident.Name,
		"successCount", successCount,
		"failureCount", failureCount,
		"totalDecisions", len(decisions))

	// If at least one notification succeeded, we consider notifications sent
	// The state will be updated to "Notified" by the caller if needed
	if successCount > 0 {
		logger.Info("at least one notification succeeded",
			"incident", incident.Name,
			"successCount", successCount)
		return nil // Success
	}

	// All notifications failed - log detailed error
	logger.Error(fmt.Errorf("all %d notification(s) failed", len(decisions)),
		"all notifications failed",
		"incident", incident.Name,
		"totalDecisions", len(decisions),
		"failureCount", failureCount)
	return fmt.Errorf("all %d notification(s) failed", len(decisions))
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
		availableNotifiers := nm.getAvailableNotifiers()
		logger.Error(fmt.Errorf("notifier %s not initialized", decision.NotifierType),
			"notifier not found",
			"incident", incident.Name,
			"notifier", decision.NotifierType,
			"availableNotifiers", availableNotifiers,
			"reason", "notifier_not_initialized")
		return fmt.Errorf("notifier %s not initialized (available: %v)", decision.NotifierType, availableNotifiers)
	}

	// Compute fingerprint for deduplication
	fingerprint := NotificationFingerprint(incident)

	// Check if notification already sent for this fingerprint
	if HasNotificationForFingerprint(incident, decision.NotifierType, decision.Target, fingerprint) {
		logger.Info("notification already sent for this fingerprint, skipping",
			"incident", incident.Name,
			"notifier", decision.NotifierType,
			"target", decision.Target,
			"fingerprint", fingerprint,
			"reason", "already_sent")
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

// getAvailableNotifiers returns a list of available notifier types.
func (nm *NotificationManager) getAvailableNotifiers() []string {
	notifiers := make([]string, 0, len(nm.notifiers))
	for k := range nm.notifiers {
		notifiers = append(notifiers, k)
	}
	return notifiers
}

// findSuccessfulDeliveriesWithThreadTS finds all successful notification deliveries that have ThreadTS.
func (nm *NotificationManager) findSuccessfulDeliveriesWithThreadTS(
	incident *v1alpha1.Incident,
) []*v1alpha1.NotificationDelivery {
	var deliveries []*v1alpha1.NotificationDelivery
	if incident.Status.Notifications == nil {
		return deliveries
	}

	for i := range incident.Status.Notifications {
		delivery := &incident.Status.Notifications[i]
		if delivery.Status == v1alpha1.NotificationStatusSuccess && delivery.ThreadTS != "" {
			deliveries = append(deliveries, delivery)
		}
	}

	return deliveries
}

// findMatchingDelivery finds a delivery matching the given notifier type and target.
func (nm *NotificationManager) findMatchingDelivery(
	deliveries []*v1alpha1.NotificationDelivery,
	notifierType, target string,
) *v1alpha1.NotificationDelivery {
	for _, delivery := range deliveries {
		if delivery.NotifierType == notifierType && delivery.Target == target {
			return delivery
		}
	}
	return nil
}

// SendResolutionNotification sends a resolution notification as a thread reply to existing notifications.
// This is called when an incident transitions to Resolved state.
func (nm *NotificationManager) SendResolutionNotification(
	ctx context.Context,
	incident *v1alpha1.Incident,
) error {
	logger := log.FromContext(ctx)

	if incident.Status.Summary.State != v1alpha1.IncidentStateResolved {
		return fmt.Errorf("incident is not in Resolved state: %s", incident.Status.Summary.State)
	}

	// Find all successful notifications for this incident that can receive thread replies
	existingDeliveries := nm.findSuccessfulDeliveriesWithThreadTS(incident)

	if len(existingDeliveries) == 0 {
		logger.Info("no existing notifications with ThreadTS found, skipping resolution notification",
			"incident", incident.Name)
		return nil // Not an error - just nothing to reply to
	}

	// Route notifications to determine targets (use same routing as initial notification)
	decisions, err := nm.router.Route(ctx, incident)
	if err != nil {
		return fmt.Errorf("failed to route resolution notifications: %w", err)
	}

	if len(decisions) == 0 {
		logger.Info("no notification routing decisions for resolution notification", "incident", incident.Name)
		return nil
	}

	// Send resolution notification as thread reply to each matching existing delivery
	successCount := nm.sendResolutionNotificationsForDecisions(ctx, incident, decisions, existingDeliveries)

	logger.Info("resolution notification sending completed",
		"incident", incident.Name,
		"successCount", successCount,
		"totalDecisions", len(decisions))

	if successCount == 0 {
		return fmt.Errorf("failed to send resolution notifications to any target")
	}

	return nil
}

// sendResolutionNotificationsForDecisions sends resolution notifications for each routing decision.
func (nm *NotificationManager) sendResolutionNotificationsForDecisions(
	ctx context.Context,
	incident *v1alpha1.Incident,
	decisions []notify.RoutingDecision,
	existingDeliveries []*v1alpha1.NotificationDelivery,
) int {
	logger := log.FromContext(ctx)
	successCount := 0

	for _, decision := range decisions {
		matchingDelivery := nm.findMatchingDelivery(existingDeliveries, decision.NotifierType, decision.Target)
		if matchingDelivery == nil {
			logger.V(1).Info("no matching existing delivery for resolution notification",
				"incident", incident.Name,
				"notifier", decision.NotifierType,
				"target", decision.Target)
			continue
		}

		// Send resolution notification as thread reply
		if err := nm.sendResolutionNotification(ctx, incident, decision, matchingDelivery); err != nil {
			logger.Error(err, "failed to send resolution notification",
				"incident", incident.Name,
				"notifier", decision.NotifierType,
				"target", decision.Target)
			// Continue with other notifiers
		} else {
			successCount++
		}
	}

	return successCount
}

// sendResolutionNotification sends a resolution notification as a thread reply.
func (nm *NotificationManager) sendResolutionNotification(
	ctx context.Context,
	incident *v1alpha1.Incident,
	decision notify.RoutingDecision,
	existingDelivery *v1alpha1.NotificationDelivery,
) error {
	logger := log.FromContext(ctx)

	notifier, ok := nm.notifiers[decision.NotifierType]
	if !ok {
		availableNotifiers := nm.getAvailableNotifiers()
		logger.Error(fmt.Errorf("notifier %s not initialized", decision.NotifierType),
			"notifier not found for resolution notification",
			"incident", incident.Name,
			"notifier", decision.NotifierType,
			"availableNotifiers", availableNotifiers,
			"reason", "notifier_not_initialized")
		return fmt.Errorf("notifier %s not initialized (available: %v)", decision.NotifierType, availableNotifiers)
	}

	// Create delivery context with ThreadTS for thread reply
	deliveryContext := &notify.DeliveryContext{
		ExistingDelivery: existingDelivery,
		Target:           decision.Target,
		IsResolution:     true, // Indicate this is a resolution notification
	}

	result, err := notifier.Notify(ctx, incident, deliveryContext)
	if err != nil {
		// Record failure
		notify.RecordDelivery(incident, decision.NotifierType, decision.Target, result)
		return fmt.Errorf("resolution notification delivery failed: %w", err)
	}

	// Record success
	notify.RecordDelivery(incident, decision.NotifierType, decision.Target, result)

	logger.Info("resolution notification sent successfully",
		"incident", incident.Name,
		"notifier", decision.NotifierType,
		"target", decision.Target,
		"threadTS", existingDelivery.ThreadTS)

	return nil
}
