package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestAntigravityIsolationHelloRootPerKeyAndGroupPlanning(t *testing.T) {
	t.Setenv("MAGPIE_ANTIGRAVITY_ISOLATION", "1")
	blockedMembers := make([]provider.Member, 0, 3)
	for _, id := range []string{"antigravity", "agy-cli", "antigravity-plugin"} {
		p := provider.Provider{
			ID:     id,
			Name:   id,
			Chat:   "https://example.invalid/v1/chat/completions",
			Key:    "synthetic-key",
			Models: []string{"gemini-3.8-flash"},
		}
		out, aside, left, barred := perKeyBarred(p, "gemini-3.8-flash", provider.Chat)
		if len(out) != 0 || len(aside) != 0 || len(left) != 0 || len(barred) != 0 {
			t.Fatalf("provider %q was not barred under isolation: out=%d aside=%d left=%d barred=%d", id, len(out), len(aside), len(left), len(barred))
		}
		withAccount := provider.Provider{
			ID:      "custom-alias",
			Chat:    "https://example.invalid/v1/chat/completions",
			Key:     "synthetic-key",
			Account: &provider.Account{Agent: id},
		}
		out, aside, left, barred = perKeyBarred(withAccount, "gemini-3.8-flash", provider.Chat)
		if len(out) != 0 || len(aside) != 0 || len(left) != 0 || len(barred) != 0 {
			t.Fatalf("account agent %q was not barred under isolation", id)
		}
		blockedMembers = append(blockedMembers, provider.Member{Provider: p, Model: "gemini-3.8-flash"})
	}

	srv := New()
	g := provider.Group{ID: "ag-only", Name: "AG Only"}
	if cands, _ := srv.planGroup(g, blockedMembers, provider.Chat); len(cands) != 0 {
		t.Fatalf("routing group with only Antigravity members planned %d candidates", len(cands))
	}

	safeProvider := provider.Provider{
		ID:     "safe-api",
		Name:   "Safe API",
		Chat:   "https://example.invalid/v1/chat/completions",
		Key:    "synthetic-safe-key",
		Models: []string{"safe-model"},
	}
	mixed := append(append([]provider.Member(nil), blockedMembers...), provider.Member{Provider: safeProvider, Model: "safe-model"})
	cands, _ := srv.planGroup(provider.Group{ID: "mixed", Name: "Mixed"}, mixed, provider.Chat)
	if len(cands) != 1 || cands[0].p.ID != "safe-api" {
		t.Fatalf("mixed routing group did not exclude Antigravity members: %+v", cands)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/hello", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/hello status %d", rec.Code)
	}
	var body struct {
		Name                 string `json:"name"`
		AntigravityIsolation bool   `json:"antigravity_isolation"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Name != "magpie" || !body.AntigravityIsolation {
		t.Fatalf("unexpected /api/hello payload: %+v", body)
	}

	rootReq := httptest.NewRequest(http.MethodGet, "/", nil)
	rootReq.RemoteAddr = "127.0.0.1:12345"
	rootRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rootRec, rootReq)
	if rootRec.Code != http.StatusOK {
		t.Fatalf("GET / status %d", rootRec.Code)
	}
	var rootBody struct {
		Name                 string `json:"name"`
		PID                  int    `json:"pid"`
		AntigravityIsolation bool   `json:"antigravity_isolation"`
	}
	if err := json.Unmarshal(rootRec.Body.Bytes(), &rootBody); err != nil {
		t.Fatal(err)
	}
	if rootBody.Name != "magpie" || rootBody.PID <= 1 || !rootBody.AntigravityIsolation {
		t.Fatalf("GET / missing antigravity_isolation: %+v", rootBody)
	}
}
