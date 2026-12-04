#!/usr/bin/env bash
# After the AI creates files (Claude Code: Write; Codex: apply_patch), tell it
# which paths of them still have no description, in each language of this
# repository's .crube/ (English and Japanese; .claude/rules/crube-usage.md).
# Only the new files and the directories above them are reported, so that a
# file made in a new directory also asks for that directory. It never blocks:
# the step before a commit (.claude/rules/crube-usage.md) is where
# status --require all has to pass. Shared by both AIs; changed-paths.sh reads
# either input.
set -euo pipefail

root=""
files=()
while IFS= read -r line; do
  if [ -z "$root" ]; then
    root=$line
  else
    files+=("$line")
  fi
done < <(bash "$(dirname "$0")/changed-paths.sh")

if [ "${#files[@]}" -eq 0 ]; then
  exit 0
fi
cd "$root"
list=$(printf '%s\n' "${files[@]}" | jq -R . | jq -s .)

report=""
for lang in en ja; do
  # No crube on PATH or a broken .crube/ is not this hook's business: the
  # step before a commit reports those.
  json=$(crube status --json --lang "$lang" 2>/dev/null) || continue
  paths=$(printf '%s' "$json" | jq -r --argjson fs "$list" '
    .items[] | select(.kind == "untracked") | .path as $p
    | select(any($fs[]; . == $p or (($p | endswith("/")) and startswith($p)))) | $p')
  if [ -n "$paths" ]; then
    report+="--lang $lang: $(printf '%s' "$paths" | sort -u | paste -sd ' ')"$'\n'
  fi
done

if [ -n "$report" ]; then
  jq -n --arg r "$report" '{hookSpecificOutput: {hookEventName: "PostToolUse",
    additionalContext: ("crube: no description yet (set it in both languages, .claude/rules/crube-usage.md):\n" + $r)}}'
fi
