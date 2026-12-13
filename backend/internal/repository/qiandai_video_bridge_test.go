//go:build unit

package repository

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestQiandaiAstraVideoSchedulingSnapshot(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		metadata := buildSchedulerMetadataAccount(service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Extra: map[string]any{service.AstraVideoBridgeExtraKey: enabled}})
		require.Equal(t, enabled, metadata.AstraVideoBridgeEnabled())
	}
}
