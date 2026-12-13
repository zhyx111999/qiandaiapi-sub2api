package astravideo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
)

// Bridge is per forwarding attempt. All continuation state comes from the
// caller's ordered Responses history, never a process-wide video_id cache.
type Bridge struct {
	videos []string
	tool   object
	choice object
}

func decode(raw []byte) (object, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var o object
	if err := dec.Decode(&o); err != nil {
		return nil, err
	}
	if o == nil || dec.More() {
		return nil, fmt.Errorf("expected one JSON object")
	}
	return o, nil
}

func Prepare(body []byte) ([]byte, *Bridge, error) {
	if !gjson.GetBytes(body, `tools.#(type=="video_read")`).Exists() {
		return body, nil, nil
	}
	req, err := decode(body)
	if err != nil {
		return nil, nil, err
	}
	tools, _ := req["tools"].([]any)
	b := &Bridge{}
	index := -1
	for i, v := range tools {
		tool, _ := v.(object)
		if str(tool, "type") != "video_read" {
			continue
		}
		if index >= 0 {
			return nil, nil, fmt.Errorf("declare video_read only once")
		}
		b.tool = tool
		index = i
	}
	if str(b.tool, "execution") == "server" {
		return body, nil, nil
	}
	if str(b.tool, "execution") != "client" {
		return nil, nil, fmt.Errorf("video_read requires execution: client or server")
	}
	if req["store"] == true || str(req, "previous_response_id") != "" || req["conversation"] != nil {
		return nil, nil, fmt.Errorf("client video bridge requires store:false with inline history")
	}
	for _, v := range tools {
		t, _ := v.(object)
		if n := str(t, "name"); n == metaName || n == readName {
			return nil, nil, fmt.Errorf("video tool name conflicts with declared function %s", n)
		}
	}
	input, _ := req["input"].([]any)
	if err := b.translateHistory(input); err != nil {
		return nil, nil, err
	}
	if len(b.videos) == 0 {
		return nil, nil, fmt.Errorf("video_read client requires an input_video_reference with video_id")
	}
	req["tools"] = slices.Replace(tools, index, index+1, b.functions()...)
	req["store"] = false
	if choice, ok := req["tool_choice"].(object); ok {
		req["tool_choice"] = b.translateChoice(choice)
	}
	data, err := json.Marshal(req)
	return data, b, err
}

func (b *Bridge) translateChoice(choice object) object {
	refs := []any{object{"type": "function", "name": metaName}, object{"type": "function", "name": readName}}
	switch str(choice, "type") {
	case "video_read":
		b.choice = choice
		return object{"type": "allowed_tools", "mode": "required", "tools": refs}
	case "allowed_tools":
		allowed, _ := choice["tools"].([]any)
		for i, raw := range allowed {
			tool, _ := raw.(object)
			if str(tool, "type") == "video_read" {
				b.choice = choice
				return object{"type": "allowed_tools", "mode": choice["mode"], "tools": slices.Replace(slices.Clone(allowed), i, i+1, refs...)}
			}
		}
	}
	return choice
}

func (b *Bridge) translateHistory(input []any) error {
	calls := make(map[string]object)
	pending := 0
	for i, v := range input {
		item, _ := v.(object)
		typ := str(item, "type")
		id := str(item, "call_id")
		if status := item["status"]; status != nil && status != "completed" {
			switch typ {
			case metaCall, readCall, metaCall + "_output", readCall + "_output":
				return fmt.Errorf("cannot replay unfinished video item at input[%d]", i)
			}
		}
		switch typ {
		case metaCall, readCall:
			if _, seen := calls[id]; id == "" || seen || str(item, "id") == "" || !slices.Contains(b.videos, str(item, "video_id")) || item["file_id"] != nil {
				return fmt.Errorf("invalid video call at input[%d]", i)
			}
			if str(item, "execution") != "client" && !(typ == readCall && item["execution"] == nil) {
				return fmt.Errorf("expected client video replay at input[%d]", i)
			}
			calls[id] = item
			pending++
			args := object{"video_id": item["video_id"]}
			name, prefix := metaName, "vmc_"
			if typ == readCall {
				name, prefix = readName, "vrc_"
				for _, k := range []string{"start_seconds", "end_seconds", "modalities", "frames", "compression"} {
					if value, ok := item[k]; ok {
						args[k] = value
					}
				}
				if err := validateRead(args); err != nil {
					return err
				}
			}
			data, err := json.Marshal(args)
			if err != nil {
				return err
			}
			input[i] = object{"type": "function_call", "name": name, "arguments": string(data), "call_id": id, "id": "fc_" + strings.TrimPrefix(str(item, "id"), prefix), "status": "completed"}
		case metaCall + "_output", readCall + "_output":
			call := calls[id]
			if call == nil || typ != str(call, "type")+"_output" || str(item, "execution") != "client" {
				return fmt.Errorf("unpaired client video output at input[%d]", i)
			}
			output, err := videoOutput(call, item["output"])
			if err != nil {
				return err
			}
			input[i] = object{"type": "function_call_output", "call_id": id, "output": output}
			calls[id] = nil
			pending--
		default:
			parts, _ := item["content"].([]any)
			for j, value := range parts {
				part, _ := value.(object)
				if str(part, "type") != "input_video_reference" {
					continue
				}
				vid := str(part, "video_id")
				if str(item, "role") != "user" || str(part, "execution") != "client" || vid == "" || part["file_id"] != nil {
					return fmt.Errorf("invalid client video reference at input[%d].content[%d]", i, j)
				}
				if !slices.Contains(b.videos, vid) {
					b.videos = append(b.videos, vid)
				}
				label, err := json.Marshal(part)
				if err != nil {
					return err
				}
				parts[j] = textPart("Client video reference (use the video functions to inspect it): " + string(label))
			}
		}
	}
	if pending != 0 {
		return fmt.Errorf("missing result for client video call; replay all paired call outputs")
	}
	return nil
}

func textPart(text string) object { return object{"type": "input_text", "text": text} }

// Keep every timestamp in source seconds, including zero. Do not rebase
// audio onto the first decoded frame: the audio track may start later.
func videoOutput(call object, value any) (any, error) {
	if msg, ok := value.(string); ok {
		return msg, nil
	}
	output, ok := value.(object)
	if !ok {
		return nil, fmt.Errorf("expected video result object or diagnostic string")
	}
	if str(call, "type") == metaCall {
		data, err := json.Marshal(output)
		return string(data), err
	}
	modes := call["modalities"].([]any) // validated on the paired call
	frames, ok := output["frames"].([]any)
	if output["frames"] != nil && !ok || len(frames) > 0 && !slices.Contains(modes, any("frames")) {
		return nil, fmt.Errorf("invalid or unrequested video frames")
	}
	parts := make([]any, 0, 2*len(frames)+2)
	start, _ := num(call, "start_seconds")
	end, _ := num(call, "end_seconds")
	last := start
	for i, v := range frames {
		frame, _ := v.(object)
		t, err := num(frame, "timestamp_seconds")
		if err != nil || t < last || t >= end || str(frame, "image_url") == "" {
			return nil, fmt.Errorf("invalid frame or source time at frames[%d]", i)
		}
		last = t
		parts = append(parts, textPart(fmt.Sprintf("Frame at %v s (source time)", frame["timestamp_seconds"])), object{"type": "input_image", "image_url": frame["image_url"]})
	}
	if raw := output["audio"]; raw != nil {
		if !slices.Contains(modes, any("audio")) {
			return nil, fmt.Errorf("unrequested video audio")
		}
		audio, _ := raw.(object)
		t, err := num(audio, "start_seconds")
		if err != nil || t < start || t >= end || str(audio, "audio_url") == "" {
			return nil, fmt.Errorf("invalid source audio or start time")
		}
		part := object{"type": "input_audio", "audio_url": audio["audio_url"]}
		if format, ok := audio["format"]; ok {
			part["format"] = format
		}
		parts = append(parts, textPart(fmt.Sprintf("Original audio starts at %v s (source time)", audio["start_seconds"])), part)
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("empty video read result; return media or a diagnostic string")
	}
	return parts, nil
}
