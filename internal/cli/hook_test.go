package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookUsage(t *testing.T) {
	h := initialized(t)

	t.Run("no arguments", func(t *testing.T) {
		if code, _, _ := h.run("hook"); code != exitUsage {
			t.Fatalf("code = %d, want %d", code, exitUsage)
		}
	})
	t.Run("one argument", func(t *testing.T) {
		if code, _, _ := h.run("hook", "claude-code"); code != exitUsage {
			t.Fatalf("code = %d, want %d", code, exitUsage)
		}
	})
	t.Run("too many arguments", func(t *testing.T) {
		if code, _, _ := h.run("hook", "claude-code", "stop", "extra"); code != exitUsage {
			t.Fatalf("code = %d, want %d", code, exitUsage)
		}
	})
	t.Run("unknown agent", func(t *testing.T) {
		code, _, errOut := h.run("hook", "unknown-agent", "stop")
		if code != exitUsage || !strings.Contains(errOut, "unknown-agent") {
			t.Fatalf("code = %d, stderr = %q", code, errOut)
		}
	})
	t.Run("unknown event", func(t *testing.T) {
		code, _, errOut := h.run("hook", "claude-code", "prompt")
		if code != exitUsage || !strings.Contains(errOut, "prompt") {
			t.Fatalf("code = %d, stderr = %q", code, errOut)
		}
	})
	// A bad --max-tokens is a mistake in the configuration: said, not ignored,
	// though hook never fails the turn over what it reads at run time.
	for _, value := range []string{"many", "-1", ""} {
		t.Run("--max-tokens "+value+" is a usage error", func(t *testing.T) {
			h.stdin = `{"session_id":"s1"}`
			code, out, errOut := h.run("hook", "claude-code", "session-start", "--max-tokens", value)
			if code != exitUsage || out != "" || !strings.Contains(errOut, "--max-tokens") {
				t.Fatalf("code = %d, out = %q, stderr = %q", code, out, errOut)
			}
		})
	}
	t.Run("--max-tokens on stop is a usage error", func(t *testing.T) {
		h.stdin = `{"session_id":"s1"}`
		code, out, errOut := h.run("hook", "claude-code", "stop", "--max-tokens", "4000")
		if code != exitUsage || out != "" || !strings.Contains(errOut, "only for session-start") {
			t.Fatalf("code = %d, out = %q, stderr = %q", code, out, errOut)
		}
	})
}

func TestHookCodex(t *testing.T) {
	h := initialized(t)
	payload, err := json.Marshal(map[string]any{
		"session_id": "codex-session", "cwd": h.root,
		"transcript_path": nil, "hook_event_name": "SessionStart",
		"model": "codex", "permission_mode": "default", "source": "startup",
	})
	if err != nil {
		t.Fatal(err)
	}
	h.stdin = string(payload)
	out := mustRun(h, "hook", "codex", "session-start", "--max-tokens", "0")
	var start struct {
		Output struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &start); err != nil {
		t.Fatal(err)
	}
	if start.Output.Event != "SessionStart" || start.Output.Context != mustRun(h, "context", "--max-tokens", "0") {
		t.Fatalf("session-start output = %s", out)
	}

	stop := func(input string) string {
		t.Helper()
		h.stdin = input
		return mustRun(h, "hook", "codex", "stop")
	}
	normal := `{"session_id":"codex-session","hook_event_name":"Stop","stop_hook_active":false,"turn_id":"t1"}`
	if got := stop(normal); got != "{}\n" {
		t.Fatalf("stop without changes = %q", got)
	}
	if err := os.WriteFile(filepath.Join(h.root, "changed"), []byte("work"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := stop(`{"session_id":"codex-session","stop_hook_active":true}`); got != "{}\n" {
		t.Fatalf("active stop = %q", got)
	}
	var block map[string]string
	if got := stop(normal); json.Unmarshal([]byte(got), &block) != nil || block["decision"] != "block" || !strings.HasPrefix(block["reason"], "Before ending: record with mtqg ") {
		t.Fatalf("first stop with changes = %q", got)
	}
	if got := stop(normal); got != "{}\n" {
		t.Fatalf("repeated stop = %q", got)
	}
	h.stdin = "bad input"
	code, got, _ := h.run("hook", "codex", "stop")
	if code != exitOK || got != "{}\n" {
		t.Fatalf("bad input: exit = %d, stop output = %q", code, got)
	}
}

func TestHookClaudeCodeSessionStart(t *testing.T) {
	t.Run("prints what context prints", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		code, out, errOut := h.run("hook", "claude-code", "session-start")
		if code != exitOK || errOut != "" {
			t.Fatalf("code = %d, stderr = %q", code, errOut)
		}
		_, wantOut, _ := h.run("context")
		if out != wantOut {
			t.Fatalf("session-start output differs from context:\ngot:  %q\nwant: %q", out, wantOut)
		}
	})

	t.Run("--max-tokens is the budget, as context's is", func(t *testing.T) {
		h := bigContextHarness(t)
		for _, budget := range []string{"600", "0"} {
			h.stdin = `{"session_id":"s1"}`
			code, out, errOut := h.run("hook", "claude-code", "session-start", "--max-tokens", budget)
			if code != exitOK || errOut != "" {
				t.Fatalf("--max-tokens %s: code = %d, stderr = %q", budget, code, errOut)
			}
			if want := mustRun(h, "context", "--max-tokens", budget); out != want {
				t.Errorf("--max-tokens %s: session-start differs from context:\ngot:  %q\nwant: %q", budget, out, want)
			}
			h.stdin = `{"session_id":"s1"}`
			if _, def, _ := h.run("hook", "claude-code", "session-start"); out == def {
				t.Errorf("--max-tokens %s gives the same as the default: the fixture proves nothing", budget)
			}
		}
	})

	t.Run("without .mtqg/, nothing is printed and it still exits 0", func(t *testing.T) {
		h := newHarness(t) // no init
		h.stdin = `{"session_id":"s1"}`
		code, out, errOut := h.run("hook", "claude-code", "session-start")
		if code != exitOK || out != "" || errOut != "" {
			t.Fatalf("code = %d, out = %q, stderr = %q", code, out, errOut)
		}
	})

	t.Run("bad JSON input is a warning, not a failure", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `not json`
		code, out, errOut := h.run("hook", "claude-code", "session-start")
		if code != exitOK || out != "" || errOut == "" {
			t.Fatalf("code = %d, out = %q, stderr = %q", code, out, errOut)
		}
	})

	t.Run("a session file is written under .local/sessions/", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		if code, _, _ := h.run("hook", "claude-code", "session-start"); code != exitOK {
			t.Fatal("session-start failed")
		}
		entries, err := os.ReadDir(filepath.Join(h.root, ".mtqg", ".local", "sessions"))
		if err != nil || len(entries) != 1 {
			t.Fatalf("entries = %v, err = %v", entries, err)
		}
	})

	t.Run("a second session-start for the same session does not move the baseline", func(t *testing.T) {
		// A change with no record between the two session-starts (a compact, say)
		// must still be seen by stop: session-start only remembers the state of a
		// session it has not seen before.
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		h.run("hook", "claude-code", "session-start")

		if err := os.WriteFile(filepath.Join(h.root, "changed.txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}

		h.stdin = `{"session_id":"s1","source":"compact"}`
		if code, _, _ := h.run("hook", "claude-code", "session-start"); code != exitOK {
			t.Fatal("second session-start failed")
		}

		h.stdin = `{"session_id":"s1"}`
		code, out, _ := h.run("hook", "claude-code", "stop")
		if code != exitOK || !strings.Contains(out, `"decision":"block"`) {
			t.Fatalf("code = %d, out = %q, want a block: the change before the second session-start was never recorded", code, out)
		}
	})
}

func TestHookClaudeCodeStop(t *testing.T) {
	change := func(h *harness) {
		if err := os.WriteFile(filepath.Join(h.root, "changed.txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("blocks once when there was work and nothing was recorded", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		h.run("hook", "claude-code", "session-start")
		change(h)

		h.stdin = `{"session_id":"s1"}`
		code, out, errOut := h.run("hook", "claude-code", "stop")
		if code != exitOK || errOut != "" {
			t.Fatalf("code = %d, stderr = %q", code, errOut)
		}
		if !strings.Contains(out, `"decision":"block"`) {
			t.Fatalf("out = %q, want a block decision", out)
		}

		// A second Stop for the same session does not ask again.
		h.stdin = `{"session_id":"s1"}`
		code, out, _ = h.run("hook", "claude-code", "stop")
		if code != exitOK || out != "" {
			t.Fatalf("second stop: code = %d, out = %q, want nothing", code, out)
		}
	})

	t.Run("says nothing when nothing changed", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		h.run("hook", "claude-code", "session-start")

		h.stdin = `{"session_id":"s1"}`
		code, out, _ := h.run("hook", "claude-code", "stop")
		if code != exitOK || out != "" {
			t.Fatalf("code = %d, out = %q, want nothing", code, out)
		}
	})

	t.Run("says nothing when a record was written meanwhile", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		h.run("hook", "claude-code", "session-start")
		if code, _, _ := h.run("m", "add", "noted something"); code != exitOK {
			t.Fatal("m add failed")
		}
		change(h)

		h.stdin = `{"session_id":"s1"}`
		code, out, _ := h.run("hook", "claude-code", "stop")
		if code != exitOK || out != "" {
			t.Fatalf("code = %d, out = %q, want nothing", code, out)
		}
	})

	t.Run("stop_hook_active stays quiet even with work and nothing recorded", func(t *testing.T) {
		h := initialized(t)
		h.stdin = `{"session_id":"s1"}`
		h.run("hook", "claude-code", "session-start")
		change(h)

		h.stdin = `{"session_id":"s1","stop_hook_active":true}`
		code, out, _ := h.run("hook", "claude-code", "stop")
		if code != exitOK || out != "" {
			t.Fatalf("code = %d, out = %q, want nothing", code, out)
		}
	})

	t.Run("a session that never called session-start says nothing", func(t *testing.T) {
		h := initialized(t)
		change(h)
		h.stdin = `{"session_id":"never-started"}`
		code, out, _ := h.run("hook", "claude-code", "stop")
		if code != exitOK || out != "" {
			t.Fatalf("code = %d, out = %q, want nothing", code, out)
		}
	})
}
