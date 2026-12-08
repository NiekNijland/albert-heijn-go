package albertheijn_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type localServer struct {
	*httptest.Server

	mu      sync.Mutex
	headers http.Header
}

func (s *localServer) sawHeader(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.headers.Get(name)
}

// newLocalServer answers the anonymous token and the Bonus metadata like AH does.
func newLocalServer(t *testing.T) *localServer {
	t.Helper()

	local := &localServer{}

	mux := http.NewServeMux()
	mux.HandleFunc("/mobile-auth/v1/auth/token/anonymous", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(anonymousTokenBody))
	})
	mux.HandleFunc("/mobile-services/bonuspage/v3/metadata", func(w http.ResponseWriter, r *http.Request) {
		local.mu.Lock()
		local.headers = r.Header.Clone()
		local.mu.Unlock()

		_, _ = w.Write([]byte(`{"periods":[{"bonusStartDate":"2026-09-14"}]}`))
	})

	local.Server = httptest.NewServer(mux)

	t.Cleanup(local.Close)

	return local
}
