# Incident Analysis Report - Waste Identification

## Summary Statistics
- **Total Incidents**: 20
- **State**: All in "Analyzed" state ✅
- **Incidents with AI Metadata**: 0 ❌
- **Incidents without AI Metadata**: 20
- **Unknown Category**: 16 (80% of incidents)
- **Low Confidence (< 0.8)**: 18 (90% of incidents)

## Wasteful Patterns Identified

### 1. **AI Called But Metadata Not Stored** 🚨 MAJOR WASTE
- **Evidence**: Logs show ~15 incidents were analyzed with `ai_used: true`
- **Issue**: None of the 20 incidents have `status.AI` metadata populated
- **Impact**: 
  - AI API calls are being made (costing money/time)
  - Results aren't being persisted or tracked
  - Cannot audit what AI analyzed vs deterministic analysis
- **Likely Cause**: 
  - Status update race conditions (saw one "object has been modified" error)
  - Provider name hardcoded as "vertex" in code but deployment uses "openai"
  - Status updates may be overwriting AI metadata

### 2. **High Rate of "Unknown" Classifications** ⚠️ MODERATE
- **Count**: 16 out of 20 incidents (80%) classified as "Unknown"
- **Confidence**: Most have very low confidence (0.15-0.55)
- **Impact**: 
  - AI should be helping classify these but results aren't visible
  - Many incidents remain unclassified despite AI analysis

### 3. **Low Confidence Determinations** ⚠️ MODERATE  
- **Count**: 18 out of 20 incidents have confidence < 0.8
- **Pattern**: These should trigger AI analysis per threshold logic
- **Status**: AI is being called (per logs) but classifications remain low confidence
- **Possible Reasons**:
  - AI results not being applied correctly
  - AI confidence also low (but we can't verify without metadata)
  - Race condition losing AI results

## Recommendations

### Immediate Fixes
1. **Fix AI Metadata Storage**: 
   - Fix hardcoded provider name (line 190 in analyzer.go: `"vertex"` → get from config)
   - Add retry logic for status updates to handle race conditions
   - Add logging when AI metadata is successfully saved
2. **Fix Status Update Race Conditions**: 
   - Implement optimistic locking retries
   - Refresh incident before final status update

### Optimization Opportunities
1. **Review Unknown Classifications**: Many "Unknown" incidents may be false positives or have insufficient evidence
2. **Review AI Confidence Thresholds**: Consider adjusting threshold if AI isn't improving confidence enough
3. **Add Metrics**: Track AI usage cost vs. value (how often does AI improve classification?)

## Category Breakdown
- Unknown: 16 incidents (80%)
- OOMKilled: 2 incidents (10%) - High confidence, correct ✅
- DependencyUnavailable: 1 incident (5%)
- ConfigError: 1 incident (5%)

## Tracking

See `docs/TASKS.md` for the up-to-date checklist.
