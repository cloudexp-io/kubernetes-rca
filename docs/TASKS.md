# Tasks (Tracking)

This file tracks implementation work derived from `docs/incident_analysis_report.md`.

## Immediate fixes (critical)

- [ ] **Fix AI metadata provider name**: Remove the hardcoded provider `"vertex"` in `internal/worker/analyzer.go` and populate it from the configured provider (`openai` / `vertex` / `anthropic`).
- [ ] **Add retry logic for status updates (AI metadata)**: When saving `Incident.status` (especially after AI analysis), retry on optimistic-lock conflicts (`the object has been modified`).
- [ ] **Add logging for AI metadata persistence**: Emit a log when AI metadata is successfully written to `Incident.status` (provider, model, confidence, incident name).
- [ ] **Implement optimistic-lock handling for status updates**: Add a reusable helper (or use controller-runtime retry patterns) to `Get()` latest + `Status().Update()` with backoff.
- [ ] **Refresh incident before final status update**: Ensure the worker updates the latest `resourceVersion` before writing final status (reduce lost updates / conflicts).

## Optimization opportunities (after correctness)

- [ ] **Review Unknown classifications**: Investigate why many incidents end up as `Unknown` (false positives vs. insufficient evidence). Improve evidence collection/classifiers accordingly.
- [ ] **Review AI confidence thresholds**: Validate if default threshold (`0.8`) is appropriate for RCA; consider making it configurable and tuning based on results.
- [ ] **Add AI usage metrics**: Track cost/value signals (AI called count, AI success rate, confidence improvement rate, time spent, error rates).

