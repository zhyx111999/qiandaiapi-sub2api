package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service/astravideo"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type astraVideoKey struct{}

// Before account selection only the required protocol is known. The model
// mapping and account opt-in are checked separately on each forwarding attempt.
func AstraVideoNeedsResponses(cfg *config.Config, body []byte) bool {
	return cfg != nil && len(cfg.Gateway.AstraVideoBridgeAccountIDs) != 0 &&
		gjson.GetBytes(body, `tools.#(type=="video_read").execution`).Str == "client"
}

func (s *OpenAIGatewayService) prepareAstraVideo(c *gin.Context, a *Account, body []byte) (*astravideo.Bridge, []byte, error) {
	if !a.IsOpenAI() || !AstraVideoNeedsResponses(s.cfg, body) || !slices.Contains(s.cfg.Gateway.AstraVideoBridgeAccountIDs, a.ID) {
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
