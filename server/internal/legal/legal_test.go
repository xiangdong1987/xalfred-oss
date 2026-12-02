package legal

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPages(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, "help@example.com")
	for path, want := range map[string]string{"/terms": "Terms of Use", "/privacy": "Privacy Policy", "/support": "XAlfred Support"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, want) || !strings.Contains(body, "mailto:help@example.com") {
			t.Fatalf("%s: code %d, body missing title or contact", path, rec.Code)
		}
		if strings.Contains(body, contactPlaceholder) {
			t.Fatalf("%s: placeholder not replaced", path)
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: content type %q", path, rec.Header().Get("Content-Type"))
		}
	}
}
