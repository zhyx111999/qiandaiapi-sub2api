// Package astravideo bridges client-executed Responses video reads to two
// ordinary functions. It never opens a video or makes a provider request.
package astravideo

import (
	"encoding/json"
	"fmt"
)

const (
	metaName = "qd_video_metadata"
	readName = "qd_video_read"
	metaCall = "video_metadata_call"
	readCall = "video_read_call"
)

type object = map[string]any

func toolSchema(name, description string, props object, required ...string) object {
	return object{"type": "function", "name": name, "description": description,
		"parameters": object{"type": "object", "properties": props, "required": required, "additionalProperties": false}}
}

func rectangle(crop bool) object {
	size := object{"type": "integer", "minimum": 1}
	props := object{"width": size, "height": size}
	required := []string{"width", "height"}
	if crop {
		position := object{"type": "integer", "minimum": 0}
		props["x"], props["y"] = position, position
		required = append(required, "x", "y")
	}
	return object{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

func (b *Bridge) functions() []any {
	video := object{"type": "string", "enum": b.videos}
	metadata := toolSchema(metaName, "Get the selected local clip's duration in seconds, source fps, dimensions and audio availability. Use when needed.", object{"video_id": video}, "video_id")
	read := toolSchema(readName, "Read a source interval [start_seconds,end_seconds) from a referenced video. Choose frames, original audio or both on one timeline. For frames specify fps; optional crop is in original pixels from top left, before resizing to size. Revisit any interval or region as needed. Do not invent observations before receiving results.", object{
		"video_id":      video,
		"start_seconds": object{"type": "number", "minimum": 0},
		"end_seconds":   object{"type": "number", "exclusiveMinimum": 0},
		"modalities":    object{"type": "array", "items": object{"type": "string", "enum": []string{"frames", "audio"}}, "minItems": 1, "uniqueItems": true},
		"frames": object{"type": "object", "required": []string{"fps"}, "additionalProperties": false, "properties": object{
			"fps": object{"type": "number", "exclusiveMinimum": 0}, "crop": rectangle(true), "size": rectangle(false),
		}},
		"compression": object{"type": "number", "description": "Optional video replay compression, not JPEG quality."},
	}, "video_id", "start_seconds", "end_seconds", "modalities")
	return []any{metadata, read}
}

func str(o object, k string) string { v, _ := o[k].(string); return v }

func num(o object, k string) (float64, error) {
	v, ok := o[k].(json.Number)
	if !ok {
		return 0, fmt.Errorf("video_read requires numeric %s", k)
	}
	return v.Float64()
}

func validRect(v any, crop bool) bool {
	o, ok := v.(object)
	if !ok {
		return false
	}
	keys := []string{"width", "height"}
	if crop {
		keys = append(keys, "x", "y")
	}
	for _, key := range keys {
		n, ok := o[key].(json.Number)
		if !ok {
			return false
		}
		i, err := n.Int64()
		if err != nil || i < 0 || (i == 0 && (key == "width" || key == "height")) {
			return false
		}
	}
	return true
}

func validateRead(args object) error {
	start, e1 := num(args, "start_seconds")
	end, e2 := num(args, "end_seconds")
	if e1 != nil || e2 != nil || start < 0 || end <= start {
		return fmt.Errorf("video_read needs a valid source interval")
	}
	modes, _ := args["modalities"].([]any)
	if len(modes) == 0 {
		return fmt.Errorf("video_read missing modalities")
	}
	var frames, audio bool
	for _, mode := range modes {
		switch mode {
		case "audio":
			if audio {
				return fmt.Errorf("repeated audio modality")
			}
			audio = true
		case "frames":
			if frames {
				return fmt.Errorf("repeated frames modality")
			}
			frames = true
		default:
			return fmt.Errorf("unknown video modality")
		}
	}
	if !frames && args["frames"] != nil {
		return fmt.Errorf("audio-only video reads cannot request frames")
	}
	if frames {
		opts, _ := args["frames"].(object)
		fps, err := num(opts, "fps")
		if err != nil || fps <= 0 {
			return fmt.Errorf("video_read requires a positive frames.fps")
		}
		for _, k := range []string{"crop", "size"} {
			if opts[k] != nil && !validRect(opts[k], k == "crop") {
				return fmt.Errorf("invalid video_read frames.%s", k)
			}
		}
	}
	if args["compression"] != nil {
		if _, err := num(args, "compression"); err != nil {
			return err
		}
	}
	return nil
}
