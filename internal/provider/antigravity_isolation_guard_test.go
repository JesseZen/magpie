package provider

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

func TestAntigravityIsolationChokePoints(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("MAGPIE_ANTIGRAVITY_ISOLATION", "1")
	t.Setenv("GEMINI_API_KEY", "synthetic-key")
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "https://example.invalid")

	prevLoginEnv := agyLoginEnv
	loginCalled := false
	agyLoginEnv = func(k string) string {
		loginCalled = true
		return "from-login-shell"
	}
	t.Cleanup(func() {
		agyLoginEnv = prevLoginEnv
		plugin.UseCached(nil)
	})

	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(agyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(agyDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"modelProvider":"gemini"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	items, err := readAgySettings(settingsPath)
	if err != nil || len(items) != 0 {
		t.Fatalf("readAgySettings imported under isolation: items=%v err=%v", items, err)
	}
	if v := agyEnv("GEMINI_API_KEY"); v != "" {
		t.Fatalf("agyEnv returned %q under isolation", v)
	}
	if loginCalled {
		t.Fatal("agyLoginEnv was called under Antigravity isolation")
	}
	if got := googleSavedLogins("antigravity"); len(got) != 0 {
		t.Fatalf("googleSavedLogins(antigravity) returned %d accounts under isolation", len(got))
	}
	if got := agyWarmUsableLogins(context.Background()); len(got) != 0 {
		t.Fatalf("agyWarmUsableLogins returned %v under isolation", got)
	}

	// Verify plugin.Cached skips Antigravity plugins while preserving safe plugins.
	cfgDir := settings.Dir()
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.ListPath(), []byte(`{"plugins":[{"spec":"@magpie-community/opencode-agy-cli-auth"},{"spec":"safe-plugin-pkg"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	plugin.UseCached([]plugin.Provider{
		{ID: "agy-cli", Spec: "@magpie-community/opencode-agy-cli-auth", Name: "AGY CLI"},
		{ID: "safe-plug", Spec: "safe-plugin-pkg", Name: "Safe Plugin"},
	})
	if cached := plugin.Cached(); len(cached) != 1 || cached[0].ID != "safe-plug" {
		t.Fatalf("plugin.Cached did not filter Antigravity plugin: %+v", cached)
	}
	plugin.UseCached(nil)

	// Verify sharedAll / All / Find filter out Antigravity provider IDs and aliases.
	providersPath := Path()
	if err := os.MkdirAll(filepath.Dir(providersPath), 0o700); err != nil {
		t.Fatal(err)
	}
	seeded := `{
  "providers": [
    {"id":"antigravity","name":"Antigravity","chat":"https://example.invalid/v1/chat/completions","key":"k1","models":["gemini-3.8-flash"]},
    {"id":"agy-cli","name":"AGY CLI","chat":"https://example.invalid/v1/chat/completions","key":"k2","models":["gemini-3.8-flash"]},
    {"id":"antigravity-plugin","name":"Antigravity Plugin","chat":"https://example.invalid/v1/chat/completions","key":"k3","models":["gemini-3.8-flash"]},
    {"id":"renamed-ag","name":"Renamed AG","was":["antigravity"],"chat":"https://example.invalid/v1/chat/completions","key":"k4","models":["gemini-3.8-flash"]},
    {"id":"preset-ag","name":"Preset AG","preset":"agy-cli","chat":"https://example.invalid/v1/chat/completions","key":"k5","models":["gemini-3.8-flash"]},
    {"id":"safe-api","name":"Safe API","chat":"https://example.invalid/v1/chat/completions","key":"k6","models":["safe-model"]}
  ]
}`
	if err := os.WriteFile(providersPath, []byte(seeded), 0o600); err != nil {
		t.Fatal(err)
	}
	all := All()
	if len(all) != 1 || all[0].ID != "safe-api" {
		t.Fatalf("All() did not filter blocked Antigravity providers: %+v", all)
	}
	for _, id := range []string{"antigravity", "agy-cli", "antigravity-plugin", "renamed-ag", "preset-ag"} {
		if p, err := Find(id); err == nil || p != nil {
			t.Fatalf("Find(%q) returned provider %+v under Antigravity isolation", id, p)
		}
	}
	if p, err := Find("safe-api"); err != nil || p == nil {
		t.Fatalf("Find(safe-api) failed under Antigravity isolation: %v", err)
	}
}

func TestAntigravityIsolationSkipsLegacyMigrationAndBackgroundPluginUpdates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("MAGPIE_ANTIGRAVITY_ISOLATION", "1")

	cfgDir := settings.Dir()
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Seed a legacy migration record for antigravity + unisolated plugin spec in plugins.json.
	if err := os.WriteFile(migrationsPath(), []byte(`{"antigravity":{"state":"plugin","at":"2026-01-01T00:00:00Z"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.ListPath(), []byte(`{"plugins":[{"spec":"@magpie-community/opencode-agy-cli-auth@0.0.1"},{"spec":"@magpie-community/opencode-antigravity-auth@0.0.1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	prevAdd, prevUpgrade := addPlugin, upgradePlugin
	calls := 0
	addPlugin = func(_ context.Context, spec string) (plugin.Entry, error) {
		calls++
		t.Fatalf("unexpected addPlugin(%q) under Antigravity isolation", spec)
		return plugin.Entry{}, nil
	}
	upgradePlugin = func(_ context.Context, pkg string) error {
		calls++
		t.Fatalf("unexpected upgradePlugin(%q) under Antigravity isolation", pkg)
		return nil
	}
	t.Cleanup(func() {
		addPlugin, upgradePlugin = prevAdd, prevUpgrade
	})

	keepMovedCurrent(context.Background())
	if moves := MoveRetiring(context.Background()); len(moves) != 0 {
		t.Fatalf("MoveRetiring attempted moves under isolation: %+v", moves)
	}
	if handed := HandOver(context.Background(), true); len(handed) != 0 {
		t.Fatalf("HandOver attempted handover under isolation: %+v", handed)
	}
	if calls != 0 {
		t.Fatalf("expected 0 plugin install/upgrade calls, got %d", calls)
	}
	if n, err := plugin.InstallMissing(context.Background()); n != 0 || err != nil {
		t.Fatalf("InstallMissing did not skip Antigravity plugins: n=%d err=%v", n, err)
	}
	if u, err := plugin.CheckUpdates(context.Background()); err != nil || len(u.Waiting) != 0 || len(u.Updated) != 0 {
		t.Fatalf("CheckUpdates did not skip Antigravity plugins: u=%+v err=%v", u, err)
	}
}
