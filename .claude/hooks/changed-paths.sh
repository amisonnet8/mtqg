#!/usr/bin/env bash
# Shared by the hooks of Claude Code and Codex (AGENTS.md "権限と設定"). Reads
# the hook input of either one on standard input, and prints the repository
# root on the first line, then each file the tool call touched, relative to
# that root, one per line.
#   Claude Code (Edit / Write / MultiEdit): .tool_input.file_path, absolute.
#   Codex (apply_patch): .tool_input.command, a patch. Its "*** Add File: ",
#   "*** Update File: ", "*** Delete File: " and "*** Move to: " lines name
#   the files, relative to .cwd.
set -euo pipefail

input=$(cat)
cwd=$(jq -r '.cwd // empty' <<<"$input")
root=${CLAUDE_PROJECT_DIR:-$(git -C "${cwd:-.}" rev-parse --show-toplevel)}
printf '%s\n' "$root"

{
  jq -r '.tool_input.file_path // empty' <<<"$input"
  jq -r 'if .tool_name == "apply_patch"
    then (.tool_input.command // .tool_input.input // "")
      | if type == "array" then join("\n") else tostring end
    else empty end' <<<"$input" |
    sed -n -E 's/^\*\*\* (Add File|Update File|Delete File|Move to): //p' |
    while IFS= read -r path; do
      case "$path" in
        /*) printf '%s\n' "$path" ;;
        *) printf '%s\n' "${cwd:-$root}/$path" ;;
      esac
    done
} | while IFS= read -r path; do
  if [ -n "$path" ]; then
    printf '%s\n' "${path#"$root"/}"
  fi
done
