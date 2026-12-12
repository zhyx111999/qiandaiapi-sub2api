package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// NovelAIGenerationPricing fixes the requested model's card and user rate before
// forwarding. A mapped upstream model still determines the formula and references.
type NovelAIGenerationPricing struct {
	Rate  float64
	tiers []PricingInterval
}

func (s *OpenAIGatewayService) NovelAIImagePricing(ctx context.Context, key *APIKey, model string) *NovelAIGenerationPricing {
	quote := &NovelAIGenerationPricing{Rate: s.NovelAIUserRate(ctx, key)}
	group := referenceImageGroup(key)
	if group != nil && group.Platform == PlatformNovelAI && group.NovelAICustomPricingEnabled {
		card := matchGroupModelPricingModeForPlatform(group, model, BillingModeImage, PlatformNovelAI)
		if card != nil {
			quote.tiers = card.Intervals
		}
	}
	return quote
}

func (g *NovelAIGeneration) baseUSD(pixels int64) float64 {
	if g.Pricing != nil {
		if tier := NovelAIPixelTier(g.Pricing.tiers, pixels); tier != nil {
			return *tier.PerRequestPrice
		}
	}
	return g.basePoints(pixels) * novelAIAnlasCostUSD
}

// Validate the opt-in policy on write. Unlike channel display cards, every
// settlement row prices an explicit, inclusive pixel range; gaps use the formula.
func validateNovelAIGroupPricing(platform string, cards []ChannelModelPricing) error {
	invalid := func(message string) error {
		return infraerrors.BadRequest("INVALID_NOVELAI_GROUP_PRICING", message)
	}
	if platform != PlatformNovelAI || len(cards) == 0 {
		return invalid("NovelAI 自定义结算需要 NovelAI 分组和至少一张模型价卡")
	}
	for _, card := range cards {
		if card.Platform != PlatformNovelAI || card.BillingMode != BillingModeImage || len(card.Intervals) == 0 || card.PerRequestPrice != nil {
			return invalid(fmt.Sprintf("%v：请选择按图片计费、留空默认单价并设置像素区间", card.Models))
		}
		for _, model := range card.Models {
			if strings.TrimSpace(model) == "" {
				return invalid("NovelAI 结算模型不能为空")
			}
		}
		tiers := append([]PricingInterval(nil), card.Intervals...)
		sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinTokens < tiers[j].MinTokens })
		for i := range tiers {
			tier := &tiers[i]
			if !novelAIPixelRange(tier) || tier.PerRequestPrice == nil {
				return invalid(fmt.Sprintf("%v：请填写像素范围和每张价格，免费请填 0", card.Models))
			}
			if i > 0 && (tiers[i-1].MaxTokens == nil || *tiers[i-1].MaxTokens >= tier.MinTokens) {
				return invalid(fmt.Sprintf("%v：像素区间两端均包含，不能重叠", card.Models))
			}
		}
	}
	return nil
}

type NovelAIFormulaRow struct {
	Model      string   `json:"model"`
	SmallUSD   float64  `json:"small_usd"`
	VibeUSD    *float64 `json:"vibe_usd"`
	PreciseUSD *float64 `json:"precise_usd"`
}

type NovelAIFormulaGuide struct {
	MaxSmallPixels int64               `json:"max_small_pixels"`
	Rows           []NovelAIFormulaRow `json:"rows"`
}

// NovelAIPricingGuide quotes the unscaled formula, never the channel display card.
func NovelAIPricingGuide() NovelAIFormulaGuide {
	guide := NovelAIFormulaGuide{MaxSmallPixels: novelAIPixels1K}
	for _, model := range []string{"nai-diffusion-4-5-full", "nai-diffusion-5-full", "nai-diffusion-5-full-medium"} {
		row := NovelAIFormulaRow{Model: model, SmallUSD: defaultNovelAIGeneration(model).baseUSD(novelAIPixels1K)}
		if !novelAIMedium(model) {
			vibe, precise := novelAIReferenceRates(model)
			vibeUSD, preciseUSD := float64(vibe)*novelAIAnlasCostUSD, float64(precise)*novelAIAnlasCostUSD
			row.VibeUSD, row.PreciseUSD = &vibeUSD, &preciseUSD
		}
		guide.Rows = append(guide.Rows, row)
	}
	return guide
}
