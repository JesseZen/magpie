package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestHarborResponsesLiteCatalogs(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_CODEX_CALLER_ONLY", "1")
	chatgpt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("responses_format") {
			t.Error("Harbor format reached the official catalog")
		}
		io.WriteString(w, `{"models":[{"slug":"gpt-official","priority":1,"use_responses_lite":true}]}`)
	})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"gpt-6.2-sol"},{"id":"another-model"}]}`)
	}))
	defer upstream.Close()
	relay := provider.Provider{
		ID: "aihub", Responses: upstream.URL + "/v1",
		Key: "fixture", Models: []string{"gpt-6.2-sol", "another-model"},
	}
	if err := provider.Save(relay); err != nil {
		t.Fatal(err)
	}
	handler := lanGuard(New().Handler())
	check := func(path string, liteRequested, wantLite bool) {
		t.Helper()
		requestURL := path + "?client_version=0.172.0"
		if liteRequested && path != harborCodexLitePath+"/models" {
			requestURL += "&responses_format=lite"
		}
		w := keysCall(handler, "GET", requestURL, fromHere, "client-oauth", "", "chatgpt-account-id", "client-account")
		var list struct {
			Format string `json:"magpie_responses_format"`
			Models []struct {
				Slug string `json:"slug"`
				Lite bool   `json:"use_responses_lite"`
			} `json:"models"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil {
			t.Fatalf("%s got HTTP %d or invalid JSON", requestURL, w.Code)
		}
		got := map[string]bool{}
		for _, model := range list.Models {
			got[model.Slug] = model.Lite
		}
		if advertised, found := got["aihub/gpt-6.2-sol"]; !found || advertised != wantLite || got["aihub/another-model"] {
			t.Errorf("%s models %+v, want aihub Lite=%v", requestURL, got, wantLite)
		}
		if (list.Format == "lite") != liteRequested || (path != CodexCatalogPath && !got["gpt-official"]) {
			t.Errorf("%s format %q, models %+v", requestURL, list.Format, got)
		}
	}
	for _, path := range []string{CodexCatalogPath, CodexPath + "/models"} {
		check(path, false, false)
		check(path, true, true)
	}
	check(harborCodexLitePath+"/models", true, true)
	relay.Chat, relay.Responses = relay.Responses, ""
	if err := provider.Save(relay); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{CodexCatalogPath, CodexPath + "/models"} {
		check(path, true, false)
	}
}

func TestHarborResponsesLitePerRequest(t *testing.T) {
	fresh(t)
	type forwarded struct {
		header string
		body   string
	}
	requests := make(chan forwarded, 8)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"data":[{"id":"gpt-6.2-sol"},{"id":"another-model"}]}`)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		requests <- forwarded{r.Header.Get(liteHeader), string(body)}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"type":"response.completed","response":{"id":"r1","output":[],"usage":{"input_tokens":5,"output_tokens":2}}}`+"\n\n")
	}))
	defer upstream.Close()
	if err := provider.Save(provider.Provider{ID: "aihub", Responses: upstream.URL + "/v1",
		Models: []string{"gpt-6.2-sol", "another-model"}}); err != nil {
		t.Fatal(err)
	}
	handler := New().Handler()
	for _, check := range []struct {
		model    string
		sendLite bool
		wantLite bool
	}{
		{provider.HarborResponsesLiteModel, true, true},
		{provider.HarborResponsesLiteModel, false, false},
		{"aihub/another-model", true, false},
	} {
		body := withModel([]byte(asSentRequest), check.model)
		r := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(string(body)))
		r.Header.Set("User-Agent", "codex_cli_rs/0.172.0")
		if check.sendLite {
			r.Header.Set(liteHeader, "true")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK || len(requests) != 1 {
			t.Fatalf("%s got HTTP %d and %d upstream requests", check.model, w.Code, len(requests))
		}
		got := <-requests
		if (got.header == "true") != check.wantLite || strings.Contains(got.body, `"additional_tools"`) != check.wantLite ||
			strings.Contains(got.body, "reasoning_summary_delivery") != check.wantLite {
			t.Errorf("%s with Lite=%t forwarded header %q, body %s", check.model, check.sendLite, got.header, got.body)
		}
	}
	if p, err := provider.Find("aihub"); err != nil || p.CodexAsSent {
		t.Fatalf("Lite changed the provider's shared transport: %v", err)
	}
}
