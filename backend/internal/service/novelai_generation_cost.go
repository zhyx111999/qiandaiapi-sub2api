package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/shopspring/decimal"
)

// NovelAIGeneration records billing parameters and the areas of complete images delivered.
type NovelAIGeneration struct {
	Model    string
	Steps    int
	Strength float64
	Vibes    int
	Precise  int
	Pixels   []int64
	Pricing  *NovelAIGenerationPricing
}

func novelAIMedium(model string) bool {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "nai-diffusion-5-full-medium", "nai-diffusion-5-full-medium-inpainting":
		return true
	}
	return false
}

func novelAIV45(model string) bool {
	m := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(model)), "4.5", "4-5")
	return m == novelAIFamilyV45 || strings.HasPrefix(m, novelAIFamilyV45+"-")
}

func defaultNovelAIGeneration(model string) *NovelAIGeneration {
	return &NovelAIGeneration{Model: model, Steps: 23, Strength: 1}
}

func (g *NovelAIGeneration) params(steps, strength json.RawMessage) error {
	if len(steps) > 0 && string(steps) != "null" && !novelAIMedium(g.Model) {
		if err := json.Unmarshal(steps, &g.Steps); err != nil || g.Steps <= 0 || g.Steps > math.MaxInt32 {
			return errors.New("invalid NovelAI steps")
		}
	}
	if len(strength) > 0 && string(strength) != "null" {
		if err := json.Unmarshal(strength, &g.Strength); err != nil || g.Strength < 0 || g.Strength > 1 {
			return errors.New("invalid NovelAI strength")
		}
	}
	return nil
}

func (g *NovelAIGeneration) basePoints(pixels int64) float64 {
	const a, b = 2.951823174884865e-6, 5.753298233447344e-7
	medium := novelAIMedium(g.Model)
	v5 := CanonicalNovelAIPriceFamily(g.Model) == novelAIFamilyV5
	if pixels <= novelAIPixels1K {
		switch {
		case medium:
			return 3
		case v5:
			return 5
		default:
			return 0
		}
	}
	if medium {
		return math.Max(2, math.Ceil(float64(pixels)*(a+23*b)/1.75*1.5*g.Strength))
	}
	base := math.Max(2, math.Ceil(math.Ceil(float64(pixels)*(a+float64(g.Steps)*b))*g.Strength))
	if v5 {
		return math.Ceil(base * 1.5)
	}
	return base
}

// novelAIReferenceRates returns Anlas per reference and delivered image.
func novelAIReferenceRates(model string) (vibe, precise int) {
	switch {
	case novelAIV45(model):
		return 2, 5
	case CanonicalNovelAIPriceFamily(model) == novelAIFamilyV5 && !novelAIMedium(model):
		return 0, 5
	default:
		return 0, 0
	}
}

func (g *NovelAIGeneration) referencePoints() int {
	vibe, precise := novelAIReferenceRates(g.Model)
	return vibe*g.Vibes + precise*g.Precise
}

// priceImages uses one requested size repeated N times for admission, and
// each delivered image once for settlement. Keep formula points intact and
// add custom USD prices in decimal before applying the user rate and rounding.
func (g *NovelAIGeneration) priceImages(areas []int64, copies int, rate float64) *CostBreakdown {
	var points float64
	var custom decimal.Decimal
	for _, area := range areas {
		if tier := g.Pricing.pixelTier(area); tier != nil {
			custom = custom.Add(decimal.NewFromFloat(*tier.PerRequestPrice))
		} else {
			points += g.basePoints(area)
		}
	}
	count := decimal.NewFromInt(int64(copies))
	unit := decimal.NewFromFloat(novelAIAnlasCostUSD)
	output := decimal.NewFromFloat(points).Mul(count).Mul(unit).Add(custom.Mul(count))
	references := decimal.NewFromInt(int64(len(areas) * g.referencePoints())).Mul(count).Mul(unit)
	total := output.Add(references)
	return &CostBreakdown{
		ImageOutputCost: output.Round(UsageBillingMonetaryScale).InexactFloat64(),
		ImageInputCost:  references.InexactFloat64(),
		TotalCost:       total.Round(UsageBillingMonetaryScale).InexactFloat64(),
		ActualCost:      total.Mul(decimal.NewFromFloat(rate)).Round(UsageBillingMonetaryScale).InexactFloat64(),
		BillingMode:     string(BillingModeImage),
	}
}

func (g *NovelAIGeneration) cost(rate float64) *CostBreakdown {
	return g.priceImages(g.Pixels, 1, rate)
}

// Estimate quotes the formula at face value without a user. Once a pricing
// snapshot is attached, include its rate (including zero) before rounding.
func (g *NovelAIGeneration) Estimate(width, height int64, count int) float64 {
	pixels := novelAIPixels1K
	if width > 0 && height > 0 && width <= math.MaxInt64/height {
		pixels = width * height
	}
	rate := 1.0
	if g.Pricing != nil {
		rate = g.Pricing.Rate
	}
	return g.priceImages([]int64{pixels}, count, rate).ActualCost
}

func (s *OpenAIGatewayService) NovelAIUserRate(ctx context.Context, key *APIKey) float64 {
	if key != nil && key.Group != nil {
		id := key.UserID
		if key.User != nil {
			id = key.User.ID
		}
		return math.Max(0, s.ResolveUserGroupRateMultiplier(ctx, id, key.Group.ID, key.Group.RateMultiplier))
	}
	if s != nil && s.cfg != nil {
		return math.Max(0, s.cfg.Default.RateMultiplier)
	}
	return 1
}

func (g *NovelAIGeneration) apply(result *OpenAIForwardResult) {
	result.NovelAIGeneration = g
	result.ImageCount = len(g.Pixels)
	result.ImagePixels = 0
	for _, p := range g.Pixels {
		if p > result.ImagePixels {
			result.ImagePixels = p
		}
	}
	result.ImageSize = NovelAIImageBillingTier(result.ImagePixels, 1)
	result.ReferenceImageCount = g.Vibes + g.Precise
}
