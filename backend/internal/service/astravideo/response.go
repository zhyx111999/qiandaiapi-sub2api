package astravideo

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func functionType(name string) (kind, prefix string) {
	switch name {
	case metaName:
		return metaCall, "vmc_"
	case readName:
		return readCall, "vrc_"
	}
	return "", ""
}

func (b *Bridge) restoreCall(item object, partial bool) (object, error) {
	if str(item, "type") != "function_call" {
		return item, nil
	}
	kind, prefix := functionType(str(item, "name"))
	if kind == "" {
		return item, nil
	}
	id, callID := str(item, "id"), str(item, "call_id")
	if id == "" || callID == "" {
		return nil, fmt.Errorf("upstream video function missing item or call ID")
	}
	out := object{"type": kind, "id": prefix + strings.TrimPrefix(id, "fc_"), "call_id": callID, "execution": "client"}
	status := str(item, "status")
	if kind == readCall {
		switch {
		case status != "":
			out["status"] = status
		case partial:
			out["status"] = "in_progress"
		default:
			out["status"] = "completed"
		}
	}
	if partial || status == "incomplete" || status == "in_progress" {
		return out, nil
	}
	args, err := decode([]byte(str(item, "arguments")))
	if err != nil {
		return nil, fmt.Errorf("invalid upstream video function arguments")
	}
	vid := str(args, "video_id")
	if !slices.Contains(b.videos, vid) {
		return nil, fmt.Errorf("upstream video function referenced an unknown video_id")
	}
	out["video_id"] = vid
	if kind == readCall {
		if err := validateRead(args); err != nil {
			return nil, err
		}
		for _, k := range []string{"start_seconds", "end_seconds", "modalities", "frames", "compression"} {
			if v, ok := args[k]; ok {
				out[k] = v
			}
		}
	}
	return out, nil
}

func (b *Bridge) restoreEnvelope(response object) error {
	if tools, ok := response["tools"].([]any); ok {
		restored := make([]any, 0, len(tools))
		found := false
		for _, v := range tools {
			t, _ := v.(object)
			kind, _ := functionType(str(t, "name"))
			if kind == "" || str(t, "type") != "function" {
				restored = append(restored, v)
				continue
			}
			if !found {
				restored = append(restored, b.tool)
				found = true
			}
		}
		response["tools"] = restored
	}
	if _, ok := response["tool_choice"]; ok && b.choice != nil {
		response["tool_choice"] = b.choice
	}
	output, _ := response["output"].([]any)
	for i, v := range output {
		item, ok := v.(object)
		if !ok {
			continue
		}
		restored, err := b.restoreCall(item, false)
		if err != nil {
			return err
		}
		output[i] = restored
	}
	return nil
}

func (b *Bridge) RestoreJSON(data []byte) ([]byte, error) {
	response, err := decode(data)
	if err != nil {
		return nil, err
	}
	if err = b.restoreEnvelope(response); err != nil {
		return nil, err
	}
	return json.Marshal(response)
}
