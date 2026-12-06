package service

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"mime"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/ugorji/go/codec"
)

// The pool accepts at most 3 MP per PNG and 128 MiB per batch.
const (
	novelAIWireLimit      = 128 << 20
	novelAIImageLimit     = 24 << 20
	novelAIFrameLimit     = (32 << 20) + (64 << 10)
	novelAIDeliveryPixels = 4 << 20
)

func novelAIPNGArea(r io.Reader) int64 {
	b := bufio.NewReader(r)
	header, err := b.Peek(24)
	if err != nil || !bytes.Equal(header[:8], []byte("\x89PNG\r\n\x1a\n")) {
		return 0
	}
	w, h := int64(binary.BigEndian.Uint32(header[16:20])), int64(binary.BigEndian.Uint32(header[20:24]))
	if w < 1 || h < 1 || w > novelAIDeliveryPixels/h {
		return 0
	}
	if _, err := png.Decode(b); err != nil {
		return 0
	}
	return w * h
}

func novelAIBase64Area(s string) int64 {
	s = strings.TrimPrefix(s, "data:image/png;base64,")
	if len(s) > base64.StdEncoding.EncodedLen(novelAIImageLimit) {
		return 0
	}
	return novelAIPNGArea(base64.NewDecoder(base64.StdEncoding, strings.NewReader(s)))
}

func novelAIZipAreas(r io.ReaderAt, size int64) []int64 {
	z, err := zip.NewReader(r, size)
	if err != nil || len(z.File) > 64 {
		return nil
	}
	var areas []int64
	var expanded uint64
	for _, f := range z.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(f.Name), ".png") {
			continue
		}
		if f.UncompressedSize64 > novelAIImageLimit {
			continue
		}
		if expanded+f.UncompressedSize64 > novelAIWireLimit {
			break
		}
		expanded += f.UncompressedSize64
		part, err := f.Open()
		if err != nil {
			continue
		}
		area := novelAIPNGArea(part)
		_, crcErr := io.Copy(io.Discard, part)
		part.Close()
		if area == 0 || crcErr != nil {
			continue
		}
		areas = append(areas, area)
	}
	return areas
}

func novelAIJSONAreas(r io.Reader) []int64 {
	var body struct {
		Images []struct {
			Image string
			Index *int
		}
		Data []struct {
			B64 string `json:"b64_json"`
		}
	}
	dec := json.NewDecoder(r)
	if dec.Decode(&body) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		return nil
	}
	var areas []int64
	seen := make(map[int]bool)
	for _, img := range body.Images {
		if img.Index != nil && seen[*img.Index] {
			continue
		}
		if a := novelAIBase64Area(img.Image); a > 0 {
			areas = append(areas, a)
			if img.Index != nil {
				seen[*img.Index] = true
			}
		}
	}
	if len(body.Images) == 0 {
		for _, img := range body.Data {
			if a := novelAIBase64Area(img.B64); a > 0 {
				areas = append(areas, a)
			}
		}
	}
	return areas
}

// Non-stream responses are spooled to disk so ZIP validation can use ReaderAt.
// A response is billable only after it has been written completely.
func novelAIRelayImage(c *gin.Context, body io.Reader, g *NovelAIGeneration) error {
	f, err := os.CreateTemp("", "nai-delivery-*")
	if err != nil {
		return err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	n, err := io.Copy(f, io.LimitReader(body, novelAIWireLimit+1))
	if err != nil {
		return err
	}
	if n > novelAIWireLimit {
		return errors.New("NovelAI response exceeds the supported batch size")
	}
	var prefix [4]byte
	f.ReadAt(prefix[:], 0)
	reader := io.NewSectionReader(f, 0, n)
	var areas []int64
	if bytes.Equal(prefix[:], []byte("PK\x03\x04")) {
		areas = novelAIZipAreas(f, n)
	} else {
		areas = novelAIJSONAreas(reader)
	}
	written, err := io.Copy(c.Writer, io.NewSectionReader(f, 0, n))
	if err != nil {
		return err
	}
	if written != n {
		return io.ErrShortWrite
	}
	g.Pixels = areas
	return nil
}

type novelAIStreamDelivery struct {
	g     *NovelAIGeneration
	final map[int]bool
}

func (d *novelAIStreamDelivery) add(index int, area int64) {
	if area > 0 && index >= 0 && !d.final[index] {
		d.final[index] = true
		d.g.Pixels = append(d.g.Pixels, area)
	}
}

func (d *novelAIStreamDelivery) sse(frame []byte) {
	var data []string
	var tag string
	for _, line := range bytes.Split(frame, []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if bytes.HasPrefix(line, []byte("data:")) {
			data = append(data, strings.TrimPrefix(string(line[5:]), " "))
		}
		if bytes.HasPrefix(line, []byte("event:")) {
			tag = strings.TrimSpace(string(line[6:]))
		}
	}
	body := strings.Join(data, "\n")
	if !gjson.Valid(body) {
		return
	}
	kind := gjson.Get(body, "event_type").String()
	if kind == "" {
		kind = gjson.Get(body, "type").String()
	}
	if tag != "" && tag != kind {
		return
	}
	switch kind {
	case "final":
		d.add(int(gjson.Get(body, "samp_ix").Int()), novelAIBase64Area(gjson.Get(body, "image").String()))
	case "image_generation.completed", "image_edit.completed":
		d.add(int(gjson.Get(body, "output_index").Int()), novelAIBase64Area(gjson.Get(body, "b64_json").String()))
	}
}

func (d *novelAIStreamDelivery) msgpack(frame []byte) {
	var data struct {
		Type  string `codec:"event_type"`
		Index int    `codec:"samp_ix"`
		Image []byte `codec:"image"`
	}
	var handle codec.MsgpackHandle
	handle.MaxInitLen = 1024
	if err := codec.NewDecoderBytes(frame, &handle).Decode(&data); err == nil && data.Type == "final" {
		d.add(data.Index, novelAIPNGArea(bytes.NewReader(data.Image)))
	}
}

func novelAIRelayStream(c *gin.Context, body io.Reader, media string, start time.Time, g *NovelAIGeneration) (*int, error) {
	stream := &novelAIStreamDelivery{g: g, final: make(map[int]bool)}
	reader := bufio.NewReaderSize(body, 32<<10)
	var first *int
	write := func(p []byte) error {
		if first == nil {
			ms := int(time.Since(start).Milliseconds())
			first = &ms
		}
		n, err := c.Writer.Write(p)
		if err != nil {
			return err
		}
		if n != len(p) {
			return io.ErrShortWrite
		}
		c.Writer.Flush()
		return nil
	}
	contentType, _, _ := mime.ParseMediaType(media)
	if contentType == "application/msgpack" || contentType == "application/x-msgpack" {
		var header [4]byte
		for {
			_, err := io.ReadFull(reader, header[:])
			if err == io.EOF {
				return first, nil
			}
			if err != nil {
				return first, err
			}
			n := binary.BigEndian.Uint32(header[:])
			if n == 0 || n > novelAIFrameLimit {
				return first, errors.New("invalid NovelAI MessagePack frame length")
			}
			frame := make([]byte, n)
			if _, err = io.ReadFull(reader, frame); err != nil {
				return first, err
			}
			if err = write(header[:]); err != nil {
				return first, err
			}
			if err = write(frame); err != nil {
				return first, err
			}
			stream.msgpack(frame)
		}
	}
	var frame bytes.Buffer
	lineSize := 0
	for {
		line, err := reader.ReadSlice('\n')
		if len(line) > 0 {
			if frame.Len()+len(line) > novelAIFrameLimit {
				return first, errors.New("NovelAI SSE event exceeds limit")
			}
			if werr := write(line); werr != nil {
				return first, werr
			}
			frame.Write(line)
			lineSize += len(line)
			if line[len(line)-1] == '\n' {
				if lineSize <= 2 && len(bytes.TrimSpace(frame.Bytes()[frame.Len()-lineSize:])) == 0 {
					stream.sse(frame.Bytes())
					frame.Reset()
				}
				lineSize = 0
			}
		}
		switch err {
		case nil, bufio.ErrBufferFull:
			continue
		case io.EOF:
			return first, nil
		default:
			return first, err
		}
	}
}
