package tui_test

import (
	"os"
	"testing"

	"github.com/stiffis/lazycider/internal/config"
)

var settingsEnv = [][2]string{
	{"CIDER_API_BASE", ""},
	{"CIDER_API_TOKEN_HEADER", ""},
	{"LC_ALL", ""},
	{"LC_MESSAGES", ""},
	{"LANG", ""},
	{"LANGUAGE", ""},
	{"COLORTERM", ""},
}

func init() { envHooks = append(envHooks, pinSettingsEnv) }

func pinSettingsEnv(tb testing.TB) {
	tb.Helper()
	for _, kv := range settingsEnv {
		tb.Setenv(kv[0], kv[1])
	}
	tb.Setenv("XDG_RUNTIME_DIR", tb.TempDir())
}

func pinned() map[string]bool {
	out := map[string]bool{"CIDER_STOREFRONT": true, "XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true}
	for _, kv := range pinnedEnv {
		out[kv[0]] = true
	}
	for _, kv := range settingsEnv {
		out[kv[0]] = true
	}
	return out
}

func TestHarnessPinsEveryConfigVariable(t *testing.T) {
	have := pinned()
	for _, name := range config.EnvNames() {
		if !have[name] {
			t.Errorf("%s reaches the goldens from the host environment", name)
		}
	}
}

func TestHarnessEnvHookRuns(t *testing.T) {
	t.Setenv("CIDER_API_BASE", "http://host-value.invalid:1")
	t.Setenv("LANG", "es_PE.UTF-8")
	isolateEnvironment(t)
	if os.Getenv("CIDER_API_BASE") != "" || os.Getenv("LANG") != "" {
		t.Fatal("host values survived the harness")
	}
	if eff := config.Resolve(config.Layer{}, os.Getenv); eff.Language != "en" || eff.Backend.Cider.APIBase != "http://localhost:10767" {
		t.Fatalf("resolved %q %q", eff.Language, eff.Backend.Cider.APIBase)
	}
}
