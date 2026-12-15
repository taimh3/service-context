package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func corsRouter(cfg CORSConfig) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS(cfg))
	r.GET("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	return r
}

func do(r http.Handler, method, origin string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/x", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCORSAllowedOriginWithCredentials(t *testing.T) {
	r := corsRouter(CORSConfig{AllowOrigins: []string{"https://app.example.com"}, AllowCredentials: true})

	w := do(r, http.MethodGet, "https://app.example.com", nil)
	if w.Code != http.StatusOK ||
		w.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" ||
		w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("unexpected response: %d %v", w.Code, w.Header())
	}

	w = do(r, http.MethodGet, "https://evil.example.com", nil)
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("disallowed origin got CORS headers: %v", w.Header())
	}
}

func TestCORSWildcardNeverWithCredentials(t *testing.T) {
	r := corsRouter(CORSConfig{AllowOrigins: []string{"*"}, AllowCredentials: true})
	w := do(r, http.MethodGet, "https://any.example.com", nil)
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("wildcard must not be combined with credentials: %v", w.Header())
	}

	r = corsRouter(CORSConfig{AllowOrigins: []string{"*"}})
	w = do(r, http.MethodGet, "https://any.example.com", nil)
	if w.Header().Get("Access-Control-Allow-Origin") != "*" || w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("unexpected wildcard headers: %v", w.Header())
	}
}

func TestCORSPreflight(t *testing.T) {
	r := corsRouter(CORSConfig{AllowOrigins: []string{"https://app.example.com"}})
	w := do(r, http.MethodOptions, "https://app.example.com", map[string]string{
		"Access-Control-Request-Method":  "PATCH",
		"Access-Control-Request-Headers": "Authorization",
	})
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Methods"); got == "" || !contains(got, "PATCH") {
		t.Fatalf("PATCH not allowed: %q", got)
	}
	if w.Header().Get("Access-Control-Allow-Headers") != "Authorization" {
		t.Fatalf("requested headers not echoed: %v", w.Header())
	}
}

func contains(list, item string) bool { return strings.Contains(list, item) }
