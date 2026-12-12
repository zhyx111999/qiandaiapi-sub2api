//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestNovelAIExactBalanceReservation(t *testing.T) {
	ctx := context.Background()
	key := novelAISettlementKey()
	key.Group.NovelAICustomPricingEnabled = false
	g := defaultNovelAIGeneration("nai-diffusion-5-full")
	require.Equal(t, .15, g.Estimate(1024, 1024, 3), "unscaled formula price")
	g.Pricing = (&OpenAIGatewayService{}).NovelAIImagePricing(ctx, key, g.Model)
	g.Pixels = []int64{novelAIPixels1K, novelAIPixels1K, novelAIPixels1K}
	amount := g.Estimate(1024, 1024, 3)
	cfg := &config.Config{}
	cfg.Billing.InflightReservation.Enabled = true
	cache := &fixedChargeCacheStub{balance: .15}
	billing := NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	hold, err := billing.ReserveFixedCharge(ctx, key.User, key, key.Group, nil, amount)
	require.NoError(t, err, "exact balance should cover %.17g", amount)
	require.Equal(t, .15, hold.Amount())
	require.Equal(t, hold.Amount(), g.cost(g.Pricing.Rate).ActualCost)
	hold.HandlerDone()
	cache.balance = .14
	_, err = billing.ReserveFixedCharge(ctx, key.User, key, key.Group, nil, amount)
	require.ErrorIs(t, err, ErrInsufficientBalance)
}

func TestNovelAIExactQuotaReservation(t *testing.T) {
	ctx := context.Background()
	key := novelAISettlementKey()
	key.Group.NovelAICustomPricingEnabled = false
	key.Quota = .15
	key.Group.SubscriptionType = SubscriptionTypeSubscription
	daily := .15
	key.Group.DailyLimitUSD = &daily
	g := defaultNovelAIGeneration("nai-diffusion-5-full")
	g.Pricing = (&OpenAIGatewayService{}).NovelAIImagePricing(ctx, key, g.Model)
	amount := g.Estimate(1024, 1024, 3)
	cfg := &config.Config{}
	cfg.Billing.InflightReservation.Enabled = true
	cache := &fixedChargeCacheStub{sub: &SubscriptionCacheData{Status: SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)}}
	billing := NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	sub := &UserSubscription{ID: 4}
	hold, err := billing.ReserveFixedCharge(ctx, key.User, key, key.Group, sub, amount)
	require.NoError(t, err)
	require.Equal(t, .15, hold.Amount())
	hold.HandlerDone()
	key.Quota = .14
	_, err = billing.ReserveFixedCharge(ctx, key.User, key, key.Group, sub, amount)
	require.ErrorIs(t, err, ErrAPIKeyQuotaExhausted)
	key.Quota, daily = .15, .14
	_, err = billing.ReserveFixedCharge(ctx, key.User, key, key.Group, sub, amount)
	require.ErrorIs(t, err, ErrDailyLimitExceeded)
}

func TestNovelAIMixedPriceRounding(t *testing.T) {
	key := novelAISettlementKey()
	key.Group.RateMultiplier = 1.5
	*key.Group.ModelPricing[0].Intervals[0].PerRequestPrice = .01000001
	g := defaultNovelAIGeneration("nai-diffusion-4-5-full")
	g.Vibes = 1
	g.Pricing = (&OpenAIGatewayService{}).NovelAIImagePricing(context.Background(), key, g.Model)
	g.Pixels = []int64{novelAIPixels1K, novelAIPixels1K, novelAIPixels1K}
	// (.01000001 + .02) * 3 * 1.5 = .135000045, rounded once after scaling.
	amount := g.Estimate(1024, 1024, 3)
	require.Equal(t, .13500005, amount)
	require.Equal(t, amount, g.cost(g.Pricing.Rate).ActualCost)
	g.Pixels = []int64{novelAIPixels1K, 1536 * 1024}
	mixed := g.cost(g.Pricing.Rate)
	require.Equal(t, .27000001, mixed.ImageOutputCost)
	require.Equal(t, .04, mixed.ImageInputCost)
	require.Equal(t, .31000001, mixed.TotalCost)
	require.Equal(t, .46500002, mixed.ActualCost)
	g.Pricing.Rate = 0
	require.Zero(t, g.Estimate(1024, 1024, 3), "an explicit zero multiplier stays free")
}
