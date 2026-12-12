//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func novelAISettlementKey() *APIKey {
	maxPixels, price := int(novelAIPixels1K), 0.01
	id := int64(55)
	return &APIKey{UserID: 41, GroupID: &id, User: &User{ID: 41}, Group: &Group{
		ID: id, Platform: PlatformNovelAI, RateMultiplier: 1, NovelAICustomPricingEnabled: true,
		ModelPricing: []ChannelModelPricing{{Platform: PlatformNovelAI, BillingMode: BillingModeImage,
			Models: []string{"nai-diffusion-4-5-*"}, Intervals: []PricingInterval{{MinTokens: 1, MaxTokens: &maxPixels, PerRequestPrice: &price}},
		}},
	}}
}

func TestNovelAIGroupSettlement(t *testing.T) {
	ctx := context.Background()
	svc := &OpenAIGatewayService{}
	key := novelAISettlementKey()
	g := defaultNovelAIGeneration("nai-diffusion-4-5-full-inpainting")
	g.Pricing = svc.NovelAIImagePricing(ctx, key, g.Model)
	require.InDelta(t, .04, g.Estimate(832, 1216, 4), 1e-12)
	g.Pixels = []int64{832 * 1216, 1024 * 1024, 1024 * 1024}
	require.InDelta(t, .03, g.cost(1).ActualCost, 1e-12)
	g.Pixels = append(g.Pixels, 1536*1024)
	g.Vibes, g.Precise = 1, 1
	result := &OpenAIForwardResult{}
	g.apply(result)
	cost, err := svc.calculateOpenAIRecordUsageCost(ctx, result, key, nil, 1, 4, 1, 1.5, UsageTokens{}, "", nil, false, time.Time{})
	require.NoError(t, err)
	require.InDelta(t, .29, cost.ImageOutputCost, 1e-12)
	require.InDelta(t, .28, cost.ImageInputCost, 1e-12)
	require.InDelta(t, .855, cost.ActualCost, 1e-12)
	g.Pixels = nil
	require.Zero(t, g.cost(1).ActualCost)
	key.Group.NovelAICustomPricingEnabled = false
	require.InDelta(t, .08, g.Estimate(1024, 1024, 1), 1e-12, "the admission quote stays fixed")
	g.Pricing = svc.NovelAIImagePricing(ctx, key, g.Model)
	require.InDelta(t, .07, g.Estimate(1024, 1024, 1), 1e-12)
	key.Group.NovelAICustomPricingEnabled = true
	key.Group.Platform = PlatformComposite
	require.Empty(t, svc.NovelAIImagePricing(ctx, key, g.Model).tiers)
}

func TestNovelAIGroupPricingChatAndZero(t *testing.T) {
	key := novelAISettlementKey()
	key.Group.RateMultiplier = 1.5
	svc := &OpenAIGatewayService{}
	price := func(model string) float64 {
		q := svc.NovelAIImagePricing(context.Background(), key, model)
		g, width, height, err := novelAIChatGeneration(model, []byte(`{"messages":[{"role":"user","content":"draw"}]}`))
		require.NoError(t, err)
		var estimate float64
		ctx := WithNovelAIChatAdmission(context.Background(), q, func(amount float64) error {
			estimate = amount
			return nil
		})
		require.NoError(t, g.reserveChat(ctx, width, height))
		return estimate
	}
	require.InDelta(t, .015, price("nai-diffusion-4-5-full"), 1e-12)
	require.InDelta(t, .075, price("nai-diffusion-5-full"), 1e-12)
	require.InDelta(t, .045, price("nai-diffusion-5-full-medium"), 1e-12)
	key.Group.ModelPricing[0].Models = []string{"nai-diffusion-5-full"}
	*key.Group.ModelPricing[0].Intervals[0].PerRequestPrice = 0
	require.Zero(t, price("nai-diffusion-5-full"))
	key.Group.NovelAICustomPricingEnabled = false
	require.InDelta(t, .075, price("nai-diffusion-5-full"), 1e-12)
}

func TestNovelAIGroupPricingValidationAndGuide(t *testing.T) {
	cards := novelAISettlementKey().Group.ModelPricing
	require.NoError(t, validateNovelAIGroupPricing(PlatformNovelAI, cards))
	require.Error(t, validateNovelAIGroupPricing(PlatformOpenAI, cards))
	require.Error(t, validateNovelAIGroupPricing(PlatformNovelAI, nil))
	zero := 0.0
	cards[0].Intervals = append(cards[0].Intervals, PricingInterval{MinTokens: 1048576, PerRequestPrice: &zero})
	require.Error(t, validateNovelAIGroupPricing(PlatformNovelAI, cards))
	cards[0].Intervals[1].MinTokens++
	require.NoError(t, validateNovelAIGroupPricing(PlatformNovelAI, cards))
	cards[0].Intervals[1].PerRequestPrice = nil
	require.Error(t, validateNovelAIGroupPricing(PlatformNovelAI, cards))
	guide := NovelAIPricingGuide()
	require.Equal(t, int64(1048576), guide.MaxSmallPixels)
	require.Len(t, guide.Rows, 3)
	require.Zero(t, guide.Rows[0].SmallUSD)
	require.Equal(t, 0.02, *guide.Rows[0].VibeUSD)
	require.Equal(t, 0.05, *guide.Rows[0].PreciseUSD)
	require.Equal(t, 0.05, guide.Rows[1].SmallUSD)
	require.Zero(t, *guide.Rows[1].VibeUSD)
	require.Equal(t, 0.03, guide.Rows[2].SmallUSD)
	require.Nil(t, guide.Rows[2].VibeUSD)
	require.Nil(t, guide.Rows[2].PreciseUSD)
}

func TestNovelAIGroupPricingAuthSnapshot(t *testing.T) {
	key := novelAISettlementKey()
	service := &APIKeyService{}
	data, err := json.Marshal(service.snapshotFromAPIKey(context.Background(), key))
	require.NoError(t, err)
	var snapshot APIKeyAuthSnapshot
	require.NoError(t, json.Unmarshal(data, &snapshot))
	restored := service.snapshotToAPIKey("test", &snapshot)
	require.True(t, restored.Group.NovelAICustomPricingEnabled)
	require.Equal(t, key.Group.ModelPricing, restored.Group.ModelPricing)
}

func TestNovelAIGroupPricingAdminLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := &groupRepoStubForAdmin{createID: 54}
	admin := &adminServiceImpl{groupRepo: repo}
	cards := novelAISettlementKey().Group.ModelPricing
	group, err := admin.CreateGroup(ctx, &CreateGroupInput{Name: "partners", Platform: PlatformNovelAI, RateMultiplier: 1, ModelPricing: cards})
	require.NoError(t, err)
	require.False(t, group.NovelAICustomPricingEnabled)
	repo.getByID = group
	enabled := true
	updated, err := admin.UpdateGroup(ctx, group.ID, &UpdateGroupInput{NovelAICustomPricingEnabled: &enabled})
	require.NoError(t, err)
	require.True(t, updated.NovelAICustomPricingEnabled)
	require.True(t, cloneGroupForDuplicate(updated, "duplicate").NovelAICustomPricingEnabled)
	disabled := false
	updated, err = admin.UpdateGroup(ctx, group.ID, &UpdateGroupInput{NovelAICustomPricingEnabled: &disabled})
	require.NoError(t, err)
	require.False(t, updated.NovelAICustomPricingEnabled)
	require.Equal(t, cards, updated.ModelPricing)
	_, err = admin.CreateGroup(ctx, &CreateGroupInput{Name: "missing", Platform: PlatformNovelAI, RateMultiplier: 1, NovelAICustomPricingEnabled: true})
	require.Error(t, err)
}
