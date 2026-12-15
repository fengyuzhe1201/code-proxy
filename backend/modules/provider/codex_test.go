package provider

import (
	"context"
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

func TestCodexExec(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
[ "$*" = "exec --sandbox read-only --ephemeral --model gpt-6.3-astra -" ] || exit 2
read -r prompt
[ "$prompt" = ping ] || exit 3
printf '{"text":"PONG"}\n'
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	c := NewCodex(dir)
	req := &Request{Model: "gpt-6.3-astra", RawBody: []byte(`{"messages":[{"role":"user","content":"ping"}]}`)}
	events, err := c.Execute(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if e := <-events; e.Text != `{"text":"PONG"}` || (<-events).Type != "done" {
		t.Fatal(e)
	}
	req.Model = "invalid"
	if _, err := c.Execute(context.Background(), req); err == nil {
		t.Fatal("expected CLI failure")
	}
}
