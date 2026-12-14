package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestCredentialWorkerReleaseVersion(t *testing.T) {
	for _, tc := range []struct{ in, out string }{
		{"2.29.3-qiandai", "2.29.3"}, {"v2.29.3-qiandai", "v2.29.3"},
		{"2.29.3", "2.29.3"}, {"2.29.3-beta.1", "2.29.3-beta.1"},
		{"0.0.0-dev", "0.0.0-dev"}, {"2.29.3-other", "2.29.3-other"},
	} {
		require.Equal(t, tc.out, credentialWorkerReleaseVersion(tc.in), tc.in)
	}
}

func TestCredentialWorkerSiteBuildUsesOfficialCache(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux managed child")
	}
	t.Setenv("OPENAI_REAUTH_WORKER_TOKEN", "")
	root := t.TempDir()
	t.Setenv("DATA_DIR", root)
	dir := filepath.Join(root, "credential-worker", "2.29.3-linux-"+runtime.GOARCH)
	require.NoError(t, os.MkdirAll(dir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ready"), []byte("synthetic-cache"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "python"), []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0700))
	cfg := &config.Config{}
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.Port = 8080
	s := &OpenAIOAuthReauthService{}
	s.configureWorker(cfg, BuildInfo{Version: "2.29.3-qiandai"})
	t.Cleanup(s.stopWorker)
	s.EnsureWorker()
	require.Eventually(t, func() bool { return s.worker.Status().State == "running" }, 5*time.Second, 10*time.Millisecond)
	s.MarkWorkerSeen()
	require.Equal(t, "running", s.WorkerStatus().State)
	require.NoDirExists(t, filepath.Join(root, "credential-worker", "2.29.3-qiandai-linux-"+runtime.GOARCH))
	s.stopWorker()
	require.Equal(t, "stopped", s.WorkerStatus().State)
}

func TestCredentialWorkerThreeMinuteDefaultsPreserveSavedRules(t *testing.T) {
	repo := &accountTokenGuardV2TestRepo{}
	settings := &accountTokenGuardV2TestSettings{}
	svc := NewAccountTokenGuardV2Service(repo, settings, nil, nil, nil)
	rules, err := svc.GetRules(context.Background())
	require.NoError(t, err)
	require.Equal(t, 180, rules.ProbeIntervalSeconds)
	require.Equal(t, 300, rules.RetryIntervalSeconds)
	require.Equal(t, 1800, rules.ReloginCooldownSeconds)
	require.Equal(t, 2, rules.FailStreakThreshold)
	rules.ProbeIntervalSeconds = 1800
	raw, err := json.Marshal(rules)
	require.NoError(t, err)
	settings.raw = string(raw)
	stored, err := svc.GetRules(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1800, stored.ProbeIntervalSeconds)
	stored.ProbeIntervalSeconds = 180
	_, err = svc.SaveRules(context.Background(), stored)
	require.NoError(t, err)
	require.True(t, repo.rescheduled)
	got, err := svc.GetRules(context.Background())
	require.NoError(t, err)
	require.Equal(t, 180, got.ProbeIntervalSeconds)
	require.Equal(t, 300, got.RetryIntervalSeconds)
	require.Equal(t, 1800, got.ReloginCooldownSeconds)
}
