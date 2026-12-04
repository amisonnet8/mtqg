# CLAUDE.md

このリポジトリのAI向けの本体は`AGENTS.md`（Claude Code・Codexに共通）。ここで取り込み、その下にClaude Codeだけのことを書く。

@AGENTS.md

## Claude Codeだけのこと

- **ルールは`.claude/rules/`を起動時にすべて読む**（`AGENTS.md`「参照すべきファイル」を開き直さなくてよい）
- **MCPは`.mcp.json`**（mtqg・crube）。`.claude/settings.json`の`enabledMcpjsonServers`に無いと現れない（そのときはCLIで進める）
- **mtqgの記録者**は、`.claude/settings.json`の`env`の`MTQG_AUTHOR_KIND=ai`・`MTQG_AUTHOR_NAME=claude-code`
- **Skill**：`.claude/skills/mutation-check`は、`.agents/skills/mutation-check`への相対のシンボリックリンク。直すときはリンク先を`Edit`する（`Edit`・`Write`はシンボリックリンクを通して書かないため）
- 人間に選んでもらうときは`AskUserQuestion`を使う（`.claude/rules/working-with-human.md`）

### 権限・自動化（`.claude/settings.json`）

`.claude/settings.json`（人間が管理する）により、次の設定になっている（2026-09-30、Bashサンドボックス導入に伴い改定）。

- 拒否（deny）：`git push`、`gh pr merge`、`gh release create`
- 実行前に確認（ask）：`git reset --hard`、`git clean`、`sudo`、`gh pr create`
- **Bashコマンドは既定でOSレベルのサンドボックス（Linux bubblewrap）内で実行される。** ファイルシステムの書き込み先（`~/.cache/go-build`・`/go`・`~/.cache/trivy`・`~/.cache/golangci-lint`。このコンテナのGOPATHは`/go`（`go env GOPATH`））とネットワーク接続先（`proxy.golang.org`・`sum.golang.org`・`mirror.gcr.io`・`github.com`・`api.github.com`）は許可リストで絞られている。この範囲内なら`curl`・`wget`・`go get`などは確認なしに実行できる（askの対象から外れた理由はこれ）。リストに無い宛先・書き込み先は`sandbox_violations`として拒否される。そのときは、`.claude/rules/working-with-human.md` 2章の形（原因と、`.claude/settings.json` のどこに何を足すか）で**短く頼む**（許可を広げるかは人間が判断する）。落とし穴は`.claude/rules/testing.md`「Bashサンドボックスの落とし穴」参照

確認を求められた場合、無理に実行しようとしない。`.claude/settings.json`を変更したいときは、変更案を差分で示すにとどめること（人間が貼るだけで済む形にする）。

ビルドの自動フック（`PostToolUse`）が設定されている。`Edit`・`Write`・`MultiEdit`で`.go`・`go.mod`・`go.sum`を変えると`.claude/hooks/build.sh`が`qsoku build`を実行し、失敗すると理由がClaude Codeに返る。複数ファイルにまたがる編集の途中は、まだ書いていないファイルを参照して一時的に失敗することがある（`PLAN.md`「保留事項」参照）。

**crubeの配線**：`.mcp.json`に、crubeのMCPサーバーが1つある（`crube`。`crube mcp --allow-write`）。言語は、道具の引数`lang`（CLIは`--lang`）でいつも明示する。`Write`のあとには`.claude/hooks/crube-untracked.sh`が、説明の無いパスを言語ごとに知らせる（止めはしない）。詳細は`.claude/rules/crube-usage.md`。

This repository records its development with mtqg: run `mtqg context` at the start of a session, and see `.mtqg/SCHEMA.md` for the data format.
