package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Un 429 de limite atteinte porte les en-têtes : la lecture les rend (statut rejected) ; sans en-têtes, rien n'est lu.
func TestReadClaudeLimits429Headers291(t *testing.T) {
	withHdr := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if withHdr {
			w.Header().Set("anthropic-ratelimit-unified-5h-utilization", "1.0")
			w.Header().Set("anthropic-ratelimit-unified-5h-status", "rejected")
		}
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	defer SetClaudeUsageURLForTest(srv.URL)()
	r := ReadClaudeLimits(context.Background(), "sk-ant-oat01-x")
	if r.Code != 429 || !r.Have || r.Reading.Five.Status != "rejected" || r.Retry.Seconds() != 120 {
		t.Errorf("429 avec en-têtes : %+v", r)
	}
	withHdr = false
	if r := ReadClaudeLimits(context.Background(), "sk-ant-oat01-x"); r.Have {
		t.Errorf("429 sans en-têtes : valeur lue %+v", r)
	}
}
