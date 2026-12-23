package service

import "strings"

// Image models in the model plaza. A model generates images when the pricing catalog says so
// (the model-price repo, LiteLLM's mode "image_generation"), when NovelAI serves it (NovelAI is
// not in the catalog), or when its price is per image. The plaza shows such a model by billing
// tier with what each tier covers, plus the per-reference-image price. The price of each tier
// stays in PlazaModel.Pricing.Intervals. NovelAI cards that tier by pixel range (see
// novelai_pixel_tiers.go) are shown with their own tiers and ranges.

// pricingModeImageGeneration is the catalog mode of image-generation models.
const pricingModeImageGeneration = "image_generation"

// PlazaImageTier is one billing tier of an image model: the largest image it covers (Width x
// Height), or for a NovelAI pixel tier its total-pixel range (MaxPixels 0 = no upper bound).
type PlazaImageTier struct {
	Label     string
	Width     int
	Height    int
	MinPixels int64
	MaxPixels int64
}

// NovelAIPlazaCard contains unscaled channel prices and the fixed reference tariffs.
type NovelAIPlazaCard struct {
	Prices  map[string]float64 `json:"prices"`
	Vibe    bool               `json:"vibe"`
	Precise bool               `json:"precise"`
	Encode  bool               `json:"encode"`
}

func novelAIPlazaCard(model string, p *ChannelModelPricing) *NovelAIPlazaCard {
	vibe, precise := novelAIReferenceRates(model)
	card := &NovelAIPlazaCard{
		Prices: make(map[string]float64), Vibe: vibe > 0, Precise: precise > 0, Encode: !novelAIMedium(model),
	}
	if card.Vibe {
		card.Prices["vibe-transfer"] = float64(vibe) * novelAIAnlasCostUSD
	}
	if card.Precise {
		card.Prices["precise-reference"] = float64(precise) * novelAIAnlasCostUSD
	}
	if p == nil {
		return card
	}
	for _, iv := range p.Intervals {
		key := strings.ToLower(strings.TrimSpace(iv.TierLabel))
		switch key {
		case "", "vibe-transfer", "precise-reference":
			continue
		}
		if iv.PerRequestPrice != nil {
			card.Prices[key] = *iv.PerRequestPrice
		}
	}
	for _, slot := range []struct {
		key  string
		area int64
	}{{"1mp", novelAIPixels1K}, {"2mp", 2 * novelAIPixels1K}, {"3mp", 3 * novelAIPixels1K}} {
		if _, ok := card.Prices[slot.key]; ok {
			continue
		}
		if iv := NovelAIPixelTier(p.Intervals, slot.area); iv != nil {
			card.Prices[slot.key] = *iv.PerRequestPrice
		}
	}
	return card
}

// NovelAIDirectorExample is the base charge for one published Opus calibration example.
type NovelAIDirectorExample struct {
	Anlas int64   `json:"anlas"`
	USD   float64 `json:"usd"`
}

// NovelAINativeToolPricing is independent of the optional per-model channel card.
type NovelAINativeToolPricing struct {
	UpscaleUSD       float64                           `json:"upscale_usd"`
	EncodeVibeUSD    float64                           `json:"encode_vibe_usd"`
	SuggestTagsUSD   float64                           `json:"suggest_tags_usd"`
	USDPerAnlas      float64                           `json:"usd_per_anlas"`
	DirectorExamples map[string]NovelAIDirectorExample `json:"director_examples"`
}

func NovelAIPlazaNativeToolPricing() *NovelAINativeToolPricing {
	pricing := &NovelAINativeToolPricing{
		UpscaleUSD:       novelAIUpscaleCostUSD,
		EncodeVibeUSD:    novelAIEncodeVibeCostUSD,
		SuggestTagsUSD:   0,
		USDPerAnlas:      novelAIAnlasCostUSD,
		DirectorExamples: make(map[string]NovelAIDirectorExample, 3),
	}
	for _, sample := range []struct {
		key, tool     string
		width, height int64
	}{
		{"background_small", "bg-removal", 512, 512},
		{"background_large", "bg-removal", 1024, 1024},
		{"other_large", "colorize", 1536, 1024},
	} {
		if points, err := novelAIAugmentAnlas(sample.tool, sample.width, sample.height); err == nil {
			pricing.DirectorExamples[sample.key] = NovelAIDirectorExample{Anlas: points, USD: float64(points) * novelAIAnlasCostUSD}
		}
	}
	return pricing
}

// PlazaImage marks an image-generation model.
type PlazaImage struct {
	NovelAI *NovelAIPlazaCard
	// Tiers in ascending order, under the model's tier rule.
	Tiers []PlazaImageTier
	// ReferenceImagePrice is the surcharge per reference image (USD, before multipliers, settled
	// like the image itself); nil when reference images are free.
	ReferenceImagePrice *float64
}

// Standard longest-edge tiers. Only expose 8K when the display card explicitly prices it.
var plazaEdgeImageTiers = []PlazaImageTier{
	{Label: ImageBillingSize1K, Width: 1024, Height: 1024},
	{Label: ImageBillingSize2K, Width: 2048, Height: 2048},
	{Label: ImageBillingSize4K, Width: 4096, Height: 4096},
}

// plazaNovelAIImageTiers follow NovelAIImageBillingTier, which tiers by total pixels: 1K up to
// novelAIPixels1K, 2K up to novelAIPixels2K, the largest NovelAI generation size (no 4K).
var plazaNovelAIImageTiers = []PlazaImageTier{
	{Label: ImageBillingSize1K, Width: 1024, Height: 1024},
	{Label: ImageBillingSize2K, Width: 1536, Height: 2048},
}

// plazaImage describes m as an image model in group g, or returns nil when it is not one. It reads
// the display pricing, so it runs after fillDisplayPricing.
func (s *ModelPlazaService) plazaImage(m *PlazaModel, g *Group) *PlazaImage {
	tiers := plazaEdgeImageTiers
	switch {
	case m.Platform == PlatformNovelAI:
		tiers = plazaNovelAITiers(m.Pricing)
	case m.Pricing != nil && m.Pricing.BillingMode == BillingModeImage:
	case s.catalogImageModel(m.Name):
	default:
		return nil
	}
	image := &PlazaImage{Tiers: tiers}
	if m.Platform == PlatformNovelAI {
		image.NovelAI = novelAIPlazaCard(m.Name, m.Pricing)
		return image
	}
	if m.Pricing != nil && m.Pricing.BillingMode == BillingModeImage {
		for _, iv := range m.Pricing.Intervals {
			if iv.TierLabel == ImageBillingSize8K && iv.PerRequestPrice != nil {
				image.Tiers = append(tiers[:len(tiers):len(tiers)], PlazaImageTier{Label: ImageBillingSize8K, Width: 8192, Height: 8192})
				break
			}
		}
	}
	if price := ReferenceImageUnitPrice(g, m.Name); price > 0 {
		image.ReferenceImagePrice = &price
	}
	return image
}

// plazaNovelAITiers returns the pixel tiers of a NovelAI card, or the stock 1K/2K tiers when the
// card defines no pixel ranges.
func plazaNovelAITiers(p *ChannelModelPricing) []PlazaImageTier {
	if p == nil {
		return plazaNovelAIImageTiers
	}
	ranged := NovelAIPixelTiers(p.Intervals)
	if len(ranged) == 0 {
		return plazaNovelAIImageTiers
	}
	tiers := make([]PlazaImageTier, 0, len(ranged))
	for _, iv := range ranged {
		tier := PlazaImageTier{Label: iv.TierLabel, MinPixels: int64(iv.MinTokens)}
		if iv.MaxTokens != nil {
			tier.MaxPixels = int64(*iv.MaxTokens)
		}
		tiers = append(tiers, tier)
	}
	return tiers
}

// catalogImageModel reports whether the pricing catalog identifies model as an image model. It
// uses the deterministic lookup: a family guess is no evidence of what a model outputs.
func (s *ModelPlazaService) catalogImageModel(model string) bool {
	pricing := s.pricingService.GetIdentifiedModelPricing(model)
	return pricing != nil && pricing.Mode == pricingModeImageGeneration
}
