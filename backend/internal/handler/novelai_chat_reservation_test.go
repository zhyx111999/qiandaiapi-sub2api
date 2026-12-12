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

type novelAIChatTeam struct {
	service.TeamRuntimeRepository
	t        *testing.T
	lease    string
	amount   float64
	writes   []float64
	clearErr error
}

func (r *novelAIChatTeam) BeginRequest(_ context.Context, _, _, _ int64, lease string) error {
	require.Empty(r.t, r.lease)
	r.lease = lease
	return nil
}

func (r *novelAIChatTeam) ReserveRequest(_ context.Context, lease string, amount float64) error {
	require.Equal(r.t, r.lease, lease)
	r.writes = append(r.writes, amount)
	if amount == 0 && r.clearErr != nil {
		return r.clearErr
	}
	r.amount = amount
	return nil
}

func (r *novelAIChatTeam) EndRequest(_ context.Context, lease string) error {
	require.Equal(r.t, r.lease, lease)
	r.lease = ""
	return nil
}

type novelAIChatLedger struct {
	compatStreamUsageBillingRepo
	currentHold func() float64
	atBilling   float64
}

func (l *novelAIChatLedger) Apply(ctx context.Context, cmd *service.UsageBillingCommand) (*service.UsageBillingApplyResult, error) {
	l.atBilling = l.currentHold()
	return l.compatStreamUsageBillingRepo.Apply(ctx, cmd)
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
		firstModel    string
		firstHold     float64
		team          bool
		clearErr      error
		panicOnSend   bool
	}{
		{name: "vibe", width: 832, height: 1216, balance: .02, want: .02, rate: 1},
		{name: "public card plus mapped vibe", width: 832, height: 1216, balance: .045, want: .045, card: .01, rate: 1.5},
		{name: "formula gap", width: 1536, height: 1024, balance: .28, want: .28, rate: 1},
		{name: "insufficient before send", width: 832, height: 1216, balance: .01, want: .02, rate: 1},
		{name: "different model after failover", width: 1536, height: 1024, balance: .39, want: .28, rate: 1, firstModel: clientModel, firstHold: .39},
		{name: "personal paid to free", width: 832, height: 1216, balance: .02, rate: 1, firstModel: mappedModel, firstHold: .02},
		{name: "team paid to free", width: 832, height: 1216, balance: .02, rate: 1, team: true, firstModel: mappedModel, firstHold: .02},
		{name: "team paid to paid", width: 832, height: 1216, balance: .03, rate: 1, card: .01, want: .01, team: true, firstModel: mappedModel, firstHold: .03},
		{name: "team clear failed", width: 832, height: 1216, balance: .02, rate: 1, team: true, firstModel: mappedModel, firstHold: .02, clearErr: service.ErrBillingServiceUnavailable},
		{name: "personal panic", width: 832, height: 1216, balance: .02, want: .02, rate: 1, panicOnSend: true},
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
			lastModel := mappedModel
			if tc.firstModel != "" {
				add(tc.firstModel)
				if tc.firstModel == mappedModel {
					lastModel = clientModel
				}
			}
			add(lastModel)
			var picture bytes.Buffer
			require.NoError(t, png.Encode(&picture, image.NewGray(image.Rect(0, 0, tc.width, tc.height))))
			response := fmt.Sprintf(`{"model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":"![out](data:image/png;base64,%s)"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`, lastModel, base64.StdEncoding.EncodeToString(picture.Bytes()))
			team := &novelAIChatTeam{t: t, clearErr: tc.clearErr}
			currentHold := func() float64 {
				if tc.team {
					require.NotEmpty(t, team.lease, "the middleware owns the request lease")
					return team.amount
				}
				cache.mu.Lock()
				defer cache.mu.Unlock()
				var total float64
				for _, amount := range cache.res {
					total += amount
				}
				return total
			}
			// Inspect live reservations at the transport boundary, not just the estimate.
			var holds []float64
			upstream := &grokMediaSlotUpstream{call: func(req *http.Request, id int64) (*http.Response, error) {
				raw, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				holds = append(holds, currentHold())
				if tc.panicOnSend {
					panic("test: transport panic after reservation")
				}
				if tc.firstModel != "" && id == 1 {
					require.Equal(t, tc.firstModel, gjson.GetBytes(raw, "model").String())
					return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"busy"}}`))}, nil
				}
				require.Equal(t, lastModel, gjson.GetBytes(raw, "model").String())
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}, "X-Request-Id": {"novelai-test"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
			}}
			commands := &novelAIChatLedger{currentHold: currentHold}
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
			if tc.team {
				id := int64(17)
				key.TeamID = &id
				h.apiKeyService.SetCollaboration(service.NewTeamService(team, nil, nil, nil), nil)
				ctx, done, err := h.apiKeyService.BeginTeamRequest(c.Request.Context(), key)
				require.NoError(t, err)
				c.Request = c.Request.WithContext(ctx)
				defer func() {
					done()
					require.Empty(t, team.lease)
				}()
			}
			maxPixels := 1048576
			key.Group.RateMultiplier = tc.rate
			key.Group.NovelAICustomPricingEnabled = true
			key.Group.ModelPricing = []service.ChannelModelPricing{{Platform: service.PlatformNovelAI, Models: []string{clientModel}, BillingMode: service.BillingModeImage,
				Intervals: []service.PricingInterval{{MinTokens: 1, MaxTokens: &maxPixels, PerRequestPrice: &tc.card}}}}
			h.ChatCompletions(c)
			if tc.panicOnSend {
				require.Equal(t, http.StatusBadGateway, rec.Code)
				require.Equal(t, []float64{tc.want}, holds)
				require.Empty(t, commands.commands)
				require.Zero(t, cache.count(), "panic must release the personal reservation")
				return
			}
			require.Zero(t, cache.count())
			if tc.clearErr != nil {
				status, _, _, _ := billingErrorDetails(tc.clearErr)
				require.Equal(t, status, rec.Code)
				require.Equal(t, []float64{tc.firstHold, 0}, team.writes)
				require.Equal(t, 1, upstream.calls)
				require.Empty(t, commands.commands)
				return
			}
			if tc.balance < tc.want {
				require.Zero(t, upstream.calls)
				status, _, _, _ := billingErrorDetails(service.ErrInsufficientBalance)
				require.Equal(t, status, rec.Code, rec.Body.String())
				require.Empty(t, commands.commands)
				return
			}
			require.Equal(t, 200, rec.Code, rec.Body.String())
			wantHolds := []float64{tc.want}
			if tc.firstModel != "" {
				wantHolds = []float64{tc.firstHold, tc.want}
			}
			require.Equal(t, len(wantHolds), upstream.calls)
			require.Equal(t, wantHolds, holds)
			require.Len(t, commands.commands, 1)
			require.Equal(t, tc.want, commands.commands[0].BalanceCost)
			require.Equal(t, tc.want, commands.atBilling, "keep delivered images reserved until billing takes over")
			if tc.team {
				wantWrites := []float64{tc.firstHold, 0}
				if tc.want > 0 {
					wantWrites = append(wantWrites, tc.want)
				}
				require.Equal(t, wantWrites, team.writes)
				require.Equal(t, team.lease, commands.commands[0].FundingLeaseID)
			}
		})
	}
}
