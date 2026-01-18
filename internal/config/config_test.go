package config

import (
	"os"
	"testing"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear environment variables
	clearEnv()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed with defaults: %v", err)
	}

	// Verify defaults
	if cfg.DefaultDedupeWindowSeconds != 3600 {
		t.Errorf("DefaultDedupeWindowSeconds = %d, want 3600", cfg.DefaultDedupeWindowSeconds)
	}
	if cfg.AIEnabled != false {
		t.Errorf("AIEnabled = %v, want false", cfg.AIEnabled)
	}
	if cfg.AIConfidenceThreshold != 0.8 {
		t.Errorf("AIConfidenceThreshold = %f, want 0.8", cfg.AIConfidenceThreshold)
	}
	if cfg.AIProvider != providerVertex {
		t.Errorf("AIProvider = %q, want vertex", cfg.AIProvider)
	}
	if cfg.MaxIncidentAgeSeconds != 86400 {
		t.Errorf("MaxIncidentAgeSeconds = %d, want 86400", cfg.MaxIncidentAgeSeconds)
	}
	if cfg.MaxConcurrentReconciles != 5 {
		t.Errorf("MaxConcurrentReconciles = %d, want 5", cfg.MaxConcurrentReconciles)
	}
	if cfg.SeverityThreshold != "Warning" {
		t.Errorf("SeverityThreshold = %q, want Warning", cfg.SeverityThreshold)
	}

	// Verify evidence caps defaults
	if cfg.EvidenceCaps.EventTimeWindowSeconds != 600 {
		t.Errorf("EvidenceCaps.EventTimeWindowSeconds = %d, want 600", cfg.EvidenceCaps.EventTimeWindowSeconds)
	}
	if cfg.EvidenceCaps.MaxEvents != 30 {
		t.Errorf("EvidenceCaps.MaxEvents = %d, want 30", cfg.EvidenceCaps.MaxEvents)
	}
	if cfg.EvidenceCaps.LogPreCrashWindowSeconds != 300 {
		t.Errorf("EvidenceCaps.LogPreCrashWindowSeconds = %d, want 300", cfg.EvidenceCaps.LogPreCrashWindowSeconds)
	}
	if cfg.EvidenceCaps.LogPreCrashMaxLines != 500 {
		t.Errorf("EvidenceCaps.LogPreCrashMaxLines = %d, want 500", cfg.EvidenceCaps.LogPreCrashMaxLines)
	}
	if cfg.EvidenceCaps.LogPostStartWindowSeconds != 60 {
		t.Errorf("EvidenceCaps.LogPostStartWindowSeconds = %d, want 60", cfg.EvidenceCaps.LogPostStartWindowSeconds)
	}
	if cfg.EvidenceCaps.LogPostStartMaxLines != 100 {
		t.Errorf("EvidenceCaps.LogPostStartMaxLines = %d, want 100", cfg.EvidenceCaps.LogPostStartMaxLines)
	}
	if cfg.EvidenceCaps.LogMaxTotalSizeBytes != 131072 {
		t.Errorf("EvidenceCaps.LogMaxTotalSizeBytes = %d, want 131072", cfg.EvidenceCaps.LogMaxTotalSizeBytes)
	}
}

func TestLoad_DedupeWindow(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		want    int64
		wantErr bool
	}{
		{
			name:    "valid value",
			envVal:  "7200",
			want:    7200,
			wantErr: false,
		},
		{
			name:    "zero value",
			envVal:  "0",
			want:    0,
			wantErr: false,
		},
		{
			name:    "invalid value",
			envVal:  "invalid",
			wantErr: true,
		},
		{
			name:    "negative value",
			envVal:  "-1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("DEDUPE_WINDOW_SECONDS", tt.envVal)
			defer os.Unsetenv("DEDUPE_WINDOW_SECONDS")

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && cfg.DefaultDedupeWindowSeconds != tt.want {
				t.Errorf("DefaultDedupeWindowSeconds = %d, want %d", cfg.DefaultDedupeWindowSeconds, tt.want)
			}
		})
	}
}

func TestLoad_Concurrency(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		want    int
		wantErr bool
	}{
		{
			name:    "valid value",
			envVal:  "10",
			want:    10,
			wantErr: false,
		},
		{
			name:    "minimum value",
			envVal:  "1",
			want:    1,
			wantErr: false,
		},
		{
			name:    "invalid value",
			envVal:  "invalid",
			wantErr: true,
		},
		{
			name:    "zero value",
			envVal:  "0",
			wantErr: true,
		},
		{
			name:    "negative value",
			envVal:  "-1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("WORKER_MAX_CONCURRENT_RECONCILES", tt.envVal)
			defer os.Unsetenv("WORKER_MAX_CONCURRENT_RECONCILES")

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && cfg.MaxConcurrentReconciles != tt.want {
				t.Errorf("MaxConcurrentReconciles = %d, want %d", cfg.MaxConcurrentReconciles, tt.want)
			}
		})
	}
}

func TestLoad_AIConfidenceThreshold(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		want    float64
		wantErr bool
	}{
		{
			name:    "valid value",
			envVal:  "0.9",
			want:    0.9,
			wantErr: false,
		},
		{
			name:    "minimum value",
			envVal:  "0.0",
			want:    0.0,
			wantErr: false,
		},
		{
			name:    "maximum value",
			envVal:  "1.0",
			want:    1.0,
			wantErr: false,
		},
		{
			name:    "invalid value",
			envVal:  "invalid",
			wantErr: true,
		},
		{
			name:    "negative value",
			envVal:  "-0.1",
			wantErr: true,
		},
		{
			name:    "value above 1.0",
			envVal:  "1.1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("AI_CONFIDENCE_THRESHOLD", tt.envVal)
			defer os.Unsetenv("AI_CONFIDENCE_THRESHOLD")

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && cfg.AIConfidenceThreshold != tt.want {
				t.Errorf("AIConfidenceThreshold = %f, want %f", cfg.AIConfidenceThreshold, tt.want)
			}
		})
	}
}

func TestLoad_AIProvider(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		wantErr bool
	}{
		{
			name:    "vertex",
			envVal:  "vertex",
			wantErr: false,
		},
		{
			name:    "openai",
			envVal:  "openai",
			wantErr: false,
		},
		{
			name:    "anthropic",
			envVal:  "anthropic",
			wantErr: false,
		},
		{
			name:    "invalid provider",
			envVal:  "invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("AI_PROVIDER", tt.envVal)
			defer os.Unsetenv("AI_PROVIDER")

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && cfg.AIProvider != tt.envVal {
				t.Errorf("AIProvider = %q, want %q", cfg.AIProvider, tt.envVal)
			}
		})
	}
}

func TestLoad_AIProviderRequirements(t *testing.T) {
	tests := []struct {
		name       string
		aiEnabled  string
		provider   string
		gcpProject string
		secretName string
		wantErr    bool
	}{
		{
			name:       "vertex requires GCP_PROJECT_ID when enabled",
			aiEnabled:  "true",
			provider:   "vertex",
			gcpProject: "",
			wantErr:    true,
		},
		{
			name:       "vertex with GCP_PROJECT_ID",
			aiEnabled:  "true",
			provider:   "vertex",
			gcpProject: "my-project",
			wantErr:    false,
		},
		{
			name:       "openai requires AI_API_KEY_SECRET_NAME when enabled",
			aiEnabled:  "true",
			provider:   "openai",
			secretName: "",
			wantErr:    true,
		},
		{
			name:       "openai with AI_API_KEY_SECRET_NAME",
			aiEnabled:  "true",
			provider:   "openai",
			secretName: "api-key-secret",
			wantErr:    false,
		},
		{
			name:       "anthropic requires AI_API_KEY_SECRET_NAME when enabled",
			aiEnabled:  "true",
			provider:   "anthropic",
			secretName: "",
			wantErr:    true,
		},
		{
			name:       "disabled AI doesn't require provider config",
			aiEnabled:  "false",
			provider:   "vertex",
			gcpProject: "",
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("AI_ENABLED", tt.aiEnabled)
			os.Setenv("AI_PROVIDER", tt.provider)
			if tt.gcpProject != "" {
				os.Setenv("GCP_PROJECT_ID", tt.gcpProject)
			}
			if tt.secretName != "" {
				os.Setenv("AI_API_KEY_SECRET_NAME", tt.secretName)
			}
			defer func() {
				os.Unsetenv("AI_ENABLED")
				os.Unsetenv("AI_PROVIDER")
				os.Unsetenv("GCP_PROJECT_ID")
				os.Unsetenv("AI_API_KEY_SECRET_NAME")
			}()

			_, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoad_EvidenceCaps(t *testing.T) {
	tests := []struct {
		name    string
		envVar  string
		envVal  string
		wantErr bool
	}{
		{
			name:    "valid event time window",
			envVar:  "EVIDENCE_EVENT_TIME_WINDOW_SECONDS",
			envVal:  "900",
			wantErr: false,
		},
		{
			name:    "invalid event time window",
			envVar:  "EVIDENCE_EVENT_TIME_WINDOW_SECONDS",
			envVal:  "invalid",
			wantErr: true,
		},
		{
			name:    "valid max events",
			envVar:  "EVIDENCE_MAX_EVENTS",
			envVal:  "50",
			wantErr: false,
		},
		{
			name:    "max events zero",
			envVar:  "EVIDENCE_MAX_EVENTS",
			envVal:  "0",
			wantErr: true,
		},
		{
			name:    "valid pre-crash max lines",
			envVar:  "EVIDENCE_LOG_PRE_CRASH_MAX_LINES",
			envVal:  "1000",
			wantErr: false,
		},
		{
			name:    "pre-crash max lines zero",
			envVar:  "EVIDENCE_LOG_PRE_CRASH_MAX_LINES",
			envVal:  "0",
			wantErr: true,
		},
		{
			name:    "valid max total size",
			envVar:  "EVIDENCE_LOG_MAX_TOTAL_SIZE_BYTES",
			envVal:  "262144",
			wantErr: false,
		},
		{
			name:    "max total size too small",
			envVar:  "EVIDENCE_LOG_MAX_TOTAL_SIZE_BYTES",
			envVal:  "512",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv(tt.envVar, tt.envVal)
			defer os.Unsetenv(tt.envVar)

			_, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoad_SeverityThreshold(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		wantErr bool
	}{
		{
			name:    "Info",
			envVal:  "Info",
			wantErr: false,
		},
		{
			name:    "Warning",
			envVal:  "Warning",
			wantErr: false,
		},
		{
			name:    "Critical",
			envVal:  "Critical",
			wantErr: false,
		},
		{
			name:    "invalid severity",
			envVal:  "invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("SEVERITY_THRESHOLD", tt.envVal)
			defer os.Unsetenv("SEVERITY_THRESHOLD")

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && cfg.SeverityThreshold != tt.envVal {
				t.Errorf("SeverityThreshold = %q, want %q", cfg.SeverityThreshold, tt.envVal)
			}
		})
	}
}

func TestLoad_Notifiers(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		want    []string
		wantErr bool
	}{
		{
			name:    "single notifier",
			envVal:  "slack",
			want:    []string{"slack"},
			wantErr: false,
		},
		{
			name:    "multiple notifiers",
			envVal:  "slack,pagerduty",
			want:    []string{"slack", "pagerduty"},
			wantErr: false,
		},
		{
			name:    "all notifiers",
			envVal:  "slack,pagerduty,alertmanager",
			want:    []string{"slack", "pagerduty", "alertmanager"},
			wantErr: false,
		},
		{
			name:    "with whitespace",
			envVal:  "slack, pagerduty , alertmanager",
			want:    []string{"slack", "pagerduty", "alertmanager"},
			wantErr: false,
		},
		{
			name:    "invalid notifier",
			envVal:  "invalid",
			wantErr: true,
		},
		{
			name:    "mixed valid and invalid",
			envVal:  "slack,invalid",
			wantErr: true,
		},
		{
			name:    "empty string",
			envVal:  "",
			want:    []string{},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("NOTIFIERS", tt.envVal)
			defer os.Unsetenv("NOTIFIERS")

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if len(cfg.Notifiers) != len(tt.want) {
					t.Errorf("Notifiers length = %d, want %d", len(cfg.Notifiers), len(tt.want))
					return
				}
				for i, n := range tt.want {
					if cfg.Notifiers[i] != n {
						t.Errorf("Notifiers[%d] = %q, want %q", i, cfg.Notifiers[i], n)
					}
				}
			}
		})
	}
}

func TestLoad_TargetNamespaces(t *testing.T) {
	tests := []struct {
		name   string
		envVal string
		want   []string
	}{
		{
			name:   "single namespace",
			envVal: "default",
			want:   []string{"default"},
		},
		{
			name:   "multiple namespaces",
			envVal: "default,monitoring,production",
			want:   []string{"default", "monitoring", "production"},
		},
		{
			name:   "with whitespace",
			envVal: "default, monitoring , production",
			want:   []string{"default", "monitoring", "production"},
		},
		{
			name:   "empty string",
			envVal: "",
			want:   []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv()
			os.Setenv("TARGET_NAMESPACES", tt.envVal)
			defer os.Unsetenv("TARGET_NAMESPACES")

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() failed: %v", err)
			}

			if len(cfg.TargetNamespaces) != len(tt.want) {
				t.Errorf("TargetNamespaces length = %d, want %d", len(cfg.TargetNamespaces), len(tt.want))
				return
			}
			for i, ns := range tt.want {
				if cfg.TargetNamespaces[i] != ns {
					t.Errorf("TargetNamespaces[%d] = %q, want %q", i, cfg.TargetNamespaces[i], ns)
				}
			}
		})
	}
}

func TestValidate_AllValid(t *testing.T) {
	cfg := &Config{
		DefaultDedupeWindowSeconds: 3600,
		AIConfidenceThreshold:      0.8,
		AIProvider:                 "vertex",
		AIEnabled:                  true,
		GCPProjectID:               "my-project",
		MaxIncidentAgeSeconds:      86400,
		MaxConcurrentReconciles:    5,
		SeverityThreshold:          "Warning",
		EvidenceCaps: EvidenceCaps{
			EventTimeWindowSeconds:    600,
			MaxEvents:                 30,
			LogPreCrashWindowSeconds:  300,
			LogPreCrashMaxLines:       500,
			LogPostStartWindowSeconds: 60,
			LogPostStartMaxLines:      100,
			LogMaxTotalSizeBytes:      131072,
		},
		Notifiers: []string{"slack"},
	}

	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate() error = %v, want nil", err)
	}
}

func TestValidate_InvalidValues(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *Config
		wantErr bool
	}{
		{
			name: "negative dedupe window",
			cfg: &Config{
				DefaultDedupeWindowSeconds: -1,
			},
			wantErr: true,
		},
		{
			name: "confidence threshold too high",
			cfg: &Config{
				AIConfidenceThreshold: 1.5,
			},
			wantErr: true,
		},
		{
			name: "confidence threshold negative",
			cfg: &Config{
				AIConfidenceThreshold: -0.1,
			},
			wantErr: true,
		},
		{
			name: "invalid AI provider",
			cfg: &Config{
				AIProvider: "invalid",
			},
			wantErr: true,
		},
		{
			name: "zero concurrency",
			cfg: &Config{
				MaxConcurrentReconciles: 0,
			},
			wantErr: true,
		},
		{
			name: "negative concurrency",
			cfg: &Config{
				MaxConcurrentReconciles: -1,
			},
			wantErr: true,
		},
		{
			name: "zero max events",
			cfg: &Config{
				EvidenceCaps: EvidenceCaps{
					MaxEvents: 0,
				},
			},
			wantErr: true,
		},
		{
			name: "max total size too small",
			cfg: &Config{
				EvidenceCaps: EvidenceCaps{
					LogMaxTotalSizeBytes: 512,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid severity threshold",
			cfg: &Config{
				SeverityThreshold: "invalid",
			},
			wantErr: true,
		},
		{
			name: "invalid notifier",
			cfg: &Config{
				Notifiers: []string{"invalid"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Set defaults for fields not being tested
			if tt.cfg.DefaultDedupeWindowSeconds == 0 && tt.name != "negative dedupe window" {
				tt.cfg.DefaultDedupeWindowSeconds = 3600
			}
			if tt.cfg.AIConfidenceThreshold == 0 && tt.name != "confidence threshold too high" && tt.name != "confidence threshold negative" {
				tt.cfg.AIConfidenceThreshold = 0.8
			}
			if tt.cfg.AIProvider == "" && tt.name != "invalid AI provider" {
				tt.cfg.AIProvider = "vertex"
			}
			if tt.cfg.MaxConcurrentReconciles == 0 && tt.name != "zero concurrency" && tt.name != "negative concurrency" {
				tt.cfg.MaxConcurrentReconciles = 5
			}
			if tt.cfg.EvidenceCaps.MaxEvents == 0 && tt.name != "zero max events" {
				tt.cfg.EvidenceCaps.MaxEvents = 30
			}
			if tt.cfg.EvidenceCaps.LogMaxTotalSizeBytes == 0 && tt.name != "max total size too small" {
				tt.cfg.EvidenceCaps.LogMaxTotalSizeBytes = 131072
			}
			if tt.cfg.SeverityThreshold == "" && tt.name != "invalid severity threshold" {
				tt.cfg.SeverityThreshold = "Warning"
			}

			err := tt.cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// clearEnv clears all environment variables used by the config
func clearEnv() {
	envVars := []string{
		"DEDUPE_WINDOW_SECONDS",
		"AI_ENABLED",
		"AI_CONFIDENCE_THRESHOLD",
		"AI_PROVIDER",
		"AI_API_KEY_SECRET_NAME",
		"AI_API_KEY_SECRET_NAMESPACE",
		"AI_API_KEY_SECRET_KEY",
		"GCP_PROJECT_ID",
		"GCP_REGION",
		"AI_MODEL",
		"WORKER_MAX_INCIDENT_AGE_SECONDS",
		"TARGET_NAMESPACES",
		"WORKER_MAX_CONCURRENT_RECONCILES",
		"EVIDENCE_EVENT_TIME_WINDOW_SECONDS",
		"EVIDENCE_MAX_EVENTS",
		"EVIDENCE_LOG_PRE_CRASH_WINDOW_SECONDS",
		"EVIDENCE_LOG_PRE_CRASH_MAX_LINES",
		"EVIDENCE_LOG_POST_START_WINDOW_SECONDS",
		"EVIDENCE_LOG_POST_START_MAX_LINES",
		"EVIDENCE_LOG_MAX_TOTAL_SIZE_BYTES",
		"SEVERITY_THRESHOLD",
		"NOTIFIERS",
	}

	for _, envVar := range envVars {
		os.Unsetenv(envVar)
	}
}
