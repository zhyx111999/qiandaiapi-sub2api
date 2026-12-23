//go:build unit

package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPlazaImageTiersMatchBillingClassifiers(t *testing.T) {
	// Each tier's resolution is the largest image the billing classifier puts in that tier.
	for _, tier := range plazaEdgeImageTiers {
		got, ok := ClassifyImageBillingTier(fmt.Sprintf("%dx%d", tier.Width, tier.Height))
		require.True(t, ok)
		require.Equal(t, tier.Label, got)
	}
	for _, tier := range plazaNovelAIImageTiers {
		require.Equal(t, tier.Label, NovelAIImageBillingTier(int64(tier.Width), int64(tier.Height)))
	}
	last := plazaNovelAIImageTiers[len(plazaNovelAIImageTiers)-1]
	require.Equal(t, novelAIPixels2K, int64(last.Width*last.Height), "2K ends at the largest NovelAI size")
}

func TestPlazaImage8KRequiresExplicitPrice(t *testing.T) {
	svc := &ModelPlazaService{}
	group := &Group{Platform: PlatformGemini}
	card := &ChannelModelPricing{BillingMode: BillingModeImage, PerRequestPrice: testPtrFloat64(0.12)}
	m := &PlazaModel{Name: "image", Platform: group.Platform, Pricing: card}
	require.Equal(t, plazaEdgeImageTiers, svc.plazaImage(m, group).Tiers)
	card.Intervals = []PricingInterval{{TierLabel: ImageBillingSize8K, PerRequestPrice: testPtrFloat64(0)}}
	tiers := svc.plazaImage(m, group).Tiers
	require.Len(t, tiers, 4)
	require.Equal(t, PlazaImageTier{Label: ImageBillingSize8K, Width: 8192, Height: 8192}, tiers[3])
	m.Platform = PlatformNovelAI
	require.Equal(t, plazaNovelAIImageTiers, svc.plazaImage(m, group).Tiers)
}

func TestListGroups_MarksImageModels(t *testing.T) {
	catalog := newStubPricingServiceFromMap(map[string]*LiteLLMModelPricing{
		"gpt-image-2":  {Mode: pricingModeImageGeneration, InputCostPerToken: 5e-6},
		"gpt-6.1-sol":  {Mode: "chat", InputCostPerToken: 1e-6},
		"gemini-image": {Mode: pricingModeImageGeneration, OutputCostPerImage: 0.04},
	})
	channels := []Channel{
		plazaPricedChannel(1, "openai", []int64{10}, PlatformOpenAI, "gpt-image-2", "gpt-6.1-sol", "gpt-image-9"),
		{
			ID: 2, Name: "image", Status: StatusActive, GroupIDs: []int64{10},
			ModelPricing: []ChannelModelPricing{{
				Platform: PlatformOpenAI, Models: []string{"house-image"}, BillingMode: BillingModeImage,
				PerRequestPrice: testPtrFloat64(0.02),
			}},
		},
		{
			ID: 3, Name: "nai", Status: StatusActive, GroupIDs: []int64{20},
			ModelPricing: []ChannelModelPricing{{
				Platform: PlatformNovelAI, Models: []string{"nai-diffusion-5-full"}, BillingMode: BillingModeImage,
				PerRequestPrice: testPtrFloat64(0.035),
			}},
		},
	}
	reference := 0.01
	groups := []Group{
		{ID: 10, Platform: PlatformOpenAI, RateMultiplier: 1, ImageReferencePrice: &reference},
		{ID: 20, Platform: PlatformNovelAI, RateMultiplier: 1},
	}
	out, err := newPlazaService(channels, groups, catalog).ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 2)

	images := map[string]*PlazaImage{}
	for _, g := range out {
		for i := range g.Models {
			images[g.Models[i].Name] = g.Models[i].Image
		}
	}
	// Catalog says image: shown as an image model at the longest-edge tiers.
	require.NotNil(t, images["gpt-image-2"])
	require.Equal(t, plazaEdgeImageTiers, images["gpt-image-2"].Tiers)
	require.Equal(t, 0.01, *images["gpt-image-2"].ReferenceImagePrice)
	// Catalog chat model, and a model the catalog does not identify: not image models.
	require.Nil(t, images["gpt-6.1-sol"])
	require.Nil(t, images["gpt-image-9"])
	// Billed per image: an image model whatever the catalog says.
	require.NotNil(t, images["house-image"])
	// NovelAI uses the unscaled channel card and exposes its capabilities.
	nai := images["nai-diffusion-5-full"]
	require.NotNil(t, nai)
	require.Equal(t, plazaNovelAIImageTiers, nai.Tiers)
	require.Nil(t, nai.ReferenceImagePrice)
	require.True(t, nai.NovelAI.Precise)
	require.False(t, nai.NovelAI.Vibe)
	require.Equal(t, map[string]float64{"precise-reference": 0.05}, nai.NovelAI.Prices)
}

func TestQiandaiNovelAIPlazaModesShareNativeCard(t *testing.T) {
	zero, tier, override := 0.0, 0.04, 8.88
	card := ChannelModelPricing{
		Platform: PlatformNovelAI, BillingMode: BillingModeImage,
		Models: []string{"nai-diffusion-5-full"},
		Intervals: []PricingInterval{
			{TierLabel: "1MP", PerRequestPrice: &zero},
			{TierLabel: "2MP", PerRequestPrice: &tier},
			{TierLabel: "precise-reference", PerRequestPrice: &override},
		},
	}
	channel := Channel{ID: 1, Name: "nai", Status: StatusActive, GroupIDs: []int64{7}, RestrictModels: true, ModelPricing: []ChannelModelPricing{card}}
	group := Group{ID: 7, Platform: PlatformNovelAI, RateMultiplier: 2, ImagePrice1K: &override, AllowImageGeneration: true}
	svc := newPlazaService([]Channel{channel}, []Group{group}, nil)
	for _, mode := range []string{ModelPlazaModeV1, ModelPlazaModeV2, ModelPlazaModeV3} {
		out, err := svc.ListGroupsForMode(context.Background(), mode)
		require.NoError(t, err)
		require.Len(t, out, 1)
		require.Len(t, out[0].Models, 1)
		m := out[0].Models[0]
		require.NotNil(t, m.Image)
		require.NotNil(t, m.Image.NovelAI)
		require.Equal(t, map[string]float64{"1mp": 0, "2mp": 0.04, "precise-reference": 0.05}, m.Image.NovelAI.Prices)
	}
}

func TestNovelAIPlazaReferenceTariffs(t *testing.T) {
	stale := 8.88
	card := &ChannelModelPricing{Intervals: []PricingInterval{
		{TierLabel: "1MP", PerRequestPrice: &stale},
		{TierLabel: "Vibe-Transfer", PerRequestPrice: &stale},
		{TierLabel: "precise-reference", PerRequestPrice: &stale},
	}}
	for _, tc := range []struct {
		model         string
		vibe, precise bool
	}{
		{"nai-diffusion-4-5-curated", true, true},
		{"nai-diffusion-4-5-full-inpainting", true, true},
		{"nai-diffusion-5-full", false, true},
		{"nai-diffusion-5-full-inpainting", false, true},
		{"nai-diffusion-5-full-medium", false, false},
		{"nai-diffusion-5-full-medium-inpainting", false, false},
		{"nai-diffusion-4-full", false, false},
	} {
		for _, configured := range []*ChannelModelPricing{nil, card} {
			got := novelAIPlazaCard(tc.model, configured)
			vibe, hasVibe := got.Prices["vibe-transfer"]
			precise, hasPrecise := got.Prices["precise-reference"]
			require.Equal(t, tc.vibe, hasVibe)
			require.Equal(t, tc.precise, hasPrecise)
			if hasVibe {
				require.Equal(t, 0.02, vibe)
			}
			if hasPrecise {
				require.Equal(t, 0.05, precise)
			}
			if configured != nil {
				require.Equal(t, stale, got.Prices["1mp"])
			}
		}
	}
}
