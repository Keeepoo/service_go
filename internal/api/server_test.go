package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidRequests(t *testing.T) {
	s := New(&Store{}, 1, 2)
	defer s.Close()
	for _, body := range []string{`{}`, `{"timestamp":"bad","cpu":40,"rps":500}`, `{"timestamp":"2026-12-25T18:00:00Z","cpu":101,"rps":500}`, `{"timestamp":"2026-12-25T18:00:00Z","cpu":40,"rps":-1}`, `{"timestamp":"2026-12-25T18:00:00Z","cpu":40,"rps":500,"extra":1}`, `{} {}`, strings.Repeat("a", 5000)} {
		r := httptest.NewRequest("POST", "/ingest", strings.NewReader(body))
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("invalid body accepted: status=%d", w.Code)
		}
	}
}
func TestHealthAndMethod(t *testing.T) {
	s := New(&Store{}, 1, 2)
	defer s.Close()
	for _, tt := range []struct {
		method, path string
		code         int
	}{{"GET", "/healthz", 200}, {"GET", "/ingest", 405}, {"GET", "/missing", 404}, {"GET", "/metrics", 200}} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		if w.Code != tt.code {
			t.Fatalf("%s %s got%d", tt.method, tt.path, w.Code)
		}
	}
}
