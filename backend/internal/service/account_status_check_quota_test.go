//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAccountStatusCheckResetWindows(t *testing.T) {
	now := time.Now().UTC()
	reset := now.Add(time.Hour)
	for _, window := range []string{"5h", "7d"} {
		t.Run(window, func(t *testing.T) {
			a := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Schedulable: false, Extra: map[string]any{}}
			prefix := "codex_" + window + "_"
			a.Extra[prefix+"used_percent"] = 100.0
			require.False(t, statusCheckWaitingForReset(a, now), "unknown reset")
			a.Extra[prefix+"reset_at"] = reset.Format(time.RFC3339Nano)
			require.True(t, statusCheckWaitingForReset(a, now))
			require.False(t, statusCheckWaitingForReset(a, reset), "an expired window must not prevent recovery")
			a.Extra[prefix+"used_percent"] = 99.5
			require.False(t, statusCheckWaitingForReset(a, now))
			delete(a.Extra, prefix+"reset_at")
			a.Extra[prefix+"used_percent"] = 100.0
			a.Extra[prefix+"reset_after_seconds"] = 3600
			a.Extra["codex_usage_updated_at"] = now.Format(time.RFC3339Nano)
			require.True(t, statusCheckWaitingForReset(a, now))
			require.False(t, statusCheckWaitingForReset(a, reset))
			old := now.Add(-2 * time.Hour).UnixNano()
			a.Extra[CodexUsageFieldVersionsKey] = map[string]any{prefix + "used_percent": old, prefix + "reset_after_seconds": old}
			require.False(t, statusCheckWaitingForReset(a, now), "a different window's update must not restart the countdown")
		})
	}
}

func TestAccountStatusCheckManualWaitsForQuota(t *testing.T) {
	s, r := statusCheckHarness(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	reset := now.Add(time.Hour)
	a := issue817Account(now)
	r.admin.accounts[a.ID] = a
	statusCheckOn(t, s, a.ID, "gpt-6.3-astra")
	a.RateLimitResetAt = &reset
	require.ErrorIs(t, s.Run(context.Background(), a.ID), ErrAccountStatusCheckReset)
	now = reset
	require.NoError(t, s.Run(context.Background(), a.ID))
}

func TestAccountStatusCheckRechecksAfterClaim(t *testing.T) {
	ctx := context.Background()
	a := issue817Account(time.Now())
	plans := &issue817Claims{}
	results := &pelicanResults{}
	runner := &ScheduledTestRunnerService{
		planRepo: plans, scheduledSvc: NewScheduledTestService(plans, results),
		accountTestSvc: &AccountTestService{accountRepo: &qualitySupportAccounts{account: a}},
	}
	_, plan, err := InitialAccountStatusCheck(a.ID, time.Now(), nil)
	require.NoError(t, err)
	plan.ID = 27
	plans.afterClaim = func() {
		a.Extra["codex_7d_used_percent"] = 100.0
		a.Extra["codex_7d_reset_at"] = time.Now().Add(time.Hour).Format(time.RFC3339)
	}
	calls, policies := 0, 0
	runner.runPelican = func(_ context.Context, _ int64, _ string, cfg *PelicanTestConfig) (*ScheduledTestResult, error) {
		calls++
		return &ScheduledTestResult{Status: "success", ResponseText: "21", PelicanConfig: cfg}, nil
	}
	runner.statusCheckFinished = func(context.Context, *ScheduledTestPlan, []*ScheduledTestResult) { policies++ }
	start := time.Now()
	require.False(t, runner.runOnePlan(ctx, plan))
	require.True(t, plans.finished && plans.next.After(start))
	require.Equal(t, plans.lease, plans.finishedAt)
	require.Empty(t, results.results)
	require.Zero(t, calls)
	require.Zero(t, policies)
	// The single-round lease fake needs a fresh claim for the following tick.
	plans.claimed = false
	plans.afterClaim = nil
	a.Schedulable = false
	a.Extra["codex_7d_reset_at"] = time.Now().Add(-time.Second).Format(time.RFC3339)
	require.True(t, runner.runOnePlan(ctx, plan))
	require.Equal(t, 1, calls)
	require.Equal(t, 1, policies)
}
