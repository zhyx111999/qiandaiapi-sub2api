package astravideo

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const reference = `{"role":"user","content":[{"type":"input_text","text":"check"},{"type":"input_video_reference","video_id":"a","execution":"client"},{"type":"input_video_reference","video_id":"b","execution":"client"}]}`
const readArgs = `{"video_id":"a","start_seconds":0,"end_seconds":1.75,"frames":{"fps":2.5,"crop":{"x":0,"y":16,"width":160,"height":90},"size":{"width":80,"height":45}},"modalities":["frames","audio"],"compression":0.05}`
const result = `{"type":"video_read_call_output","call_id":"call_2","execution":"client","status":"completed","output":{"frames":[{"timestamp_seconds":0,"image_url":"data:image/jpeg;base64,YQ=="},{"timestamp_seconds":0.4,"image_url":"data:image/jpeg;base64,Yg=="}],"audio":{"start_seconds":0.1,"audio_url":"data:audio/wav;base64,Yw=="}}}`

func req(items ...string) []byte {
	return []byte(`{"model":"gpt-6.3-astra","store":false,"stream":true,"parallel_tool_calls":false,"include":["reasoning.encrypted_content"],"tools":[{"type":"video_read","execution":"client"},{"type":"function","name":"other"}],"input":[` + strings.Join(items, ",") + `]}`)
}

func TestQiandaiAstraVideoRoundTrip(t *testing.T) {
	body, b, err := Prepare(req(reference))
	require.NoError(t, err)
	require.Equal(t, metaName, gjson.GetBytes(body, "tools.0.name").String())
	require.Equal(t, readName, gjson.GetBytes(body, "tools.1.name").String())
	require.Equal(t, "other", gjson.GetBytes(body, "tools.2.name").String())
	require.Equal(t, "false", gjson.GetBytes(body, "parallel_tool_calls").Raw)
	require.JSONEq(t, `["a","b"]`, gjson.GetBytes(body, "tools.0.parameters.properties.video_id.enum").Raw)
	args, _ := json.Marshal(readArgs)
	mixed := `{"output":[{"type":"reasoning","encrypted_content":"opaque"},{"type":"function_call","id":"fc_1","call_id":"call_1","name":"qd_video_metadata","arguments":"{\"video_id\":\"b\"}","status":"completed"},{"type":"function_call","id":"fc_2","call_id":"call_2","name":"qd_video_read","arguments":` + string(args) + `,"status":"completed"},{"type":"function_call","id":"fc_3","call_id":"call_3","name":"other","arguments":"{}"}],"usage":{"output_tokens":10}}`
	output, err := b.RestoreJSON([]byte(mixed))
	require.NoError(t, err)
	items := gjson.GetBytes(output, "output").Array()
	require.Len(t, items, 4)
	require.Equal(t, "vmc_1", items[1].Get("id").Str)
	require.Equal(t, "vrc_2", items[2].Get("id").Str)
	require.Equal(t, "call_2", items[2].Get("call_id").Str)
	require.Equal(t, "b", items[1].Get("video_id").Str)
	require.Equal(t, "a", items[2].Get("video_id").Str)
	require.Equal(t, "0", items[2].Get("frames.crop.x").Raw)
	require.Equal(t, "2.5", items[2].Get("frames.fps").Raw)
	require.Equal(t, "0.05", items[2].Get("compression").Raw)
	require.Equal(t, "other", items[3].Get("name").Str)
	require.Equal(t, int64(10), gjson.GetBytes(output, "usage.output_tokens").Int())
	meta := `{"type":"video_metadata_call_output","call_id":"call_1","execution":"client","output":{"has_audio":false,"duration_seconds":4}}`
	next, _, err := Prepare(req(reference, items[0].Raw, items[1].Raw, items[2].Raw, items[3].Raw, meta, result, `{"type":"function_call_output","call_id":"call_3","output":"ok"}`))
	require.NoError(t, err)
	in := gjson.GetBytes(next, "input").Array()
	require.Len(t, in, 8)
	require.Equal(t, "opaque", in[1].Get("encrypted_content").Str)
	require.Equal(t, "fc_2", in[3].Get("id").Str)
	require.JSONEq(t, readArgs, in[3].Get("arguments").Str)
	require.Contains(t, in[5].Get("output").Str, `"has_audio":false`)
	require.Equal(t, "call_2", in[6].Get("call_id").Str)
	parts := in[6].Get("output").Array()
	require.Len(t, parts, 6)
	require.Contains(t, parts[0].Get("text").Str, "0 s")
	require.Contains(t, parts[2].Get("text").Str, "0.4 s")
	require.Contains(t, parts[4].Get("text").Str, "0.1 s")
	require.Equal(t, "data:image/jpeg;base64,YQ==", parts[1].Get("image_url").Str)
	require.Equal(t, "data:audio/wav;base64,Yw==", parts[5].Get("audio_url").Str)
}

func TestQiandaiAstraVideoBadPairs(t *testing.T) {
	call := `{"type":"video_read_call","id":"vrc_2","call_id":"call_2","execution":"client",` + readArgs[1:]
	for _, items := range [][]string{{reference, result}, {reference, call}, {reference, call, strings.Replace(result, "call_2", "wrong", 1)}, {reference, call, strings.Replace(result, "0.4", "-1", 1)}, {reference, strings.Replace(call, `"x":0`, `"x":-1`, 1), result}, {reference, call, result, result}} {
		_, _, err := Prepare(req(items...))
		require.Error(t, err)
	}
	for _, raw := range []string{`{"tools":[{"type":"video_read","execution":"server"}]}`, `{"tools":[{"type":"function","name":"video_read"}]}`, `{"input":"text"}`} {
		out, b, err := Prepare([]byte(raw))
		require.NoError(t, err)
		require.Nil(t, b)
		require.Equal(t, raw, string(out))
	}
}

func TestQiandaiAstraVideoModalities(t *testing.T) {
	for _, tc := range []struct{ args, out, want, absent string }{
		{`"modalities":["audio"]`, `{"audio":{"start_seconds":1,"audio_url":"data:audio/wav;base64,YQ=="}}`, "input_audio", "input_image"},
		{`"modalities":["frames"],"frames":{"fps":1}`, `{"frames":[{"timestamp_seconds":1,"image_url":"data:image/jpeg;base64,YQ=="}]}`, "input_image", "input_audio"},
		{`"modalities":["frames","audio"],"frames":{"fps":1}`, `{"frames":[{"timestamp_seconds":1,"image_url":"data:image/jpeg;base64,YQ=="}]}`, "input_image", "input_audio"},
		{`"modalities":["audio"]`, `"track unavailable"`, "track unavailable", "input_audio"},
	} {
		call := `{"type":"video_read_call","id":"vrc_t","call_id":"call_t","video_id":"b","start_seconds":1,"end_seconds":2,` + tc.args + `}`
		out := `{"type":"video_read_call_output","call_id":"call_t","execution":"client","status":"completed","output":` + tc.out + `}`
		next, _, err := Prepare(req(reference, call, out))
		require.NoError(t, err)
		media := gjson.GetBytes(next, "input.2.output").Raw
		require.Contains(t, media, tc.want)
		require.NotContains(t, media, tc.absent)
	}
}

func TestQiandaiAstraVideoChoiceAndFailure(t *testing.T) {
	for _, choice := range []string{`{"type":"video_read"}`, `{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"other"},{"type":"video_read"}]}`} {
		body := strings.Replace(string(req(reference)), `"input":`, `"tool_choice":`+choice+`,"input":`, 1)
		data, b, err := Prepare([]byte(body))
		require.NoError(t, err)
		translated := gjson.GetBytes(data, "tool_choice")
		require.Equal(t, "allowed_tools", translated.Get("type").Str)
		require.Contains(t, translated.Raw, metaName)
		require.Contains(t, translated.Raw, readName)
		require.Equal(t, strings.Contains(choice, "other"), strings.Contains(translated.Raw, "other"))
		event := `data: {"type":"response.failed","response":{"status":"failed","error":{"code":"upstream_error"},"tool_choice":` + translated.Raw + `,"tools":` + gjson.GetBytes(data, "tools").Raw + `}}` + "\n\n"
		out, err := io.ReadAll(b.Stream(io.NopCloser(strings.NewReader(event))))
		require.NoError(t, err)
		require.NotContains(t, string(out), "qd_video_")
		payload := gjson.ParseBytes(out[len("data: "):])
		require.Equal(t, "response.failed", payload.Get("type").Str)
		require.Equal(t, "upstream_error", payload.Get("response.error.code").Str)
		require.JSONEq(t, choice, payload.Get("response.tool_choice").Raw)
	}
}

func TestQiandaiAstraVideoInvalidHistory(t *testing.T) {
	call := `{"type":"video_read_call","id":"vrc_t","execution":"client","call_id":"call_2","status":"completed",` + readArgs[1:]
	for _, seq := range [][]string{
		{reference, call, result, call, result},
		{reference, strings.Replace(call, "completed", "incomplete", 1), result},
		{reference, call, strings.Replace(result, "completed", "failed", 1)},
		{reference, strings.Replace(call, `["frames","audio"]`, `["frames"]`, 1), result},
		{reference, strings.Replace(call, `["frames","audio"]`, `["audio"]`, 1), result},
		{reference, call, strings.Replace(result, `"frames":`, `"frames":true,"other":`, 1)},
		{reference, call, strings.Replace(result, `"start_seconds":0.1`, `"start_seconds":1.75`, 1)},
	} {
		_, _, err := Prepare(req(seq...))
		require.Error(t, err)
	}
}

func TestQiandaiAstraVideoEventIntegrity(t *testing.T) {
	_, b, err := Prepare(req(reference))
	require.NoError(t, err)
	input := `event: response.output_item.added
data: {"type":"response.output_item.added","sequence_number":1,"output_index":2,"item":{"type":"function_call","name":"qd_video_metadata","id":"fc_a","call_id":"call_a","status":"in_progress","arguments":""}}

event: response.function_call_arguments.delta
data: {"type":"response.function_call_arguments.delta","item_id":"fc_a","output_index":2,"sequence_number":2,"delta":"hidden argument"}

data: {"type":"response.function_call_arguments.delta","output_index":3,"sequence_number":3,"delta":"ordinary"}

data: {"type":"response.output_item.done","output_index":2,"sequence_number":4,"item":{"type":"function_call","name":"qd_video_metadata","id":"fc_a","call_id":"call_a","status":"completed","arguments":"{\"video_id\":\"a\"}"}}

data: {"type":"response.incomplete","sequence_number":5,"response":{"status":"incomplete","output":[]}}

`
	stream := b.Stream(io.NopCloser(iotest.OneByteReader(strings.NewReader(strings.ReplaceAll(input, "\n", "\r\n")))))
	output, err := io.ReadAll(stream)
	require.NoError(t, err)
	s := string(output)
	require.NotContains(t, s, "hidden argument")
	require.NotContains(t, s, "qd_video")
	require.NotContains(t, s, "response.completed")
	require.Contains(t, s, "ordinary")
	require.Contains(t, s, "response.incomplete")
	require.Contains(t, s, `"sequence_number":4`)
	require.Contains(t, s, `"output_index":2`)
	require.Equal(t, 2, strings.Count(s, "video_metadata_call"))
	require.Contains(t, s, `"video_id":"a"`)
	stream = b.Stream(io.NopCloser(strings.NewReader("data: {\"type\":\"response.created\"}\n\ndata: {")))
	output, err = io.ReadAll(stream)
	require.Error(t, err)
	require.NotContains(t, string(output), "completed")
}
