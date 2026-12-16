package provider

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	c := NewCodex("")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"", "invalid", `{"models":[]}`} {
		if bad != "" {
			write(bad)
		}
		if m := c.Models(); len(m) == 0 || m[0].ID != "cli-codex/5.3" {
			t.Fatal("missing legacy fallback")
		}
	}
	write(`{"models":[{"slug":"gpt-6.3-astra","display_name":"Astra","visibility":"list"},{"slug":"internal","visibility":"hide"},{"slug":"gpt-6.3-astra","visibility":"list"}]}`)
	m := c.Models()
	if len(m) != 2 || m[0].ID != "cli-codex/gpt-6.3-astra" || m[0].Name != "Astra" || m[1].ID != "codex/gpt-6.3-astra" {
		t.Fatal(m)
	}
	if mapCodexCLIModel("6.3-astra") != "gpt-6.3-astra" || mapCodexCLIModel("5.3") != "gpt-5.3-codex" {
		t.Fatal("wrong model mapping")
	}
	write(`{"models":[{"slug":"gpt-new","visibility":"list"}]}`)
	if c.Models()[0].ID != "cli-codex/gpt-new" {
		t.Fatal("stale cache")
	}
}
