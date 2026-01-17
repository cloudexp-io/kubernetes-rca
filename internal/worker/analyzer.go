package worker

// TODO: queue-driven analyzer:
// - gather evidence (pod status/events/log excerpts/limits)
// - deterministic classification first
// - call AI only if ambiguous
// - update Incident.status and emit notifications
