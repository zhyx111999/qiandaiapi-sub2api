package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
)

func isNovelAIGenerationPath(path string) bool {
	switch path {
	case "/ai/generate-image", "/v1/ai/generate-image", "/ai/generate-image-stream", "/v1/ai/generate-image-stream":
		return true
	}
	return false
}

// Consume the JSON client's query selector before group selection. This gives
// admission, model mapping, billing and the upstream the same body model.
func normalizeNovelAIGenerationModel(c *gin.Context) bool {
	req := c.Request
	if req.Method != http.MethodPost || !isNovelAIGenerationPath(req.URL.Path) || req.URL.RawQuery == "" || !strings.EqualFold(c.ContentType(), "application/json") {
		return true
	}
	query := req.URL.Query()
	models := query["model"]
	if len(models) == 0 {
		return true
	}
	if len(models) != 1 {
		writeGatewayInvalidRequest(c, http.StatusBadRequest, "Specify model only once in the query")
		c.Abort()
		return false
	}
	// Consume even an empty selector so an upstream cannot prefer it over
	// the body fallback or a model subsequently mapped by gateway policy.
	query.Del("model")
	req.URL.RawQuery = query.Encode()
	model := strings.TrimSpace(models[0])
	if model == "" {
		return true
	}
	body, ok := readAdmissionRequestBody(c)
	if !ok {
		return false
	}
	doc := bytes.TrimSpace(requestmodel.TrimUTF8BOM(body))
	if len(doc) == 0 || doc[0] != '{' || !json.Valid(doc) {
		writeGatewayInvalidRequest(c, http.StatusBadRequest, "request body must be a JSON object")
		c.Abort()
		return false
	}
	// Patch just the field. Other bytes, including repeated fields checked
	// by the regular conflict middleware, must retain their original meaning.
	updated, err := sjson.SetBytes(doc, "model", model)
	if err != nil {
		writeGatewayInvalidRequest(c, http.StatusBadRequest, "Unable to set request model")
		c.Abort()
		return false
	}
	requestmodel.ResetRequestBody(req, updated)
	return true
}
