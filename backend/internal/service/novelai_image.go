package service

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

// novelAIImageArea counts the pixels of a complete native generation result.
// ZIP members and data URLs also identify the expected encoding.
func novelAIImageArea(r io.Reader, expected string) int64 {
	b := bufio.NewReader(r)
	header, err := b.Peek(24)
	if err != nil {
		return 0
	}
	var cfg image.Config
	var decode func(io.Reader) (image.Image, error)
	var pixels io.Reader = b
	switch {
	case bytes.HasPrefix(header, []byte("\x89PNG\r\n\x1a\n")) && (expected == "" || expected == "png"):
		cfg.Width = int(binary.BigEndian.Uint32(header[16:20]))
		cfg.Height = int(binary.BigEndian.Uint32(header[20:24]))
		decode = png.Decode
	case string(header[:4]) == "RIFF" && string(header[8:12]) == "WEBP" && (expected == "" || expected == "webp"):
		size := int64(binary.LittleEndian.Uint32(header[4:8])) + 8
		if size > novelAIImageLimit {
			return 0
		}
		// A decoder may finish at the pixel chunk, before the trailing EXIF/XMP.
		raw, err := io.ReadAll(io.LimitReader(b, size+1))
		if err != nil || int64(len(raw)) != size {
			return 0
		}
		cfg, err = webp.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return 0
		}
		pixels, decode = bytes.NewReader(raw), webp.Decode
	default:
		return 0
	}
	w, h := int64(cfg.Width), int64(cfg.Height)
	if w < 1 || h < 1 || w > novelAIDeliveryPixels/h {
		return 0
	}
	im, err := decode(pixels)
	if err != nil || im.Bounds().Dx() != cfg.Width || im.Bounds().Dy() != cfg.Height {
		return 0
	}
	return w * h
}
