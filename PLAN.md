# PLAN

mtqgの実装計画・進捗管理ドキュメント。実装が進むにつれて随時更新すること（特に「現在地」「保留事項」は、セッションをまたぐたびに参照・更新する）。

段階の理由は設計§12。段階3まではmtqg自身の経緯をこのファイルと`docs/design/`に残し、段階4からは`.mtqg/`に記録する。

## 開発の段階

| 段階 | すること | 区切り | mtqg自身の記録 |
|---|---|---|---|
| 1. コアとCLIを作る | ジャーナル層を先に作って固め、モデル層はCLIのコマンドと一緒に足していく。記録作成、表示、`context`、`status`、`--json`、シェル補完 | 完了で**v0.1** | 使わない（このファイル） |
| 2. サンプルPJで使う | 別のサンプルPJにmtqgを導入し、CLIだけで記録しながら開発する | | 使わない |
| 3. 問題を吸収する | 出た問題をCLIに反映する。2と3を繰り返す | 完了で**v0.2** | 使わない |
| 4. 外部ツール連携 | MCP・フック・VSCode拡張（設計§11）を、mtqgで記録しながら開発する | | **ここから使う**（形式0） |
| 5. 問題を吸収する | 4で出た問題を片付ける。4と5を繰り返す | 完了で**v1** | 使う |
| 6. v1を確定する | 4〜5の記録をAIが形式1に変換し、形式を1として確定する | | 使う（形式1） |
| 7. 移行 | このファイル等によるルール運用から完全に移行する | | 使う |

### 区切りの条件

| 区切り | 条件 |
|---|---|
| **v0.1** | コアとCLI（段階1の範囲）ができた |
| **v0.2** | サンプルPJを1つ最後までやり切り、その間に出た「CLIで直すもの」が片付いた |
| **v1** | 設計§11の機能をmtqgで記録しながら開発し、その間に出た問題が片付いた |

- v1確定前は、`.mtqg/version`と各行の`v`を`0`（形式が未確定）とする。形式を変えても`version`を上げず、過去の行の書き換え・破棄・変換を許す
- サンプルPJのデータは使い捨てにしてよい
- **v1確定時の変換**：段階4〜5でmtqg自身に記録したデータは捨てずに、`docs/reference/schema.md`（と`schema_ja.md`）をv1として確定させ、それを仕様としてAIが形式1へ変換する。`id`・`ts`・`author`は変えない。変換後、全行が警告なく読めること、件数と状態が一致することを確かめ、変換と`version`を`1`にする変更を1つのコミットにまとめる。これは一度きりの作業で、`mtqg upgrade`とは別

## 段階1のステップ

順番は **足場 → ジャーナル層 → モデル層とCLI** 。

- **ジャーナル層は先に作って固める。** 仕様（`docs/reference/schema.md`、`.claude/rules/journal-format.md`）がほぼ決まっていて使われ方に左右されず、ロックや並行書き込みのような難しいところを先に片付けられるため
- **モデル層は先に作らない。** 状態の組み立て・検証・`context`の中身などは、コマンドが何を必要とするかで形が決まる。CLIのコマンドを作るときに、そのコマンドに要る分だけ一緒に足していく。「コアを全部作ってからCLI」ではない（設計§10.7「使われ方が見えないまま作り込むと、要らない汎用性を作りがち」）


1. **Step 1: 足場固め**
   - `go.mod`（モジュールパス`github.com/amisonnet8/mtqg`）、`Makefile`、`.gitignore`、`schema.go`（`docs/reference/schema.md`をembed）、`cmd/mtqg/main.go`（空の入口）
   - `.golangci.yaml`と`trivy.yaml`は配置済み。`make check`・`make trivy`から使う（`golangci-lint run`、`trivy fs --config trivy.yaml .`）
   - `Makefile`のターゲット：`build`、`test`（e2e）、`check`（fmt・vet・lint・単体テスト）、`fmt`、`race`、`trivy`、`shellcheck`
   - `.gitignore`：ビルドした`mtqg`、`dist/`、`.claude/settings.local.json`。**`mtqg`はルート直下に限定して`/mtqg`と書く**（`mtqg`だけだと`cmd/mtqg/`まで無視され、`main.go`がコミットされない）。Windows向けの`/mtqg.exe`も入れる。public化で個人の設定が見えないよう、最初の`git add`より前に置く（2026-09-20、先に配置済み）
   - `README.md`・`README_ja.md`：**注意書きだけ**（未完成で、まだ使わないでほしい旨。「READMEとGitHubの看板」の「未完成の間の注意書き」）。看板としてのREADMEではない
   - `.github/workflows/`：3OSマトリクスで`make check`、`race`（ubuntu・macOS）、`shellcheck`（ubuntu）、`trivy`（ubuntu）。落とし穴は`.claude/rules/testing.md`。リポジトリはpublicなので、Actionsの分数は気にしなくてよい
   - **`Makefile`ができた時点で、`PostToolUse`フック（`.go`・`go.mod`・`go.sum`の編集後に`make build`）の設定を提案する**（「保留事項」参照）
2. **Step 2: ジャーナル層**（コアの下の層を先に固める。この時点ではモデル層・CLIのコマンドは作らない）
   - `.mtqg/`の探索（`-C`を含む）、`version`の確認、読み込み（壊れた行・衝突マーカーの警告、同一行の同一視）、追記（書き出し規則、`.mtqg/.local/`のロック、UUIDの生成）、書き直しの汎用操作（一時ファイルは`.mtqg/.local/tmp/`）
   - ロックの並行テスト（追記どうし、追記と書き直し）、`make race`
3. **Step 3: CLI順1** — `init`、`m add`、`t add`、`t done`、`t list`、`status`。モデル層はここから、各コマンドに要る分だけ足していく（Step 3〜9共通）。**これだけでGoogle Keepの代わりになる。ここから自分で使い始められる**
4. **Step 4: CLI順2** — `q add`（質問・回答）／`done`／`reopen`／`list`、`g add`／`list`、`show`、`log`。4種類が揃う
   - **Step 4.5: 5つ目の種類`bug`**（2026-09-21に挿入。Step 5〜9の番号は変えない）— `bug add`（不具合と返信）／`done`／`reopen`／`list`。qaと同じ形（親＋`re`を持つ返信）で、データ形式は`type`に`bug`を足すだけ。`--json`の形は外部との約束になるので、種類が5つ揃ってからStep 5に入る
5. **Step 5: CLI順3** — `context`、全コマンドの`--json`。AIに渡せる
6. **Step 6: CLI順4** — `edit`、`delete`、`undo`、`search`、`review`、`format`
7. **Step 7: CLI順5** — `archive`（`-n`を含む）
8. **Step 8: e2e・docsの例の確認** — 複数クローン・ブランチをまたぐ検証（`.claude/rules/testing.md`「mtqg固有の検証項目」）、`docs/reference/`の例の実測確認の仕組み。Step 3以降、できるところから並行して足してよい。**例の取得は、Step 3・4・4.5・5・6・7で同じ手作業（日時とIDを固定した記録を作る→本物のバイナリで動かす→文書の該当ブロックを差し替える）を6回繰り返した**（作業用のスクリプトはセッションの一時領域で、リポジトリには無い）。**完了（2026-09-21）：**フィクスチャを`e2e/testdata/examples/`に置き、文書の例をHTMLコメントの印で`Run`（時計を固定）と本物のバイナリに突き合わせる仕組みにした。`make docs-examples`が文書に書き戻す（`testing.md`「e2eとdocsの例の確認」）。一覧の未実施のe2eもすべて足した
9. **Step 9: シェル補完** — **実装と手元の検証が済んだ（2026-09-21。CIの確認待ち）。**動的：`mtqg completion <shell>`（bash・zsh・fish・PowerShell）が固定のスクリプトを出し、TABのたびに`mtqg candidates`が`args.go`の表から候補（コマンド・オプション・`--kind`の値・ID）を計算する。本物の4つのシェルで動かして確かめた（`e2e/completion_test.go`）

Step 3が動いた時点でサンプルPJ（段階2）を始められる。

**段階1の意図的なスコープ外（段階4以降）:** `mtqg mcp`、`mtqg hook`、`mtqg init --agent`、VSCode拡張、`mtqg upgrade`（形式2が出るまで作らない）、`docs/tour/`・`docs/examples/`、看板としてのREADME（注意書きだけのREADMEはStep 1で置く）、GitHub Releasesのバイナリ。

**段階1完了（v0.1）の判定:** `make check`・`make test`・`make race`が通る／GitHub Actionsの3OSマトリクスがgreen（Windowsでのロックと一時ファイルの置き換えを含む）／`go install`で入れたバイナリで`mtqg version`が意味のあるバージョンを出す／`docs/reference/`の例が実際の出力と一致している。

## 段階2：サンプルPJ

**題材を決定（2026-09-23、人間の判断）：qsoku——リポジトリ固有のコマンドの近道を`qsokufile`に書き、どこにいても`qsoku <名前>`で呼べるCLI。** 置き場所は`/home/vscode/qsoku`、設計メモは`/home/vscode/qsoku/qsoku-note.md`。

**選定の経緯：** 最初は日本の営業日計算（祝日対応）を選んだが（設計§12.3の基準に沿って提案・決定）、仕様がいったん決まるとフラグに従って日付をフィルタするだけになり、判断のほとんどが実装前の話し合いに前倒しになって「実装しながら迷いどころが出る」度合いが低いと人間が判断（2026-09-22〜23）。アルゴリズム視覚化ツール、Goコードの可視化ツールも検討したが、最終的に**qsoku**に決定。理由（設計メモに記載）：外部データへの依存が無い（amicalの弱点の裏返し）、`//`の置き換え規則・`cd`の持ち帰り方・`sh`固定の理由など、実装しながら決めた・直したことがすでにメモの時点で多く記録されている、シェル補完（mtqgのStep 9と比較材料になる。qsokuはPowerShell対象外、bash・zsh・fishのみ）。**「本当に便利な道具になりそうなので、記録は使い捨てにせず残す方向」**（設計メモ）。

**リポジトリは分ける。** このリポジトリ（mtqg本体）ではコードを書かない。qsokuのリポジトリでの開発は、このリポジトリの外（別セッション、`/home/vscode/qsoku`）で行われる。ここでの役割は2つ。

1. **qsokuのリポジトリの初期構成を作った（2026-09-23）。** モジュールパスは`github.com/amisonnet8/qsoku`。公開範囲はmtqg本体と同じ「公開の2段階」方針（最初からpublic、タグは打たない。未完成の間は注意書きだけのREADME・README_ja）。mtqgの入れ方は**人間が用意する**（devcontainerビルド後にこのリポジトリをclone。初期構成では入れていない）。報告の形式は設計§12.3の「CLIで直すもの」「11章で解くもの」の2分類。**人間が指定したツリー（`*`の付いた項目）に沿って、`CLAUDE.md`、`docs/design/`（設計メモを`note.md`として原文のまま移し、`README.md`・`history.md`を添えた）、`docs/reference/README.md`（仕様は未着手、置き場所の決まりだけ）、ルートの設定ファイル一式（`LICENSE`・`.gitattributes`・`.golangci.yaml`・`trivy.yaml`・`.gitignore`・注意書きREADME）、`.devcontainer/`（mtqgと同じ形、PowerShellの節は除く）、`.claude/`（`settings.json`と4つのrules）を作成。**`Makefile`・`go.mod`・`cmd/`・`internal/`・`e2e/`・CI・`.claude/hooks/`は意図的に作っていない**（qsokuのセッションで作る）。`git init`し、コミットのメールアドレスはこのリポジトリと同じnoreplyアドレスに設定、1コミットで作成（`6716c3a`。pushは人間）。**決定（この作業で確認済み）：qsoku側にPLAN.md相当の進捗管理の文書は置かない。現在地・次にやること・保留事項はqsoku自身のmtqgのtodo・memoに入れる**（設計§12.3の「AIエージェントにもCLIで記録させる」を、進捗管理そのものにも適用する形。理由と詳細はqsoku側の`docs/design/history.md`）。
2. **開発後の報告を受け取った（2026-09-23）。** qsokuは1日・9ステップで最後まで作り切られた（仕様執筆→qsokufileの解析→`//`置き換え→実行→管理用コマンド→シェル連携・補完→e2e→docsの実測→仕上げ）。出た問題は`docs/design/08-development.md`「12.3.1 qsokuからの報告」に、設計§12.3の2分類（CLIで直すもの3件／11章で解くもの3件）と「うまく機能したこと」でそのまま記録した（記録の内訳、記録ID、詳細はそちら）。**段階3（問題を吸収する）に着手し、完了した（下の「段階3：CLIで直すもの」の節）。** v0.2の区切り条件（設計§12.4「サンプルPJを1つ最後までやり切り、その間に出た『CLIで直すもの』が片付いた」）は**両方満たした（2026-09-24）**。11章で解くもの3件は、段階4（MCP・フック）に着手するかどうかの判断材料としてそのまま残す

## 開発ツール：MakeからQsokuへ（2026-09-23）

**決定：`Makefile`をやめ、mtqg自身の開発の近道を`qsokufile`（`qsoku`使用）に置き換えた。** 経緯：段階2のサンプルPJ「qsoku」がv0.1.1としてリリースされ（`github.com/amisonnet8/qsoku`）、qsoku自身の開発セッションに「make→qsokuの置き換えを試すならどのPJがよいか」を尋ねたところ、「qsoku自身のCIをqsokuに任せるのは、qsokuの不具合が自分自身のCIを誤って壊す循環リスクがあるため避け、開発が進んでいる別PJで試すのがよい」との回答を得た（qsoku側の判断はqsokuリポジトリのコミット`7c900db`に記録されている）。mtqgはこの「開発が進んでいる別PJ」に当たるため、Make→qsoku移行の実地検証をここで行った。詳細な経緯・技術確認・置き換えた対象の一覧は`docs/design/history.md`（2026-09-23の最後のエントリ）。

作業はブランチ`qsoku-build`で行い、問題があればすぐ戻せるようにした（人間の指示）。11個の`qsokufile`のエントリ（`build`・`fmt`・`vet`・`lint`・`unit`・`check`・`test`・`docs-examples`・`race`・`trivy`・`shellcheck`）はすべて手元で実行して確認済み。**CIも3OS全ジョブgreen（Windowsで`qsoku`が呼ぶ`sh`が見つかることを含む。PR #1、2026-09-23、人間が確認）。mainへマージ済み。**

## 段階3：CLIで直すもの（着手・完了。2026-09-23）

qsokuからの報告（`docs/design/08-development.md`「12.3.1」）の3件すべてに着手し、完了した。作業はブランチ`stage3-cli-fixes`。

1. **`mtqg <kind> --help`が種類別のヘルプを出さない。** `parseArgs`の分岐順を直し、`invocation.kindHelp`を足した。種類だけ決まって動詞が無いときの`-h`／`--help`は、その種類の動詞一覧（`commandsOf`）を出す。`docs/reference/cli.md`・`cli_ja.md`に`-h`／`--help`の3段階（全体／種類／コマンド）を先に書いてから実装した。
2. **`log`／`search`で回答・返信が暗くならない。** `model.State`に`Parent`（既存の非公開`parentOf`の公開ラッパー）を足し、`printRecordLines`が答え・返信のときは親の状態を見て暗くするようにした（`qa list`／`bug list`と同じ判断）。表示上の装飾なので仕様書の更新は不要と判断した。
3. **`review`・`status`が、同じ記録への並行した変更（ステータス変更＋edit）を検知しない。** 調査の結果、**今のイベント形式では原理的に判定できない**と判明（editイベントに「何を基に編集したか」の情報が一切ない）。人間に確認し、**データ形式に`basis`フィールドを足す方針**で進めた（2026-09-23、人間の判断）。`basis`（整数、`status`・`edit`のイベントに付く。省略可）は、書く人がそのイベントを書く直前に見ていた、その記録のイベント数（`create`を含む）。既存の`from`不一致検知（statusどうしの食い違い）はそのまま残し、`basis`不一致検知（種類をまたぐ食い違いも拾う）を追加した。Go関数名・`Summary`のフィールド名・`--json`の`concurrent_status_changes`キーは変えていない（cli-output.mdの「変えるのはフィールドを足すことだけ」を守るため）。仕様（`schema.md`・`schema_ja.md`・`cli.md`・`cli_ja.md`）を先に更新してから実装した。

**CIも3OS全ジョブgreen（PR #2、2026-09-24、人間が確認）。mainへマージ済み。**

**手元で確かめたこと：** `qsoku check`・`qsoku test`（e2e）・`qsoku race`が通る。`qsoku docs-examples`は冪等（見出しの文言変更のみ反映、他は差分なし）。**壊して確かめた**（mutation-checkスキル、9個の変異、すべて検出）：editのbasis不一致を見ない、statusのbasis不一致を見ない、fromの既存判定を壊す、`HasState()`でない記録を素通りする、`seen`を数え違える、`SetStatus`・`EditText`が`basis`を書かない、`append.go`が負の`basis`を受け付ける、`review`の表示がeditをstatusとして誤表示する。**1つ生き残ってからテストを足して直した**：statusイベント自身のbasis判定だけを外す変異が最初は生き残った（既存のテストはどれも「statusどうしの食い違い」か「editのbasis不一致」のどちらかで、statusの`from`は一致するのに`basis`だけが食い違う場面（editが先に起きたことを知らずに書かれたstatus変更）を確かめるテストが無かったため）。詳細は`.claude/rules/testing.md`「mtqg固有の検証項目」。

**実装しながら見つけて記録したこと：** `encoding/json/v2`の`omitempty`は数値の`0`を省かない（JSON側の「空」の定義のため）。`omitzero`を使う必要がある（`.claude/rules/journal-format.md`に追記）。

## 種類`rule`の追加（2026-09-25）

qsoku（段階2）とのやり取りの中で、人間とClaude Codeの対話から出た提案：「読めばそのまま従える決まり事」（例：「mtqgには日本語で登録する」）を残す場所が欲しい。人間との議論の末、6つ目の種類`rule`を足すことに決めた（`docs/design/history.md`2026-09-25の項に、向き・不向きの線引きの議論を含めて詳しく記録。別のAI（ChatGPT）にcontextの表示案をレビューさせ、その指摘も一部採用した）。作業はブランチ`rule-kind`。

- **形はmemoと同じ**（本文だけ、`word`なし、状態なし）。違うのは振る舞いの2点：①`archive`で移さない（glossaryと同じ、削除したときだけ移る）、②`context`で専用の区画「Rules」をAttentionの直後に置き、**予算に関わらず削らず、本文も100文字で切らない**（従うべき決まりが予算で消えたり途中で切れたりすると意味がないため）。`context`の案内文も、方針の置き場所を`Rules`に集約する形に書き換えた（`Respect what has been decided (answered questions, memos stating a policy)`→`Follow the rules listed under Rules` / `Respect answered questions`）
- 仕様（`schema.md`・`cli.md`と日本語版、`docs/design/03-data-model.md`§5.1）を先に更新してから、ジャーナル層→モデル層→CLI層の順に実装した
- `docs/reference/cli.md`・`cli_ja.md`に、Rules区画専用の`context`の例を1つ足した（`e2e/testdata/examples/rules`・`rules_ja`という専用の小さいフィクスチャから。共有フィクスチャ`parser`は、件数を固定した例が多数それに依存しているため広げなかった）
- テストも同じ理由で、大きな共有フィクスチャ（`contextFixture`・`archiveFixture`・`jsonFixture`）は広げず、rule専用の小さいテスト（`TestContextRules`・`TestArchiveTreatsRulesLikeGlossary`等）を足した

**手元で確かめたこと：** `qsoku check`・`qsoku test`（e2e、本物のシェルの補完も含む）・`qsoku race`が通る。`qsoku docs-examples`は冪等（手で書いた下書きと、実際に動かした出力の差は、100文字を超える本文が実際に`...`で切られなかったことを示す1点のみ）。**壊して確かめた**（mutation-checkスキル、6個の変異、すべて検出。1つ生き残ってからテストを直した詳細は`.claude/rules/testing.md`「mtqg固有の検証項目」）：`kindOf`からruleのケースを外す（質問扱いになる）、`archivable`がruleを移す、`context`の`Reduced`がRulesを削る、`context`がruleの本文を100文字で切る、`countArchived`がruleを数えない、journalの`validate`がruleを断る。

**CIも3OS全ジョブgreen（PR #3、2026-09-25、人間が確認）。mainへマージ済み。**

## 段階4a：`mtqg hook claude-code`・`mtqg init --agent claude-code`（2026-09-25）

人間の指示で段階4（外部ツール連携。設計§11）に着手。設計§11.6の順（指示ファイル→フック→MCP）に沿い、段階4を区切って進める。**今回（4a）は、mtqg自身での記録の開始、`mtqg hook claude-code`（`session-start`・`stop`）、`mtqg init --agent claude-code`まで。** MCP（設計§11.2）・VSCode拡張（設計§11.4）は次の区切りへ送った。作業はブランチ`stage4a-hooks`。

- **mtqg自身の開発過程を`.mtqg/`に記録する運用を始めた。** mainから`go install ./cmd/mtqg`した安定版バイナリを使う（開発中のビルド`./mtqg`とは分け、壊れた実装で自分の記録を壊さないため）。`.claude/rules/mtqg-usage.md`を新設し、`CLAUDE.md`の該当節を更新した
- **`mtqg hook <agent> <event>`**：`session-start`は`mtqg context`と同じ文章を出力し、セッションの開始時の状態（`HEAD`、`.mtqg/`を除く作業ツリーのダイジェスト）を`.mtqg/.local/sessions/<session-id>.json`に覚える。`stop`は、セッション開始以降に記録が無く・何かが変わっていて・まだ促していないときだけ、1度だけ`{"decision":"block","reason":"..."}`を出す。エージェント依存でない判定（`model.ShouldPrompt`）と、Claude Code固有のアダプタ（`internal/cli/hook_claude.go`）を分けた。**`internal/hook/`は作らなかった**：`session-start`の出力はCLIの層が持つ`context`の文章そのものだから（`.claude/rules/directory-structure.md`に理由を記録）
- **`mtqg init --agent claude-code [-n]`**：`.claude/settings.json`の`hooks`（`SessionStart`・`Stop`）と`env`（`MTQG_AUTHOR_KIND`・`MTQG_AUTHOR_NAME`）を配線し、`CLAUDE.md`に1行足す。既存の値は一切上書きしない。既存の`.mtqg/`は`--agent`付きならエラーにしない
- 仕様（`schema.md`・`cli.md`と日本語版）を先に更新してから、ジャーナル層→モデル層→CLI層の順に実装した。`docs/design/07-integrations.md`§11.3に実装ノートを追記（session状態の置き場所は実は2026-09-19に既に決めていたが、11.3の下書きが古いままだったのを実装時に見つけて直した、など。詳細はそちら）

**手元で確かめたこと：** `qsoku check`・`qsoku test`（e2e）・`qsoku race`・`qsoku shellcheck`が通る。`qsoku docs-examples`はこの区切りでは使わず、新しい例（`init --agent`・`-n`・`--json`）は手で書いてからe2eの`TestDocExamples`で実際の出力と一致することを確認した（`mtqg hook`はJSON標準入力が要るため、このドキュメント例の仕組み（`git ... | mtqg ...`しか対応しない）では動かせず、プレーンな説明文に留めた）。**壊して確かめた**（mutation-checkスキル、10個の変異、すべて検出）。1つ生き残ってからテストを足した詳細、および実装中に見つけた2つの不具合（`ShouldPrompt`の丸めの向き、`init --agent -n`が実際に書き込んでいた）は`.claude/rules/testing.md`「mtqg固有の検証項目」を参照。

**CIも3OS全ジョブgreen（PR #4、2026-09-25、人間が確認。mainへマージ済み、`b12183a`）。** 途中、`windows-latest`の`check`が`TestRewriteWhileGoroutinesAppend`（既知の間欠的フレーク、`testing.md`「証明にならないガード」参照）で1度落ちたが、このPRの変更とは無関係と確認のうえ再実行して通った。マージ前に、`docs/reference/`の`--json`の例（`init --agent --json`）でWindows固有の不具合を1件見つけて直した（`e2e/examples_test.go`のパス置き換えがJSONエスケープ後のバックスラッシュに対応していなかった。詳細は`.claude/rules/testing.md`「GitHub Actions CIの落とし穴」）。

**段階4aの実地配線・確認も完了した（2026-09-25）。** `mtqg init --agent claude-code`をこのリポジトリ自身に実行し配線（コミット`c31da37`）。`SessionStart`は次のセッションの開始で実地確認できた。`Stop`は判定ロジックの動作は手動シミュレーションで確認できたが、実際のセッションでの目視確認は、Claude Codeがフックへ渡す`session_id`がエージェント側から見えないため手段が無く打ち切った（詳細は`docs/design/07-integrations.md`§11.3「実地配線と確認」）。

## 段階4b：AIエージェント向けMCPサーバー（`mtqg mcp`）（2026-09-25〜）

人間の指示で段階4bに着手。設計§11.6の順（指示ファイル→フック→MCP）に沿い、段階4aの次としてMCP（設計§11.2）を実装する。**スコープ外**：段階4aで残った「11章で解くもの」2件（memoとbugの使い分けの一貫性、変異確認の機械化）、VSCode拡張（設計§11.4）、`delete`・`undo`・`archive`・`review`・`format`のMCP公開（破壊的・複雑な操作をAIの判断だけで実行させない）。作業はブランチ`stage4b-mcp`。

**人間と確認済みの決定**：
- **MCPプロトコル（JSON-RPC 2.0、stdio）は公式Go SDK `github.com/modelcontextprotocol/go-sdk`（Anthropic公式。ライセンスはMITからApache-2.0への移行中で、両方が混在。どちらもtrivy.yamlの許可リストに入る）を採用する。** CLAUDE.mdの依存ポリシー（標準ライブラリと`golang.org/x/`だけ）の**例外として人間が承認済み**。理由：①標準・`x/`に無い。自前でJSON-RPC/MCPプロトコルを実装すると、仕様の細部・将来の版変更への追従を自分で持ち続けることになる。**実際に`go get github.com/modelcontextprotocol/go-sdk@v1.8.0`を実行し、コードで使う分だけ`go mod tidy`で確定した依存**（事前の見積もりとは中身が少し違った。`go mod tidy`は実際にimportされるコードパスだけを見るため）：直接依存はSDK本体1つ、間接依続が7つ——`golang.org/x/`でないもの4つ（`google/jsonschema-go` MIT、`segmentio/encoding` MIT、`segmentio/asm` MIT、`yosida95/uritemplate/v3` BSD系）と`x/oauth2`・`x/sync`・`x/time`（すべてBSD-3-Clause）。**Trivy（`qsoku trivy`）は脆弱性0件。ライセンスは自動検出されなかったため、各モジュールのLICENSEファイルを手で確認し、すべて許可される種類（MIT・Apache-2.0・BSD）であることを確かめた（2026-09-25）**
- **`internal/mcp/`は作らず`internal/cli/`に置く。** MCPのハンドラが要るもの（エラー文言・記録のJSON・`context`の文章・本文の正規化・ジャーナルの開き方）はすべて既にCLIの層にある。プロトコル層はSDKが引き受けるので、mtqgに残るのは「引数の解釈・文言・出力の形」＝CLIの層の役目。段階4aで`internal/hook/`を作らなかった判断と同じ構図。`.golangci.yaml`の`depguard`で、ジャーナル層・モデル層からSDKへのimportを禁じて歯止めにする
- **公開ツールは記録作成中心に絞るが、`edit`も含める**（人間の要望）。`$EDITOR`は使わず新しい本文を引数で渡す。質問と回答、バグと返信は別ツールに分ける（CLIの「最初の語がIDらしいか」判定は使わない）
- 記録者：`author.kind`は常に`ai`、`author.name`は`initialize`の`clientInfo.name`（`MTQG_AUTHOR_*`やgitのuser.nameは見ない）
- 対象リポジトリ：新しい引数は作らず既存の`-C`を使う。起動時でなくツール呼び出しのたびに`.mtqg/`を探す
- 詳細な設計（ツール一覧18個、エラーの扱い、テスト方針、進め方の順序）はプランモードで作成した計画に記録済み

**実装した（2026-09-25）。** 文書を先に更新→依存の追加（Trivy確認済み）→CLIの層の下ごしらえ（`cleanText`の切り出し、`ctx.authorAs`、`reportOf`のエラーJSON共通化、`jsonSearchSummary`）→`internal/cli/mcp.go`・`mcp_tools.go`（18ツール）→`init --agent`の`.mcp.json`拡張→単体テスト（`mcp_test.go`）→e2e（`e2e/mcp_test.go`）→mutation-check、の順で進めた。手元の検証：`qsoku check`・`qsoku test`・`qsoku race`・`qsoku shellcheck`・`qsoku trivy`すべて通った。**壊して確かめた**（mutation-checkスキル、9個の変異、8個killed、1個は本当に同じ意味として残した。詳細は`.claude/rules/testing.md`「mtqg固有の検証項目」）。実装しながら見つけたテスト自体の不具合2件（ツール結果の`IsError`を確認せずデコードしていた箇所、`ts`が同じ秒になりうる`search`の順序テストのflakiness）も同ファイルに記録した。

**CIも3OS全ジョブgreen（PR #5、2026-09-25、人間が確認。mainへマージ済み、`4df2674`）。** 途中、`race (macos-latest)`が`TestRewriteWhileGoroutinesAppend`（既知の間欠的フレーク、`testing.md`「証明にならないガード」参照）で1度落ちたが、このPRが`internal/journal/`を一切変更していないことを確認のうえ再実行して通った。

**mtqg自身への実地配線・実機での動作確認とも完了した（2026-09-25）。** `mtqg init --agent claude-code`をこのリポジトリ自身に実行し`.mcp.json`を配線（コミット`2e68f2a`）。次のセッションで`SessionStart:resume`が発火し、`mcp__mtqg__*`（18個のツール）が実際にClaude Codeへ認識された。`memo_add`ツールを実際に呼び、記録者が接続したクライアント名（`ai`/`claude-code`）で正しく付くことも確認できた。

**qsokuの報告「11章で解くもの」の残り2件に着手・完了した（2026-09-25）。** 人間と方針を確認（`mtqg q` `f5d40bd4fe`）：①memoとbugの使い分けは文書・ルールの強化だけにする。②手作業の変異確認の機械化は、AST変異を自動生成するツールを`.claude/skills/`に作る。

1. **memo/bugの使い分け：** `.claude/rules/mtqg-usage.md`の`b add`行に判定基準（「本来動くべきものが動いていなかった」「仕様と実装がずれていた」はbug、単なる気づきはmemo。「直したから」は理由にならない）を明記し、MCPの`memo_add`・`bug_report`ツールの説明文にも同じ基準を（互いを参照する形で）追記した。フックでの能動的な促しは作らない（誤検知のリスクと、人間が確認済みの対策範囲を越えるため）。CLIの`--help`要約・`docs/reference/`は変えていない（使い方の指南であって仕様の契約ではないため、CLAUDE.md「ドキュメントの書き方」の線引きに従った）。
2. **手作業の変異確認の機械化：** `.claude/skills/mutation-check/gen-mutants/`（mtqg本体とは別のGoモジュール、標準ライブラリのみ）を新設した。`go/parser`でファイルを解析し、比較・論理・算術演算子の反転、真偽値リテラルの反転、先頭`!`の削除、整数リテラルの境界値（±1）という、構文だけで判定できる変異を自動で列挙し、1つずつ入れてテストコマンドを回し、`mutate.sh`と同じ語彙（killed/SURVIVED/not compiled）で報告する。仕様の意味を読まないと判定できない変異（`mutate.sh`が引き続き担当）は代替しない。`internal/cli/candidates.go`で動作確認：90変異中78 killed・6 not compiled・6 SURVIVED（うち1件は境界で結果が同じになる等価変異と確認）。詳細・使い方は`.claude/skills/mutation-check/SKILL.md`、`.claude/rules/testing.md`。

11章の外部ツール連携（設計§11）のうち残るのはVSCode拡張（設計§11.4、別リポジトリの方向）だけ。v1確定（設計§12.4）に進むかどうかは人間の判断。

## 現在地

**AIのルールをClaude Code・Codexで共通にした（2026-12-04、人間がルール・設定を共通化し、残りを追随させた）。** ルールの本体を`AGENTS.md`に移し、`CLAUDE.md`は`@AGENTS.md`を取り込んでClaude Codeだけのことを書く形にした。Skill`mutation-check`の本体を`.agents/skills/`に移し、`.claude/skills/mutation-check`はそこへのリンクにした。Codexの設定`.codex/`（`config.toml`・`hooks.json`・`rules/`）を足し、`.claude/hooks/`のスクリプトは`changed-paths.sh`を通して両方の入力を読む。追随として、`CLAUDE.md`・`.claude/skills/`を指していた古い参照（`testing.md`・`directory-structure.md`・`internal/journal/bench_test.go`のコメント・`postCreate.sh`のコメント）を直した。Goの動き・CI・`docs/`には影響が無かった。続けてCodexにPJの確認を頼み、その指摘から、Codexに当てはまらない記述（`crube-usage.md`・`mtqg-usage.md`・`testing.md`・`working-with-human.md`・`AGENTS.md`のフックの見分け方）と、文書とコードの食い違い3件（質問`74d6c6ca86`）を直した。調査中に見つけたbug`2c9fe811e1`（セッションの`started_at`がUTCでない）も直した。`~/.cache/go-build`に書けなかったのは、Codexを起動し直していなかったため（起動し直して解決）。SessionStartのフックが動かなかったのは、人間がSessionStartを信頼し漏らしていたため（不具合ではない）。信頼して起動し直したあと、Codexの配線（SessionStart・PostToolUse・記録者）が動くことをCodex自身が確かめた。Codexのサンドボックスでは空の`/tmp/.git`のため単体テストが5件落ちる（不具合ではない。memo`915386b452`）。

**Codex のフックと MCP の配線に対応（2026-12-03、了承 `50bb8ab2a9`）。** `mtqg hook codex session-start` と `stop` が既存のセッション判定を共有し、Codex の形式で context と記録の促しを返す。`mtqg init --agent codex` は既存の設定を保って `.codex/hooks.json` と `.codex/config.toml` に配線する。仕様は `docs/reference/cli.md`・`cli_ja.md` を先に更新した。**依存の例外として `github.com/BurntSushi/toml` v1.6.0（MIT）を足した（了承 `1cc5a34e43`）。** 理由：`.codex/config.toml` の既存の内容を壊さずに読み書きするため。標準ライブラリ・`golang.org/x/` に TOML が無く、自前で書くと正しさの確認が難しい。使うのは `internal/cli/agent_codex.go` だけで、追記の前後をパースして検証する。`.golangci.yaml` の `depguard` で、コアからの import を禁じた。

**fnazeをやめた（2026-12-03、人間がルール・設定を共通化し、残りを追随させた）。** コミットごとの説明（`.fnaze/changes/`）、`.githooks/pre-commit`、`fnaze-usage.md`、`.mcp.json`・`.claude/settings.json`のfnazeのMCPサーバー、`postCreate.sh`の`fnaze`の導入・`fnaze init`・`core.hooksPath`の設定・補完を廃止した。`qsoku shellcheck`の対象は追跡中の`*.sh`・`*.bash`だけに戻った。決まり事`5f5c2d9ec9`（道具の版を固定しない）からもfnazeを外した。Goのコード・CI・`docs/`には影響が無かった。以下の段落のfnazeに関する記述は、その時点の経緯として残す。

**crube v0.2.0に合わせ、crubeのMCPサーバーを1つにした（2026-11-13、人間がルール・設定を直し、残りを追随させた）。** 言語は道具の引数`lang`（CLIは`--lang`）でいつも明示し、`crube-ja`と`CRUBE_LANG`を使わない（`.mcp.json`・`.claude/settings.json`・`.claude/hooks/crube-untracked.sh`・`crube-usage.md`）。同時に、fnazeの`title`・`set`・`rm`はいつも`--`を付ける（`fnaze-usage.md`）、`TZ`を変えて流すテストは`GOFLAGS=-count=1`を付ける（`datetime.md`）、`spec.txt`に空白で挟んだ縦棒を書かない（mutation-checkのSKILL.md）が足された。追随として、CLAUDE.md・`directory-structure.md`の`crube status --require all`を`--lang en`・`--lang ja`の形にした。Goのコード・CI・`docs/`には影響が無かった。

**sairdからの改善案（人間が`/home/vscode/mtqg-improvements.md`に置いたもの）のうち、推奨案の3つを入れた（2026-11-12）。** 見え方の変更は質問`ae60b19c91`で了承を得てから、仕様（英日）→実装の順に進めた。①`context`の削る順序：Recent records 10→5、定義、最新の回答、Recent 5→3、古い質問・bug、Recent 3→0、最後にtodoを**新しい側から**削る（後ろに`(N newer; see mtqg todo list)`）。sairdの「次のtodoが隠れる」「Recent recordsが空になる」は、表示の不具合ではなく削る順序が原因だった（`16bf547`）。②`mtqg hook <agent> session-start --max-tokens N`（誤った値・`stop`への指定は終了コード2。`init --agent`が書くコマンドは今のまま）（`471b206`）。③`mtqg show <id>...`（渡した順、1度だけ、1つでも誤れば何も出さない。`--json`はIDが2つ以上なら`records`。MCPの`show`は1件のまま）（`a650a8d`）。それぞれ`spec.txt`に変異を足し、すべて検出。**採らなかった案**：todoの「作業中」の状態（多段階のステータスになり設計§2.7に反する）、記録どうしの参照（`refs`。記録を結び付ける機能を持たない方針、廃止した`at`と同じ理由）。mtqg-vscode（`c836aed`）は、`show`をIDを1つで呼び、`context --json`は`open_todos.total`だけを読むので、影響はない。

**srwr・bcuzをやめ、fnazeを入れた（2026-11-12、人間がルール・設定を共通化し、残りを追随させた）。** ファイルの変更は組み込みの`Edit`・`Write`に戻り（srwrの厳格モード・テープ`.srwr/`・Skill`commit-with-tape`を廃止）、Bashのコマンドは`bcuz`を通さない（`.bcuz/`・`require-bcuz.sh`・`qsoku hook`を廃止）。代わりに、コミットごとに変えたファイルの説明を英日でfnazeに書き（`.fnaze/changes/`）、`.githooks/pre-commit`が説明の無いコミットを止める（`.claude/rules/fnaze-usage.md`）。追随として、crubeの説明（`ci.yml`の`hook`ジョブ、`.gitattributes`の`merge=union`）を直し、拡張子の無い`.githooks/pre-commit`も`qsoku shellcheck`の対象に足した。CLAUDE.mdに「文書と今のコードが食い違うときはコードに従い、食い違いは最後の返答で挙げる」を足した（rule `c1545f6044`）。

**各PJ共通のルールに揃えた（2026-10-15、人間の依頼）。** 人間がルールを共通化し（bcuzで全コマンドを記録・srwrの厳格モード・道具は`@latest`・`documentation.md`・`working-with-human.md`・`datetime.md`など）、それに合わせて実装・文書・設定を追随させた。①golangci-lintを`@latest`にしたら、`internal/journal/find.go`の`.mtqg/`の探索がgosec G703で落ちたので、1階層ずつ`os.Root`で見る形に直した（`.mtqg`自体が外を指すリンクならエラー。bug `a322108cd4`、質問`cad1cae53f`）。②`docs/design/`を「今の設計」だけにした：`history.md`を廃止し、各章の日付つきの経緯・実装記録・廃止した設計（記録元ID、`<git-dir>/mtqg/`、`at`など）を今の設計に書き直し、戻すと再発する理由だけを残した（質問`d7513dd9a8`）。**このPLAN.mdの中の`docs/design/history.md`への参照は、廃止前のコミット`da1ada5`の版で読める**（`git show da1ada5:docs/design/history.md`）。③`working-with-human.md`4章に、mtqgでの対象と資料の置き場所（`q add`の本文）を書き足した。④CIの`shellcheck`ジョブで`qsoku hook`（bcuzを強制するフックの判定表）も回すようにした。⑤mutation-checkのSKILL.mdの例をbcuzの形に直した（gen-mutantsのビルド例がもともと動かなかったのも直した。bug `9f40ef5250`）。

**`v1.1.0`をpush・公開した（2026-09-28、人間の作業）。CI green。** 内容は`--at`廃止（下記段落）とSCHEMA.mdの鮮度マーカー（直後の段落）の2つ。ドキュメントの見直し中に`docs/design/03-data-model.md`§5.3の「SCHEMA.mdを書き換えるのはinitと形式を上げるときだけ」という記述が今回の変更で不正確になっていたのを追記で直し（コミット`49e5363`）、タグをそのコミットへ付け直してからpushした。**mtqg本体側は完了。** qsoku・mtqg-vscode側は、`go install github.com/amisonnet8/mtqg/cmd/mtqg@v1.1.0`への入れ替えと`mtqg upgrade`の実行を、各リポジトリの作業として案内する。

**SCHEMA.mdの鮮度マーカーを実装した（2026-09-28）。** 直前の`at`廃止（下記の段落）で`docs/reference/schema.md`の中身が変わったが、形式のバージョンは上げなかったため、既存リポジトリ（このリポジトリ自身も含む）の`.mtqg/SCHEMA.md`が古いまま取り残されると人間から指摘があった。原因は`mtqg upgrade`のSCHEMA.md書き換えが形式バージョンの上昇だけに連動していたこと。`.mtqg/version`自体を`X.Y.Z`にする案は、`readVersion`が全桁数字以外をハードエラーにするため退け（既存バイナリを壊す）、代わりに`docs/reference/schema.md`のソースに静的マーカー`<!-- schema as of mtqg 1.1.0 -->`（Versioning節末尾）を書き、`internal/journal/version.go`に手動管理の`journal.SchemaVersion`定数を置いて、両者の一致を**テストで機械的に確認する**設計にした（人間の提案：「schema.mdそのままでいい」「ビルドする時にschema.mdとコードの定数が一致しているかチェックする」）。`mtqg upgrade`は、形式が変わらなくてもSCHEMA.mdのマーカーが古ければSCHEMA.mdだけ書き直す（`.mtqg/version`には一切触れない）。実装・テスト・mutation-check（9個、7 killed・2 SURVIVED、どちらも等価変異と判断）まで完了、`qsoku check`・`test`・`race`・`docs-examples`すべてgreen。**このリポジトリ自身の`.mtqg/SCHEMA.md`も`mtqg upgrade`で最新化し、`docs/reference/schema.md`と完全一致することを確認済み。** 設計の詳細は`docs/design/cli.md`§11.4。人間の判断で`v1.1.0`タグに含めることになり（`--at`廃止と合わせて1つのリリースに）、上記のとおりpush・公開済み。

**`at`フィールドを廃止した（v1.1.0、2026-09-28）。** `v1.0.0`公開後、人間がmtqg-vscode（VSCode拡張）のUIで`--at`を実際に使う様子を見て、「位置に紐付ける」という発想自体がわかりにくく、コードが変わっていく以上あまり価値が無いと判断した。対応はmtqg本体（このセッション）とmtqg-vscode側（別セッション、UI削除・本文にファイル名を入力しやすくする機能の追加）の2つに分かれ、**ここではmtqg本体からの削除だけを行った。** `internal/journal`（`Event.At`・`At`構造体・`GitShortHead`）→`internal/model`（`Record.At`）→`internal/cli`（`at.go`丸ごと削除、`args.go`の6コマンドから`--at`除去、MCPの`replyInput`を`idTextInput`に統合）の順に実装し、関連テスト（削除5件・編集5件）に加えて、**過去に`at`付きで書かれた行が今後も警告なくパースでき、他のフィールドは正しく読めることを確認する後方互換の回帰テスト**を新設した。**形式のバージョンは1のまま変えていない**（`at`はもともと`omitempty`の任意フィールドで、書かなくなっても既存の読み手を誤読させないため。schema.md「Versioning」の規則どおり）。設計文書（`docs/design/`）は既存の`at`の説明を残したまま廃止の経緯を追記し（§5.5・`cli.md`§11.3）、参照文書（`docs/reference/`）・実例（`docs/examples/`）・README（英日とも）からは`at`関連の記述を完全に削除した。**既存の`journal.jsonl`にすでに書かれた`at`は書き換えない**（追記だけ・既存行は書き換えないという設計の芯どおり）。ただし`Event`の構造体から`At`フィールドが無くなったため、**生ファイルには`"at":{...}`が残る一方、mtqgの出力（`show --json`等）からは、過去の記録も含めて`at`が完全に見えなくなる**（実機で確認済み）。`qsoku check`・`test`・`race`すべてgreen。次はコミットして`v1.1.0`の注釈付きタグを打つ（push・確認は人間）。qsoku・mtqg-vscode側は別リポジトリの作業として、`go install ...@v1.1.0`への入れ替えを案内する。

**Step 8（正式公開）を完了した（2026-09-28）。`v1.0.0`の注釈付きタグを打ち、人間が`main`とタグをpush。CI・Releaseワークフローとも green、GitHub Releasesにバイナリが並び、pkg.go.devへの反映も確認済み。GitHubのDescription・Topicsも最終案どおり設定済み。** todo`f8188fa8b3`（v1確定、設計§12.4）を`t done`にした。**これでmtqg本体は「完成として公開」の段階に入った。** 残る作業はqsoku・mtqg-vscode側の対応（`go install github.com/amisonnet8/mtqg/cmd/mtqg@v1.0.0`で入れ替え→各リポジトリで`mtqg upgrade`を実行し`.mtqg/version`・`.mtqg/SCHEMA.md`をv1へ→変更をコミット）で、これは各リポジトリ自身の作業として案内する（このリポジトリの`.mtqg/`・`PLAN.md`には残らない）。人間から、mtqg-vscode拡張の公開はこの完了を待っていたと聞いている（上の段落「Step 4〜7」の続き）。

**Step 4〜7（GoReleaser・README用素材・看板のREADME・公開前の点検）を完了した（2026-09-28）。** Step 4：`.goreleaser.yaml`と`.github/workflows/release.yml`を追加（`cmd/mtqg`をlinux/darwin/windows×amd64/arm64向けにビルド、`v*`タグのpushでGitHub Releasesへ。`goreleaser check`・`release --snapshot --clean`で手元確認済み）。Step 5：`docs/assets/logo.svg`（`mtqg`の由来を4色チップで表現、`prefers-color-scheme`対応）と`docs/assets/demo.tape`/`demo.gif`（vhs v0.11.0で録画。`init`→`t add`→`q add`→回答→`q list`→`log`→`context`。`mtqg log`は人間の指摘で追加）。Step 6：看板の`README_ja.md`→`README.md`を作成（ロゴ・バッジ・Features・Demo・Install・Quick start・Learn more。出力例は`docs/examples/`の検証済みブロックと完全一致することをスクリプトで確認。対話形式ガイド（Gemini Notebook製、人間が用意したURL）へのリンクも追加）。`docs/design/README.md`の章立て表のファイル名リンク化も同時期に実施（人間の指摘）。Step 7：名前の同名チェックを再確認（下記「名前の同名チェックの再確認」）、`qsoku check`・`test`・`race`・`shellcheck`・`trivy`すべてgreen。GitHubのTopicsも最終確定（`mcp`・`claude-code`を追加、`vscode-extension`は見送り。下記「GitHubのTopics」）。**次はStep 8（`v1.0.0`タグ、push・CI確認は人間、pkg.go.devへの反映）。人間から、mtqg-vscode拡張の公開はこのv1作業待ちで、完了後すぐに公開予定と聞いている（2026-09-28）。Step 8を急ぐ理由がある。**

**`docs/tour/`を廃止し、`docs/examples/`に統合した（2026-09-28、人間の指摘：単体の文書としては小さすぎた）。** 直後の下の段落で新設した`tour.md`・`tour_ja.md`の内容（`init`から6種類すべて・`--at`・`log`まで）を、`examples.md`・`examples_ja.md`の冒頭の節（mtqgとは・始める・起きたことを書き留める・どこについて書いたかを示す・見て回る・ブランチ/マージ/AIエージェント）として統合し、そのあとに元からあった「小さなプロジェクト」「mtqg自身の開発」を続けた。見出しを9+2=11から8つに減らし、内容が薄い節を統合して読みやすくした。フィクスチャ`tour-at`・`tour-at_ja`は`at-demo`・`at-demo_ja`に改名（「tour」の呼び名が無くなったため）。`e2e/examples_test.go`の`documents`から`tour/tour.md`・`tour/tour_ja.md`のペアを外すだけで、(英語,日本語)ペアを一般化した実装はそのまま使えた。`docs/tour/`ディレクトリ自体を削除。

**`docs/tour/`・`docs/examples/`を新設した（2026-09-28、v1確定・公開に向けた作業のStep 3）。** `tour.md`・`tour_ja.md`は、何もないところから`mtqg init`し、6つの種類すべてと`--at`・`log`・`context`・ブランチ/マージ・AIエージェント連携に触れる歩いて回る入門。`examples.md`・`examples_ja.md`は、既存の`parser`・`parser_ja`フィクスチャを「実際に何日か使われたリポジトリ」として通しで読む例（`context`→`archive`→復元）と、mtqg自身の`.mtqg/`を実例として案内するプロース。実装面では、`e2e/examples_test.go`の`documents`を(英語,日本語)ペアのリストに一般化し、`docs/reference/`だけでなく`docs/`配下の任意のペアを対象にできるようにした（既存の`cli.md`/`cli_ja.md`は無変更で動作確認済み）。**教訓（`.claude/rules/testing.md`に記録済み）：** `repo=empty ids=any`で作った直後の記録を`t list`・`log`・`context`でそのまま見せると、日付が実行時の本物の時計由来で再現できない（`Journal.now`は本物の時計、`Env.Now`は表示の「今日」判定だけに効く）。避けるため、`add`はID出力止まりにするか、日付が固定されたフィクスチャ側の読み取りだけに絞った。`--at`の実演も同じ理由で、`at`付きの記録1件だけを持つ最小フィクスチャ（`tour-at`・`tour-at_ja`）を新設し、`show --json`で読むだけにした。

**v1確定（設計§12.4）に着手した（2026-09-28、人間の指示、todo`f8188fa8b3`）。第1段階：形式のバージョンを0から1に上げ、`mtqg upgrade`を実装した。** `.mtqg/version`・各行の`v`ともに、番号だけを0から1に上げる方式にした（当初案の「AIが記録を一括変換する」は、段階4〜5でフィールド・構造を一度も変えていなかったため不要と判断。質問`5e8500e6dc`・回答`1bc7ab51ff`）。すでに形式0で使っているリポジトリ（このリポジトリ・qsoku・mtqg-vscode）の移行手段として、新しく`mtqg upgrade [-n]`コマンドを実装した：`.mtqg/version`と`.mtqg/SCHEMA.md`の2ファイルだけを、`journal.jsonl`の書き直しと同じ一時ファイル経由の置き換えで書き、**`journal.jsonl`の行には一切触れない**（質問`424c090620`・回答`cf58edef78`）。既存の`v:0`の行は、そのまま`v:1`の行と同じ意味で読み続けられる。`docs/reference/schema.md`・`cli.md`（英日とも）、`docs/design/08-development.md`§12.4追記を更新し、実装・テスト・mutation-check（5個、すべて検出）まで完了。**このリポジトリ自身も`mtqg upgrade`で形式1に移行済み。** qsoku・mtqg-vscode側の移行は、`v1.0.0`のタグを機に行う（下記の「MCPのpath/line対応は……」の判断と足並みを揃える）。次にやること：`docs/reference/`・`.claude/rules/`・`CLAUDE.md`・`PLAN.md`の文書見直し（Step 2）、`docs/tour/`・`docs/examples/`の新設（Step 3）、GoReleaser（Step 4）、README（Step 5〜6）、公開前点検（Step 7）、タグ付け（Step 8）と続く。

**MCPのpath/line対応は、v1.0.0まで新しいタグを打たずに待ち、v1.0.0のタグを機にqsoku・mtqg-vscode側へ導入する（2026-09-28、人間の判断。質問`6c2c93083e`・回答`957beb0a57`）。** コミット`913f294`はpush済み・CI green（origin/mainと一致）だが、`v0.4.1`のような小刻みなタグは打たない。したがって、それまでは`go install .../mtqg@latest`・`@v0.4.0`のどちらでもこの変更は入らず、使うには`main`のHEADからのソースビルドが要る（このリポジトリ自身の自己記録用バイナリは`go install ./cmd/mtqg`で入れ替え済み）。着手待ちのtodo`f8188fa8b3`（v1確定）はそのまま開けておく——今回の判断は「タグ付けの順番」の確認であり、v1確定作業そのものの着手指示ではない

**MCPのadd系ツールに`--at`相当の位置情報を対応させた（2026-09-28）。** §11で見送っていたtodo`e07645f91a`への対応。人間から、対応するならv1確定の前に済ませたいという要望があり着手した。`memo_add`・`rule_add`・`todo_add`・`qa_ask`・`qa_answer`・`bug_report`・`bug_reply`・`glossary_define`に`path`・`line`フィールドを追加（CLIの`--at "path:line"`という1文字列ではなく、構造化されたJSON引数として別々のフィールドにした。人間に確認済み、質問`0c690d9b67`・回答`21f530ff5b`）。`edit`には追加しない（`at`は作成時点の事実で、以後更新されないため）。`line`を`path`無しで渡すと新しいエラー種別`bad_at`になる。実装・テスト・mutation-check・docs更新（英日）・実バイナリでの目視確認まで完了。設計判断の詳細は`docs/design/cli.md`§11.2

**段階4のVSCode拡張と段階5が完了した（2026-09-27、人間の報告）。** 段階5（「VSCode拡張対応→mtqgを使ってqsoku側で改修を行って出た問題を修正」、上の質問`08b09858fc`の回答）は、qsokuのWindows/PowerShell対応の作業中に出た問題を修正するもので、**修正はすべてVSCode拡張側（`/home/vscode/mtqg-vscode`）で完結し、mtqg本体への変更は無かった**。詳細（何が問題で、どう直したか）はmtqg-vscode側の`.mtqg/`にある（このリポジトリの`PLAN.md`・`.mtqg/`には残らない、上の「以降の進捗はmtqg-vscode側の`.mtqg/`で記録され」を参照）。ロードマップ上の残りは**v1確定**（設計§12.4）だけで、**方針としてはv1に進むが、今すぐではない（人間の回答、質問`c866d1c576`・回答`4af7d33896`）。タイミングは追って人間が指示する。着手の指示があるまで、v1確定の作業には入らない。**

**mtqg-vscode側から追加の依頼で、`log --json --events`が削除された記録も見せるようにした（2026-09-27）。** Memo画面を「消しても跡が残る」タイムライン（Slack・Discord風）にしたいが、`delete`は今まで`show`・`search`・すべての`list`・`--events`無しの`log`から完全に見えなくなっていた（`journal.jsonl`には残っているのに、読み取り側のどこからも辿れない）。人間に2点確認（質問`0f4644a1b4`・回答`e947630ab7`）：有効化は別フラグでなく`--events`に含める、削除された記録自身だけでなく親が削除されて隠れた回答・返信も`deleted:true`で含める。モデル層に`Every`・`Hidden`・`EveryBefore`・`ResolveAny`（可視性で絞らない`All`・`Before`・`Resolve`の対）を追加、`log --json --events`だけがそれらを使う（`--events`が無い、または`--json`が無い`log`は今まで通り）。`--before`も`--events`のときだけ削除された記録のIDを受け付ける（ページの末尾がそれになりうるため）。実装・テスト・mutation-check・docs更新（英日）まで完了（設計判断の詳細は`docs/design/cli.md`§11.1、mutation-checkの詳細は`.claude/rules/testing.md`）。mtqg-vscode側への回答は`/home/vscode/mtqg-cli-response-deleted.md`に書き出した。コミット`684c87d`。

**`v0.4.0`のタグを作成した（2026-09-27、コミット`684c87d`、人間の判断・指示）。** `v0.3.0`以降の変更（上記、下位互換）をまとめた区切り。**pushはまだしていない**（人間が行う）。

**`v0.3.0`のタグを作成し、push済み（2026-09-26、コミット`134142e`、人間の判断・指示。push自体は人間が行った）。** `v0.2.0`以降の変更（`$EDITOR`未設定時のnanoフォールバック、CIフレーク3件の修正、`--at`・`log --before`・`log --json --events`の3新機能。すべて下位互換）をまとめた区切り。タグの内容は`git tag -n999 v0.3.0`で見られる（release note風のannotated tag）。`go install .../mtqg@v0.3.0`が使える。

**初回リリース`v0.2.0`をタグ付け・push済み（2026-09-25）。** `go install github.com/amisonnet8/mtqg/cmd/mtqg@v0.2.0`でインストールでき、`mtqg version`が`v0.2.0`を正しく表示することを確認した（上の「公開の2段階」）。段階1（コア・CLI）・段階3（qsokuでのCLIで直すもの）・`rule`の追加・段階4a（フック）・4b（MCP）までの内容を含む。「公開中・未完成」の段階自体は変わらない（READMEは注意書きのまま）。qsoku側でも`go install .../mtqg@latest`でインストール・動作確認ができた（人間の報告、2026-09-26）。

**リリース前後に「様子見」で開いていたCIフレーク2件と、その調査中に見つけた同型の潜在リスク1件を、すべて調査・修正した（2026-09-26）。** インフラの偶発事象ではなく、テスト側の設計に原因があった：①`TestRewriteWhileGoroutinesAppend`（`internal/journal/rewrite_test.go`）が、追記側の決めた回数（4×30）に対し書き直し側の「3回以上」を事後に確かめるだけの古い形のままで、CIで3回flakeした（`only 1 rewrites ran while appending`。windows-latest・race macos-latest）。兄弟の`TestArchiveWhileGoroutinesAppend`が既に採っている「追記は書き直しが必要な回数を終えるまで続ける」形に直して解消。②`e2e/examples_test.go`の`copyOf`が、フィクスチャのgitリポジトリを`filepath.WalkDir`でコピーする際、gitが`.git/objects/`の中に作って消す一時ファイル（`maintenance.lock`）に競合してmacos-latestで1回落ちた。一覧に載ってから読むまでに消えたファイルは飛ばすようにし、決定的な回帰テスト（`TestCopyEntrySkipsVanishedFiles`・`TestCopyEntrySkipsFilesThatVanishAfterStat`）を追加、mutation-checkで両方killedを確認。③調査の過程で見つけた同型の潜在リスク`TestRewriteWhileProcessesAppend`（プロセス版）も、思ったより軽く直せると判り、当日中に修正した：`TestHelperProcess`の`append`モードに「`MTQG_COUNT`が0以下なら`kill`されるまで無限に書き続ける」を足し、書けた件数はプロセスに報告させず`journal.jsonl`から直接数える形にした。詳細は`.claude/rules/testing.md`（「並行テストには『証明にならない』ガードを入れる」「GitHub Actions CIの落とし穴」）。

**`$EDITOR`未設定時のnanoフォールバック（2026-09-26）。** `$EDITOR`が空（未設定・空白のみ）のとき、以前は止まっていたのを`nano`にフォールバックするよう変更（人間の指示によるtodo）。`docs/reference/cli.md`・`cli_ja.md`も更新、e2eは本物のバイナリを`nano`という名前でPATHに置いて本物のPATH解決で確認。

**段階4の最後の項目、VSCode拡張の着手が決まった（2026-09-26、人間の回答。質問`08b09858fc`）。** 順序は「VSCode拡張対応→mtqgを使ってqsoku側で改修を行って出た問題を修正（これを段階5とする）→v1確定」。設計§11.4（`docs/design/07-integrations.md`）に画面構成（ToDo・QA・Bugs・Rules・用語集の5画面＋Slack風メモのタイムライン、計6画面。2026-09-26に見直してBugs・Rulesを追加。下記）・実装方針（VSCodeのWebview、`--json`経由でコアとつながる、別リポジトリにする）まで書いてあるが、レイアウトの詳細は未定（設計「14章」）。**新しいリポジトリは`/home/vscode/mtqg-vscode`に作ることに決めた（このmtqgリポジトリの外。人間の指示、2026-09-26）。** 初期構成（環境のみ：`CLAUDE.md`・`.claude/`・`docs/design/`・`.devcontainer/`・`LICENSE`・`.gitattributes`・`trivy.yaml`・`.mtqg/`。`mtqg init --agent claude-code`で`.mcp.json`とCLAUDE.mdの配線も完了）を人間の指示メモに従って作り、コミット済み（`af21674`）。mtqgのrule 3件を人間名義で移植し、3つの質問（雛形の範囲・npm依存の線引き・rule移植）をq add→回答→doneまで記録した。拡張自身の雛形（`package.json`・`tsconfig.json`・`src/`・`qsokufile`）と`.github/workflows/`は、Node.jsが要るためmtqg-vscode側の次のtodoとして残した。**以降の進捗はmtqg-vscode側の`.mtqg/`で記録され、このPLAN.mdやこのリポジトリの`.mtqg/`には残らない。**

**人間から3件の指摘を受け、mtqg本体→mtqg-vscodeの順で見直した（2026-09-26）。** ①タグラインに`rule`を反映：`(m)emo & rules, (t)odo, (q)a & bugs, (g)lossary`（上の「READMEとGitHubの看板」）。②設計§11.4の画面構成が`bug`・`rule`追加後一度も更新されておらず両方とも抜けていたのを見直し、Bugs画面・Rules画面を足して6画面にした（`docs/design/07-integrations.md`§11.4「見直し」）。③devcontainer・CIの`qsoku`インストールを`@v0.1.1`固定から`@latest`に変更（qsokuの開発がまだ活発なため。mtqgの開発が一段落したら固定し直す）、あわせてmtqg本体のdevcontainerに`mtqg`自身のインストールと補完の登録を追加した。3点ともmtqg-vscode側に追随済み（コミット`dd69202`）。詳細は`docs/design/history.md`2026-09-26。

**mtqg-vscode側の実装計画中に見つかったCLIの不足3件を、すべて実装した（2026-09-26）。** mtqg-vscode側から依頼が届いた（`/home/vscode/01-vscode-extension.md`「mtqg本体への依頼」）：①記録作成時に位置（`at`：path・line）を渡す手段が無い、②`log`にページングの手段が無い、③`log --json`がイベント履歴を含まない。設計はCLAUDE.mdの禁止事項（成果物の位置の*追跡*）とは無関係（`at`は§5.5で承認済みの「書いた時点の事実」）と確認したうえで、実装方針3点を人間に確認（`AskUserQuestion`→`q add`）：`--at`は全ての作成コマンドに一律／`log`のページングはカーソル型`--before <id>`／イベント履歴は`--events`フラグで`log --json`に埋め込む。**3つとも実装・テスト・mutation-check・docs更新（英日）まで完了**（コミット`40e8f66`・`bf4545f`・`d7ccbae`）。設計判断の詳細は`docs/design/cli.md`§11。MCPのadd系ツールへの対応は見送り、追跡todoとして記録済み。mtqg-vscode側への回答は`/home/vscode/mtqg-cli-response.md`に書き出した（人間が向こうのコンテナへ運ぶ）。

**v0.2の区切り（設計§12.4）に達した（2026-09-24）：サンプルPJ（qsoku）を最後まで作り切り、そこで出た「CLIで直すもの」3件をすべて片付けた（上の「段階3：CLIで直すもの」の節、PR #2、CIの3OSがgreen、mainへマージ済み）。開発ツールもMakeからqsokuへ置き換え済み（上の節、PR #1、マージ済み）。段階1のステップもすべて終わっている。**

**種類`rule`を追加した（2026-09-25。上の「種類`rule`の追加」の節）。** qsoku・人間との対話から出た、v0.2区切り後の追加機能。PR #3、CIの3OS全ジョブgreen、mainへマージ済み。

**段階4a（`mtqg hook claude-code`・`mtqg init --agent claude-code`）を実装した（2026-09-25。上の「段階4a」の節）。** 手元の検証（`qsoku check`・`qsoku test`・`qsoku race`・`qsoku shellcheck`、mutation-check）に加え、CIも3OS全ジョブgreen（PR #4、mainへマージ済み）。

**このリポジトリ自身への実地配線も完了した（2026-09-25）。** 安定版バイナリで`mtqg init --agent claude-code -n`→差分を確認（`.claude/settings.json`の`env`とSessionStart／Stopフックの追加、`CLAUDE.md`末尾の1行）→人間の承認を得て本実行・コミット（`c31da37`。pushは人間）。既存の`permissions`・`PostToolUse`フックの中身は壊れておらず、キー順だけアルファベット順に変わった（設計文書に書いた想定どおり）。

**SessionStartは実地で確認できた（2026-09-25、次のセッションの開始時）。** `SessionStart:resume`フックが成功し、`mtqg context`の内容（Rules・Open todos・Open bugs・Recent records）がそのままセッションの冒頭に入った。記録者も、コマンドの前に明示せず`.claude/settings.json`の`env`だけで`ai`/`claude-code`になることを確認済み（前の区切りで確認済み）。

**Stopの実地確認は、ロジックの確認まではできたが、目視確認は手段が無く打ち切った（2026-09-25）。** 記録せずに応答を終える実験を複数回試み、その過程で判定の性質が2つ実地で分かった：①セッション開始より前からあった未コミットの変更は「セッション中の作業」としてカウントされない（`start`と`now`のGitStatusDigestが同じまま）。②既に変更済みのファイルへさらに追記しても`git status --porcelain`の行自体は変わらないため、StatusDigestも変わらない（ファイル単位の変更検出で、diffの中身までは見ない。いずれも設計どおりの挙動）。この2つを踏まえて条件を揃えたが、それでも会話上に促しは現れなかった。`.mtqg/.local/sessions/`のファイルから使われていそうなセッションIDを推測し、`mtqg hook claude-code stop`を手動でその入力で呼んだところ、`{"decision":"block","reason":...}`が正しく返り、**判定ロジック自体は動くことを確認できた**。ただし、**Claude Codeが実際にフックへ渡す`session_id`はエージェント側からは見えない**ため、その推測が実際のセッションのものだったかは確認できず（このシミュレーション自体が対象セッションの`prompted`をtrueにする副作用も持つ）、これ以上の目視確認の手段が無いと判断した。

**段階4b（`mtqg mcp`）を実装した（2026-09-25。上の「段階4b」の節）。** 人間の指示とプランモードでの合意を経て、公式SDKを依存ポリシーの例外として採用し、18ツールを`internal/cli/mcp.go`・`mcp_tools.go`に実装した。手元の検証（`qsoku check`・`qsoku test`・`qsoku race`・`qsoku shellcheck`・`qsoku trivy`、mutation-check）はすべて済んだ。**CIも3OS全ジョブgreen（PR #5、mainへマージ済み、`4df2674`）。**

**できたもの：**
- **仕様**（`docs/reference/cli.md`・`cli_ja.md`の「Shell completion」。実装より先に書いた）。`mtqg completion <shell>`（`bash`・`zsh`・`fish`・`powershell`。ほかは終了コード2）と、`mtqg candidates [--word=<打ちかけの語>] -- <語>...`。候補は1行1件（`値`、または`値<TAB>説明`）。`help`にも`--json`のコマンド一覧にも出る（隠しコマンドにしない）。
- **`internal/cli/candidates.go`**：語を寛容に歩き（`parseArgs`は使い回さない。誤りで止まるため）、位置から候補を決める。**文法を持たず、`args.go`の表を読む**。表に`ids`（`idsOpen`・`idsDone`・`idsAll`・`idsParents`）と`choices`のフィールドを足した。IDはモデル層から新しい順に。**何があっても終了コード0で、標準エラー出力に何も出さない**（`.mtqg/`が無い、形式が新しすぎる、衝突マーカー、読めない行）。説明は1行・60桁で切る（`--json`でも）。
- **`internal/cli/completion.go`と`completions/`**：4つのスクリプト（固定のテキスト。コマンドの一覧を持たない）を`embed`して出す。打ちかけの語は`--word=<語>`で渡す（空の引数を渡さない）。
- **環境**：`.devcontainer/postCreate.sh`にzsh・fish・PowerShell（Linux版のpwsh、Microsoftのaptリポジトリ）を足した。今のコンテナには同じコマンドで入れた（fish 3.6.0、pwsh 7.6.6）。`make shellcheck`が`.bash`も対象にする。

**Step 9で決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** ①動的（スクリプトに文法を焼き込まない）。②候補を出すコマンドは公開（`candidates`）。③4つのシェル（最初はbash・zsh・fishの3つを推奨したが、人間の判断でPowerShellも入れ、テストは手元のLinux版pwshで動かす）。④コマンド・オプション・`--kind`の値に加えてIDまで補完する。実装前に決めたこと：1文字の短縮形は候補に出さない、`todo add`などの本文と用語は補完しない、`--kind=todo`の形は補完しない（`--kind <TAB>`）、10桁が重なるIDは完全なIDで出す、打ちかけの語は`--word=`で渡す。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`（`-tags e2e`も）とテストのコンパイルが通る（**実行はCI**）。**本物のシェルで動かして確かめた**：bash（`COMP_WORDS`を組んで`_mtqg`）、fish（`complete -C`）、PowerShell（`TabExpansion2`。引用符つきの`-C`、行の途中でのTAB、`$LASTEXITCODE`が変わらないことも）、zsh（`_mtqg`を直接。補完のしくみ自体は端末が要るので動かしていない）。壊して確かめた（すべて検出）：候補の絞り込み・並び・10桁の扱い・オプションの表との一致・警告を出す・スクリプトの語の渡し方（4つとも）など（`testing.md`）。1件だけ生き残った：fishの`"--word=$cur"`の引用符を外しても、fish 3.6では通る（残した）。`make docs-examples`は冪等（例は30個ずつ、英日同数）。

**実際のシェルで動かして見つけた不具合（直した）：**fishのスクリプトで、語が0個のとき`printf '%s\n' $words`が空行を1つ出し、空の語が1つ渡って「未知のコマンド」になり、`mtqg t<TAB>`が何も出さなかった。

**CIで確かめられたこと：** 3OSのCIがgreen（人間が確認）。**分からないこと：**どのシェルのe2eが実際に動き、どれがskipされたか（CIは`go test -v`ではないので、skipは見えない。見たくなったら`-run 'TestCompletionIn' -v`を足したジョブで確かめる）。**確かめられないこと：**対話のシェルでの実際のTAB（bashが`=`で語を切ること、zshの補完のしくみ自体、fish 4系、PowerShell 5.1の引数の渡し方）。

**段階1完了（v0.1）の判定の進み具合：** `make check`・`make test`・`make race`は通る（手元）／**3OSのCIがgreen：確認済み（2026-09-21、人間）**／`go build`のバイナリの`mtqg version`は`v0.0.0-<コミット時刻>-<ハッシュ>+dirty`の疑似バージョンを出す。**`go install ...@タグ`で意味のあるバージョンが出るかは、タグを打つまで確かめられない**（`@main`で試すこともできるが、プロキシにコミットが記録されるので、人間の判断を待つ）／`docs/reference/`の例は実際の出力と一致している（30個、`make docs-examples`が冪等）。**判定の4項目のうち、`go install`の1つだけが未確認。**

**v0.1のタグは打たない（人間の判断、2026-09-21）。** 「公開の2段階」の決まり（v0.1まではタグを打たない。タグはプロキシに残り、後から消せない）のまま、リポジトリは「公開中・未完成」の段階に留まる。看板のREADMEと`docs/tour/`・`docs/examples/`は作らない。したがって、判定の残り1項目（`go install ...@タグ`で意味のあるバージョンが出るか）は、タグを打つ日まで確かめない。

**Step 9に含めなかったもの：** 用語（`g add <TAB>`）・`archive`の期間・`search`の語・`--limit`の値の補完、`docs/tour/`・`docs/examples/`、看板としてのREADME（実装完了後）。

**Skillを作った（人間の判断。Step 9の提案から）：** `.claude/skills/mutation-check/`。「壊して確かめる」（変異を入れて、テストが落ちるかを見て、戻す）を、Step 7・8・9で毎回その場のシェル関数で書いていたので固定した。`mutate.sh`が、ファイルを退避し、文字列を置き換え、テストを走らせ、killed／SURVIVED／コンパイルできない、を言って、**どう終わっても元に戻す**。`SKILL.md`に、変異の一覧の書き方と、生き残った変異の読み方（変異が何も変えていない／テストが足りない／本当に同じ意味）を書いた。`mutate.sh`は、killed・生き残り・コンパイルできない・文字列が無い・変異前にテストが落ちている・使い方の誤り、の6つの終わり方と、SIGTERMで中断しても元に戻り一時ファイルが残らないことを、実際に動かして確かめた（`make shellcheck`の対象）。

**（前の状態）** **段階1 Step 8（e2eとdocsの例の確認）：完了（2026-09-21、CIの3OSがgreen。人間が確認）。次はStep 9（シェル補完）。** これで段階1は、シェル補完を除いて終わった。

**できたもの：**
- **docsの例の確認**（`e2e/examples_test.go`）。`docs/reference/cli.md`・`cli_ja.md`の`$`で始まるコードブロックは、直前のHTMLコメント`<!-- mtqg:example repo=parser -->`の指定で、`e2e/testdata/examples/`のフィクスチャ（`parser`・`parser_ja`・`years`・`ambiguous`・`refuse`・`broken`。`none`・`empty`は特別）から作ったリポジトリのコピーで動かし、出力を文書と比べる。**`Run`を直接、`Env.Now`（2026-09-21 12:00 UTC）と`Env.Location`を固定して呼ぶ**（時計の裏口を製品に作らない）。`binary`の印のブロック（`archive`・`format`）は、本物のバイナリでも同じ出力になることを確かめる。`make docs-examples`が実際の出力を文書に書き戻す（**例は手で書かない**）。例が28個（うち1つは`skip=`）、英語版・日本語版とも。取りこぼしを止めるテスト（印なし、理由なしの`skip=`、フィクスチャの言語違い、2言語で例の数が違う）。
- **e2eの残り**（`.claude/rules/testing.md`の一覧はすべてe2eにある）：`boundaries_test.go`（衝突マーカー、知らない`version`、`.local/`を消した後、submoduleと既存`.mtqg/`への`init`）、`lock_unix_test.go`（worktreeとシンボリックリンクのロック。**LinuxとmacOSだけ**）、`records_test.go`（曖昧なID、種類の取り違え、`edit`・`delete`・`search`）。

**Step 8で決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** ①`Run`を時計を固定して直接呼ぶ（`MTQG_NOW`は作らない）。②印はフェンスの直前のHTMLコメント。③今ある例は、1つの整合したフィクスチャから作り直して差分を確認する。④e2eは一覧の未実施をすべて足す。**`testscript`は要らないと結論した**（未確認事項4）。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`（`-tags e2e`）とテストのコンパイルが通る（**実行はCI**）。仕組みを壊して確かめた（すべてテストが検出）：例を1文字変える、印を外す、理由のない`skip=`、`ids=any`を外す、英語版が日本語のフィクスチャを使う、残った印、本物のバイナリの出力を変える。`make docs-examples`を続けて2回実行しても差分が出ない。新しいe2eは、製品側を壊して確かめた（すべてe2eが検出）：追記が衝突マーカーを無視する、新しい形式を受け入れる、`.local/`を作り直さない、ロックが待たない、曖昧な前方一致が最初の1件を選ぶ、質問を消しても回答が残る、3桁のIDを受け入れる。

**作り直しで見えたこと：** 例は28個（うち1つは`skip=`で、`mtqg version`）。食い違っていたのは、英語版が1つのブロック（`todo list`の2つの例。Step 3のフィクスチャのまま「3 open」だったが、同じ文書の`status`は5）、日本語版が2つのブロック（同じ例と、`undo`の拒否の例のID。英語版と別の値）だけで、残りは最初から実際の出力と一致していた。実装の不具合は見つからなかった。

**CIで見つかったこと：** 最初のpushで、例の確認のうち`path=`を使う4つ（`init`と`No .mtqg/ found`の例、英日）がmacOSとWindowsだけで落ちた。mtqgはリンクと短縮名を解決したパス（`/private/var`、Windowsの長い名前）を出すのに、例を動かす一時ディレクトリを解決していなかった。`EvalSymlinks`で解決して直り、CIの3OSがgreenになった（`testing.md`。手元では`TMPDIR`をリンクにすると再現する）。**CIで確かめられたこと：** 例の確認（`git show HEAD`の出力、`format`が相対パスのファイルを読むこと、`.git`の読み取り専用のファイルを含むコピー）と新しいe2eが、Windows・macOSで通る。**確かめられないこと：** `lock_unix_test.go`はWindowsでは走らない（ジャーナル層のテストが担当）。

**Step 8に含めなかったもの：** シェル補完（Step 9）、`docs/tour/`・`docs/examples/`（実装完了後）、`schema.md`の例（コマンドの出力ではないので対象外）。

**提案（作っていない）：** 「例のブロックを足すときは、印を付けて`make docs-examples`」という手順は`.claude/rules/testing.md`に書いた。Skillにするほどの繰り返しではない。

**（前の状態）** **段階1 Step 7（`archive`）：完了（2026-09-21、CIの3OSがgreen。人間が確認。Step 5・6の分も同時に確認済み）。次はStep 8（e2eとdocsの例の仕組み）。** これで**段階1のコマンドはすべてそろった**（残りはStep 8の検証の仕組みとStep 9のシェル補完）。

**できたもの：** ジャーナル層の`Archive`（アーカイブへ追記して`fsync`→`journal.jsonl`を置き換え。移す行＋残す行が読んだ行と合わなければ何も書かない。`Rewrite`と読み込み・置き換えを共有）。モデル層の`ArchiveTargets`（項目＝記録＋従う回答・返信。最後のイベントで期間を判定）。CLIの`archive`（範囲の解釈`parseRange`、`-n`／`--dry-run`、`--json`は件数だけ、記録者は要らない）。未実装のコマンドが無くなったので、`not_available`のテストは`withUnbuiltCommand`（テストの中で仮のコマンドを足す）に直した（e2eは該当のケースを外した）。

**Step 7で決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** ①削除した記録は種類も状態も問わず対象。②質問・バグの「最後のイベント」は回答・返信（削除したものを含む）まで含めたスレッド全体。③親のない回答・返信はmemoと同じ1項目。④`--json`は件数だけ。実装前に決めたこと：`Archived:`に回答・返信の件数を足す、`-n`は1行目に`(dry run)`、何も移さないときは`Archived: nothing`でファイルを作らない、順序は「アーカイブへ追記して`fsync`→`journal.jsonl`を置き換え」、`create`の無い`id`のイベントは移さず残す。実装中に決めたこと：JSONに`lines`（移した行数）は入れない（dry runでは生の行数が取れず、`records`で足りる）。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`（`-tags e2e`も）とテストのコンパイルが通る（**実行はCI**）。壊して確かめた変異（すべてテストが検出。1つだけ最初は生き残り、`from`がゼロ時刻の場合のテストを足した）：順序を逆にする、ロックを外す、行数の検査を外す、何も移さなくても`archive/`を作る、改行を足さない、glossaryを移す、未完了を移す、回答を親と移さない・回答の日付を見ない、削除を移さない、終了日を含めない・開始日を含めない、UTCで判定する、`-n`が書く、読めなかった行も移す、記録者を要る、範囲の誤りを通す。`cli.md`・`cli_ja.md`の`archive`の例は、**日時とIDを固定した記録（2024・2025年）を本物のバイナリで動かした実際の出力**（英語版は中身も英語、日本語版は日本語）。

**実装して見えたことと、直したこと：** ①**別々のブランチが隣り合う行をそれぞれアーカイブしてマージすると、unionマージは両方の行を`journal.jsonl`に戻す**（アーカイブのファイルにも残る。もう一度アーカイブすれば片付く）。設計§9.1の「割り切っていること」と同じ仕組みで、e2eで実際に確かめた。行が離れていれば戻らない。仕様（`schema.md`）に1文足した。②並行テストの「証明にならない」ガードが、実行時間を縮めたら間欠的に発火した（追記を決めた回数で止めていたため）。追記を「アーカイブが必要な回数を終えるまで続ける」形にして直した（`testing.md`）。

**Step 7に含めなかったもの：** docsの例の確認の仕組み化（Step 8。**同じ手作業が今回で6回目**）、シェル補完（Step 9）、`unarchive`（作らない・設計§9.1）。

**CIで確かめられたこと（Step 5〜7）：** Windows・macOSでの`archive/`の作成と追記、`journal.jsonl`の置き換え、`context`・`edit`・`undo`・`review`など新しいコマンドの動き、`MTQG_TTY`からの`tty`（e2e）。**CIで確かめられないこと：** Windowsの色と端末の幅（変わらず）。デバイス番号からの`tty`（CIには端末が無い）。書き込み失敗で順序を確かめるテストは、Windowsとrootではskipされる。

**（前の状態）** **段階1 Step 6（`edit`・`delete`・`undo`・`search`・`review`・`format`、`tty`）：実装と手元の検証が済んだ（2026-09-21）。CIの3OSの確認待ち（人間がpushして確認。Step 5の分も未確認）。次はStep 7（`archive`）。** これで、記録を書く・読む・直す・消す・取り消す・探す・食い違いを見る、が一通りそろった。

**できたもの：** `tty`（端末のデバイス番号か`MTQG_TTY`のsha256の先頭8桁。`Env.TTY`と`tty_unix.go`／`tty_windows.go`）。`edit`（今の本文を入れて`$EDITOR`が開く。同じ本文なら`Unchanged:`）、`delete`（一緒に隠れた回答・返信の件数と記録者を言う）、`$EDITOR`は書く本文が無いときすべて（`q add <id>`・`b add <id>`・`g add <word>`）で開く。`undo`（モデル層の`UndoTarget`・`Orphaned`・`CanUndo`。CLIは`Rewrite`の中で行を返すか、断って何も書かない）。`search`（`Search`。`log`と同じ行）。`format`（`.mtqg/`を要らない。順序はモデル層の`EventOrder`と共有。diffの文脈行は表に出さない）。`review`（`ConcurrentStatusChanges`・`UnattachedReplies`）。`status`の`Conflicts`の行、`context`のAttentionの並行した状態変更、`show`の`re`の文言（`to bug <id>`と言い切らない）。

**Step 6で決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** ①種類をまたぐ`re`の行は**案C**。②`$EDITOR`は**書く本文が無いときすべて**で開く。③`undo`が断るのは**`create`を消すと他のイベントが記録なしで残るときだけ**。④`tty`は**端末のデバイス番号のハッシュ、`MTQG_TTY`を今入れる**。実装前に決めたこと：`undo`の「最後の行」は`ts`が最後、同じ秒ならファイルで最後（`id`はランダム）。並行した状態変更は、その時点の状態と`from`の比較（同じ`from`が2つ、では`open→done→open→done`を誤検出する）。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`（`-tags e2e`も）とテストのコンパイルが通る（**実行はCI**）。壊して確かめた変異（すべてテストが検出）：`edit`が`word`・状態も書く、同じ本文でも書く、`delete`が回答の件数を言わない、`undo`が端末・記録者を見ない、宙に浮く判定をしない、同じ秒を`id`で決める、時刻でなくファイルの位置だけで選ぶ、同じ内容の行を1つしか消さない、`search`が大小を区別する・用語を見ない、`format`が時刻順に並べない・`-`の行に印を付けない・文脈行を出す、並行した状態変更が「同じ`from`」で判定する・判定しない、`status`・`context`が`Conflicts`を出さない、`UnattachedReplies`が全部の返信を返す。`cli.md`・`cli_ja.md`の`status`・`log`・`search`・`review`・`context`・`format`・`edit`／`delete`・`undo`の例は、**日時とIDを固定したフィクスチャ（並行した状態変更と、親のない返信を入れたもの）を本物のバイナリで動かした実際の出力**（英語版は中身も英語、日本語版は日本語。`undo`の例だけは、`init`しただけの小さなリポジトリで取った）。

**実装して見えたことと、直したこと：** ①`git show`の出力を`format`に渡すと、diffの文脈行（変更していない行）まで表に出て、そのコミットで書かれていない行が混ざった。**直した：**文脈行は表に出さず、状態変更・削除の本文を補うだけにした（仕様が先）。②`undo`の例をフィクスチャで取ると、フィクスチャにある今日の未来の時刻の行が「最新」になり、別の行が消えた。これは`ts`で選ぶ以上の事実でもあるので、**仕様に1文足した**（進んだ時計で書かれた行は、時刻が追いつくまで最新）。例は小さなリポジトリで取り直した。③`show`の文言が、`re`が質問を指す返信を`to bug <id>`と言っていた欠陥（Step 4.5から）は、案Cとして直した。④「まだ作っていないコマンド」のテストが`undo`を使っていて、作ったら3か所が落ちた。今は`archive`を使っている（Step 7で未実装のコマンドが無くなる。`testing.md`）。

**Step 6に含めなかったもの：** `archive`（Step 7）、docsの例の確認の仕組み化（Step 8。**今回で同じ手作業が5回目**）、シェル補完（Step 9）、並行した**回答**の検出と`search`の絞り込み（サンプルPJで判断）。

**CIで確かめられないこと：** Windowsの色と端末の幅（変わらず）。デバイス番号からの`tty`は、CIには端末が無いので確かめられない（手元のptyでは、`script`で実行して`tty`が付くことと、パイプ越しでは付かないことを確かめた）。`MTQG_TTY`からの`tty`は、e2eが3OSで確かめる。

**（前の状態）段階1 Step 5（`context`と全コマンドの`--json`）：実装と手元の検証が済んだ（2026-09-21）。CIの3OSの確認待ち（人間がpushして確認）。** これで**AIに渡せる**：`mtqg context`をセッションの始めに読ませ、`--json`で拡張やスクリプトがつながる。サンプルPJ（段階2）でAIにも使わせられる。

**できたもの：** `--json`（実装済みの全コマンド。`internal/cli/json.go`に形を1か所）と、エラー・警告の報告（`report.go`。人間向けの文言とJSONの`kind`を1か所で作る。`describe`を`reportOf`に一般化し、既存の文言は変えていない）。`context`：ジャーナル層に`GitBranch`（`git branch --show-current`）、モデル層に`context.go`（中身と削る順序：`Context`・`Steps`・`Reduced(n)`）、CLIに`context.go`（文章にする、文字数からの見積もり、収まる最小の削りを二分探索）。`--max-tokens`（既定2000、`0`で上限なし）。`help --json`は、まだ作っていないコマンドも`available:false`で返す（Step 9のシェル補完の土台）。

**Step 5で決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** `--json`は常にJSONオブジェクト1つ（最初のフィールドは`command`）。エラーと警告も、標準エラー出力に1行のJSON（`kind`で機械が見分ける）。`context`の分量は文字数からの近似（ASCII 4文字＝1トークン、ほかは1文字＝1トークン）で、近似であることを仕様に明記。削る順序は仕様で固定。ブランチ名は`git branch --show-current`。下書きの`(mtqg review)`は`(see mtqg glossary list)`にした（`review`はStep 6）。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`とテストのコンパイルが通る（**実行はCI**）。`--json`の4つの変異（本文を`sanitize`する、IDを短縮する、エラーを標準出力へ、UTCでなくする）と、`context`の変異（todoを新しい順に削る、定義より先に質問を削る、予算を無視する、完了したtodoが混ざる、下限を外す・変える、bugだけ下限を外す）を、テストが検出した（完了したtodoと、bugだけ下限を外す変異は、最初はテストが検出できなかったので、フィクスチャとテストを足した）。`cli.md`・`cli_ja.md`の`--json`と`context`の例は、**日時とIDを固定した記録を本物のバイナリで動かした実際の出力**（英語版は中身も英語、日本語版は日本語）。

**実装して見えたことと、直したこと：** 仕様どおりの削る順序では、質問とbugをすべて削ってから初めてtodoを削るので、todoが多いと質問が1件も見えなくなった。**直した（人間の決定）：最新の3件の質問と3件のbugは、予算に収まらなくても最後まで削らない。** それより古い質問・bugを（2つの区画をあわせて）古い順に削り、そのあとでtodoをなくなるまで削る。元の順序は3つのAI（Copilot、Gemini、ChatGPT）に尋ねて決めたもので、今回の問題も同じ3つに尋ね、3つとも「下限を持たせる」を選んだ（交互に削る案は採らなかった。`docs/design/history.md`）。下限の3件が妥当かは、サンプルPJで判断する。

**Step 5に含めなかったもの：** `review`と、`status`・`context`の「並行した状態変更」（Step 6）、`edit`・`delete`・`undo`・`search`・`format`（Step 6）、`archive`（Step 7）、シェル補完（Step 9）。種類をまたぐ`re`の行の読み方（A・B・C）はStep 6の`review`で決める（今は今の振る舞いのまま`--json`に出る）。

**CIで確かめられないこと：** Windowsの色と端末の幅（変わらず）。`context`のブランチ名は、e2eが本物のgitで確かめる（3OSで初めて動く）。

**（前の状態）段階1 Step 4.5（5つ目の種類`bug`）：完了（2026-09-21、CIの3OSがgreen。人間が確認）。次はStep 5（`context`と全コマンドの`--json`）。** ユーザーの決定で`bug`を足した（サブコマンド`bug`、1文字`b`。qaと同じ形で、`type`に`bug`を足すだけ。返信の`re`はbugだけを指す）。`bug add`（不具合と返信）・`list`・`done`・`reopen`、`show`・`log --kind bug`・`status`の`Open bugs`の行。5種類（memo・todo・qa・bug・glossary）が揃った。

**決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** 返信の呼び名は`reply`（`show`・`log`の種類の列は memo / todo / question / answer / bug / reply / glossary）。Step 4.5として独立させ、CIを通してからStep 5に入る。仕様書でのbugは「不具合そのもの」（不具合の報告と、そのやり取り。`done`は、直った／もう追わない）。**名前は`mtqg`のまま**（設計§3の「要判断」を「改名しない」と決定）。課題管理への線引きは設計§2.7に足した：bugはqaと同じ形（親＋返信、open/doneだけ）に留め、重要度・担当者・再現手順・影響バージョンの欄は持たない。

**できたもの：** ジャーナル層に`TypeBug`（`append.go`の許可リストを含む）。モデル層は、qaとbugを1つの「親と返信」の形にまとめた：`Parents(typ)`・`Replies(parentID)`・`HasParent`・`ParentKind`・`ReplyKind`・`ParentCreate`・`ReplyCreate`・`CanHaveReplies`・`IsReply`・`NoRepliesError`。**返信は親と同じ`type`を持つ**：`re`が別の`type`の記録（や回答）を指していても、返信にならず、エラーにもならない。CLIの層は、`kindSpec`の表に`type`を持たせ、`qa.go`を`thread.go`にして両方の種類が同じコードを使う。種類違いの案内（`mtqg qa done`が要る記録に`mtqg t done`を打った、など）は、種類の表から作る（今まで2つの`if`で書いていた）。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`とテストのコンパイルが通る（**実行はCI**）。モデル層の4つの変異（返信が親の`type`を見ない、`parentOf`が`type`を見ない、bugを消しても返信が残る、返信が常に`qa`で書かれる）とCLIの3つの変異（bugの一覧が質問を出す、案内が常に`qa`、打ち間違えたIDが新しいbugになる）を、テストが検出した。`cli.md`・`cli_ja.md`の新しい例（`status`・`bug list`・`show`・`log --kind bug`）と、文章中のエラー文言は、**日時とIDを固定した記録を本物のバイナリで動かした実際の出力**（英語版は中身も英語、日本語版は日本語）。

**Step 4.5に含めなかったもの：** `--json`と`context`のbugの区画（Step 5。`cli.md`の`context`の下書きには`## Open bugs`を足してある）、`review`と`status`の`Conflicts`（Step 6）、`edit`・`delete`・`undo`・`search`・`format`（Step 6）、`archive`（Step 7）。`format`の例の種類の列が`qa`のままなので、Step 6で`question`・`answer`・`bug`・`reply`に揃える。

**（前の状態）段階1 Step 4（CLI順2）：完了（2026-09-21、CIの3OSがgreen。人間が確認）。次はStep 5（`context`と全コマンドの`--json`）。** 4種類（memo・todo・qa・glossary）が揃い、書いた記録を`show`・`log`で読み返せる。

**できたもの：** モデル層に、質問と回答（`Questions`・`Answers`・`HasQuestion`）、`Glossary`、`DuplicateWords`、`All`、`History`、`QuestionCreate`・`AnswerCreate`・`GlossaryCreate`、`Summary`の拡張、IDの最短4桁（`MinIDDigits`・`IsIDLike`・`TooShortError`）。質問を消すと回答も隠れる判定（`visible`）。CLIの層に、`q add`（質問と回答）・`q list`・`q done`／`reopen`、`g add`・`g list`、`show`、`log`（`--limit`・`--kind`）、`status`の`Open questions`・`Glossary`の行。一覧の整形は表の関数1つ（`formatTable`）にまとめ、todo・質問・用語・`log`が使う。コマンドごとの「値を取るオプション」と「必須の語数」を文法の表に持たせた。

**手元で確かめたこと：** `make check`・`make test`（e2e）・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`とテストのコンパイルが通る（**実行はCI**）。モデル層とCLIの新しい振る舞いは、壊して確かめた（打ち間違えたIDが黙って質問になる、回答が最古になる、`log`が古い順になる、質問を消しても回答が残る、など、13の変異をテストが検出）。`cli.md`・`cli_ja.md`の新しい例（`status`・`qa list`・`glossary list`・`show`・`log`・`q add`のエラー）は、**日時とIDを固定した記録を本物のバイナリで動かした実際の出力**。

**Step 4で決めたこと（この会話で確認済み。理由は`docs/design/history.md`）：** IDは**4桁以上**で受け付ける（今までは下限なし）。`q add`は、**最初の引数が16進数の4桁以上だけでできていれば回答先のID**（当てはまる記録がなければ質問にせずエラーにして、引用符で括るよう案内する）。IDだけで本文がなければエラー（結果、`$EDITOR`が開くのは引数がまったくないときだけで、回答と定義を`$EDITOR`で書く方法は無い。Step 6の`edit`で見直す）。`log`は**新しい順・20件**（暫定。サンプルPJで判断する）。glossaryの重複は`word`の完全一致。

**Step 4に含めなかったもの：** `--json`（Step 5）、`status`の`Conflicts`の行と`review`（Step 6）、`edit`・`delete`・`undo`・`search`・`format`（Step 6）、`archive`（Step 7）、`tty`（Step 6）。`format`の例の種類の列が`qa`のままなので、Step 6で`question`・`answer`に揃える。

**CIで確かめられたこと（Step 4.5）：** bugの追加を含め、3OSでgreen（人間が確認）。

**CIで確かめられたこと（Step 4）：** Windows・macOSでの新しいコマンドの出力（e2eの`TestQuestionsAnswersAndTheGlossary`の`└`の文字、日本語の桁揃えを含む）。**CIで確かめられないこと：** Windowsの色と端末の幅（CIに端末が無い。Step 3から変わらない）。

**（前の状態）段階1 Step 3（CLI順1）：完了（2026-09-21、CIの3OSがgreen。人間が確認）。** Windowsで見つかった`Init`の後片付けの不具合（開いたままの`os.Root`が`RemoveAll`を妨げる）は、閉じてから消すよう直した（`testing.md`）。これで、**Google Keepの代わりに自分で使い始められる**（`init`・`m add`・`m list`・`t add`・`t list`・`t done`・`t reopen`・`status`・`version`・`help`）。サンプルPJ（段階2）を始められる。

**できたもの：** ジャーナル層に`Init`と`git.go`（`user.name`、コミット済みの`journal.jsonl`）、モデル層（`Build`・`Resolve`・`ResolveKind`・`MemoCreate`・`TodoCreate`・`SetStatus`。qa・glossaryも表せる形）、CLIの層（`internal/cli/`。文法を表でデータとして持つ。`messages.go`に英語の文言をすべて置く）、`e2e/`（本物のバイナリと本物のgit。`merge=union`で2つのブランチの記録が両方残ることも確認）、`make test`、CIの`check`ジョブに`make test`。

**手元で確かめたこと：** `make check`（`vet`は`-tags e2e`も）・`make test`・`make race`・`make trivy`・`make shellcheck`が通る。macOS・Windows向けに`go vet`とテストのコンパイルが通る（`ansi_windows.go`を含む。**実行はCIで**）。`cli.md`・`cli_ja.md`の出力例（`init`・`todo list`・`done`／`reopen`・曖昧なID）は、**実際に動かした結果**（サンプルの日付・IDで固定した記録を、本物のバイナリで動かした）。

**実装しながら決めたこと・見つかったこと：**
- **不具合を1つ直した（`Build`）：** 時刻が記録の`create`より前の変更を、「作成のない記録への変更」として捨てていた。時計の進んだマシンが作ったtodoを、時計が正しいマシンが完了にすると、その完了が消える。作成を先に適用し、時刻が前の変更も、その後で順に適用するようにした（`schema.md`・`schema_ja.md`に1文、`history.md`に理由）。出力例を実際に動かして取ろうとして見つかった
- **Goのソースに見えない文字が入っていた：** `\uXXXX`のエスケープが、書き込みの途中で実際の文字に展開されていた（`render.go`の双方向制御文字、Step 2の`event_test.go`のU+2028）。gosecのG116が検出。数値・`\x`のバイト列に直し、`source_test.go`が全`.go`を検査する（`testing.md`）
- オプションの解釈は、`flag.FlagSet`ではなく**自前の小さな解釈**（約60行、標準ライブラリだけ）。`--`とインターリーブ（`t done <id> --full-id`）を、仕様どおりに扱うため
- **`//nolint:gosec`を1か所だけ、確認を取って足した**（`$EDITOR`の起動。G204）。除外の設定（`.golangci.yaml`の`exclusions`）は足していない。`.golangci.yaml`には`run.build-tags: e2e`を足した（e2eもlintの対象）
- `mtqg version`の表示は、`go build`が疑似バージョン（`v0.0.0-<時刻>-<ハッシュ>+dirty`）を作ることを確かめてから決めた（`-ldflags`の値 → ビルドのモジュールのバージョン → `dev`）
- `init`が作る`.mtqg/`は`0750`、中のファイルは`os.Root.Create`（`0666`からumaskを引いたもの。普通のファイル）

**CIで確かめられないこと：** Windowsでの色（`SetConsoleMode`）と端末の幅（`x/term`）は、CIでは端末が無いので**確かめられない**（手元にWindowsも無い）。`$EDITOR`の起動と引用符（`"C:\Program Files\..."`）はe2eが確かめる。macOSの`/var`→`/private/var`、`-C`とパスの表示。

**Step 3に含めなかったもの：** `--json`（Step 5）、qa・glossary（Step 4）、`status`のqa・glossary・Conflictsの行（Step 4・6）、端末識別子`tty`と`undo`（Step 6。今は`tty`を書かない）、シェル補完（Step 9）。**AIの記録者は環境変数で名乗る**（`MTQG_AUTHOR_KIND`・`MTQG_AUTHOR_NAME`）。指示ファイルに書く運用は、Step 5・段階4で整える。それまで、環境変数の無いAIの記録は人間の名前になる。

**依存の例外の記録：** 2つ（標準ライブラリと`golang.org/x/`以外）。`github.com/modelcontextprotocol/go-sdk`（段階4b、MCPプロトコル。下の「段階4b」）と`github.com/BurntSushi/toml`（2026-12-03、Codexの配線。「現在地」の同日の段落）。どちらも`.golangci.yaml`の`depguard`で、コア（`internal/journal/`・`internal/model/`）からのimportを禁じている。

**（前の状態）段階1 Step 2（ジャーナル層）：完了（2026-09-20、CIの3OSがgreen）。** Step 1（足場）は完了済み（コミット`9e3bc6f`・`4bc8efd`、CIの3OSがgreen、`PostToolUse`フックの反映）。

**ジャーナル層（`internal/journal/`）にあるもの**（計画は承認済み。JSONは`encoding/json/v2`、ロックの待ち時間は5秒、`golang.org/x/sys`を追加）：`errors.go`（エラーの種類）、`id.go`（UUIDv4）、`event.go`（書き出し・読み取り。JSONを触るのはここだけ）、`read.go`（`Scan`）、`find.go`（`.mtqg/`の探索）、`version.go`、`journal.go`（`Open`・`Read`）、`lock*.go`（`flock`／`LockFileEx`）、`append.go`、`rewrite.go`＋`replace_*.go`。テストは`*_test.go`（ゴールデン、別プロセスの並行、ロックを持つプロセスの`Kill`、シンボリックリンク、ベンチ）。

**手元で確かめたこと：** `make build`・`make check`・`make race`（10回×3の繰り返しでも失敗なし）・`make shellcheck`・`make trivy`が通る。macOS・Windows向けに`go vet`とテストバイナリのコンパイルが通る（実行はCIで確認）。ロックを無効にする変異と、`Rewrite`からロックを外す変異で、それぞれテストが失敗することを手で確かめた（`testing.md`）。Trivyは`golang.org/x/sys`のBSD-3-Clauseを検出し、脆弱性は0件。

**CIで見つかった問題（2026-09-20、macOS）：** `TestAppendConcurrentGoroutines`が`openat .local/lock: no such file or directory`で失敗した（`check`と`race`の2件。同じ原因）。`.local/`が無い状態（cloneした直後）で、複数のgoroutineが同時に`MkdirAll`と`OpenFile`をすると起きる。**原因は特定できていない**：Linuxでは、3000回×16並行のストレステストでも再現せず、標準ライブラリの`os.Root`にdarwin向けの特別な処理も見当たらない。対策として、①ロックのファイルを先に開き、`.local/`が無いときだけ作る（通常時は`MkdirAll`を呼ばない）、②`no such file`は上限つきで再試行する（`.local/`は「いつ消えても困らない」ものなので、開く直前に消えた場合にも正しい）、③macOSのCIで競合を毎回検出するテスト（`TestLockWhenManyStartTogetherWithoutTheLocalDirectory`）を足した。**この修正でmacOSのCIが通った（人間が確認）。** ただし原因は特定できないまま（macOSのカーネルの挙動か、Goの不具合かは不明）。再発したら、`TestLockWhenManyStartTogetherWithoutTheLocalDirectory`が検出する。

**CIで確かめたこと（人間が確認、3OSがgreen）：** WindowsでのLockFileEx（別プロセスの排他、`Kill`後の解放）、Windowsでの置き換え（開いているファイルへの再試行）、macOSでのロックとシンボリックリンク（`/var`→`/private/var`）、`make race`（ubuntu・macOS）。Windowsのシンボリックリンクのテストは、権限が無ければskipされる（skipされたかは未確認）。

**実装しながら決めたこと（計画に無かったもの）：**
- **`.mtqg/`の中はすべて`os.Root`経由**（`Journal.openRoot`）。外を指すシンボリックリンクに書かない。悪意のあるリポジトリが`journal.jsonl`や`.local`を外へのリンクとしてコミットしていても、cloneした直後に動かされたmtqgがリンク先へ書かない。gosecのG703も、除外を足さずに解消した（`journal-format.md`）
- `Append`が`journal.jsonl`を新しく作るときの権限は`0600`（gosecのG302を、除外なしで通すため）。**`init`（Step 3）が作る`journal.jsonl`の権限は、そのとき決める**（普通のファイルとして共有されるので`0644`にしたいが、gosecの除外が要るなら確認を取る）。書き直しは、既存の権限を引き継ぐ
- **ロックは公平ではない。** 休みなしで追記し続けると、待っている書き直しを締め出しうる。実際の使い方（短いコマンド、間に休み）では問題にならないと判断した。`lock`のコメントに書いた
- 追記は、ファイルの末尾が改行でなければ改行を先に足す（書きかけの行に次の行がくっつかない）
- `make build`は全パッケージをコンパイルする（`cmd/mtqg`がimportしていないパッケージのビルドエラーを、`PostToolUse`フックが見逃さないため）

**性能（AMD Ryzen 9・Linux、1行約250バイト）：** 追記は1万行で0.95ms、10万行で7.7ms（毎回、全体を読んで衝突マーカーを探す。「書き込みの速さが最優先」を満たす）。読み込みは1万行で19ms、10万行で180ms（1行あたり約1.8µs）。書き直しは1万行で25ms、10万行で159ms。読み込みが10万行で目立つ点は、サンプルPJで使ってから判断する（遅ければ、読み取りの割り当てを減らす、`archive`で小さく保つ）。JSONのv1との速度比較はしていない（v2は速さではなく、正しさで選んだ）。

**Step 2に含めなかったもの：** `init`と`.mtqg/`の作成、`git config user.name`・端末識別子の解決（どちらもStep 3）、アーカイブへの移動（Step 7）。

**公開の方針を決めた（2026-09-20）：リポジトリは最初からpublicにする。** 完成してから公開するのではなく、未完成のまま公開し、READMEの注意書きで「まだ使わないでほしい」と伝える（下記「公開の2段階」）。GitHubリポジトリの作成と`git init`は人間が行い、済んだらStep 1に入る。

**名前の同名チェック（2026-09-20、Claude Codeが実施。公開中・未完成の段階として十分）：** `amisonnet8/mtqg`は未使用（404）。pkg.go.devの検索は0件、モジュールプロキシにも記録なし。npm・PyPI・crates.io・Homebrew（core）に`mtqg`は無い。GitHubの名前検索では別のアカウントの`mtqg`（中国語のEC系の記述が2件）と、ベトナム語の略語`MTQG`（「国家目標」）を使うリポジトリがあるが、いずれも無関係で、Goのパスは`github.com/amisonnet8/mtqg`なので衝突しない。**製品・企業・ブランドの同名チェック（同日）：** Web検索（ソフトウェア・製品・企業・商標・略語の意味）で、`MTQG`という製品・企業・ブランドは見つからなかった。紛らわしいのは綴りが近いものだけ：`MTG`（株式会社MTG＝美容機器、Magic: The Gathering、「meeting」の略）と`MQTT`（IoTのプロトコルとそのツール群）。どちらも綴りが違い、分野も違う。`mtqg.com`はGoDaddyの売り出し用の駐車ページ（製品や企業のサイトではない）。`mtqg.dev`・`mtqg.io`は名前解決できなかったが、登録の有無は確認できていない（RDAPが403）。**未確認：** apt・Scoop・winget・Nixなどの他のパッケージマネージャー、正式な商標調査（USPTO・J-PlatPat・WIPOの検索は、Web検索では確かめられなかった）、ドメインの登録状況。完成として公開するとき（「公開前にやること」）に、範囲を広げて再確認する

**名前の同名チェックの再確認（2026-09-28、Step 7・完成として公開する直前）：** WebSearchで再度確認した。GitHub：`amisonnet8/mtqg`・`amisonnet8/mtqg-vscode`本体以外に見つかったのは`morganmichael08/mtqg`（説明が`content`とだけの、同じアカウントの`nfimp`・`hhhx`などと並ぶ量産型の空リポジトリで、無関係）。pkg.go.dev・npm・PyPI・crates.io・Homebrewはいずれも該当なし（前回と同じ）。**新たに見つかった綴りの近い既存語：**`MTQG`はShureのワイヤレスマイク用コネクタ規格の型番サフィックス（TQGロッキングカラー、例：`DH5T/O-MTQG`）として音響機器業界で使われているが、ソフトウェア・分野とも無関係で、綴りが一致していても実害のある衝突ではないと判断した。`MTQ Corporation`（オフショア掘削機器の会社）も見つかったが綴りが`MTQ`で異なる。**結論：Goのモジュールパス・GitHubリポジトリ名として問題になる衝突は無い。** apt・Scoop・winget・Nix、正式な商標調査、ドメイン登録状況は今回も確認していない（CLIツールの配布先として現実的な干渉経路ではないと判断し、範囲を広げなかった）

`docs/design/`は、開発開始前に書かれた「構想メモ」と「CLI検討案」を分割したもの。未決事項はこのファイルに移した。

## 未確認事項（実装前に決める・確かめる）

1. ~~Goのモジュールパス。~~ **確定：`github.com/amisonnet8/mtqg`**（コマンドは`github.com/amisonnet8/mtqg/cmd/mtqg`）
2. ~~Trivyのライセンス検出がGoの依存で効くか。~~ **確認済み（2026-09-20）：効く。** `golang.org/x/sys`を足した後、閾値を一時的に下げて（`--severity UNKNOWN,LOW,...`、設定ファイルは変更しない）実行すると、`golang.org/x/sys`のBSD-3-Clause（分類はnotice、深刻度はLOW）が検出・表示された。既定の閾値（HIGH・CRITICAL）では通る。依存を足したら同じ手順で確かめること
3. ~~JSONの書き出しに`encoding/json`と`encoding/json/v2`のどちらを使うか。~~ **確定：`encoding/json/v2`**（2026-09-20）。v1は`SetEscapeHTML(false)`でもU+2028・U+2029を常にエスケープし、不正なUTF-8を黙って置き換える。理由は`docs/design/history.md`。JSONを扱うのは`internal/journal/event.go`だけにして、ゴールデンテストで固定する
4. **e2eの仕組み。** **決定（2026-09-21）：`e2e/`に、ビルドタグ`e2e`のGoのテスト。ビルドした本物のバイナリと本物のgitを`exec`で動かす。** `testscript`は`golang.org/x/`ではないので使わない（依存の基準）。**Step 8で再評価し、`testscript`は要らないと確定した**（2026-09-21。文書の印と`-update`で足りた。`.claude/rules/testing.md`）
5. ~~ロックの待ち時間~~ **確定：5秒**（2026-09-20）。ロックを持つのは追記の一瞬か書き直しの間だけなので、5秒待って取れなければ、ロックを持ったまま固まったプロセスがいるとみなす。テストでは短い値に差し替えられるようにする

## 保留事項

- **`PostToolUse`フックは反映済み（2026-09-20。2026-10-15〜11-11はsrwrの`edit`・`new`が対象だったが、srwrをやめて組み込みの`Edit`・`Write`・`MultiEdit`に戻した）。** `.claude/hooks/build.sh`が、`Edit`・`Write`・`MultiEdit`で`.go`・`go.mod`・`go.sum`を変えたあとに`qsoku build`を実行し、失敗時は終了コード2で理由をClaudeへ返す。スクリプトはShellCheckの対象（`qsoku shellcheck`。追跡されているので自動で拾われる）。複数ファイルにまたがる編集の途中は、まだ書いていないファイルを参照してビルドが一時的に失敗し、その通知が出る点に注意。`.claude/settings.json`は人間が管理するので、変更は差分で示すにとどめる
- **`ubuntu-latest`がUbuntu 26.04に移行する（2026-10-19開始、11-19完了。段階的）。** 今は対応しない：警告だけでCIは通っており、移行期間中にCIが自動で新しいイメージで動く。`ubuntu-latest`を前提にしているのは`.github/workflows/ci.yml`と`.claude/rules/testing.md`。**10月中旬に見直すこと。** 移行期間中にCIが落ちたら、`ubuntu-24.04`に一時的に固定して原因を調べ、直してから戻す。影響を受けそうなのは、`shellcheck`ジョブが使うプリインストールの`shellcheck`と、`race`が使う`gcc`（移行の告知にこれらのバージョン変更の記載は無く、変わらないとも言えない）。`ubuntu-26.04`のラベルは今でも使える。出典：actions/runner-images#14748
- **devcontainer.json反映待ちリスト**：コンテナをリビルドせずに進める間、手動でインストール・設定したものはここに追記し、区切りでまとめて`.devcontainer/`へ反映する
  - （なし）
- **サンプルPJの題材は未定**（設計§12.3）。急がない（始めるのはStep 3以降）。選び方の基準：数日〜2週間程度、仕様に迷いどころがある（qaとglossaryが自然に生まれる）、AIエージェントと一緒に作る、少しはブランチ・worktree・別端末で並行して記録する
  - 選択肢：まったく別の題材にする／下記の着想のごく一部だけを切り出す（「実行ファイルがデータを抱え、`-c`で状態を進め、`undo`・`redo`できる」部分だけなら2週間に収まり、将来の大きなPJの最初の実験にもなる）
- **保留：v1以降の「本番の題材」候補（サンプルPJには大きすぎる）**
  - 着想：**サンドボックス化・SQLite・Lua・ファイルシステムを実行ファイルに組み込み、実行ファイルのコマンド実行だけでアプリにできるツール**。SanDBoxの延長のポータブルなデータベースとしてではなく、その上でアプリを作れる土台（フレームワーク）として見せる。理論上はSanDBoxの知見で実現できるはず
  - サンプルPJに向かない理由：4つの要素それぞれに設計の山があり、数日〜2週間の基準に収まらない。題材そのものの開発が主役になり、mtqgの評価から離れてしまう
  - 本番の題材に向く理由：規模が大きく長く続き、並列開発が自然に起き、判断の積み重ねがそのまま資産になる。サンプルPJで形を整えたmtqgを、ここで本格的に使う
  - これまでに出た考え（着想のメモ）：
    - 使う人は2段階：フレームワークで**アプリを作る人**と、できた**アプリを使う人**。アプリを使う人は中の仕組みを意識しない
    - **ファイル1つがアプリであり、そのアプリの1つの実体でもある。** `cp`するだけで実体が増え、人に渡せばデータごと動く。スナップショットは機能として持たず`cp`に任せる。「ツール＋既存のLinuxコマンド」で機能を増やす方針（mtqgの「版の管理はgitに任せる」と同じ考え方）
    - コマンドを打つたびに中のデータが書き換わり、`undo`・`redo`で行き来できる
    - フレームワークが引き受けるもの：状態の保存、`undo`・`redo`、いつコピーしても壊れていない書き換え（一時ファイル経由の置き換え）、`-c`とREPLの受け付け、`--json`と終了コード、排他。ファイルの外に状態を持たない
    - 早くから出そうな問い：アプリの定義の書き方、定義とデータの同居のさせ方、実行中の自分自身の書き換え（Windowsの上書き不可、macOSのコード署名、ウイルス対策ソフト）、履歴の持ち方、同時実行の排他、gitとの相性、「アプリ」「実体」「エンジン」などの用語の使い分け

### サンプルPJで判断すること

使ってみないと判断できないので、段階2〜3で決める。

- `context`の出力内容と分量、上限を超えたときの優先順位（設計§9、§11.3）。**質問とbugの下限（最新の3件ずつ）が妥当か**（上の「実装して見えたことと、直したこと」）。既定の2000トークンが多すぎ・少なすぎないか。冒頭の指示文を外すオプション（`--no-guide`）が要るか。「最近の記録」が上の区画と重なっている（同じ記録を2回読む）のが無駄でないか
- qaの回答の「確定」をどう表現するか（設計§5.2）。`qa list`で確定待ちをどう見分けさせるか（記録者の種別で足りるか、確定の事実を別に持つか）
- 変更前の状態（`from`）による並行した状態変更の判定方式の妥当性（設計§7.6）
- 並行した回答を`review`で検出するか
- memoやtodoにも親（`re`）を持たせたくなるか
- **bugの使い分けと線引き：** bugとqa・todoで書き分けに迷うか。bugに重要度・再現手順などの欄が欲しくなるか（設計§2.7の線引き「bugはqaと同じ形に留める」が保てるか）
- ~~**種類をまたぐ`re`の行の読み方**~~ **決定（2026-09-21、Step 6）：案C。**読み方は今のまま（返信として結び付けず、エラーにもしない）、`show`の文言を直し、`review`に「親のない回答・返信」の区画を足す。サンプルPJで、この区画が実際に役に立つか（そもそもそのような行が生まれるか）を見る
- AIの記録者名の粒度（モデル名まで残すか）（設計§5.2）
- 成果物の位置（`at`）の形式（設計§5.5）
- `log`の既定の件数と並び順、`search`に必要な絞り込み（種類、記録者、期間。今は持たない）
- 引用符なし入力で実際に困る場面がどれくらいあるか
- `undo`の端末識別子（デバイス番号のハッシュ）で誤爆が起きるか（閉じた端末の番号は再利用される。起きたら、シェルのプロセスIDなどを混ぜる。設計§4.5）。~~後続イベントがある場合に断るか~~は決定済み（Step 6：`create`を消すと記録なしでイベントが残るときだけ断る）
- `journal.jsonl`の衝突を手作業で解決して困るか（困るなら自動解決のコマンドを足す）

### 段階4で決めること

- 終了時フックで記録を促す条件（「一定の作業が行われた」の判定方法）（設計§11.3）
- フックのセッションの記録：**まず何も保存しない方法を探す**（フックの入力のセッション情報と`journal.jsonl`の`ts`で判断できないか）。保存が必要なときだけ`.mtqg/.local/sessions/`を使う
- 最初に対応するエージェント以外のアダプタの対象と範囲（設計§11.3）
- 各エージェントの指示ファイルに書くルールの具体的な文面（設計§11.3）
- `mtqg init --agent`と「既存の`.mtqg/`があればエラー」のルールの関係
- VSCode拡張の初期機能の範囲、4画面の具体的なデザイン（特にQA表のレイアウト）、メンションを扱うか（設計§11.4）
- **VSCode拡張を別リポジトリにするかの最終判断**（別リポジトリにする方向）。別にする場合：`--json`の形を`docs/reference/cli.md`に約束として書く、拡張は`mtqg version`で対応バージョンを確かめる、mtqg自身の記録が2つのリポジトリの`.mtqg/`に分かれる（v1確定時の変換も両方で行う）。`mtqg mcp`・`mtqg hook`は同じバイナリに入るので本体に置く（決定済み）

### 公開の2段階

リポジトリはpublicで作る（2026-09-20決定。理由：privateのActionsは無料枠を消費し、3OSマトリクスではmacOSが10倍、Windowsが2倍で減るため）。そのため「公開」は2段階になる。

| 段階 | 状態 | READMEと文書 |
|---|---|---|
| **公開中・未完成**（Step 1〜v0.1の前まで） | リポジトリはpublic。使ってほしくない | 注意書きだけの`README.md`・`README_ja.md`。`docs/tour/`・`docs/examples/`は無くてよい |
| **完成として公開**（v0.1以降、看板を掲げるとき） | 使ってよい | 下記「公開前にやること」をすべて満たす。看板としてのREADMEを最後に作る |

**「完成として公開」の条件をすべて満たし、正式に公開した（2026-09-28、Step 8完了）。** `v1.0.0`の注釈付きタグを打ち、人間が`main`とタグをpush。CI・Releaseワークフローとも green、GitHub Releasesにlinux/darwin/windows×amd64/arm64のバイナリとchecksumsが並び、pkg.go.dev（`https://pkg.go.dev/github.com/amisonnet8/mtqg@v1.0.0`）への反映も確認済み。GitHubのDescriptionから`(work in progress)`を外し、Topics（`mcp`・`claude-code`を追加した最終案。上の「GitHubのTopics」）も設定済み。**リポジトリは「公開中・未完成」から「完成として公開」に移行した。** todo`f8188fa8b3`（v1確定）を`t done`。

公開中・未完成の間の決まり：

- **タグは、バージョンを指定して`go install`できるようにするためだけの操作であり、「完成として公開する」（下の表の段階を進める）とは別の判断。** 元々はv0.1まで一切打たない方針だったが、**`v0.2.0`からタグを打つことにした（人間の判断、2026-09-25。`.claude/rules/distribution.md`）**。タグを打つとGoのモジュールプロキシ（`proxy.golang.org`）にバージョンが記録され、後から消せないため、それでも「公開中・未完成」のまま（READMEは注意書きのまま、GoReleaser・GitHub Releasesは作らない）でよいかは、タグを打つたびに人間が判断する
- **コミットのメールアドレスは、GitHubのnoreply（`ID+ユーザー名@users.noreply.github.com`）にする。** 履歴に残り、public化で見えるようになる。コミット済みのアドレスを直すには履歴の書き換えが要る。最初のコミットの前に`git config user.email`を決めること
- **名前の同名チェック**（下記「公開前にやること」）は、リポジトリを作る前に済ませるのが望ましい。public化すると名前を変えにくくなる
- READMEの注意書きは、範囲を「未完成で使わないでほしい」だけにする。売り文句・機能の説明・使い方は書かない（看板は最後。「READMEとGitHubの看板」）
- 完成として公開するとき、READMEの注意書きを外し、看板に置き換える。外した後もGitHubのDescriptionの`(work in progress)`を忘れずに外す

### 公開前にやること（完成として公開するとき）

- **文書を英語版と日本語版でそろえる。** 完成として公開する時点で、次のすべてに英語版（`*.md`）と日本語版（`*_ja.md`）がある状態にする
  - 相互リンクを**見出しのすぐ下**（本文の一番上）に置く。現在の言語を太字にする

    ```
    英語版： *[日本語](README_ja.md) | **English***
    日本語版： *[English](README.md) | **日本語***
    ```

  - `README.md` / `README_ja.md`（看板としてのREADMEは最後に作る。下記。注意書きだけのREADMEは、Step 1で先に置く）
  - `docs/reference/`（`schema.md`・`cli.md`は英語版・日本語版とも作成済み。以後も同じ変更で両方を直す）
  - `docs/examples/`（英語版・日本語版とも作成済み。2026-09-28。入門から実例まで1つの文書にまとめている）
  - `docs/design/`は日本語のみで、英語版は作らない（設計の経緯の記録であり、利用者向けではないため）
  - 英語版の例は記録の中身も英語、日本語版は日本語（`CLAUDE.md`「ドキュメントの言語」）
- 名前の同名チェック（GitHub、Goのパッケージ等で`mtqg`が使われていないか）と、種別が変わった場合の名前の扱い（設計§3）

## READMEとGitHubの看板

**看板としてのREADMEは最後に作る（英語版と日本語版の両方）。** READMEは中身の説明ではなく、リポジトリの**看板**（外から見た顔）。作りながら見えてきたmtqgの一番の魅力を、完成に近い段階でまとめて打ち出す。初期に書くと、その時点の想像で作った看板に後の実装や文書が引っ張られるおそれがあるため、**段階1〜3の間に看板を作らないこと。**

ただし、リポジトリをpublicで作るため（「公開の2段階」）、**未完成の間は注意書きだけのREADMEを置く。** 注意書きは看板ではない。売り文句・機能の説明・使い方・名前の由来を書かず、「未完成で、まだ使わないでほしい」だけを伝える。看板を引っ張る想像が入り込まないので、上の理由には当たらない。

### 未完成の間の注意書き

`README.md`（英語）と`README_ja.md`（日本語）を同時に置く。相互リンクを見出しのすぐ下に置き、現在の言語を太字にする（「公開前にやること」）。

```markdown
# mtqg

*[日本語](README_ja.md) | **English***

> **Work in progress. Not ready to use yet.**
> mtqg is under active development. There is no released version, and the
> data format and commands may change without notice. Please do not use it in
> your projects for now.
```

日本語版は同じ内容を日本語で書く。**これ以上足さない。** 足したくなったら、それは看板の仕事なので最後に回す。

材料：名前の由来を縦に並べて見せる（`bug`はqaの隣に添える。見せ方は、看板のREADMEを作るときに決める）。

```
(m)emo
(t)odo
(q)a
(g)lossary
```

**GitHubのDescription（仮決め。看板のREADMEを作るときに一緒に見直す）**

> mtqg - (m)emo & rules, (t)odo, (q)a & bugs, (g)lossary: a project journal in your git repo, for humans and AI agents.

`bug`を足した（2026-09-21）ので`(q)a`のあとに`& bugs`を、`rule`を足した（2026-09-25）ので`(m)emo`のあとに`& rules`を、それぞれ構造が同じ種類として添えた（2026-09-26に更新）。名前は変えない（設計§3）。**実際のDescriptionは、当面`work in progress`とだけ書いてある**（人間の判断、2026-09-21）。気にしなくてよい。看板のREADMEを作るときに、この仮決めと一緒に見直す。

未完成の間は、末尾に`(work in progress)`を足す。READMEを開かない人にも伝わるようにするため。

- READMEは`README.md`（英語）と`README_ja.md`（日本語）を同時に作る
- 短さを優先した。候補から外した要素：`append-only`（設計の芯だが長くなる）、「チャットの履歴に埋もれない」という売り文句（READMEで打ち出す）

**GitHubのTopics**

- 今付ける：`cli`、`go`、`git`、`jsonl`、`append-only`、`developer-tools`、`ai-agents`、`llm`、`decision-log`、`todo`、`glossary`、`knowledge-management`
- 段階4でできてから足す：`mcp`、`claude-code`、`vscode-extension`（まだない機能のTopicsを先に付けない）

**完成として公開する時点（Step 7、2026-09-28）での判断：**`mcp`・`claude-code`は段階4a・4bが完了し、`mtqg mcp`・`mtqg init --agent claude-code`として実在するので今回付ける。**`vscode-extension`は付けない。** 拡張本体は別リポジトリ`mtqg-vscode`であり、マーケットプレイスへの公開状況もこのリポジトリからは確認できないため、このリポジトリのTopicsに含めるのは時期尚早と判断した（拡張自身が公開されたら`mtqg-vscode`側のTopicsに付けるべき事柄）。**最終的なTopics一覧：**`cli`・`go`・`git`・`jsonl`・`append-only`・`developer-tools`・`ai-agents`・`llm`・`decision-log`・`todo`・`glossary`・`knowledge-management`・`mcp`・`claude-code`（設定は人間が行う）
