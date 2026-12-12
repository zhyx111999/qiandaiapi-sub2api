package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// Only completed Markdown images in assistant output are recorded.
type novelAIChatImages struct {
	choices map[int]*strings.Builder
}

func newNovelAIChatImages(account *Account) *novelAIChatImages {
	if account == nil || account.Platform != PlatformNovelAI {
		return nil
	}
	return &novelAIChatImages{choices: make(map[int]*strings.Builder)}
}

func (o *novelAIChatImages) Observe(payload string) {
	if o == nil || !gjson.Valid(payload) {
		return
	}
	for _, choice := range gjson.Get(payload, "choices").Array() {
		content := choice.Get("delta.content")
		if !content.Exists() {
			content = choice.Get("message.content")
		}
		if content.Type != gjson.String || content.Str == "" {
			continue
		}
		index := int(choice.Get("index").Int())
		text := o.choices[index]
		if text == nil {
			text = &strings.Builder{}
			o.choices[index] = text
		}
		text.WriteString(content.Str)
	}
}

func (o *novelAIChatImages) Apply(result *OpenAIForwardResult) {
	if o == nil || result == nil {
		return
	}
	g := defaultNovelAIGeneration(result.UpstreamModel)
	for _, text := range o.choices {
		remaining := text.String()
		for {
			start := strings.Index(remaining, "![")
			if start < 0 {
				break
			}
			remaining = remaining[start+2:]
			_, target, ok := strings.Cut(remaining, "](")
			if !ok {
				break
			}
			imageURL, rest, complete := strings.Cut(target, ")")
			if !complete {
				break // A truncated data URL is not a delivered image.
			}
			remaining = rest
			if !strings.HasPrefix(imageURL, "data:image/png;base64,") {
				continue
			}
			if area := novelAIBase64Area(imageURL); area > 0 {
				g.Pixels = append(g.Pixels, area)
			}
		}
	}
	g.apply(result)
}

// The last user message accepts plain text or a JSON drawing payload.
func novelAIChatPayload(body []byte) map[string]json.RawMessage {
	msgs := gjson.GetBytes(body, "messages").Array()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Get("role").String() != "user" {
			continue
		}
		content := msgs[i].Get("content")
		if content.IsArray() {
			parts := content.Array()
			if len(parts) != 1 || parts[0].Get("type").String() != "text" {
				return nil
			}
			content = parts[0].Get("text")
		}
		return novelAIJSONObject([]byte(content.String()))
	}
	return nil
}

func novelAIChatGeneration(model string, body []byte) (*NovelAIGeneration, int64, int64, error) {
	g := defaultNovelAIGeneration(model)
	fields := novelAIChatPayload(body)
	i2i, inpaint := novelAIJSONObject(fields["i2i"]), novelAIJSONObject(fields["inpaint"])
	var strength json.RawMessage
	if i2i != nil {
		strength = i2i["strength"]
	} else if inpaint != nil {
		strength = inpaint["strength"]
	}
	if err := g.params(fields["steps"], strength); err != nil {
		return nil, 0, 0, err
	}
	g.Vibes = novelAIReferenceEntries(novelAIJSONObject(fields["controlnet"])["images"])
	g.Precise = novelAIReferenceEntries(fields["character_references"])
	var size []int64
	if json.Unmarshal(fields["size"], &size) == nil && len(size) == 2 {
		return g, size[0], size[1], nil
	}
	return g, 1216, 832, nil
}

type novelAIChatAdmissionKey struct{}

type novelAIChatAdmission struct {
	pricing *NovelAIGenerationPricing
	reserve func(float64) error
}

// WithNovelAIChatAdmission carries the public model's price card to the point
// where both the final account mapping and the outbound payload are known.
func WithNovelAIChatAdmission(ctx context.Context, pricing *NovelAIGenerationPricing, reserve func(float64) error) context.Context {
	return context.WithValue(ctx, novelAIChatAdmissionKey{}, novelAIChatAdmission{pricing, reserve})
}

func (g *NovelAIGeneration) reserveChat(ctx context.Context, width, height int64) error {
	admission, ok := ctx.Value(novelAIChatAdmissionKey{}).(novelAIChatAdmission)
	if !ok {
		return nil
	}
	g.Pricing = admission.pricing
	return admission.reserve(g.Estimate(width, height, 1))
}
