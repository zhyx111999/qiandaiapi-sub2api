package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service/astravideo"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type astraVideoKey struct{}

const AstraVideoBridgeExtraKey = "openai_astra_video_bridge"

// Both native and bridged client reads require Responses, never Chat.
func AstraVideoNeedsResponses(body []byte) bool {
	return gjson.GetBytes(body, `tools.#(type=="video_read").execution`).Str == "client"
}

func (a *Account) AstraVideoBridgeEnabled() bool {
	return a.IsOpenAI() && a.Extra[AstraVideoBridgeExtraKey] != false
}

func (s *OpenAIGatewayService) prepareAstraVideo(c *gin.Context, a *Account, body []byte) (*astravideo.Bridge, []byte, error) {
	if !a.AstraVideoBridgeEnabled() || !AstraVideoNeedsResponses(body) {
		return nil, body, nil
	}
	model := resolveOpenAIAccountUpstreamModelForRequest(a, gjson.GetBytes(body, "model").String(), false)
	if openai.GPT63ModelID(model) == "" {
		return nil, body, nil
	}
	if GetOpenAIClientTransport(c) == OpenAIClientTransportWS || isOpenAIResponsesCompactPath(c) || IsOpenAINativeCompactionV2(c) {
		return nil, nil, fmt.Errorf("Astra client video bridge requires HTTP POST /responses or /v1/responses")
	}
	if shouldForwardOpenAIResponsesViaChatCompletions(a, body) {
		return nil, nil, fmt.Errorf("Astra video requires a Responses upstream, not a Chat-only account")
	}
	rewritten, bridge, err := astravideo.Prepare(body)
	return bridge, rewritten, err
}

// The adapter sits inside the existing attempt. The gateway still owns the
// original status, error handling, stream lifecycle, usage and settlement.
func (s *OpenAIGatewayService) doResponsesHTTP(ctx context.Context, c *gin.Context, req *http.Request, proxy string, a *Account, stream bool) (*http.Response, error) {
	resp, err := s.doOpenAIUpstream(req, proxy, a)
	bridge, _ := ctx.Value(astraVideoKey{}).(*astravideo.Bridge)
	if bridge == nil || err != nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	c.Header("X-Qiandai-Video-Mode", "client-function-bridge")
	resp.Header.Del("Content-Length")
	resp.ContentLength = -1
	ct := resp.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "text/event-stream") || (ct == "" && (stream || a.UsesOpenAICodexProtocol())) {
		resp.Body = bridge.Stream(resp.Body)
		return resp, nil
	}
	defer resp.Body.Close()
	raw, err := readUpstreamResponseBodyLimited(resp.Body, resolveUpstreamResponseReadLimit(s.cfg))
	if err != nil {
		return nil, err
	}
	restored, err := bridge.RestoreJSON(raw)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(restored))
	return resp, nil
}
