//go:build unit

package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/ugorji/go/codec"
)

func TestNovelAIGenerationPrice(t *testing.T) {
	models := []string{"nai-diffusion-4-5-full", "nai-diffusion-5-full", "nai-diffusion-5-full-medium-inpainting"}
	for _, tc := range []struct {
		w      int64
		points [3]float64
	}{
		{1024, [3]float64{0, 5, 3}}, {1536, [3]float64{26, 39, 22}}, {2048, [3]float64{34, 51, 30}},
		{2560, [3]float64{43, 65, 37}}, {3072, [3]float64{51, 77, 44}},
	} {
		for i, model := range models {
			g := defaultNovelAIGeneration(model)
			require.Equal(t, tc.points[i], g.basePoints(tc.w*1024))
		}
	}
	g := defaultNovelAIGeneration(models[0])
	g.Vibes = 1
	g.Pixels = []int64{1024 * 1024, 1536 * 1024}
	require.InDelta(t, .45, g.cost(1.5).ActualCost, 1e-12)
	g.Pixels = g.Pixels[:1]
	require.InDelta(t, .03, g.cost(1.5).ActualCost, 1e-12)
	g.Model = models[1]
	g.Strength = .5
	g.Vibes = 3
	g.Precise = 2
	g.Pixels = []int64{1536 * 1024}
	require.InDelta(t, .30, g.cost(1).TotalCost, 1e-12)
	g.Model = models[2]
	g.Steps = 50
	require.InDelta(t, .11, g.cost(1).TotalCost, 1e-12)
	g.Model = "nai-diffusion-4-full"
	require.Zero(t, g.referencePoints())
}

func TestNovelAIDeliveryFormats(t *testing.T) {
	var raw bytes.Buffer
	require.NoError(t, png.Encode(&raw, image.NewGray(image.Rect(0, 0, 96, 64))))
	picture := raw.Bytes()
	encoded := base64.StdEncoding.EncodeToString(picture)
	require.Zero(t, novelAIBase64Area(base64.StdEncoding.EncodeToString(picture[:len(picture)-12])))
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, name := range []string{"image_0.png", "image_1.png"} {
		entry, err := writer.Create(name)
		require.NoError(t, err)
		_, err = entry.Write(picture)
		require.NoError(t, err)
	}
	broken, err := writer.Create("incomplete.png")
	require.NoError(t, err)
	_, err = broken.Write(picture[:24])
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	require.Equal(t, []int64{96 * 64, 96 * 64}, novelAIZipAreas(bytes.NewReader(archive.Bytes()), int64(archive.Len())))
	require.Empty(t, novelAIZipAreas(bytes.NewReader(archive.Bytes()), int64(archive.Len()-20)))
	for _, body := range []string{`{"data":[{"b64_json":"` + encoded + `"}]}`, `{"images":[{"image":"` + encoded + `","index":0}]}`} {
		require.Equal(t, []int64{96 * 64}, novelAIJSONAreas(strings.NewReader(body)))
	}
	for _, media := range []string{"text/event-stream", "application/msgpack"} {
		var wire bytes.Buffer
		for _, kind := range []string{"intermediate", "final", "final", "error"} {
			event := map[string]any{"event_type": kind, "samp_ix": 0, "image": picture}
			if media == "text/event-stream" {
				data, err := json.Marshal(event)
				require.NoError(t, err)
				wire.WriteString("event: " + kind + "\ndata: " + string(data) + "\n\n")
			} else {
				var data []byte
				require.NoError(t, codec.NewEncoderBytes(&data, new(codec.MsgpackHandle)).Encode(event))
				require.NoError(t, binary.Write(&wire, binary.BigEndian, uint32(len(data))))
				wire.Write(data)
			}
		}
		g := defaultNovelAIGeneration("nai-diffusion-5-full")
		c, rec := novelAITestContext(http.MethodPost, "/ai/generate-image-stream")
		_, err := novelAIRelayStream(c, bytes.NewReader(wire.Bytes()), media, time.Now(), g)
		require.NoError(t, err)
		require.Equal(t, wire.Bytes(), rec.Body.Bytes())
		require.Equal(t, []int64{96 * 64}, g.Pixels)
	}
}
