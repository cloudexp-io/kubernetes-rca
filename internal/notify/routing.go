package notify

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// RoutingRule defines a routing rule for notifications.
type RoutingRule struct {
	// LabelMatcher matches incidents by workload labels (empty for no label matching).
	LabelMatcher map[string]string

	// Notifiers is a list of notifier types to use (e.g., "slack", "pagerduty", "alertmanager").
	Notifiers []string

	// NamespaceMatcher matches incidents by namespace (exact match or empty for all).
	NamespaceMatcher string

	// SeverityThreshold is the minimum severity required (Info, Warning, Critical).
	// Empty means no severity threshold.
	SeverityThreshold string

	// DefaultTarget is the default target for each notifier (e.g., channel name, service ID).
	// This can be overridden by Incident.spec.routing.Channel or routing-specific targets.
	DefaultTarget string
}

// RoutingConfig holds the routing configuration.
type RoutingConfig struct {
	// Rules are evaluated in order, first match wins (after explicit Incident.spec.routing override).
	Rules []RoutingRule

	// DefaultNotifiers are used if no rules match and no Incident.spec.routing is set.
	DefaultNotifiers []string

	// DefaultTarget is used for default notifiers.
	DefaultTarget string
}

// RoutingDecision represents a decision to send a notification to a specific notifier/target.
type RoutingDecision struct {
	NotifierType string
	Target       string
}

// Router handles notification routing decisions.
type Router struct {
	config RoutingConfig
	client client.Reader // Use Reader to avoid requiring list/watch permissions
	scheme *runtime.Scheme
}

// NewRouter creates a new router with the given configuration.
// Uses client.Reader (non-cached) to avoid requiring list/watch RBAC permissions
// for workload resources when fetching labels.
func NewRouter(config RoutingConfig, k8sClient client.Reader, scheme *runtime.Scheme) *Router {
	return &Router{
		config: config,
		client: k8sClient,
		scheme: scheme,
	}
}

// Route determines which notifiers should receive notifications for an incident.
// It returns a list of routing decisions based on:
// 1. Explicit Incident.spec.routing (highest priority)
// 2. Routing rules (namespace, workload labels, severity threshold)
// 3. Default configuration (fallback)
//
// Routing supports multiple notifiers simultaneously.
func (r *Router) Route(ctx context.Context, incident *v1alpha1.Incident) ([]RoutingDecision, error) {
	// Step 1: Check for explicit Incident.spec.routing override (highest priority)
	if incident.Spec.Routing != nil {
		return r.routeFromIncidentRouting(incident), nil
	}

	// Step 2: Get workload labels if possible (for label-based routing)
	workloadLabels, err := r.getWorkloadLabels(ctx, incident)
	if err != nil {
		// If we can't get workload labels, continue without them (not fatal)
		// This allows routing to work even if the workload resource doesn't exist
		workloadLabels = map[string]string{}
	}

	// Step 3: Evaluate routing rules (first match wins)
	for _, rule := range r.config.Rules {
		if r.ruleMatches(incident, workloadLabels, &rule) {
			return r.decisionsFromRule(incident, &rule), nil
		}
	}

	// Step 4: Fall back to default configuration
	return r.decisionsFromDefaults(incident), nil
}

// routeFromIncidentRouting routes based on explicit Incident.spec.routing configuration.
func (r *Router) routeFromIncidentRouting(incident *v1alpha1.Incident) []RoutingDecision {
	routing := incident.Spec.Routing
	decisions := []RoutingDecision{}

	// If Incident.spec.routing.Notifiers is specified, use those
	// Otherwise, use all configured notifiers from rules/defaults
	notifiers := routing.Notifiers
	if len(notifiers) == 0 {
		// If no notifiers specified, try to determine from config
		// This is a fallback - ideally Incident.spec.routing.Notifiers should be set
		if len(r.config.DefaultNotifiers) > 0 {
			notifiers = r.config.DefaultNotifiers
		} else {
			// Extract unique notifiers from all rules
			notifierSet := make(map[string]bool)
			for _, rule := range r.config.Rules {
				for _, n := range rule.Notifiers {
					notifierSet[n] = true
				}
			}
			for n := range notifierSet {
				notifiers = append(notifiers, n)
			}
		}
	}

	// Determine target: use Incident.spec.routing.Channel if set, otherwise use DefaultTarget
	target := routing.Channel
	if target == "" {
		target = r.config.DefaultTarget
	}

	// Apply severity threshold if specified
	incidentSeverity := ""
	if incident.Status.Classification != nil {
		incidentSeverity = incident.Status.Classification.Severity
	}

	if routing.SeverityThreshold != "" && !meetsSeverityThreshold(incidentSeverity, routing.SeverityThreshold) {
		// Severity threshold not met - return empty decisions
		return []RoutingDecision{}
	}

	// Create decisions for each notifier
	for _, notifierType := range notifiers {
		decisions = append(decisions, RoutingDecision{
			NotifierType: notifierType,
			Target:       target,
		})
	}

	return decisions
}

// ruleMatches checks if a routing rule matches the incident.
func (r *Router) ruleMatches(incident *v1alpha1.Incident, workloadLabels map[string]string, rule *RoutingRule) bool {
	// Check namespace match
	if rule.NamespaceMatcher != "" && incident.Spec.Scope.Namespace != rule.NamespaceMatcher {
		return false
	}

	// Check label match
	if len(rule.LabelMatcher) > 0 {
		if !labelsMatch(workloadLabels, rule.LabelMatcher) {
			return false
		}
	}

	// Check severity threshold
	if rule.SeverityThreshold != "" {
		incidentSeverity := ""
		if incident.Status.Classification != nil {
			incidentSeverity = incident.Status.Classification.Severity
		}
		if !meetsSeverityThreshold(incidentSeverity, rule.SeverityThreshold) {
			return false
		}
	}

	return true
}

// decisionsFromRule creates routing decisions from a matching rule.
func (r *Router) decisionsFromRule(incident *v1alpha1.Incident, rule *RoutingRule) []RoutingDecision {
	decisions := []RoutingDecision{}

	// Determine target: prefer Incident.spec.routing.Channel if set, otherwise use rule default
	target := rule.DefaultTarget
	if incident.Spec.Routing != nil && incident.Spec.Routing.Channel != "" {
		target = incident.Spec.Routing.Channel
	}
	if target == "" {
		target = r.config.DefaultTarget
	}

	for _, notifierType := range rule.Notifiers {
		decisions = append(decisions, RoutingDecision{
			NotifierType: notifierType,
			Target:       target,
		})
	}

	return decisions
}

// decisionsFromDefaults creates routing decisions from default configuration.
func (r *Router) decisionsFromDefaults(incident *v1alpha1.Incident) []RoutingDecision {
	decisions := []RoutingDecision{}

	target := r.config.DefaultTarget
	if incident.Spec.Routing != nil && incident.Spec.Routing.Channel != "" {
		target = incident.Spec.Routing.Channel
	}

	for _, notifierType := range r.config.DefaultNotifiers {
		decisions = append(decisions, RoutingDecision{
			NotifierType: notifierType,
			Target:       target,
		})
	}

	return decisions
}

// getWorkloadLabels retrieves labels from the workload resource.
func (r *Router) getWorkloadLabels(ctx context.Context, incident *v1alpha1.Incident) (map[string]string, error) {
	if r.client == nil {
		return nil, fmt.Errorf("no client available to fetch workload labels")
	}

	workloadRef := incident.Spec.WorkloadRef
	namespace := incident.Spec.Scope.Namespace
	nn := types.NamespacedName{Namespace: namespace, Name: workloadRef.Name}

	var labels map[string]string

	switch workloadRef.Kind {
	case "Deployment":
		var dep appsv1.Deployment
		if err := r.client.Get(ctx, nn, &dep); err != nil {
			return nil, fmt.Errorf("failed to get Deployment: %w", err)
		}
		labels = dep.Labels
	case "StatefulSet":
		var sts appsv1.StatefulSet
		if err := r.client.Get(ctx, nn, &sts); err != nil {
			return nil, fmt.Errorf("failed to get StatefulSet: %w", err)
		}
		labels = sts.Labels
	case "DaemonSet":
		var ds appsv1.DaemonSet
		if err := r.client.Get(ctx, nn, &ds); err != nil {
			return nil, fmt.Errorf("failed to get DaemonSet: %w", err)
		}
		labels = ds.Labels
	case "ReplicaSet":
		var rs appsv1.ReplicaSet
		if err := r.client.Get(ctx, nn, &rs); err != nil {
			return nil, fmt.Errorf("failed to get ReplicaSet: %w", err)
		}
		labels = rs.Labels
	case "Job":
		var job batchv1.Job
		if err := r.client.Get(ctx, nn, &job); err != nil {
			return nil, fmt.Errorf("failed to get Job: %w", err)
		}
		labels = job.Labels
	case "CronJob":
		var cj batchv1.CronJob
		if err := r.client.Get(ctx, nn, &cj); err != nil {
			return nil, fmt.Errorf("failed to get CronJob: %w", err)
		}
		labels = cj.Labels
	default:
		return nil, fmt.Errorf("unsupported workload kind: %s", workloadRef.Kind)
	}

	// Return empty map instead of nil if labels is nil
	if labels == nil {
		return map[string]string{}, nil
	}

	return labels, nil
}

// labelsMatch checks if workload labels match the label matcher.
// All labels in the matcher must be present and match.
func labelsMatch(workloadLabels, matcher map[string]string) bool {
	for key, value := range matcher {
		if workloadValue, ok := workloadLabels[key]; !ok || workloadValue != value {
			return false
		}
	}
	return true
}

// meetsSeverityThreshold checks if the incident severity meets the threshold.
// Severity levels: Info < Warning < Critical
func meetsSeverityThreshold(incidentSeverity, threshold string) bool {
	if incidentSeverity == "" {
		return false
	}

	severityLevels := map[string]int{
		"Info":     1,
		"Warning":  2,
		"Critical": 3,
	}

	incidentLevel, ok1 := severityLevels[incidentSeverity]
	thresholdLevel, ok2 := severityLevels[threshold]

	if !ok1 || !ok2 {
		return false
	}

	return incidentLevel >= thresholdLevel
}
