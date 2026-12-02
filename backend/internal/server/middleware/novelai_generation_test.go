package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNovelAIGenerationBrowserRequest(t *testing.T) {
	for _, path := range []string{"/ai/generate-image", "/v1/ai/generate-image", "/ai/generate-image-stream", "/v1/ai/generate-image-stream"} {
		t.Run(path, func(t *testing.T) {
			router := gin.New()
			router.Use(CORS(config.CORSConfig{AllowedOrigins: []string{"https://panel.example"}, AllowCredentials: true}))
			router.POST(path, func(c *gin.Context) {
				if c.GetHeader("Authorization") == "" {
					c.AbortWithStatus(http.StatusUnauthorized)
					return
				}
				normalizeNovelAIGenerationModel(c)
			}, RejectConflictingRequestFields(), func(c *gin.Context) {
				body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
				require.NoError(t, err)
				req, err := service.ParseNovelAIRequest(path, c.ContentType(), body)
				require.NoError(t, err)
				require.Equal(t, "nai-diffusion-5-full", req.Model)
				require.Equal(t, "apple", req.Prompt)
				require.False(t, c.Request.URL.Query().Has("model"))
				require.Equal(t, []string{"a", "b"}, c.Request.URL.Query()["tag"])
				c.Status(http.StatusOK)
			})
			for _, tc := range []struct {
				name, method, query, body string
				key                       bool
				status                    int
			}{
				{"preflight", "OPTIONS", "", "", false, 204},
				{"auth error", "POST", "", "{}", false, 401},
				{"query only", "POST", "&model=nai-diffusion-5-full", `{"input":"apple"}`, true, 200},
				{"query priority", "POST", "&model=nai-diffusion-5-full", `{"model":"old","input":"apple"}`, true, 200},
				{"body only", "POST", "", `{"model":"nai-diffusion-5-full","input":"apple"}`, true, 200},
				{"empty query", "POST", "&model=", `{"model":"nai-diffusion-5-full","input":"apple"}`, true, 200},
				{"ambiguous query", "POST", "&model=a&model=b", `{}`, true, 400},
				{"malformed JSON", "POST", "&model=a", `{`, true, 400},
				{"duplicate field", "POST", "&model=a", `{"model":"b","model":"c"}`, true, 400},
			} {
				t.Run(tc.name, func(t *testing.T) {
					r := httptest.NewRequest(tc.method, path+"?tag=a&tag=b"+tc.query, strings.NewReader(tc.body))
					r.Header.Set("Origin", "http://localhost:8000")
					if tc.method == "OPTIONS" {
						r.Header.Set("Access-Control-Request-Method", "POST")
						r.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
					} else {
						r.Header.Set("Content-Type", "application/json; charset=utf-8")
					}
					if tc.key {
						r.Header.Set("Authorization", "Bearer test")
					}
					w := httptest.NewRecorder()
					router.ServeHTTP(w, r)
					require.Equal(t, tc.status, w.Code, w.Body.String())
					require.Equal(t, "*", w.Header().Get("Access-Control-Allow-Origin"))
					require.Empty(t, w.Header().Get("Access-Control-Allow-Credentials"))
					require.Contains(t, w.Header().Values("Vary"), "Origin")
					if tc.method == "OPTIONS" {
						require.Empty(t, w.Body.String())
						require.Contains(t, w.Header().Get("Access-Control-Allow-Headers"), "Authorization")
						require.Contains(t, w.Header().Get("Access-Control-Allow-Headers"), "Content-Type")
						require.Contains(t, w.Header().Get("Access-Control-Allow-Methods"), "POST")
					}
				})
			}
		})
	}
}

func TestNovelAIBrowserMetadataCORS(t *testing.T) {
	router := gin.New()
	router.Use(CORS(config.CORSConfig{}))
	for _, path := range []string{"/models", "/v1/models", "/user/subscription", "/v1/user/subscription"} {
		router.GET(path, func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) })
		for _, method := range []string{http.MethodOptions, http.MethodGet} {
			req := httptest.NewRequest(method, path, nil)
			req.Header.Set("Origin", "http://localhost:8000")
			if method == http.MethodOptions {
				req.Header.Set("Access-Control-Request-Method", "GET")
				req.Header.Set("Access-Control-Request-Headers", "authorization")
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if method == http.MethodOptions {
				require.Equal(t, http.StatusNoContent, w.Code)
			} else {
				require.Equal(t, http.StatusUnauthorized, w.Code)
			}
			require.Equal(t, "*", w.Header().Get("Access-Control-Allow-Origin"))
			require.Equal(t, "GET, OPTIONS", w.Header().Get("Access-Control-Allow-Methods"))
		}
	}
	for _, tc := range []struct{ path, method string }{{"/user/subscription", "POST"}, {"/ai/generate-image", "GET"}, {"/api/v1/admin/users", "GET"}} {
		r := httptest.NewRequest(http.MethodOptions, tc.path, nil)
		r.Header.Set("Origin", "http://localhost:8000")
		r.Header.Set("Access-Control-Request-Method", tc.method)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, http.StatusForbidden, w.Code)
		require.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
	}
}
