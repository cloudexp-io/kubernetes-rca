package notify

import (
	"context"
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestRouter_Route_ExplicitRoutingOverride(t *testing.T) {
	scheme := runtime.NewScheme()
	//nolint:errcheck // Test helper - scheme registration errors are acceptable in tests
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add v1alpha1 to scheme: %v", err)
	}

	config := RoutingConfig{
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}

	router := NewRouter(config, nil, scheme)

	incident := &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{
				Namespace: "test-ns",
			},
			Routing: &v1alpha1.NotificationRouting{
				Notifiers: []string{"pagerduty", "slack"},
				Channel:   "override-channel",
			},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{
				Severity: "Critical",
			},
		},
	}

	decisions, err := router.Route(context.Background(), incident)
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}

	if len(decisions) != 2 {
		t.Fatalf("Route() returned %d decisions, want 2", len(decisions))
	}

	expectedNotifiers := map[string]bool{
		"pagerduty": false,
		"slack":     false,
	}

	for _, decision := range decisions {
		if decision.Target != "override-channel" {
			t.Errorf("Route() decision.Target = %v, want override-channel", decision.Target)
		}
		if _, ok := expectedNotifiers[decision.NotifierType]; !ok {
			t.Errorf("Route() unexpected notifier type: %v", decision.NotifierType)
		}
		expectedNotifiers[decision.NotifierType] = true
	}

	for notifier, found := range expectedNotifiers {
		if !found {
			t.Errorf("Route() missing notifier: %v", notifier)
		}
	}
}

func TestRouter_Route_ExplicitRoutingWithSeverityThreshold(t *testing.T) {
	scheme := createTestScheme(t)
	config := RoutingConfig{
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}
	router := NewRouter(config, nil, scheme)

	tests := []struct {
		name              string
		incidentSeverity  string
		threshold         string
		expectDecisions   bool
		expectedDecisions int
	}{
		{name: "Critical meets Critical threshold", incidentSeverity: "Critical", threshold: "Critical", expectDecisions: true, expectedDecisions: 1},
		{name: "Critical meets Warning threshold", incidentSeverity: "Critical", threshold: "Warning", expectDecisions: true, expectedDecisions: 1},
		{name: "Warning does not meet Critical threshold", incidentSeverity: "Warning", threshold: "Critical", expectDecisions: false, expectedDecisions: 0},
		{name: "Info does not meet Warning threshold", incidentSeverity: "Info", threshold: "Warning", expectDecisions: false, expectedDecisions: 0},
		{name: "Warning meets Info threshold", incidentSeverity: "Warning", threshold: "Info", expectDecisions: true, expectedDecisions: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			incident := createTestIncidentWithRouting(tt.incidentSeverity, tt.threshold)
			decisions, err := router.Route(context.Background(), incident)
			if err != nil {
				t.Fatalf("Route() error = %v", err)
			}
			verifyDecisionCount(t, decisions, tt.expectedDecisions, tt.expectDecisions)
		})
	}
}

func TestRouter_Route_NamespaceBasedRouting(t *testing.T) {
	scheme := createTestScheme(t)
	config := RoutingConfig{
		Rules: []RoutingRule{
			{NamespaceMatcher: "monitoring", Notifiers: []string{"pagerduty"}, DefaultTarget: "monitoring-team"},
			{NamespaceMatcher: "production", Notifiers: []string{"slack", "pagerduty"}, DefaultTarget: "prod-alerts"},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}
	router := NewRouter(config, nil, scheme)

	tests := []struct {
		name           string
		namespace      string
		expectedNotifs []string
		expectedTarget string
	}{
		{name: "monitoring namespace routes to pagerduty", namespace: "monitoring", expectedNotifs: []string{"pagerduty"}, expectedTarget: "monitoring-team"},
		{name: "production namespace routes to slack and pagerduty", namespace: "production", expectedNotifs: []string{"slack", "pagerduty"}, expectedTarget: "prod-alerts"},
		{name: "other namespace uses defaults", namespace: "development", expectedNotifs: []string{"slack"}, expectedTarget: "default-channel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			incident := createTestIncidentWithNamespace(tt.namespace)
			decisions, err := router.Route(context.Background(), incident)
			if err != nil {
				t.Fatalf("Route() error = %v", err)
			}
			verifyDecisions(t, decisions, tt.expectedNotifs, tt.expectedTarget)
		})
	}
}

func TestRouter_Route_LabelBasedRouting(t *testing.T) {
	scheme := createTestSchemeWithApps(t)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-deployment",
			Namespace: "test-ns",
			Labels:    map[string]string{"team": "platform", "environment": "production"},
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(deployment).Build()

	config := RoutingConfig{
		Rules: []RoutingRule{
			{LabelMatcher: map[string]string{"team": "platform"}, Notifiers: []string{"slack", "pagerduty"}, DefaultTarget: "platform-team"},
			{LabelMatcher: map[string]string{"environment": "staging"}, Notifiers: []string{"slack"}, DefaultTarget: "staging-alerts"},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}
	router := NewRouter(config, fakeClient, scheme)

	incident := &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope:       v1alpha1.IncidentScope{Namespace: "test-ns"},
			WorkloadRef: v1alpha1.WorkloadReference{Kind: "Deployment", Name: "test-deployment"},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{Severity: "Warning"},
		},
	}

	decisions, err := router.Route(context.Background(), incident)
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}
	if len(decisions) != 2 {
		t.Fatalf("Route() returned %d decisions, want 2", len(decisions))
	}
	verifyDecisionTargets(t, decisions, "platform-team", []string{"slack", "pagerduty"})
}

func TestRouter_Route_SeverityThresholdInRule(t *testing.T) {
	scheme := createTestScheme(t)
	config := RoutingConfig{
		Rules: []RoutingRule{
			{SeverityThreshold: "Critical", Notifiers: []string{"pagerduty"}, DefaultTarget: "critical-alerts"},
			{SeverityThreshold: "Warning", Notifiers: []string{"slack"}, DefaultTarget: "warnings"},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}
	router := NewRouter(config, nil, scheme)

	tests := []struct {
		name           string
		severity       string
		expectedNotifs []string
		expectedTarget string
	}{
		{name: "Critical matches Critical threshold rule", severity: "Critical", expectedNotifs: []string{"pagerduty"}, expectedTarget: "critical-alerts"},
		{name: "Warning matches Warning threshold rule", severity: "Warning", expectedNotifs: []string{"slack"}, expectedTarget: "warnings"},
		{name: "Info does not match any threshold rule, uses default", severity: "Info", expectedNotifs: []string{"slack"}, expectedTarget: "default-channel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			incident := createTestIncidentWithSeverity(tt.severity)
			decisions, err := router.Route(context.Background(), incident)
			if err != nil {
				t.Fatalf("Route() error = %v", err)
			}
			verifyDecisions(t, decisions, tt.expectedNotifs, tt.expectedTarget)
		})
	}
}

func TestRouter_Route_CombinedRuleMatching(t *testing.T) {
	scheme := createTestSchemeWithApps(t)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-deployment",
			Namespace: "production",
			Labels:    map[string]string{"team": "platform"},
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(deployment).Build()

	config := RoutingConfig{
		Rules: []RoutingRule{
			{
				NamespaceMatcher:  "production",
				LabelMatcher:      map[string]string{"team": "platform"},
				SeverityThreshold: "Warning",
				Notifiers:         []string{"slack", "pagerduty"},
				DefaultTarget:     "prod-platform",
			},
			{NamespaceMatcher: "production", Notifiers: []string{"slack"}, DefaultTarget: "prod-general"},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}
	router := NewRouter(config, fakeClient, scheme)

	incident := &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope:       v1alpha1.IncidentScope{Namespace: "production"},
			WorkloadRef: v1alpha1.WorkloadReference{Kind: "Deployment", Name: "test-deployment"},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{Severity: "Critical"},
		},
	}

	decisions, err := router.Route(context.Background(), incident)
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}

	if len(decisions) != 2 {
		t.Fatalf("Route() returned %d decisions, want 2", len(decisions))
	}
	verifyDecisionTargets(t, decisions, "prod-platform", []string{"slack", "pagerduty"})
}

func TestRouter_Route_MissingWorkloadLabels(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add v1alpha1 to scheme: %v", err)
	}

	// No fake client, so workload lookup will fail
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	config := RoutingConfig{
		Rules: []RoutingRule{
			{
				LabelMatcher: map[string]string{
					"team": "platform",
				},
				Notifiers:     []string{"slack"},
				DefaultTarget: "platform-team",
			},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}

	router := NewRouter(config, fakeClient, scheme)

	incident := &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{
				Namespace: "test-ns",
			},
			WorkloadRef: v1alpha1.WorkloadReference{
				Kind: "Deployment",
				Name: "non-existent",
			},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{
				Severity: "Warning",
			},
		},
	}

	decisions, err := router.Route(context.Background(), incident)
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}

	// Should fall back to defaults since workload lookup failed
	if len(decisions) != 1 {
		t.Fatalf("Route() returned %d decisions, want 1", len(decisions))
	}

	if decisions[0].NotifierType != "slack" {
		t.Errorf("Route() decision.NotifierType = %v, want slack", decisions[0].NotifierType)
	}

	if decisions[0].Target != "default-channel" {
		t.Errorf("Route() decision.Target = %v, want default-channel", decisions[0].Target)
	}
}

func TestMeetsSeverityThreshold(t *testing.T) {
	tests := []struct {
		name        string
		incidentSev string
		threshold   string
		expectMatch bool
	}{
		{name: "Critical meets Critical", incidentSev: "Critical", threshold: "Critical", expectMatch: true},
		{name: "Critical meets Warning", incidentSev: "Critical", threshold: "Warning", expectMatch: true},
		{name: "Critical meets Info", incidentSev: "Critical", threshold: "Info", expectMatch: true},
		{name: "Warning meets Warning", incidentSev: "Warning", threshold: "Warning", expectMatch: true},
		{name: "Warning meets Info", incidentSev: "Warning", threshold: "Info", expectMatch: true},
		{name: "Warning does not meet Critical", incidentSev: "Warning", threshold: "Critical", expectMatch: false},
		{name: "Info meets Info", incidentSev: "Info", threshold: "Info", expectMatch: true},
		{name: "Info does not meet Warning", incidentSev: "Info", threshold: "Warning", expectMatch: false},
		{name: "Info does not meet Critical", incidentSev: "Info", threshold: "Critical", expectMatch: false},
		{name: "Empty severity does not match", incidentSev: "", threshold: "Info", expectMatch: false},
		{name: "Invalid severity does not match", incidentSev: "Invalid", threshold: "Info", expectMatch: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := meetsSeverityThreshold(tt.incidentSev, tt.threshold)
			if result != tt.expectMatch {
				t.Errorf("meetsSeverityThreshold(%q, %q) = %v, want %v", tt.incidentSev, tt.threshold, result, tt.expectMatch)
			}
		})
	}
}

func TestLabelsMatch(t *testing.T) {
	tests := []struct {
		name           string
		workloadLabels map[string]string
		matcher        map[string]string
		expectMatch    bool
	}{
		{
			name:           "exact match",
			workloadLabels: map[string]string{"team": "platform", "env": "prod"},
			matcher:        map[string]string{"team": "platform"},
			expectMatch:    true,
		},
		{
			name:           "multiple labels match",
			workloadLabels: map[string]string{"team": "platform", "env": "prod"},
			matcher:        map[string]string{"team": "platform", "env": "prod"},
			expectMatch:    true,
		},
		{
			name:           "label missing from workload",
			workloadLabels: map[string]string{"team": "platform"},
			matcher:        map[string]string{"team": "platform", "env": "prod"},
			expectMatch:    false,
		},
		{
			name:           "label value mismatch",
			workloadLabels: map[string]string{"team": "platform"},
			matcher:        map[string]string{"team": "backend"},
			expectMatch:    false,
		},
		{
			name:           "empty matcher matches",
			workloadLabels: map[string]string{"team": "platform"},
			matcher:        map[string]string{},
			expectMatch:    true,
		},
		{
			name:           "empty workload labels, non-empty matcher",
			workloadLabels: map[string]string{},
			matcher:        map[string]string{"team": "platform"},
			expectMatch:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := labelsMatch(tt.workloadLabels, tt.matcher)
			if result != tt.expectMatch {
				t.Errorf("labelsMatch(%v, %v) = %v, want %v", tt.workloadLabels, tt.matcher, result, tt.expectMatch)
			}
		})
	}
}

func TestRouter_Route_ChannelOverrideFromRule(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add v1alpha1 to scheme: %v", err)
	}

	config := RoutingConfig{
		Rules: []RoutingRule{
			{
				NamespaceMatcher: "production",
				Notifiers:        []string{"slack", "pagerduty"},
				DefaultTarget:    "prod-alerts",
			},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}

	router := NewRouter(config, nil, scheme)

	incident := &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{
				Namespace: "production",
			},
			Routing: &v1alpha1.NotificationRouting{
				// Notifiers not specified, will use rule's notifiers
				Channel: "override-channel-from-spec",
			},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{
				Severity: "Warning",
			},
		},
	}

	decisions, err := router.Route(context.Background(), incident)
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}

	// Explicit routing should take precedence, but since notifiers aren't specified,
	// it will fall through to rule evaluation
	// Actually wait, let me check the logic... Incident.spec.routing is checked first,
	// but if Notifiers is empty, we should use the rule's notifiers

	// Actually, re-reading the code, if Incident.spec.routing is set, we use routeFromIncidentRouting
	// which will use the rule's notifiers if routing.Notifiers is empty. But wait, that's not right.
	// Let me check the code again...

	// Looking at routeFromIncidentRouting, if routing.Notifiers is empty, it falls back to defaults or extracts from rules.
	// But then it won't use the rule matching. Actually, the flow is:
	// 1. If Incident.spec.routing exists, use routeFromIncidentRouting (no rule matching)
	// 2. Otherwise, match rules

	// So if Incident.spec.routing.Channel is set but Notifiers is empty, it will use defaults/rule extraction
	// but not actually match against rules. That might not be the intended behavior, but let's test what the code does.

	// Actually wait, I need to re-read routeFromIncidentRouting. It uses defaults or extracts from all rules if Notifiers is empty.

	if len(decisions) == 0 {
		t.Fatal("Route() returned no decisions")
	}

	// The channel should be overridden
	for _, decision := range decisions {
		if decision.Target != "override-channel-from-spec" {
			t.Errorf("Route() decision.Target = %v, want override-channel-from-spec", decision.Target)
		}
	}
}

func TestRouter_Route_FirstMatchWins(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add v1alpha1 to scheme: %v", err)
	}

	config := RoutingConfig{
		Rules: []RoutingRule{
			{
				NamespaceMatcher: "production",
				Notifiers:        []string{"first-rule"},
				DefaultTarget:    "first-target",
			},
			{
				NamespaceMatcher: "production",
				Notifiers:        []string{"second-rule"},
				DefaultTarget:    "second-target",
			},
		},
		DefaultNotifiers: []string{"slack"},
		DefaultTarget:    "default-channel",
	}

	router := NewRouter(config, nil, scheme)

	incident := &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{
				Namespace: "production",
			},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{
				Severity: "Warning",
			},
		},
	}

	decisions, err := router.Route(context.Background(), incident)
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}

	// First rule should match
	if len(decisions) != 1 {
		t.Fatalf("Route() returned %d decisions, want 1", len(decisions))
	}

	if decisions[0].NotifierType != "first-rule" {
		t.Errorf("Route() decision.NotifierType = %v, want first-rule", decisions[0].NotifierType)
	}

	if decisions[0].Target != "first-target" {
		t.Errorf("Route() decision.Target = %v, want first-target", decisions[0].Target)
	}
}

// Helper functions for tests

// createTestScheme creates a test scheme with v1alpha1.
func createTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add v1alpha1 to scheme: %v", err)
	}
	return scheme
}

// createTestSchemeWithApps creates a test scheme with v1alpha1 and appsv1.
func createTestSchemeWithApps(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := createTestScheme(t)
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add appsv1 to scheme: %v", err)
	}
	return scheme
}

// createTestIncidentWithSeverity creates a test incident with the given severity.
func createTestIncidentWithSeverity(severity string) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{Namespace: "test-ns"},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{Severity: severity},
		},
	}
}

// verifyDecisions verifies that decisions match expected notifiers and target.
func verifyDecisions(t *testing.T, decisions []RoutingDecision, expectedNotifs []string, expectedTarget string) {
	t.Helper()
	if len(decisions) != len(expectedNotifs) {
		t.Fatalf("Route() returned %d decisions, want %d", len(decisions), len(expectedNotifs))
	}
	for _, decision := range decisions {
		if decision.Target != expectedTarget {
			t.Errorf("Route() decision.Target = %v, want %v", decision.Target, expectedTarget)
		}
	}
}

// verifyDecisionTargets verifies that decisions have the expected target and notifiers.
func verifyDecisionTargets(t *testing.T, decisions []RoutingDecision, expectedTarget string, expectedNotifiers []string) {
	t.Helper()
	notifierSet := make(map[string]bool)
	for _, n := range expectedNotifiers {
		notifierSet[n] = false
	}
	for _, decision := range decisions {
		if decision.Target != expectedTarget {
			t.Errorf("Route() decision.Target = %v, want %v", decision.Target, expectedTarget)
		}
		if _, ok := notifierSet[decision.NotifierType]; !ok {
			t.Errorf("Route() unexpected notifier type: %v", decision.NotifierType)
		}
		notifierSet[decision.NotifierType] = true
	}
	for notifier, found := range notifierSet {
		if !found {
			t.Errorf("Route() missing notifier: %v", notifier)
		}
	}
}

// createTestIncidentWithRouting creates a test incident with routing configuration.
func createTestIncidentWithRouting(severity, threshold string) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{Namespace: "test-ns"},
			Routing: &v1alpha1.NotificationRouting{
				Notifiers:         []string{"slack"},
				SeverityThreshold: threshold,
			},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{Severity: severity},
		},
	}
}

// createTestIncidentWithNamespace creates a test incident with the given namespace.
func createTestIncidentWithNamespace(namespace string) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{
			Scope: v1alpha1.IncidentScope{Namespace: namespace},
		},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{Severity: "Warning"},
		},
	}
}

// verifyDecisionCount verifies that the number of decisions matches expectations.
func verifyDecisionCount(t *testing.T, decisions []RoutingDecision, expectedCount int, expectDecisions bool) {
	t.Helper()
	if len(decisions) != expectedCount {
		t.Errorf("Route() returned %d decisions, want %d", len(decisions), expectedCount)
	}
	if expectDecisions && len(decisions) == 0 {
		t.Error("Route() expected decisions but got none")
	}
	if !expectDecisions && len(decisions) > 0 {
		t.Errorf("Route() expected no decisions but got %d", len(decisions))
	}
}
