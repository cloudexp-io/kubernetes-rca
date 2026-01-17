# FAILURE_PLAYBOOKS

## Common Kubernetes Failure Patterns and RCA Playbooks

### Purpose

This document defines **known, high-signal Kubernetes failure patterns** and how they should be interpreted by the system.

These playbooks:

- guide deterministic RCA logic
- reduce unnecessary AI calls
- ensure consistent explanations
- serve as “institutional memory” for common failures

AI should only be used when these playbooks cannot confidently explain the incident.

---

## Playbook Structure

Each failure pattern includes:

- **Category**
- **Trigger Signals**
- **Primary Evidence**
- **Confidence Heuristics**
- **Typical Causes**
- **Suggested Verification Steps**
- **Common Fixes**

---

## 1) OOMKilled

### Category

`OOMKilled`

### Trigger Signals

- `containerStatus.lastTerminationState.reason = OOMKilled`
- `exitCode = 137`
- memory usage near or above limit (if metrics available)

### Primary Evidence

- Pod status termination reason
- Events: `Killing` with OOM message
- Memory limit < observed usage

### Confidence Heuristics

- High confidence if termination reason is explicitly `OOMKilled`
- Medium confidence if exit code 137 + memory pressure events

### Typical Causes

- memory limit too low
- memory leak in application
- sudden workload spike
- large queries or dashboards (e.g. Grafana)

### Verification Steps

- check memory usage over time
- inspect recent workload changes
- review logs for memory-intensive operations

### Common Fixes

- increase memory limit
- optimize memory-heavy operations
- add caching or pagination
- set appropriate resource requests/limits

---

## 2) Probe Failure (Liveness / Readiness)

### Category

`ProbeFailure`

### Trigger Signals

- repeated `Unhealthy` events
- pod restarts without OOM or crash
- container killed by kubelet due to probe failures

### Primary Evidence

- Events: `Unhealthy`
- Probe configuration (timeouts, initialDelay)
- Logs showing slow startup or hung requests

### Confidence Heuristics

- High confidence if `Unhealthy` events precede restarts
- Medium confidence if restart reason unclear but probes present

### Typical Causes

- startup time longer than probe delay
- overloaded application
- misconfigured probe endpoint
- dependency not ready

### Verification Steps

- compare startup time vs probe settings
- test probe endpoint manually
- inspect logs during startup window

### Common Fixes

- increase `initialDelaySeconds`
- increase `timeoutSeconds`
- separate liveness and readiness logic
- delay probes until dependencies are ready

---

## 3) Application Crash

### Category

`ApplicationCrash`

### Trigger Signals

- non-zero exit code (1, 2, etc.)
- stack traces or panics in logs
- no Kubernetes-level kill reason

### Primary Evidence

- Container exit code
- Error stack traces or fatal log lines
- Crash timestamps

### Confidence Heuristics

- High confidence if logs show explicit crash
- Medium confidence if exit code non-zero but logs limited

### Typical Causes

- unhandled exception
- misconfiguration
- incompatible library/version
- runtime errors

### Verification Steps

- inspect error logs and stack traces
- reproduce locally or in staging
- validate config inputs

### Common Fixes

- fix application bug
- validate and default config values
- add error handling
- roll back recent changes

---

## 4) Config Error

### Category

`ConfigError`

### Trigger Signals

- `CreateContainerConfigError`
- container fails immediately on startup
- errors parsing config files or env vars

### Primary Evidence

- Pod status reason
- Events referencing config or secrets
- Logs indicating invalid config

### Confidence Heuristics

- High confidence if pod never reaches running state
- High confidence if error references missing/invalid config

### Typical Causes

- missing environment variable
- invalid YAML/JSON
- incompatible config version
- secret not mounted correctly

### Verification Steps

- inspect referenced ConfigMaps/Secrets
- validate config syntax
- check recent config changes

### Common Fixes

- correct config values
- add defaults
- validate config at startup
- improve config error messages

---

## 5) Image Pull Error

### Category

`ImagePullError`

### Trigger Signals

- `ImagePullBackOff`
- `ErrImagePull`
- pod never starts

### Primary Evidence

- Events referencing image pull failures
- Image name/tag

### Confidence Heuristics

- High confidence when event reason matches
- No AI required

### Typical Causes

- wrong image tag
- registry authentication issues
- network issues
- deleted image

### Verification Steps

- check image exists in registry
- verify imagePullSecrets
- test pull manually

### Common Fixes

- fix image reference
- update credentials
- roll back to known-good image

---

## 6) Storage / Mount Error

### Category

`StorageMountError`

### Trigger Signals

- `FailedMount`
- `MountVolume.SetUp failed`
- pod stuck in `ContainerCreating`

### Primary Evidence

- Events with `FailedMount`
- Volume and PVC references

### Confidence Heuristics

- High confidence with explicit mount errors
- No AI required

### Typical Causes

- missing PVC
- permission issues
- storage backend unavailable
- node-specific mount issues

### Verification Steps

- inspect PVC/PV status
- check storage class
- check node health

### Common Fixes

- fix PVC binding
- adjust permissions
- restart storage components
- reschedule pod

---

## 7) Dependency Unavailable

### Category

`DependencyUnavailable`

### Trigger Signals

- connection errors in logs
- DNS resolution failures
- timeouts to upstream services
- restarts without local crash

### Primary Evidence

- Logs showing connection refused / timeout
- Events showing network-related warnings
- Service/DNS resolution errors

### Confidence Heuristics

- Medium confidence; often needs correlation
- AI helpful when multiple dependencies involved

### Typical Causes

- database down
- service name changed
- network policy blocking traffic
- DNS issues

### Verification Steps

- check dependency pod/service health
- test DNS resolution
- inspect network policies

### Common Fixes

- restore dependency
- fix service name or endpoint
- adjust network policies
- add retries/backoff

---

## 8) Node Pressure

### Category

`NodePressure`

### Trigger Signals

- `NodeHasMemoryPressure`
- `NodeHasDiskPressure`
- multiple pods failing on same node

### Primary Evidence

- Node events
- Pod scheduling failures
- Resource eviction messages

### Confidence Heuristics

- High confidence with explicit node pressure events
- AI not required

### Typical Causes

- overloaded node
- disk full
- memory exhaustion
- noisy neighbor pods

### Verification Steps

- inspect node resource usage
- check other pods on node
- review eviction history

### Common Fixes

- scale cluster
- rebalance workloads
- add resource limits
- cordon/drain affected node

---

## 9) Unknown / Insufficient Evidence

### Category

`Unknown`

### Trigger Signals

- missing logs
- missing events
- ambiguous exit codes

### Primary Evidence

- lack of strong signals
- partial or missing data

### Confidence Heuristics

- Low confidence by definition
- Must explicitly state uncertainty

### Typical Causes

- log retention too short
- crash too fast
- external system behavior

### Verification Steps

- increase log retention
- add startup logging
- add metrics or probes

### Common Fixes

- improve observability
- adjust evidence collection windows

---

## Usage Rules

- Deterministic playbooks take precedence over AI
- If a playbook matches with high confidence, AI must not override it
- AI may enrich explanations but not contradict strong signals
- All RCA outputs should reference the relevant playbook category

---

## One-Sentence Summary

> These playbooks encode common Kubernetes failure knowledge so the system explains failures consistently and only uses AI when human-level reasoning is truly required.

---
