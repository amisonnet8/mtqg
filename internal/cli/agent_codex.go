package cli

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"regexp"

	"github.com/BurntSushi/toml"
)

const codexHooksPath = ".codex/hooks.json"
const codexConfigPath = ".codex/config.toml"

const codexMCPConfig = `[mcp_servers.mtqg]
command = "mtqg"
args = ["mcp"]

[mcp_servers.mtqg.env]
MTQG_AUTHOR_KIND = "ai"
MTQG_AUTHOR_NAME = "codex"
`

type codexAgentFile struct {
	path     string
	original []byte
	existed  bool
	output   []byte
}

func wireCodex(root string, dryRun bool) ([]agentFileResult, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("cli: %w", err)
	}
	defer func() { _ = r.Close() }()

	// Validate both inputs and prepare replacements before changing either file.
	hooks, err := prepareCodexFile(r, codexHooksPath, addCodexHooks)
	if err != nil {
		return nil, err
	}
	config, err := prepareCodexFile(r, codexConfigPath, addCodexMCP)
	if err != nil {
		return nil, err
	}
	var results []agentFileResult
	for _, file := range []codexAgentFile{hooks, config} {
		result, err := writeRootFile(r, file.path, file.original, file.existed, file.output, dryRun)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}

func prepareCodexFile(root *os.Root, path string, merge func([]byte) ([]byte, error)) (codexAgentFile, error) {
	original, existed, err := readRootFile(root, path)
	if err != nil {
		return codexAgentFile{}, err
	}
	input := original
	if !existed && path == codexHooksPath {
		input = []byte("{}")
	}
	output, err := merge(input)
	if err != nil {
		return codexAgentFile{}, &failure{kindHookConfigInvalid, msgAgentSettingsInvalid(path, err)}
	}
	return codexAgentFile{path: path, original: original, existed: existed, output: output}, nil
}

type codexHookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

func addCodexHooks(input []byte) ([]byte, error) {
	var settings map[string]jsontext.Value
	if err := jsonv2.Unmarshal(input, &settings); err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, errors.New("expected a hooks configuration object")
	}
	hooks := map[string]jsontext.Value{}
	if raw, exists := settings["hooks"]; exists {
		if err := jsonv2.Unmarshal(raw, &hooks); err != nil {
			return nil, err
		}
		if hooks == nil {
			return nil, errors.New("expected a hooks object")
		}
	}
	changed := false
	for _, event := range []struct{ name, command string }{
		{"SessionStart", "mtqg hook codex session-start"},
		{"Stop", "mtqg hook codex stop"},
	} {
		next, err := addCodexHookGroup(hooks[event.name], event.command)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", event.name, err)
		}
		if next != nil {
			hooks[event.name] = next
			changed = true
		}
	}
	if !changed {
		return input, nil
	}
	raw, err := jsonv2.Marshal(hooks, jsonv2.Deterministic(true))
	if err != nil {
		return nil, err
	}
	settings["hooks"] = raw
	output, err := jsonv2.Marshal(settings, jsontext.WithIndent("  "), jsonv2.Deterministic(true))
	return append(output, '\n'), err
}

func addCodexHookGroup(input jsontext.Value, command string) (jsontext.Value, error) {
	type group struct {
		Hooks []codexHookHandler `json:"hooks"`
	}
	var groups []jsontext.Value
	if input != nil {
		if err := jsonv2.Unmarshal(input, &groups); err != nil {
			return nil, err
		}
		if groups == nil && input.Kind() != '[' {
			return nil, errors.New("expected an array of hook groups")
		}
	}
	found := false
	for _, raw := range groups {
		var g group
		if err := jsonv2.Unmarshal(raw, &g); err != nil {
			return nil, err
		}
		if g.Hooks == nil {
			return nil, errors.New("expected a hook group with a hooks array")
		}
		for _, handler := range g.Hooks {
			if handler.Type == "command" && handler.Command == command {
				found = true
			}
		}
	}
	if found {
		return nil, nil
	}
	raw, err := jsonv2.Marshal(group{Hooks: []codexHookHandler{{Type: "command", Command: command}}})
	if err != nil {
		return nil, err
	}
	return jsonv2.Marshal(append(groups, raw))
}

func addCodexMCP(input []byte) ([]byte, error) {
	var config map[string]any
	_, err := toml.Decode(string(input), &config)
	if err != nil {
		return nil, err
	}
	var servers map[string]any
	if raw, exists := config["mcp_servers"]; exists {
		var ok bool
		servers, ok = raw.(map[string]any)
		if !ok {
			return nil, errors.New("expected an mcp_servers table")
		}
		if _, exists := servers["mtqg"]; exists {
			return input, nil
		}
	}
	var output bytes.Buffer
	if offset, inline := codexInlineServers(input); inline {
		output.Write(input[:offset])
		output.WriteString(" mtqg = { command = \"mtqg\", args = [\"mcp\"], env = { MTQG_AUTHOR_KIND = \"ai\", MTQG_AUTHOR_NAME = \"codex\" } }")
		if len(servers) > 0 {
			output.WriteByte(',')
		}
		output.Write(input[offset:])
	} else {
		appendCodexMCP(&output, input)
	}
	if _, err := toml.Decode(output.String(), &config); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func appendCodexMCP(output *bytes.Buffer, input []byte) {
	output.Write(input)
	if len(input) > 0 {
		if !bytes.HasSuffix(input, []byte("\n")) {
			output.WriteByte('\n')
		}
		output.WriteByte('\n')
	}
	output.WriteString(codexMCPConfig)
}

// Find candidate inline assignments, including quoted keys. Confirm each with
// the TOML parser so text inside a multiline string or a nested table cannot
// be mistaken for the top-level mcp_servers key.
var codexInlineTable = regexp.MustCompile("(?m)^\uFEFF?[\t ]*(mcp_servers|'mcp_servers'|\"(?:[^\"\\\\\\r\\n]|\\\\.)*\")[\t ]*=[\t ]*\\{")

func codexInlineServers(input []byte) (int, bool) {
	for _, match := range codexInlineTable.FindAllSubmatchIndex(input, -1) {
		var probe map[string]any
		if _, err := toml.Decode(string(input[:match[3]])+" = true\n", &probe); err == nil && probe["mcp_servers"] == true {
			return match[1], true
		}
	}
	return 0, false
}
