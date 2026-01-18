# Tasks (Tracking)

This file tracks implementation work derived from `docs/incident_analysis_report.md`.

## Immediate fixes (critical)

- [x] **Fix AI metadata provider name**: Remove the hardcoded provider `"vertex"` in `internal/worker/analyzer.go` and populate it from the configured provider (`openai` / `vertex` / `anthropic`). (Implemented via `AnalyzerConfig.AIProviderName` + `AnalyzerConfig.AIModel` in `cmd/worker/main.go` → `internal/worker/analyzer.go`.)
- [x] **Add retry logic for status updates (AI metadata)**: When saving `Incident.status` (especially after AI analysis), retry on optimistic-lock conflicts (`the object has been modified`). (Implemented in `internal/worker/analyzer.go` using `Status().Patch()` + conflict retry.)
- [x] **Add logging for AI metadata persistence**: Emit a log when AI metadata is successfully written to `Incident.status` (provider, model, confidence, incident name). (Implemented in `internal/worker/analyzer.go`.)
- [x] **Implement optimistic-lock handling for status updates**: Add a reusable helper (or use controller-runtime retry patterns) to `Get()` latest + `Status().Update()` with backoff. (Implemented as a status-patch helper in `internal/worker/analyzer.go`, plus controller-side conflict-safe patching in `internal/controller/incident_controller.go`.)
- [x] **Refresh incident before final status update**: Ensure the worker updates the latest `resourceVersion` before writing final status (reduce lost updates / conflicts). (Implemented by patching against the latest fetched object in the worker; controller uses the same pattern.)

## Optimization opportunities (after correctness)

- [x] **Review Unknown classifications**: Investigate why many incidents end up as `Unknown` (false positives vs. insufficient evidence). Improve evidence collection/classifiers accordingly.
- [ ] **Review AI confidence thresholds**: Validate if default threshold (`0.8`) is appropriate for RCA; consider making it configurable and tuning based on results.
- [ ] **Add AI usage metrics**: Track cost/value signals (AI called count, AI success rate, confidence improvement rate, time spent, error rates).

