package api

import (
	"net/http"
	"testing"
)

// order=fresh is accepted and echoed; an unknown order is a 400 (ADR-092).
func TestQueueOrderParameter(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	for _, o := range []string{"due", "random", "fresh"} {
		var q QueueResponse
		if resp := c.json(http.MethodGet, "/api/review/queue?order="+o, nil, &q); resp.StatusCode != 200 {
			t.Fatalf("order=%s: %d", o, resp.StatusCode)
		}
		if string(q.Order) != o {
			t.Errorf("order=%s echoed as %q", o, q.Order)
		}
	}
	if resp, _ := c.do(http.MethodGet, "/api/review/queue?order=shuffled", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown order: want 400, got %d", resp.StatusCode)
	}
}
