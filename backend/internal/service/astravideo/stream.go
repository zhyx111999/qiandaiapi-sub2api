package astravideo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// Consume only the private functions' argument events. Event indices and
// sequence numbers belong to the upstream, including interleaved normal calls.
type stream struct {
	io.Closer
	bridge    *Bridge
	reader    *bufio.Reader
	pending   bytes.Buffer
	functions map[string]bool
	indexes   map[string]bool
}

func (b *Bridge) Stream(src io.ReadCloser) io.ReadCloser {
	return &stream{Closer: src, bridge: b, reader: bufio.NewReader(src), functions: map[string]bool{}, indexes: map[string]bool{}}
}

func (s *stream) translate(raw []byte) ([]byte, error) {
	event, err := decode(raw)
	if err != nil {
		return nil, err
	}
	typ := str(event, "type")
	index, _ := event["output_index"].(json.Number)
	switch typ {
	case "response.output_item.added", "response.output_item.done":
		item, ok := event["item"].(object)
		if !ok {
			return raw, nil
		}
		kind, _ := functionType(str(item, "name"))
		if kind == "" || str(item, "type") != "function_call" {
			return raw, nil
		}
		s.functions[str(item, "id")] = true
		if index != "" {
			s.indexes[index.String()] = true
		}
		event["item"], err = s.bridge.restoreCall(item, typ == "response.output_item.added")
		if err != nil {
			return nil, err
		}
	case "response.function_call_arguments.delta", "response.function_call_arguments.done":
		if s.functions[str(event, "item_id")] || s.indexes[index.String()] {
			return nil, nil
		}
		return raw, nil
	case "response.created", "response.queued", "response.in_progress", "response.completed", "response.done", "response.incomplete", "response.failed":
		response, ok := event["response"].(object)
		if !ok {
			return raw, nil
		}
		if err := s.bridge.restoreEnvelope(response); err != nil {
			return nil, err
		}
	default:
		return raw, nil
	}
	return json.Marshal(event)
}

// Frame-boundary parsing works across arbitrary TCP fragmentation. No reader
// goroutine: cancellation, stream timeouts and closing remain the gateway's.
func (s *stream) next() error {
	var fields, data []string
	for {
		raw, err := s.reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		line := strings.TrimRight(raw, "\r\n")
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(line[5:], " "))
		} else if line != "" {
			fields = append(fields, line)
		}
		if err == io.EOF && len(fields)+len(data) == 0 {
			return io.EOF
		}
		if line == "" || err == io.EOF {
			break
		}
	}
	payload := strings.Join(data, "\n")
	if payload != "" && payload != "[DONE]" {
		rewritten, err := s.translate([]byte(payload))
		if err != nil {
			return err
		}
		if rewritten == nil {
			return nil
		}
		payload = string(rewritten)
	}
	for _, field := range fields {
		s.pending.WriteString(field)
		s.pending.WriteByte('\n')
	}
	if len(data) > 0 {
		for _, line := range strings.Split(payload, "\n") {
			s.pending.WriteString("data: ")
			s.pending.WriteString(line)
			s.pending.WriteByte('\n')
		}
	}
	s.pending.WriteByte('\n')
	return nil
}

func (s *stream) Read(p []byte) (int, error) {
	for s.pending.Len() == 0 {
		if err := s.next(); err != nil {
			return 0, err
		}
	}
	return s.pending.Read(p)
}
