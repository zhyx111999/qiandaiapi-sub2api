//go:build unit

package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type novelAIChatBalance struct{ *handlerInflightCache }

func (b novelAIChatBalance) DeductUserBalance(_ context.Context, _ int64, amount float64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.balance -= amount
	return nil
}

func TestNovelAIChatMappedReservation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const clientModel = "nai-diffusion-5-full"
	const mappedModel = "nai-diffusion-4-5-full"
	for _, tc := range []struct {
		name          string
		width, height int
		balance, want float64
		card, rate    float64
		retry         bool
	}{
		{name: "vibe", width: 832, height: 1216, balance: .02, want: .02, rate: 1},
		{name: "public card plus mapped vibe", width: 832, height: 1216, balance: .045, want: .045, card: .01, rate: 1.5},
		{name: "formula gap", width: 1536, height: 1024, balance: .28, want: .28, rate: 1},
		{name: "insufficient before send", width: 832, height: 1216, balance: .01, want: .02, rate: 1},
		{name: "different model after failover", width: 1536, height: 1024, balance: .39, want: .28, rate: 1, retry: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Billing.InflightReservation.Enabled = true
			cache := novelAIChatBalance{newHandlerInflightCache(tc.balance)}
			billing := service.NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			var accounts []service.Account
			add := func(model string) {
				accounts = append(accounts, service.Account{ID: int64(len(accounts) + 1), Priority: len(accounts), Type: service.AccountTypeAPIKey,
					Platform: service.PlatformNovelAI, GroupIDs: []int64{24}, Status: service.StatusActive, Schedulable: true, Concurrency: 5,
					Credentials: map[string]any{"base_url": "https://nai.example.test/v1", "api_key": "test", "model_mapping": map[string]any{clientModel: model}},
				})
			}
			if tc.retry {
				add(clientModel)
			}
			add(mappedModel)
			var picture bytes.Buffer
			require.NoError(t, png.Encode(&picture, image.NewGray(image.Rect(0, 0, tc.width, tc.height))))
			response := fmt.Sprintf(`{"model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":"![out](data:image/png;base64,%s)"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`, mappedModel, base64.StdEncoding.EncodeToString(picture.Bytes()))
			// Inspect live reservations at the transport boundary, not just the estimate.
			var holds []float64
			upstream := &grokMediaSlotUpstream{call: func(req *http.Request, id int64) (*http.Response, error) {
				raw, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				cache.mu.Lock()
				for _, amount := range cache.res {
					holds = append(holds, amount)
				}
				cache.mu.Unlock()
				if tc.retry && id == 1 {
					require.Equal(t, clientModel, gjson.GetBytes(raw, "model").String())
					return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"busy"}}`))}, nil
				}
				require.Equal(t, mappedModel, gjson.GetBytes(raw, "model").String())
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}, "X-Request-Id": {"novelai-test"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
			}}
			commands := &compatStreamUsageBillingRepo{}
			concurrency := service.NewConcurrencyService(&grokMediaSlotsCache{accounts: map[string]int64{}, users: map[string]int64{}})
			gateway := service.NewOpenAIGatewayService(
				openAIImagesFailoverAccountRepo{accounts: accounts}, nil, &novelAINativeUsageSpy{}, commands,
				nil, nil, nil, nil, cfg, nil, concurrency, service.NewBillingService(cfg, nil), nil, billing,
				upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			h := NewOpenAIGatewayHandler(gateway, concurrency, billing, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
			h.maxAccountSwitches = 2
			payload := fmt.Sprintf(`{"size":[%d,%d],"controlnet":{"images":[{"image":"cmVm"}]}}`, tc.width, tc.height)
			body := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":%q}]}`, clientModel, payload)
			c, rec := novelAINativeContext(http.MethodPost, "/v1/chat/completions", body)
			key, _ := middleware.GetAPIKeyFromContext(c)
			maxPixels := 1048576
			key.Group.RateMultiplier = tc.rate
			key.Group.NovelAICustomPricingEnabled = true
			key.Group.ModelPricing = []service.ChannelModelPricing{{Platform: service.PlatformNovelAI, Models: []string{clientModel}, BillingMode: service.BillingModeImage,
				Intervals: []service.PricingInterval{{MinTokens: 1, MaxTokens: &maxPixels, PerRequestPrice: &tc.card}}}}
			h.ChatCompletions(c)
			require.Zero(t, cache.count())
			if tc.balance < tc.want {
				require.Zero(t, upstream.calls)
				status, _, _, _ := billingErrorDetails(service.ErrInsufficientBalance)
				require.Equal(t, status, rec.Code, rec.Body.String())
				require.Empty(t, commands.commands)
				return
			}
			require.Equal(t, 200, rec.Code, rec.Body.String())
			wantHolds := []float64{tc.want}
			if tc.retry {
				wantHolds = []float64{.39, tc.want}
			}
			require.Equal(t, len(wantHolds), upstream.calls)
			require.Equal(t, wantHolds, holds)
			require.Len(t, commands.commands, 1)
			require.Equal(t, tc.want, commands.commands[0].BalanceCost)
		})
	}
}
