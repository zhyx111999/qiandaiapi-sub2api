package admin

import (
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGroupHandlerNovelAISettlement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newStubAdminService()
	h := NewGroupHandlerWithConfig(svc, nil, nil, &config.Config{})
	r := gin.New()
	r.POST("/groups", h.Create)
	r.PUT("/groups/:id", h.Update)
	r.GET("/groups/novelai-pricing", h.GetNovelAIPricing)
	guide := serveGroupRequest(r, http.MethodGet, "/groups/novelai-pricing", "")
	require.Equal(t, http.StatusOK, guide.Code)
	require.Equal(t, int64(1048576), gjson.Get(guide.Body.String(), "data.max_small_pixels").Int())
	body := `{"name":"partner","platform":"novelai","rate_multiplier":1,"novelai_custom_pricing_enabled":true,"model_pricing":[{"platform":"novelai","billing_mode":"image","models":["nai-diffusion-4-5-*"],"intervals":[{"min_tokens":1,"max_tokens":1048576,"per_request_price":0.01}]}]}`
	created := serveGroupRequest(r, http.MethodPost, "/groups", body)
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	require.True(t, svc.createdGroups[0].NovelAICustomPricingEnabled)
	require.Equal(t, .01, *svc.createdGroups[0].ModelPricing[0].Intervals[0].PerRequestPrice)
	for _, change := range []string{`{"novelai_custom_pricing_enabled":false}`, `{"name":"renamed"}`} {
		updated := serveGroupRequest(r, http.MethodPut, "/groups/1", change)
		require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	}
	require.NotNil(t, svc.updatedGroups[0].NovelAICustomPricingEnabled)
	require.False(t, *svc.updatedGroups[0].NovelAICustomPricingEnabled)
	require.Nil(t, svc.updatedGroups[1].NovelAICustomPricingEnabled)
	require.True(t, dto.GroupFromServiceAdmin(&service.Group{Platform: service.PlatformNovelAI, NovelAICustomPricingEnabled: true}).NovelAICustomPricingEnabled)
}
