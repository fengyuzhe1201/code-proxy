package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Codex is the provider for OpenAI Codex CLI
type Codex struct {
	workDir  string
	sessions sessionPool
}

// NewCodex creates a Codex CLI provider
func NewCodex(workDir string) *Codex {
	return &Codex{workDir: workDir}
}

func (c *Codex) Name() string      { return "codex-cli" }
func (c *Codex) Category() string  { return "cli" }
func (c *Codex) IsAvailable() bool { return CLIBinaryAvailable("codex") }

func (c *Codex) Models() []Model {
	// Both prefixes resolve to this same local CLI. Keep legacy IDs usable
	// when Codex has not yet populated its per-account model cache.
	if models := cachedCodexModels(); len(models) > 0 {
		return models
	}
	return []Model{
		// CLI models (local binary)
		{ID: "cli-codex/5.3", Name: "GPT 5.3 Codex", OwnedBy: "openai"},
		{ID: "cli-codex/5.3-xhigh", Name: "GPT 5.3 Codex (xHigh)", OwnedBy: "openai"},
		{ID: "cli-codex/5.3-high", Name: "GPT 5.3 Codex (High)", OwnedBy: "openai"},
		{ID: "cli-codex/5.3-low", Name: "GPT 5.3 Codex (Low)", OwnedBy: "openai"},
		{ID: "cli-codex/5.3-none", Name: "GPT 5.3 Codex (None)", OwnedBy: "openai"},
		{ID: "cli-codex/5.3-spark", Name: "GPT 5.3 Codex Spark", OwnedBy: "openai"},

		{ID: "cli-codex/5.4", Name: "GPT 5.4 Codex", OwnedBy: "openai"},
		{ID: "cli-codex/5.4-xhigh", Name: "GPT 5.4 Codex (xHigh)", OwnedBy: "openai"},
		{ID: "cli-codex/5.4-high", Name: "GPT 5.4 Codex (High)", OwnedBy: "openai"},
		{ID: "cli-codex/5.4-low", Name: "GPT 5.4 Codex (Low)", OwnedBy: "openai"},
		{ID: "cli-codex/5.4-none", Name: "GPT 5.4 Codex (None)", OwnedBy: "openai"},
		{ID: "cli-codex/5.4-spark", Name: "GPT 5.4 Codex Spark", OwnedBy: "openai"},

		{ID: "cli-codex/5.2-codex", Name: "GPT 5.2 Codex", OwnedBy: "openai"},
		{ID: "cli-codex/5.2-base", Name: "GPT 5.2", OwnedBy: "openai"},

		{ID: "cli-codex/5.1", Name: "GPT 5.1 Codex", OwnedBy: "openai"},
		{ID: "cli-codex/5.1-max", Name: "GPT 5.1 Codex Max", OwnedBy: "openai"},
		{ID: "cli-codex/5.1-mini", Name: "GPT 5.1 Codex Mini", OwnedBy: "openai"},
		{ID: "cli-codex/5.1-mini-high", Name: "GPT 5.1 Codex Mini (High)", OwnedBy: "openai"},
		{ID: "cli-codex/5.1-base", Name: "GPT 5.1", OwnedBy: "openai"},

		{ID: "cli-codex/5-codex", Name: "GPT 5 Codex", OwnedBy: "openai"},
		{ID: "cli-codex/5-mini", Name: "GPT 5 Codex Mini", OwnedBy: "openai"},
		{ID: "cli-codex/o4-mini", Name: "o4 Mini", OwnedBy: "openai"},
		{ID: "cli-codex/o3", Name: "o3", OwnedBy: "openai"},

		// OAuth models (subscription token)
		{ID: "codex/5.3", Name: "GPT 5.3 Codex", OwnedBy: "openai"},
		{ID: "codex/5.3-xhigh", Name: "GPT 5.3 Codex (xHigh)", OwnedBy: "openai"},
		{ID: "codex/5.3-high", Name: "GPT 5.3 Codex (High)", OwnedBy: "openai"},
		{ID: "codex/5.3-low", Name: "GPT 5.3 Codex (Low)", OwnedBy: "openai"},
		{ID: "codex/5.3-spark", Name: "GPT 5.3 Codex Spark", OwnedBy: "openai"},
		{ID: "codex/5.4", Name: "GPT 5.4 Codex", OwnedBy: "openai"},
		{ID: "codex/5.4-xhigh", Name: "GPT 5.4 Codex (xHigh)", OwnedBy: "openai"},
		{ID: "codex/5.4-high", Name: "GPT 5.4 Codex (High)", OwnedBy: "openai"},
		{ID: "codex/5.4-low", Name: "GPT 5.4 Codex (Low)", OwnedBy: "openai"},
		{ID: "codex/5.4-spark", Name: "GPT 5.4 Codex Spark", OwnedBy: "openai"},
		{ID: "codex/5.2-codex", Name: "GPT 5.2 Codex", OwnedBy: "openai"},
		{ID: "codex/5.1", Name: "GPT 5.1 Codex", OwnedBy: "openai"},
		{ID: "codex/5.1-max", Name: "GPT 5.1 Codex Max", OwnedBy: "openai"},
		{ID: "codex/5.1-mini", Name: "GPT 5.1 Codex Mini", OwnedBy: "openai"},
		{ID: "codex/5-codex", Name: "GPT 5 Codex", OwnedBy: "openai"},
		{ID: "codex/5-mini", Name: "GPT 5 Codex Mini", OwnedBy: "openai"},
		{ID: "codex/o4-mini", Name: "o4 Mini", OwnedBy: "openai"},
		{ID: "codex/o3", Name: "o3", OwnedBy: "openai"},
	}
}

func cachedCodexModels() []Model {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		home = filepath.Join(userHome, ".codex")
	}
	data, err := os.ReadFile(filepath.Join(home, "models_cache.json"))
	if err != nil {
		return nil
	}
	var cache struct {
		Models []struct {
			Slug        string
			DisplayName string `json:"display_name"`
			Visibility  string
		}
	}
	if json.Unmarshal(data, &cache) != nil {
		return nil
	}
	var models []Model
	seen := make(map[string]bool)
	for _, m := range cache.Models {
		if m.Visibility != "list" || m.Slug == "" || seen[m.Slug] {
			continue
		}
		seen[m.Slug] = true
		name := m.DisplayName
		if name == "" {
			name = m.Slug
		}
		for _, prefix := range []string{"cli-codex/", "codex/"} {
			models = append(models, Model{ID: prefix + m.Slug, Name: name, OwnedBy: "openai"})
		}
	}
	return models
}

func (c *Codex) Execute(ctx context.Context, req *Request) (<-chan Event, error) {
	model := req.Model
	if len(model) > 0 && model[0] >= '0' && model[0] <= '9' {
		model = mapCodexCLIModel(model)
	}
	if req.Session != nil {
		return c.sessionTurn(ctx, req, model)
	}
	system, user := ExtractPrompt(req.RawBody)
	prompt := strings.TrimSpace(system + "\n\n" + user)
	if prompt == "" {
		return nil, errors.New("Codex requires a prompt")
	}
	if req.Stream {
		return c.stream(ctx, model, prompt)
	}
	args := []string{"exec", "--sandbox", "read-only", "--ephemeral"}
	if model != "" {
		args = append(args, "--model", model)
	}
	cmd := exec.CommandContext(ctx, "codex", append(args, "-")...)
	cmd.Dir = c.workDir
	cmd.Stdin = strings.NewReader(prompt)
	// Plain codex exec writes the final answer to stdout and diagnostics to
	// stderr. Check its exit status before committing an HTTP success response.
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Codex CLI failed: %w", err)
	}
	if len(strings.TrimSpace(string(output))) == 0 {
		return nil, errors.New("Codex CLI returned no output")
	}
	events := make(chan Event, 2)
	events <- Event{Type: "text", Text: strings.TrimSuffix(string(output), "\n")}
	events <- Event{Type: "done"}
	close(events)
	return events, nil
}

func mapCodexCLIModel(cleanModel string) string {
	// Match shorthand like 6.3-astra before applying the old 5.x aliases.
	for _, m := range cachedCodexModels() {
		if m.ID == "cli-codex/gpt-"+cleanModel {
			return "gpt-" + cleanModel
		}
	}
	// cleanModel examples (coming from registry.ResolveProvider on "codex/" prefix):
	// - "5.4-xhigh"       -> "gpt-5.4-codex-xhigh"
	// - "5.4"             -> "gpt-5.4-codex"
	// - "5.2-codex"       -> "gpt-5.2-codex"
	// - "5.2-base"        -> "gpt-5.2"
	// - "5.1-mini-high"  -> "gpt-5.1-codex-mini-high"

	if strings.HasSuffix(cleanModel, "-base") {
		base := strings.TrimSuffix(cleanModel, "-base")
		return "gpt-" + base
	}

	if strings.Contains(cleanModel, "-codex") {
		return "gpt-" + cleanModel
	}

	if !strings.Contains(cleanModel, "-") {
		return fmt.Sprintf("gpt-%s-codex", cleanModel)
	}

	parts := strings.SplitN(cleanModel, "-", 2)
	ver := parts[0]
	rest := parts[1]
	return fmt.Sprintf("gpt-%s-codex-%s", ver, rest)
}
