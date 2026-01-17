package controller

// TODO: implement controller-runtime reconciler:
// - watch Pods (restart count increments / CrashLoopBackOff)
// - watch Events relevant to failing pods
// - optionally watch workloads for context / config changes
// - compute incident key (dedupe window)
// - create/update Incident CR (state: Pending)
