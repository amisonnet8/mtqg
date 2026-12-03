package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitCodex(t *testing.T) {
	h := newHarness(t)
	if out := mustRun(h, "init", "--agent", "codex", "-n"); !strings.Contains(out, codexHooksPath) || !strings.Contains(out, codexConfigPath) {
		t.Fatalf("dry run output = %s", out)
	}
	if _, err := os.Stat(filepath.Join(h.root, ".codex")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("dry run unexpectedly created .codex: %v", err)
	}

	hooks := `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"prepare"}]}],"PostToolUse":[]},"number":9007199254740993}`
	config := "# Preserve existing settings and comments.\napproval_policy = 'on-request'\n[mcp_servers]\n[mcp_servers.other]\ncommand = 'other'"
	put := func(path, value string) {
		t.Helper()
		path = filepath.Join(h.root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(codexHooksPath, hooks)
	put(codexConfigPath, config)
	put("AGENTS.md", "Existing instructions\n")
	mustRun(h, "init", "--agent", "codex")

	gotHooks := readAgentFile(t, h, codexHooksPath)
	for _, want := range []string{`"PostToolUse"`, `"prepare"`, `"startup"`, `9007199254740993`, `"mtqg hook codex session-start"`, `"mtqg hook codex stop"`} {
		if strings.Count(gotHooks, want) != 1 {
			t.Errorf("wanted exactly one %s in hooks: %s", want, gotHooks)
		}
	}
	gotConfig := readAgentFile(t, h, codexConfigPath)
	if !strings.HasPrefix(gotConfig, config+"\n\n") || !strings.Contains(gotConfig, "[mcp_servers.mtqg]\ncommand = \"mtqg\"\nargs = [\"mcp\"]") {
		t.Fatalf("unexpected config: %s", gotConfig)
	}
	if readAgentFile(t, h, "AGENTS.md") != "Existing instructions\n" {
		t.Fatal("AGENTS.md changed")
	}

	custom := `mcp_servers."mtqg".command = "custom"`
	put(codexConfigPath, custom)
	mustRun(h, "init", "--agent", "codex")
	if readAgentFile(t, h, codexConfigPath) != custom || readAgentFile(t, h, codexHooksPath) != gotHooks {
		t.Fatal("a second init changed existing wiring")
	}

	inline := `"mcp_servers" = { other = { command = "other" } }`
	put(codexConfigPath, inline)
	mustRun(h, "init", "--agent", "codex")
	if got := readAgentFile(t, h, codexConfigPath); !strings.HasPrefix(got, `"mcp_servers" = { mtqg = {`) || !strings.HasSuffix(got, `, other = { command = "other" } }`) {
		t.Fatalf("inline configuration = %s", got)
	}

	put(codexHooksPath, hooks)
	put(codexConfigPath, "[invalid")
	code, _, stderr := h.run("init", "--agent", "codex")
	if code == exitOK || !strings.Contains(stderr, codexConfigPath) {
		t.Fatalf("invalid configuration: exit = %d, stderr = %q", code, stderr)
	}
	if readAgentFile(t, h, codexHooksPath) != hooks || readAgentFile(t, h, codexConfigPath) != "[invalid" {
		t.Fatal("invalid TOML changed a Codex file")
	}
}

func TestCodexInlineServersIgnoresOtherContexts(t *testing.T) {
	input := `prompt = """
mcp_servers = {}
"""
[mcp_servers]
[unrelated]
mcp_servers = {}
`
	output, err := addCodexMCP([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(output), input) || !strings.Contains(string(output), "[mcp_servers.mtqg]\n") {
		t.Fatalf("unexpected output: %s", output)
	}
}
