package service

import (
	"context"
	"time"
)

// Only a live account cooldown or a full Codex window with a known reset
// blocks the check. A disabled scheduler alone must not block recovery tests.
func statusCheckWaitingForReset(a *Account, now time.Time) bool {
	if a.RateLimitResetAt != nil && now.Before(*a.RateLimitResetAt) {
		return true
	}
	if !a.IsOpenAIOAuth() || !openAICodexSnapshotIdentityTrusted(a) {
		return false
	}
	for _, window := range []string{"5h", "7d"} {
		extra := a.Extra
		// A merged snapshot's relative countdown belongs to the observation
		// that supplied it, not the latest update of the other window.
		if _, absolute := extra["codex_"+window+"_reset_at"]; !absolute && extra[CodexUsageFieldVersionsKey] != nil {
			extra = qualityQuotaWindowObservation(extra, window, now)
		}
		if readOpenAIQuotaUsedPercent(extra, window) >= 100 && openAIQuotaWindowResetPending(extra, window, now) {
			return true
		}
	}
	return false
}

// Recheck after claiming the plan, including a manual run queued before
// the account ran out. Other plans keep the upstream template policy.
func (s *ScheduledTestRunnerService) pelicanQuotaAvailable(ctx context.Context, plan *ScheduledTestPlan) (bool, error) {
	if !isAccountStatusCheckPlan(plan) {
		return s.qualityTemplateQuotaAvailable(ctx, plan)
	}
	account, err := s.accountTestSvc.accountRepo.GetByID(ctx, plan.AccountID)
	if err != nil {
		return false, err
	}
	return !statusCheckWaitingForReset(account, time.Now()), nil
}
