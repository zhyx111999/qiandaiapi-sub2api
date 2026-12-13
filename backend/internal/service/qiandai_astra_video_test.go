//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestQiandaiAstraVideoRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	video := []byte(`{"model":"gpt-6.3-astra","tools":[{"type":"video_read","execution":"client"}],"input":[{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"synth"}]}]}`)
	require.True(t, AstraVideoNeedsResponses(video))
	require.True(t, (&Account{Platform: PlatformOpenAI}).AstraVideoBridgeEnabled())
	require.False(t, (&Account{Platform: PlatformAnthropic}).AstraVideoBridgeEnabled())
	for _, raw := range []string{`{"tools":[{"type":"video_read","execution":"server"}]}`, `{"tools":[{"type":"function","name":"video_read"}]}`, `{"input":"video_read"}`} {
		require.False(t, AstraVideoNeedsResponses([]byte(raw)))
	}
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	a := Account{ID: 5, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Extra: map[string]any{"openai_responses_supported": true}}
	chat := Account{ID: 6, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 10, Extra: map[string]any{"openai_responses_supported": false}}
	svc := &OpenAIGatewayService{cfg: cfg, accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{chat, a}}, cache: &schedulerTestGatewayCache{}, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{})}
	group := int64(21)
	selection, _, err := svc.SelectAccountWithSchedulerForCapability(context.Background(), &group, "", "", "gpt-6.3-astra", nil, OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityResponses, false, false, false)
	require.NoError(t, err)
	require.Equal(t, a.ID, selection.Account.ID)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/responses", nil)
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	before := openAITurnRouteFingerprint(&a)
	a.Extra[AstraVideoBridgeExtraKey] = false
	require.NotEqual(t, before, openAITurnRouteFingerprint(&a))
	bridge, out, err := svc.prepareAstraVideo(c, &a, video)
	require.NoError(t, err)
	require.Nil(t, bridge)
	require.Equal(t, video, out)
	a.Extra[AstraVideoBridgeExtraKey] = true
	bridge, _, err = svc.prepareAstraVideo(c, &a, video)
	require.NoError(t, err)
	require.NotNil(t, bridge)
	other := bytes.Replace(video, []byte("gpt-6.3-astra"), []byte("gpt-5.6-sol"), 1)
	bridge, out, err = svc.prepareAstraVideo(c, &a, other)
	require.NoError(t, err)
	require.Nil(t, bridge)
	require.Equal(t, other, out)
	_, _, err = svc.prepareAstraVideo(c, &chat, video)
	require.ErrorContains(t, err, "Chat-only")
	MarkOpenAINativeCompactionV2(c)
	_, _, err = svc.prepareAstraVideo(c, &a, video)
	require.ErrorContains(t, err, "HTTP POST")
}

func TestQiandaiAstraVideoForward(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const msg = `{"role":"user","content":[{"type":"input_text","text":"Inspect the clip."},{"type":"input_video_reference","video_id":"clip","execution":"client"}]}`
	const args = `{"video_id":"clip","modalities":["frames","audio"],"start_seconds":0.25,"end_seconds":1.5,"frames":{"fps":2,"crop":{"x":0,"y":8,"width":16,"height":16}}}`
	const frame = `{"type":"video_read_call_output","execution":"client","status":"completed","call_id":"call_r","output":{"frames":[{"timestamp_seconds":0.25,"image_url":"data:image/jpeg;base64,QQ=="}],"audio":{"start_seconds":0.25,"audio_url":"data:audio/wav;base64,Qg=="}}}`
	for _, pass := range []bool{true, false} {
		for _, stream := range []bool{true, false} {
			t.Run(fmt.Sprintf("pass=%t/stream=%t", pass, stream), func(t *testing.T) {
				history := []string{msg}
				a := &Account{ID: 51, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Concurrency: 1, Credentials: map[string]any{"access_token": "fixture", "chatgpt_account_id": "fixture"}, Extra: map[string]any{"openai_passthrough": pass}, RateMultiplier: f64p(1)}
				cfg := &config.Config{}
				quoted, _ := json.Marshal(args)
				for turn, answer := range []string{`{"type":"function_call","id":"fc_m","call_id":"call_m","status":"completed","name":"qd_video_metadata","arguments":"{\"video_id\":\"clip\"}"}`, `{"type":"function_call","id":"fc_r","call_id":"call_r","status":"completed","name":"qd_video_read","arguments":` + string(quoted) + `}`, `{"type":"message","id":"msg_end","role":"assistant","content":[{"type":"output_text","text":"answer"}]}`} {
					payload := fmt.Sprintf(`{"model":"gpt-6.3-astra","instructions":"audit","store":false,"stream":%t,"include":["reasoning.encrypted_content"],"tools":[{"type":"video_read","execution":"client"}],"input":[%s]}`, stream, strings.Join(history, ","))
					terminal := fmt.Sprintf(`{"type":"response.completed","sequence_number":2,"response":{"id":"resp_%d","object":"response","status":"completed","model":"gpt-6.3-astra","output":[%s],"usage":{"input_tokens":10,"output_tokens":4}}}`, turn, answer)
					data := "data: {\"type\":\"response.output_item.done\",\"sequence_number\":1,\"output_index\":0,\"item\":" + answer + "}\n\ndata: " + terminal + "\n\ndata: [DONE]\n\n"
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(data))}}
					svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest("POST", "/v1/responses", bytes.NewBufferString(payload))
					SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
					res, err := svc.Forward(context.Background(), c, a, []byte(payload))
					require.NoError(t, err)
					require.NotNil(t, res)
					require.Len(t, upstream.requests, 1)
					require.Equal(t, 200, rec.Code)
					require.Equal(t, "client-function-bridge", rec.Header().Get("X-Qiandai-Video-Mode"))
					wire := gjson.ParseBytes(upstream.lastBody)
					require.Equal(t, "qd_video_metadata", wire.Get("tools.0.name").Str)
					require.Equal(t, "qd_video_read", wire.Get("tools.1.name").Str)
					require.Equal(t, "gpt-6.3-astra", wire.Get("model").Str)
					require.Equal(t, "false", wire.Get("store").Raw)
					require.NotContains(t, rec.Body.String(), "qd_video_")
					if turn > 0 {
						require.Equal(t, "call_m", wire.Get("input.1.call_id").Str)
						require.Equal(t, "call_m", wire.Get("input.2.call_id").Str)
					}
					if turn == 2 {
						require.Equal(t, "call_r", wire.Get("input.4.call_id").Str)
						require.Equal(t, "input_audio", wire.Get("input.4.output.3.type").Str)
						require.Contains(t, rec.Body.String(), "answer")
						continue
					}
					item := gjson.GetBytes(rec.Body.Bytes(), "output.0")
					if stream {
						for _, line := range strings.Split(rec.Body.String(), "\n") {
							if strings.HasPrefix(line, "data: ") {
								evt := gjson.Parse(line[6:])
								if evt.Get("type").Str == "response.completed" {
									item = evt.Get("response.output.0")
								}
							}
						}
					}
					if turn == 0 {
						require.Equal(t, "video_metadata_call", item.Get("type").Str)
						history = append(history, item.Raw, `{"type":"video_metadata_call_output","execution":"client","call_id":"call_m","output":{"duration_seconds":2,"width":32,"height":32,"source_fps":24,"has_audio":true}}`)
					} else {
						require.Equal(t, "video_read_call", item.Get("type").Str)
						require.Equal(t, "0", item.Get("frames.crop.x").Raw)
						history = append(history, item.Raw, frame)
					}
				}
			})
		}
	}
}
