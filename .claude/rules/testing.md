# テスト方針

理由は設計§10.10。

## 開発環境の前提

開発者の手元環境は**Linux（devcontainer）のみ**。Windows・macOSでの動作確認は手元では行わず、GitHub Actionsのホステッドランナーに委ねる。

| 対象 | 進め方 |
| :--- | :--- |
| コア（ジャーナル層・モデル層） | Linux・Goだけで開発し、ロジックの正しさを固める。フィードバックを最速に保つ |
| クロスプラットフォーム（Windows・macOS） | 開発初期からGitHub Actionsの3OSマトリクスで回す。**ロックの実装がOSで分かれる**（`flock`と`LockFileEx`）ため、後回しにしない |
| 依存の脆弱性・ライセンス | `trivy`（下記） |
| シェルスクリプト | `shellcheck`（下記） |
| シェル補完（bash・zsh・fish・PowerShell） | 4つとも**devcontainerに入れてある**（bashとzshはベースイメージ、fishは`postCreate.sh`のapt、pwshは`devcontainer.json`のfeature `powershell`。pwshはLinux版）。補完スクリプトは本物のシェルで動かして確かめる（下記「シェル補完」） |

## 実装後の動作確認

実装したら、ビルド確認に加えて実際の動作確認を行うこと。ロジック上正しそうに見えても、動かして初めて見つかる不具合はある。

- `qsoku check`（vet・lint・cross・単体テスト。整形の差異は`lint`が報告する）は作業の区切りで必ず通す
- e2e（`qsoku test`）を走らせる粒度は作業規模で判断する
  - 小規模な修正（数行、1関数内）は、一連の作業の最後に1回でよい
  - 複数ファイルにまたがる変更、ジャーナル層・ロック・マージに関わる変更は、各ステップの区切りごとに実行する
  - 迷ったら実行する側に倒す
- 並行性・排他制御に関わる変更は`qsoku race`も通す
- 依存を足したら`qsoku trivy`（既知の脆弱性・ライセンス）を通す
- シェルスクリプトを足したら`qsoku shellcheck`を通す（`git add`してから走らせる。追跡中のものだけが対象）

## Goのテスト

- コア（ジャーナル層・モデル層）は**表示と切り離して単体でテストする**
- 一時ファイル・ディレクトリは`t.TempDir()`で作る。作成も後片付けもテストの仕組みに任せ、`rm -rf`で片付けない
- gitを使うテストは**本物の`git`コマンド**で一時リポジトリを作る。gitの動きを模したものに置き換えない
- テスト内のgitは、開発者の設定の影響を受けないようにする。`HOME`と`GIT_CONFIG_GLOBAL`を一時ディレクトリに向け、`user.name`・`user.email`はテスト内で設定する（`t.Setenv`）
- **期待値は、テストを書く前に決める。** 推測で埋めて、落ちてから直す、をしない
  - **計算で決まる値**（ハッシュ・表示幅・日時の書式など）は、実装とは別の道具（`sha256sum`など）で求めて書く。実装の出力を写すだけでは、実装の誤りを固定してしまう
  - **動かして決まる値**（走査・照合の結果など）は、先に実装を動かして出力を読み、1件ずつ正しいと確かめてから貼る
  - **件数より中身で比べる**（名前の一覧など）。件数は数え間違えても気づきにくく、落ちたときに何が違うか分からない
  - 例（mtqg、Step 5）：手で数えた「記録11件」と、写し間違えた質問IDが、正しい実装の出力と食い違った
  - テストが落ちたときは、実装と期待値のどちらが誤りかを先に確かめる
  - 「〇〇と同じ書式・動き」と仕様にあるものは、その本家を道具として使って期待値を求める（gitignore の書式なら`git check-ignore`。パスに末尾の`/`を付けて聞くと、ディレクトリそのものの判定が本来と変わることがある。付けずに聞く）
- **表の形の行（行末のコメント、map の値）を手で桁揃えしない。** gofmt が揃え方を決めるので、`qsoku lint`が`File is not properly formatted (gofmt)`で落ちる。書いたら`qsoku fmt`で整形してから`qsoku check`する
- **`Run`を直接呼ぶテストで、`Env.Now`が効くのは表示だけ。** ジャーナルに書かれる`ts`は、ジャーナル層の本物の時計（`Journal.now`）から入る。書いた行の`ts`を固定値と比べるテストは書けない（正規表現で形を確かめる。時刻の並びを確かめたいときは`setJournal`で行を用意する）。Step 6で、`edit`の行の`ts`を`Env.Now`の値と比べて落ちた
- **「まだ作っていないコマンド」（`run`が無いコマンド）のテストは、実在のコマンドに頼らず、テストの中で`commands`に仮のコマンドを足して書く。** Step 6で`undo`を作ったとき、それを使っていた3か所（`commands_test.go`・`json_test.go`・`e2e_test.go`）が落ちた。Step 7で`archive`を作って未実装のコマンドが無くなったので、仮のコマンドを`t.Cleanup`で戻す形にした（このパッケージのテストは`t.Parallel`を使わない）。e2eは本物のバイナリに仮のコマンドを足せないので、このケースを持たない（`run == nil`の扱いは単体テストの担当）
- **gosecのG602（添字の範囲）は、除外を足さず、添字を使わない書き方にして解消する。** 「見つけた最良の行の添字」を持ち回る代わりに、その行の時刻を持ち回った（`model/undo.go`）
- ロックは、複数のgoroutine・複数のプロセスから同時に書いて、行が欠けないこと・混ざらないことを確かめる。書き直し（`undo`・`archive`）と追記を同時に走らせても行が消えないことも確かめる
- **壊して確かめる手順は、下の「壊して確かめる（mutation-check）」。** 2026-10-22に、テンプレートの Skill（変異の道具`mutants/`と、仕様の変異の一覧`spec.txt`）に置き換えた（前の`mutate.sh`・`gen-mutants`はテンプレートの元になった形）
- **並行・排他のテストは、壊して確かめる。** ロックを無効にする（`tryLock`が常に成功する、`Rewrite`がロックを取らない）変異を手で入れ、テストが失敗するかを一度見て、元に戻す。追記どうしの並行は、`O_APPEND`のおかげでロックなしでも通ってしまう。排他を直接確かめるテスト（待ち時間切れ、保持者を`Kill`する、シンボリックリンク経由）と、追記と書き直しの並行テスト（ロックを外すと120行中33行しか残らない）が、ロックの有無を区別する。通るだけのテストは、効いているとは限らない
- **並行テストには「証明にならない」ガードを入れる。** 書き直しが3回未満なら失敗にする、など。ロックは公平ではない（`lock`のコメント）ので、休みなしで追記し続けると書き直しが締め出され、テストが何も確かめないまま通る（実際に`-race`で1回だけ失敗した）。追記の合間に短い休みを入れて、実際の使い方（短いコマンドの間に休みがある）に近づける
  - **ガードを入れるだけでは、実行時間を縮めたときに間欠的に落ちる**（Step 7で、`archive`のテストの追記の回数を減らしたら、10回に2回、アーカイブが1回しか重ならず落ちた）。**追記の側を「決めた回数」でなく「書き直す側が必要な回数を終えるまで続ける」形にする**と、ロックの分け方に関わらず、必ず重なる。書けた行数を数えておき、あとで期待値にする
  - **`TestArchiveWhileGoroutinesAppend`はこの形に直したが、兄弟の`TestRewriteWhileGoroutinesAppend`は「追記が決めた回数（4×30）で止まり、書き直しが『3回以上』を事後に確かめるだけ」の古い形のまま残っていて、実際にCIで3回flakeした**（`only 1 rewrites ran while appending: the test proves nothing`。windows-latest・PR #4、race macos-latest・PR #5、windows-latest・`e9f85c4`。2026-09-25〜26、mtqgのbug `2d18b2a6ad`）。「様子見」にせず、`TestArchiveWhileGoroutinesAppend`と同じ形（追記は`stop`が立つまで回り、書き直しは`wantRewrites`回で終える）に直して解消した。**似た形のテストを1つ直しても、同じファイルの兄弟テストまでは直らない**という教訓（`TestRewriteWhileProcessesAppend`は同型のまま残っていたが、後日これも直した。下記）
  - **`TestRewriteWhileProcessesAppend`（プロセス版）も同じ日に直した**（mtqgのbug `5e7e4a8492`、2026-09-26）。goroutine版と違い、追記側は別プロセスなので`stop`のようなフラグを直接は渡せない。**`TestHelperProcess`の`append`モードに「`MTQG_COUNT`が0以下（未指定を含む）なら、killされるまで無限に書き続ける」を足し**、書けた件数はプロセスに報告させず（killされた側は報告できない）、**killしたあとに`journal.jsonl`を読んで、写し先のprefixごとの連番から直接数える**。書き直し側は`wantRewrites`回を必ず行い、かつ「何かが実際に追記されるまで」は続ける（`appended() == 0`のガード。プロセスの起動待ちで追記が1件も無いまま`wantRewrites`に達する可能性があるため）。500回という上限は、本当におかしくなったとき用の安全弁であり、狙って踏む前提の値ではない。**mutation-checkは行わなかった**（テストインフラ自体の修正であり、生成側の実装を確かめるものではないため。かわりに`-count=30`・`qsoku race`の繰り返しで安定性を確認した）。生き残りとして扱わなかった判断：`wantRewrites`の値そのものを弱くする変異（例：3→0）は、ループの継続条件`appended() == 0`が独立に効くため検出できない——これは「確認の回数を決める定数」を、その定数自身が作るループでしか確かめようがないという構造上の限界で、`TestArchiveWhileGoroutinesAppend`の`wantArchives`にも同じ限界がある。テストを足しても直せる類のものではないので、そのまま受け入れる
- 別のプロセスから書くテストは、テストバイナリ自身を`os.Args[0]`で再実行するヘルパー（`TestHelperProcess`、環境変数で動作を切り替える）で書く。シェルスクリプトは使わない
- 並行テストは、`-count=10`や`qsoku race`の繰り返しで、たまにしか落ちないことを確かめてから区切りにする
- **Goのソースに、見えない文字（ゼロ幅、U+2028・U+2029、結合文字、文字の向きを変える制御文字、そのほかの制御文字）をそのまま書かない。** 書き込みの途中で本物の文字に置き換わると、見た目では気づけない不具合になる
  - **UTF-8 のバイトのエスケープで書く**（U+2028 なら`\xe2\x80\xa8`）。何の文字かは、コメントかテストの名前に残す。バイトのエスケープは文字列リテラルの中でだけ使える（rune リテラルには使えない）
  - **バックスラッシュと`u`で始まる、コードポイントのエスケープは使わない。** ファイルを書く道具の引数はJSONで渡るので、そう書くと引数の段階で本物の文字になって届く（srwrの`edit`・`new`で、U+2028・U+2029・U+0301・U+200Dで実測。`Edit`・`Write`の引数もJSON）
  - 書いたあとに`grep -P '[\x{2028}\x{2029}\x{200D}\x{0301}]'`で、本物の文字が無いことを確かめる。`qsoku lint`（staticcheckのST1018）が見つけるのは書式文字だけ
  - ルートの`source_test.go`が、すべての`.go`を検査する（最初の草稿の、自分自身のコメントも検出した）。`\uXXXX`と書いたつもりが、書き込みの途中で実際の文字に展開されていたことがあり（`internal/journal/event_test.go`にU+2028が入り、JSONのエスケープを読むテストの入力が普通の文字に変わっていた）、gosecのG116が検出した。文字の範囲を書くときも、数値で書く

## 壊して確かめる（mutation-check）

通るだけのテストは、効いているとは限らない。実装を1か所ずつ壊して、テストが落ちるかを見る。手順・道具（`mutants/`）・仕様の変異の一覧（`spec.txt`）は、Skill`mutation-check`（`.agents/skills/mutation-check/`。Claude Codeは`.claude/skills/`のリンクから使う）にある。生き残った変異は、握りつぶさずに読み、テストを足すか、同じ意味だと理由を書いて残す。

- **作業ツリーではなく、写しで壊す。** `$TMPDIR`に写しを作り（書き方は Skill の手順1）、その中で変異を入れる。作業ツリーをBashで書き換えると、戻し忘れの心配がある。足したテストは、写しへコピーしてから同じ変異をもう一度入れ、落ちることを確かめる
- **パッケージ自身のテストで生き残ったものは、全テスト（`go test ./...`。e2eがあれば、それも含む）でもう一度回す。** CLIの出力の変異は、e2eが捕まえることが多い
- **見落としやすい形**：整える処理（書き出しの整形など）を通して比べるテストは、手前の誤り（読み込みで空白を残す、など）を隠す。整える処理がもう一度直すため。読み込んだ結果そのものを比べる。期待値が偶然一致することもある（境目ちょうどの例を足す）
- **意味が同じなので残した変異**：今までのものは「mtqg固有の検証項目」の各項目の「生き残った変異」にある。新しく残したものと理由は、ここに足す。`spec.txt`では、行を`#`でコメントにして上に理由を書いてある
- **mtqgの仕様の変異は`spec.txt`にある**（2026-10-23、下の「mtqg固有の検証項目」に文章で残っていたものを移した。q `d4cc254cc7`）。下の各項目の「壊して確かめた変異」は、そのときの経緯として残す。**仕様の約束を足したら、`spec.txt`に行を足す**
- **mtqgでは、②（`-spec`）のテストのコマンドにe2eを含める**：`go test -tags e2e -count=1 ./...`。シェルの補完スクリプトとCLIの出力の変異は、e2eでないと捕まらない（e2eは`TestMain`で本物のバイナリを写しからビルドする）

## mtqg固有の検証項目

単体テストでは確かめにくい、**複数のクローンやブランチをまたぐ動き**がmtqgの設計の芯である。e2eで押さえること。

**Step 8で、この一覧の項目はすべてe2eにある**（`e2e/`）。対応：unionマージと行順・両ブランチが同じ質問に答える・同じtodoを別々に閉じる（`e2e_test.go`）、衝突マーカー（読みは警告・書きは拒否、消せば正しく読める）・知らない`version`・`.mtqg/.local/`を消しても動く・submodule・既存`.mtqg/`への`init`（`boundaries_test.go`）、worktreeとシンボリックリンクのロック（`lock_unix_test.go`。テストがロックを握って、別のmtqgが待つかを見る。**LinuxとmacOSだけ**で、WindowsのLockFileExはジャーナル層の別プロセスのテストが担当する）、曖昧なID・種類の取り違え・`edit`・`delete`・`search`（`records_test.go`）、`archive`の各項目（`e2e_test.go`）。壊して確かめた変異：追記が衝突マーカーを無視する、新しい形式を受け入れる、`.local/`を作り直さない、ロックが待たない、曖昧な前方一致が最初の1件を選ぶ、質問を消しても回答が残る、3桁のIDを受け入れる（すべてe2eが検出）

- 2つのクローン（またはworktree）でそれぞれ記録し、マージして両方の記録が残る（unionマージ）
- unionマージ後に行順が混ざっても、状態が正しく組み立てられる
- `.gitattributes`のマージ指定が効かない形で衝突させ、衝突マーカーがある状態で「読み込みは警告、書き込みは拒否」になる
- 衝突マーカーを消して両側を残せば、正しく読める
- 同じ`from`から別々に状態を変えると`review`に出る
- `archive`した後、archive前に分岐していたブランチをマージしても壊れない。`archive/`のファイルを`cat >>`で戻すと元どおりになる
- worktreeを追加しても、それぞれの`.mtqg/.local/`で排他が分かれ、互いに干渉しない
- `.mtqg/.local/`を消しても、次のコマンドが正しく動く（ロックと`tmp/`を作り直す）
- 同じ`.mtqg/`を別のパス（シンボリックリンク経由など）から開いても、同じロックで排他される
- 前方一致が曖昧なIDを渡すと、候補を完全なIDで並べて止まる
- 種類の取り違え：`qa`と`bug`のIDを取り違えると（`b add <質問id>`、`q add <バグid>`、返信への返信、`q done <バグid>`）、どの向きでもエラーで止まり、`journal.jsonl`には何も書かれない。正しいコマンドがあるときは案内される。種類をまたぐ`re`の行（他のツールが書く）は、エラーにせず、返信先のない記録として読む（モデル層のテスト）
- `--json`：どのコマンドも、標準出力にJSONオブジェクト1つ（最初のフィールドが`command`）。エラーと警告は標準エラーに1行のJSONで、標準出力は空のまま。`--full-id`・`--no-color`・端末の幅で出力が変わらない。本文は書かれたまま（制御文字を置き換えない、切らない）。壊して確かめる変異：本文を`sanitize`する、IDを10桁にする、エラーを標準出力へ出す、時刻をUTCでなくする
- `context`：予算に収まる、削る順序が仕様どおり、空の区画を出さない、削ったものを区画の中で言う。**削る順序は、予算を少しずつ下げながら、後の削りが先に起きないことを不変条件で確かめる**（「この予算ならこうなる」という数字を固定すると、文言を1つ直すたびに壊れる）。予算を無視する、todoを新しい順に削る、定義を残して質問を削る、完了したtodoが混ざる、最新の3件の下限を外す（bugだけ外すのも）、の変異で確かめた。**予算をどれだけ絞っても、最新の3件の質問とbugが残ること**も確かめる
- `undo`：**行を消す唯一のコマンドなので、消えてはいけないものが消えないことを確かめる。** 別の端末（`MTQG_TTY`を変える）・別の記録者の行が消えない、端末のない行（パイプ越しのAI）と端末のある行が互いの対象にならない、同じ秒の2行で後に書いたほうが消える、`create`を消すと他のイベントが記録なしで残るときは断って`journal.jsonl`が1バイトも変わらない、`status`・`edit`・`delete`の行は後に何があっても消える、同じ内容の行は全部消える、他の行は元のバイト列のまま残る。壊して確かめる変異：端末を見ない、記録者を見ない、宙に浮く判定をしない、同じ秒を`id`で決める
- `edit`・`delete`：`edit`が本文だけを変える（`word`・状態は変わらない）、同じ本文なら何も書かない、`$EDITOR`に今の本文が入る、`delete`が質問・バグの回答・返信を隠す（件数と記録者を言う）、回答だけ消しても質問の状態は変わらない。変異：`edit`が`word`も書き換える、`delete`が回答を隠さない
- `review`・`search`・`format`：**並行した状態変更の判定は、正しい順番の変更（`open→done→open→done`）を誤検出しないことと、本当の並行を検出することの両方を確かめる**（同じ`from`が2つ、という判定は前者を誤る）。`from`のない行は判定しない、同じ行の繰り返しは食い違いでない。`search`は大文字小文字を区別しない・用語も探す・見える記録だけ。`format`は`git show`の出力を丸ごと渡されても落ちない・時刻順に並べる・`-`の行に印を付ける。変異：`from`を見ず件数で判定する、`search`が大小を区別する、`format`が時刻順に並べない
- `tty`：`Env.TTY`と`MTQG_TTY`から作った値が、同じ端末なら同じ、別の端末なら別になる。e2eは`MTQG_TTY`で端末を作り分ける（Windowsのランナーでも動く）。デバイス番号からの`tty`は、Linux・macOSで、標準入出力が端末のときだけ値を持つ（CIには端末がなく、テストできないので、手で確かめる）
- `archive`：**行を移す2つ目のコマンドなので、行が失われないことを確かめる。** 移した行がアーカイブに元のバイト列のまま入り、残る行も元のバイト列のまま、移した行と残した行を合わせると元の行の全部になる、`cat archive >> journal.jsonl`で元の状態に戻る、読めなかった行は移らない、`-n`は1バイトも書かず`archive/`も作らない、移す行が0なら`archive/`を作らない、衝突マーカーがあれば何も書かない、`移す＋残す`が合わなければ何も書かない。期間は両端の日を含むこと（ローカルの日付）、質問・バグは回答・返信の日付まで含めて判定すること、削除した記録は種類を問わず移ること、未完了のtodo・質問・bugとglossaryは移らないこと、親のない返信はmemoと同じに扱うこと。アーカイブと追記を同時に走らせても行が消えない。壊して確かめる変異：終了日を含めない、UTCで判定する、未完了のtodoも移す、glossaryも移す、回答を親と一緒に移さない、回答の日付を見ない、削除した記録を移さない、`-n`が書く、読めなかった行も移す、行数の検査を外す。**移す順序（先にアーカイブへ追記、あとで`journal.jsonl`を置き換える）は、書き込みを失敗させて確かめる**：`archive/`を書き込み不可にすると`journal.jsonl`は変わらず、`.local/`を書き込み不可にすると（一時ファイルが作れず置き換えが失敗する）行がアーカイブにもある、の両方を見る（順序を逆にする変異はこれで検出される。root と Windows では権限が効かないのでskip）。**e2eは、片方のブランチがアーカイブし、もう片方が隣の行を変えてマージすると、行が`journal.jsonl`に戻ることがある**（失われはしない）ので、「行が失われない」「衝突マーカーがない」「もう一度アーカイブすれば片付く」を確かめ、戻るか戻らないかは決めつけない
- **シェル補完（Step 9）：候補は`mtqg candidates`が決め（`internal/cli/candidates_test.go`）、スクリプトが行をそのまま渡すことは本物のシェルが確かめる（`e2e/completion_test.go`）。** 単体テスト：位置ごとの候補の表（1語目、種類の次、オプション、`--kind`の値、ID）、**表との一致**（`commands`のすべてが1語目に出る、`optionsAt`のオプションと`parseArgs`が受け付けるものが両方向で一致する、IDを取るコマンドは`ids`を持つ）、何があっても黙って0で終わる（`.mtqg/`が無い、形式が新しすぎる、衝突マーカー、読めない行、`-C`が存在しない）、説明の切り詰め・制御文字・全角、10桁が重なるIDは完全なID。e2e：**同じ13行を4つのシェルに打たせ、出るものが同じであること**（順序はシェルが決めるので、並べ替えて比べる）。bashは`COMP_WORDS`・`COMP_CWORD`を組んで`_mtqg`を呼ぶ。fishは`complete -C`。PowerShellは`TabExpansion2`（登録した補完がそのまま効く）。zshは補完のしくみが端末を要るので、`words`・`CURRENT`を組んで`_mtqg`を呼び、`_describe`の代わりの関数が受け取るものを読む（`zsh -n`の構文検査も）。1つのシェルにつきプロセスは1回（pwshは起動が0.5秒かかる）。**シェルは、無ければskip、あるのに本物のmtqgを動かせなければ失敗**（何も確かめずに通るのを避ける。Windowsの`bash`はWSLの起動用のものになりうるので、Git for Windowsのbashを探す）。壊して確かめた変異（すべて検出）：候補が前方一致で絞らない、`done`が完了済みも出す、古い順、10桁の重なりを見ない、10桁より長く打っても10桁で出す、本文の途中でオプションを出す、`-n`と`--dry-run`を別に数える、`-C`の値を読まない、説明を切らない・制御文字を置き換えない、警告を出す、短縮形の1文字を出す、未実装のコマンドを出す、`--mark`を出さない、パースされないオプションを出す。スクリプト：`--word=`を渡さない、打ちかけの語を語の並びに入れる、`mtqg`自身を語に入れる（4つのシェルとも）。**生き残った変異：**fishで`"--word=$cur"`の引用符を外しても、fish 3.6では通る（空のトークンでも`$cur`は空文字1つで、空のリストにならない）。引用符は残した（空のリストを展開すると引数ごと消えることは確かめた）。**実際のシェルで動かして見つけた不具合：**fishのスクリプトで、語が0個のとき`printf '%s\n' $words`が空行を1つ出し、空の語が1つ渡って「未知のコマンド」になった（`mtqg t<TAB>`が何も出さない）。**確かめていないこと：**対話のシェルでの実際のTAB（bashの`COMP_WORDBREAKS`が`=`で語を切ること、zshの補完のしくみ自体、fish 4系、PowerShell 5.1の引数の渡し方）。**CIで動くシェル：**ランナーの画像にあるものだけ（bash・pwshは3OSにあるはずだが、動くかはCIを見るまで分からない。zsh・fishは無ければskip）。
- **`basis`（段階3。status変更とeditの並行検知）：`internal/model/review_test.go`の`TestBasis`が、edit同士の並行、statusとeditの並行（両方の向き：editが先でstatusが基準を見落とす場合と、statusが先でeditが基準を見落とす場合）、逐次編集（並行でない）は検知しないこと、`basis`が無い古いデータは判定しないこと、`HasState()`でない記録（memo・glossary）のeditも対象になることを確かめる。**`from`と`basis`は独立した信号**（`from`は状態の値の食い違い、`basis`はその記録に起きたこと全部の数の食い違い）で、片方だけでは足りない場面がある：status同士の食い違いは`from`だけで判定でき`basis`は実質何も足さないが、status一つのイベント単独で見ると、`from`は一致するのに`basis`だけが食い違う場面（editが先に起き、それを知らずに書かれたstatus変更）があり、**この場面を確かめるテストが無いと`statusのbasis判定を外す変異が生き残る**（実際に生き残ってから気づいた。テストを足して`TestBasis`に追加）。壊して確かめた変異（すべて検出）：editのbasis不一致を見ない、statusのbasis不一致を見ない、fromの既存判定を壊す、`HasState()`でない記録を素通りする、`seen`を数え違える、`SetStatus`・`EditText`が`basis`を書かない、`append.go`が負の`basis`を受け付ける、`review`の表示がeditを`status`として扱う（`from -> status`と誤表示する）
- **`rule`（6つ目の種類。2026-09-25）：構造はmemoと同じだが振る舞いだけが違う種類を足すときの落とし穴を、壊して確かめた（すべて検出）：`internal/model/record.go`の`kindOf`から`case journal.TypeRule`を外す（既定の分岐に落ちて質問扱いになる。エラーにならないので気づきにくい）、`internal/model/archive.go`の`archivable`がruleを移す（glossaryと同じ「決して移さない」扱いを外す）、`internal/cli/context.go`の`Reduced`がruleを削る（`ContextData.Rules`を削る手順に入れてしまう）、同じくruleの本文を100文字で切る（他の区画と同じ扱いにしてしまう。**この変異は、フィクスチャの本文が100文字以下だと生き残る**——実際に一度生き残ってから、テストの本文を100文字超に直した。テストを足すときは、切る・切らないを確かめる本文の長さそのものを確かめること）、`internal/cli/archive.go`の`countArchived`がruleを数えない、`internal/journal/append.go`の`validate`がruleを断る。テストは、大きな共有フィクスチャ（`contextFixture`・`archiveFixture`・`jsonFixture`。件数を固定したテストが多数ある）を広げず、rule専用の小さなフィクスチャ（`TestContextRules`・`TestArchiveTreatsRulesLikeGlossary`）を別に足す形にした（cli-output.mdの「文書の例の確認」でdocs/reference/cli.mdの共有フィクスチャを広げなかった判断と同じ理由）
- **`mtqg hook claude-code`・`mtqg init --agent claude-code`（段階4a。2026-09-25）：壊して確かめた（10個の変異、すべて検出）**：`internal/model/session.go`の`ShouldPrompt`が`prompted`を見ない、開始時刻を秒へ切り詰めない、状態が変わっていないときの判定を外す。`internal/cli/hook_claude.go`（今は`hook_adapter.go`）の`hookStop`が`stop_hook_active`を見ない、促した後に`Prompted`をセッションへ書き戻さない（毎回促してしまう）、**`session-start`が既存のセッションを上書きする**（`compact`で`session-start`がもう一度呼ばれても、最初に見た開始時刻・状態を保ったままでなければならない。最初の状態を覚え直してしまうと、2回目のセッション開始より前に起きた未記録の変更が「無かったこと」になる）。`internal/journal/git.go`の`statusWithoutMtqgDir`が`.mtqg/`を除外しない（mtqg自身の書き込みが「作業あり」と誤検知される）。`internal/cli/init.go`の`ensureMtqg`が`-n`を見ずに`journal.Init`を呼んでしまう（`-n`なのに実際に`.mtqg/`を作る。手動確認で最初に見つかった不具合そのもの）。`internal/cli/agent_claude.go`の`ensureEnvDefault`が既存の`env`の値を上書きする、`ensureHookEvent`が同じコマンドのフックを二重に足す。**1つ生き残ってからテストを足した**：「`session-start`が既存のセッションを上書きする」変異は、最初はどのテストも検出できず生き残った（既存のテストは、1回だけの`session-start`か、2回目の`session-start`を全く呼ばないケースしか確かめていなかった）。`TestHookClaudeCodeSessionStart`に、1回目の`session-start`の後に未記録の変更をし、2回目の`session-start`（`compact`を模す）を呼んでから`stop`が正しく促すことを確かめるケースを足し、同じ変異を入れ直してkilledになることを確認した。**壊して確かめる過程で見つけた実装の不具合（本番のミス、mutation-check自体が見つけたのではなく手動確認で見つけたもの）**：`ShouldPrompt`の丸めの向き（`journal.Event.TS`は秒精度、`Session.StartedAt`はサブ秒精度のまま比較していたため、開始と同じ秒に書かれた記録を見落とす）と、`init --agent -n`が実際には`.mtqg/`を作ってしまう不具合（`-n`が`ensureMtqg`まで届いていなかった）。どちらも自動テストを足して修正を確かめた（`internal/model/session_test.go`・`internal/cli/agent_claude_test.go`）
- **`mtqg mcp`（段階4b。2026-09-25）：壊して確かめた（9個の変異、8個検出、1個は「本当に同じ意味」として残した）**：`internal/cli/mcp.go`の記録者の名前が接続したクライアントの名前を無視して固定値になる、エラーの結果を`isError:true`のツール結果ではなくGoの`error`として返す（SDKにプロトコルエラー扱いされる）。`internal/cli/mcp_tools.go`の`mcpChangeStatus`（`todo_done`等）・`mcpEdit`が変化なし（`ErrNoChange`）でも書き込んでしまう、`mcpReplyAdd`（`qa_answer`・`bug_reply`）と`mcpChangeStatus`が`ResolveKind`ではなく`Resolve`を使い種類を見ない（他の種類のIDでも通ってしまう）、`searchSummaryText`が本文を切らない。`internal/cli/agent_claude.go`の`ensureMCPServer`が既存の`mcpServers.mtqg`エントリを上書きする。**生き残った変異**：`internal/cli/text.go`の`cleanText`の空文字列チェックを外しても検出できなかった——`cleanText`は`model.MemoCreate`等の呼び出し前に早く断るためのものだが、モデル層の各`Create`・`EditText`関数（`internal/model/resolve.go`）が同じ`strings.TrimSpace(text) == ""`のチェックを独自に持っており、`cleanText`を無効化しても最終的に`model.ErrEmptyText`で断られ、外部から見た結果（`isError:true`、`kind:"empty_text"`）が変わらない。二重のチェックであり、そのまま残した（`.agents/skills/mutation-check/SKILL.md`の「本当に同じ意味で、区別できない」に該当）。**テストが足りず最初に生き残ったもの**：`mcpChangeStatus`が種類を見ない変異——既存のテストは同じ種類内の成功パスしか確かめておらず、`todo_done`にqaのIDを渡すような取り違えを確かめていなかった。`TestMCPChangeStatus`に「`todo_done`が質問のIDを`wrong_kind`で断る」ケースを足し、killedになることを確認した。**mutation-check中に見つけたテスト自体の不備**：複数のテストが、ツール結果の`IsError`を確かめずに`json.Unmarshal`していた。`jsonErrorBody`と`jsonChangeResult`等は共通のフィールドを持たないため、エラー結果を成功の型へUnmarshalしても失敗せず、全フィールドがゼロ値のまま「たまたま」変異前と同じ判定になり、変化なし系の変異（2a）が生き残っていた。`mcpHarness.callOK`（`isError`なら`t.Fatalf`してからデコードする）を足し、成功を期待する呼び出しをすべてこちらに揃えて直した。**mutation-check以前に見つけたflakyテスト（手動）**：`TestMCPSearch`が、同じ秒に書いた2件のレコードの順序（新しい順）を検証していたが、`ts`は秒精度のためテスト実行が速いと同じ秒になり、その場合`id`（ランダム）順になって順序の前提が崩れる（testing.md既知の仕様）。`setJournal`で`ts`を1秒ずらしたフィクスチャに直した
- **`log --json --events`が削除された記録も連れ戻す（2026-09-27。mtqg-vscodeからの依頼：Memo画面で「消しても跡が残る」を実現するため）：壊して確かめた（6個の変異、5個検出、1個は「本当に同じ意味」として残した）**：`internal/cli/log.go`の`runLog`が`--events`のときも`state.Every()`でなく`state.All()`を使う、`recs[i].Deleted`を設定しない、`--before`が`--events`のときも`state.Resolve`・`state.Before`のまま（`ResolveAny`・`EveryBefore`に切り替えない）、`--events`無しの`--json`チェックを外す。`internal/model/record.go`の`Hidden`が`s.visible(r)`でなく`r.Deleted`だけを見る（親が削除された記録を見落とす）。**生き残った変異**：`internal/cli/json.go`の`recordJSON`（`log`以外の全コマンドが使う）に`Deleted: r.Deleted`を足しても、`TestJSONEventsOnlyOnLog`を含む`internal/cli`パッケージ全体のテストで検出できなかった——`recordJSON`は常に`state.All()`由来の可視な記録にしか呼ばれず（`list`・`search`・`show`・`add`はどれも`pick`で絞った後の記録しか渡さない）、`r.Deleted`はそこでは常に`false`。`deleted`は`omitzero`なので、`false`はJSONに出ずキー自体が現れない。**「削除された記録は他のコマンドの`jsonRecord`まで届かないので、`r.Deleted`を足しても観測できる違いが生まれない」という真の等価変異**（`.agents/skills/mutation-check/SKILL.md`の「本当に同じ意味で、区別できない」に該当）。`Deleted`を設定するのは`runLog`の`--events`だけ、というコメント（`json.go`）はこの理由から来ている。**最初の1回でモデル層の変異コマンドが誤って生き残った**：シェル変数`Tmodel`にダブルクォートで包んだ複数語のテストコマンド（`go test ... -run 'A|B'`）を渡したところ、`mutate.sh`側でクォートが崩れ、変異前のベースラインからテストが失敗する誤検出になった（`EveryBefore`が`Every()`でなく`All()`を使う、`prefixBefore`のオフバイワン、の2件）。**教訓：`mutate.sh`のテストコマンドには、複数のテスト名をシェルのクォートでまとめず、単純な`-run <正規表現>`の1語で渡すか、それぞれ別呼び出しにする。** シェルのクォートを疑い、単語に分けて渡し直したところ両方とも正しくkilledになった
- **`mtqg upgrade`とv1確定（2026-09-28）：壊して確かめた（5個の変異、すべて検出）**：`internal/journal/upgrade.go`の`Upgrade`が「既に最新版・dry runなら何も書かない」を外す（同じ版でもSCHEMA.mdを書いてしまう）、衝突マーカーを見ない、`SCHEMA.md`を渡された内容で書かない、`.mtqg/version`に`to`でなく`from`を書く、成功後に`j.version`を更新しない。`SupportedVersion`を0から1に上げたことに伴い、「形式が新しすぎる」を確かめる既存のテスト（`internal/journal/journal_test.go`・`internal/cli/candidates_test.go`・`commands_test.go`・`json_test.go`・`e2e/boundaries_test.go`）が軒並み「1はもう新しすぎない」で落ちたため、ハードコードされた数字を`journal.SupportedVersion`を参照する形に直した（次に上げるときの手間を無くすため）。`internal/journal/rewrite.go`の`writeTemp`・（旧）`replaceJournal`を、対象ファイル名を引数に取る`replaceRootFile`に一般化し、`journal.jsonl`の書き直しと`version`・`SCHEMA.md`の書き換えとで同じ一時ファイル経由の置き換えを共用した
- **SCHEMA.mdの鮮度マーカー（2026-09-28）：壊して確かめた（9個の変異、7個killed、2個SURVIVED）**：`internal/journal/upgrade.go`の`Upgrade`が、SCHEMA.mdのマーカーが古くても`schemaUpdated`をfalseにする（`stale`を無視）、`internal/journal/schema.go`の`schemaStale`がマーカーの無いSCHEMA.mdを古いと判定しない、`Upgrade`がdry runでも実際に書き込む、`internal/cli/upgrade.go`が`--json`の`schema_updated`を常にfalseにする、`Upgrade`が形式を上げても`j.version`を更新しない、書き込みが要らないのに衝突マーカーのチェックをスキップしてしまう（＝チェックを外す変異）、`schemaOlder`をX.Y.Zの数値比較でなく文字列の辞書式比較にする（`"1.9.0" < "1.10.0"`が偽になる）——すべてkilled。**SURVIVEDの2個はどちらも「本当に同じ意味で区別できない」と判断してそのまま残した**：①`schemaOlder`の`pa[i] < pb[i]`を`pa[i] <= pb[i]`にする変異——この行に到達するのは直前の`if pa[i] != pb[i]`を通った後だけなので、両者が等しい（`<`と`<=`が違う結果を返しうる）ケースはそもそもこの行に来ない。②`Upgrade`が形式を上げる必要がない（`raise == false`）ときも`.mtqg/version`への書き込みを無条件で行う変異——`raise == false`のとき`to == from`なので、たとえ書いても中身は既存のファイルと同じになり、外から観測できる違い（ファイルの中身、`--json`の`from`/`to`）が生まれない
- `.mtqg/`の探索（リポジトリの外、サブディレクトリ、サブモジュール、既存の`.mtqg/`への`init`）。**`os.Root`経由の探索（2026-10-15）は壊して確かめた（4個、すべて検出）**：開始点の権限エラーも飛ばす、読めない祖先を飛ばさない、`.mtqg`のリンクをたどらない、外を指す`.mtqg`のエラーを無視する。**最後の1つは最初生き残った**：エラーを無視すると上へたどって`ErrNotInRepository`になり、「何かのエラー」しか見ないテストを満たしてしまった。テストを「`NotInitializedError`でも`ErrNotInRepository`でもないエラー」に締めて検出した。権限のテストは、rootとWindowsではskip（`internal/journal/find_test.go`）
- `version`が知らない番号のとき、読み書きとも断る

## lint

- `golangci-lint`（`.golangci.yaml`）。版は固定せず`@latest`（devcontainer・CIとも。下の「Bashサンドボックスの落とし穴」のgolangci-lintの項目）。設定を変えたら`golangci-lint config verify`で確かめる。新しいlintの指摘で赤くなったら、設定か指摘を直す
- `qsoku cross`が、`GOOS=windows`・`darwin`でも`go vet`・`golangci-lint run`を動かす（ロック・端末のファイルがOSで分かれるため。`.claude/rules/qsoku-usage.md`）
- `depguard`で層の依存の向き（`cli → model → journal`）とgitライブラリ（go-git）の禁止を、`forbidigo`で`internal/cli`・`cmd`以外の`fmt.Print`系を機械的に検査する
- **ルールを破る指摘が出たら、除外を足すのではなく配置を見直すこと。** 除外（`//nolint`や`exclusions`）を足す必要があるときは、理由を説明して確認を取る。`//nolint`には対象のlinterと理由を必ず書く（`nolintlint`で検査される）

## e2eとdocsの例の確認

- **例を取るフィクスチャの日付が「今日」のとき、その日の未来の時刻の行が、実際に書く行より「最新」になる。** Step 6で、`q add`のあとの`undo`の例が、フィクスチャにある今日の14:30の行を消した（`undo`は`ts`が最後の行を選ぶ）。書き込んで結果を見せる例（`undo`など）は、フィクスチャではなく、`init`しただけの小さなリポジトリで取る

- e2eは**シェルではなくGoで書く**。`e2e/`に、ビルドタグ`e2e`を付けたGoのテストとして置き、**ビルドした本物の`mtqg`と本物の`git`を`exec`で動かす**（`qsoku test`は`go test -tags e2e`。`qsoku check`には含めない）。`testscript`（`github.com/rogpeppe/go-internal`）は`golang.org/x/`ではないので使わない（依存の基準・`AGENTS.md`）。**Step 8で「どうしても必要か」を再評価し、要らないと結論した**（docsの例の確認は、下の「文書の例の確認」の印と`-update`で足りる）。`$EDITOR`のように別のプロセスが要るものは、テストバイナリ自身を再実行するヘルパーで書く
- CLIは`Run(env, args)`を直接呼ぶテスト（`internal/cli/`）で細部を、e2eで「本物のバイナリと本物のgitでつながること」を確かめる
- `docs/reference/`などに載せるコマンドの実行例と出力例は、**実際に動かして確かめたもの**にする。**手で書かず、`qsoku docs-examples`（`-update`）が文書に書き戻す**（Step 3〜7で、同じ手作業を6回繰り返し、節ごとに別のフィクスチャを使ったので、文書の中で件数が食い違っていた）

### 文書の例の確認（Step 8。`e2e/examples_test.go`）

- **対象は`docs/reference/`だけでなく`docs/`配下の任意の文書に広げた（2026-09-28、v1確定に伴う文書整備）。** `documents`を(英語, 日本語)のペアのリスト（パスは`docs/`からの相対）にし、`loadDocument`・`apply`は`docs/reference/`決め打ちをやめて`docs/<name>`を読み書きする。ペアごとの整合性チェック（例の数・印・コマンド数が一致）も、2ファイル固定から任意個のペアを回す形に一般化した。新しい文書を対象に加えるときは、この`documents`にペアを1行足すだけでよい。最初は入門を`docs/tour/`として独立させ、その後`docs/examples/`に統合して`docs/tour/`は廃止したが（同日、人間の指摘。単体では小さすぎた）、この一般化自体はどちらの構成でも変わらず使えた
- **印：**例のフェンスの直前に、HTMLコメント`<!-- mtqg:example repo=<フィクスチャ> ... -->`を置く。GitHubの表示には出ない。**最初の行が`$ `で始まるフェンスに印が無ければテストが失敗する**（足し忘れを止める）。印の指定は`repo=`（`e2e/testdata/examples/`のフィクスチャの名前、`none`は`.mtqg/`の無いgitリポジトリ）、`ids=any`（新しく作られるIDは比較の前にマスクする）、`path=`（出力に出るリポジトリのパス）、`author=ai:<名前>`、`binary`（本物のバイナリでも同じ出力になることを確かめる）、`setup="<コマンド>"`（その例の前に、見せずに動かすコマンド。前の例が書いた状態が要るとき）、`skip="<理由>"`（理由は必須）。**`$`で始まるブロックは、すべて動かす例。** 使い方の形を並べるだけのブロック（`mtqg archive 2021..2023`など）には`$`を付けない。出力の途中に空行があってよく（`show`・`context`）、コマンドの区切りは次の`$`の行。英語版と日本語版は、例の数・印・コマンドの数が同じでなければ失敗する（片側だけ直すのを止める）
- **`Run(env, args)`を直接呼ぶ。**時計（`Env.Now`）と表示の地域（`Env.Location`）を固定しないと、「今日はHH:MM、それ以前は日付」の表示が実行日ごとに変わって落ちる。`MTQG_NOW`のような、テストのためだけの裏口を製品に作らない。gitは本物。本物のバイナリとの差は`main.go`の`OSEnv`（端末・`$EDITOR`）だけで、例の出力には効かない。**この差が本当に効かないことは、`binary`の印を付けたブロック（時計に依存しない`archive`・`format`の例）を本物のバイナリでも動かして確かめる**
- **フィクスチャは1つの整合したもの**（`parser`・`parser_ja`）から、節をまたいで取る。節ごとにフィクスチャを作らない。例の値が節ごとに食い違うため。書き込む例（`add`・`undo`）は、フィクスチャに未来の時刻の行があると意図しない行が「最新」になるので、`empty`（`init`しただけ）で取る
- **ブロックごとにリポジトリのコピーを作って動かす**（書き込む例が、後続の例に影響しない）
- **出力に出るパスと比べるテストは、一時ディレクトリを`filepath.EvalSymlinks`で解決してから使う。** mtqgが出すのは、リンクと短縮名を解決したパス（macOSは`/var`→`/private/var`、Windowsは`RUNNER~1`→長い名前）。`t.TempDir()`のままだと、`path=`の置き換えが合わず、macOSとWindowsのCIだけで落ちた（Step 8。既存の`newRepo`は同じ理由で解決していた）。**手元（Linux）では、`TMPDIR`をシンボリックリンクにして走らせると再現する**
- **例を実際に動かして取ると、実装の不具合が見つかる。** Step 3で、出力例を取ろうとして、`done`が反映されないことに気づいた（時計が遅れたマシンが書いた変更を、作成より前に並んだという理由で捨てていた）。例は、手で書かずに、動かして貼る
- **例に使う出力は、日時とIDを固定した記録（`journal.jsonl`をフィクスチャとして書いたもの）から取る。** コマンドを続けて打って記録を作ると、`ts`は秒単位なので同じ秒の記録が`id`の順（ランダム）に並び、「最新の回答」や`show`の`Events`が意図と違う並びになる（Step 4で実際に起きた）。これは仕様どおり（`schema.md`の「Reading」）で、不具合ではない。「今日」の記録は`HH:MM`、それ以前は日付で表示される。Step 7まではフィクスチャの日付を実行する日に合わせていたが、今は`Env.Now`を固定するので合わせなくてよい（フィクスチャの「今日」は2026-09-21）
- 英語版（記録の中身が英語）と日本語版（記録の中身が日本語）で例の中身が違うので、確認の対象は両方になる。記録の中身が日本語でも表示が崩れない（桁の揃え、切り詰め）ことの確認も兼ねる

## Trivy：既知の脆弱性とライセンス

- `trivy fs`で、依存モジュールの**既知の脆弱性（CVE）**と**ライセンス**を検査する（`qsoku trivy`）
- mtqgはMITで配布する。**MIT・BSD・Apache-2.0等は許可、GPL・AGPL等の互換性のないライセンスは失敗**にする
- 何を失敗とみなすか（深刻度、禁止するライセンスの種類）は`trivy.yaml`で固定する。HIGH・CRITICALで失敗し、ライセンスはTrivyの既定の分類に従う（forbidden＝CRITICAL、restricted＝HIGHなのでGPL系は失敗、reciprocal＝MEDIUMのMPLや、notice＝LOWのMIT・BSD・Apacheは通る）。分類を上書きするときは理由を`PLAN.md`に記録する
- `go get`で依存を足したら、必ずTrivyを通す。**依存は、Goの標準ライブラリと`golang.org/x/`だけ**（`AGENTS.md`）。それ以外は「どうしても必要な場合」の例外で、足す前に理由を説明して確認を取り、`PLAN.md`に記録する（`go get`自体は、どちらのAIでも確認なしに動く。足す前に自分で止まって聞く）。`x/`に限るので、ライセンスは実質BSD-3-Clauseだけになる
- Trivyは脆弱性データベースの取得に通信が要る（devcontainerのBashサンドボックスでは、下記「Bashサンドボックスの落とし穴」参照）
- ソースコード自体のコピペ検出は対象外（人間のレビューに委ねる）

## ShellCheck：シェルスクリプト

- シェルスクリプトは最小限にする。込み入った処理はGoで書く
- `qsoku shellcheck`は`git ls-files '*.sh' '*.bash'`で追跡中のものを列挙して`shellcheck`にかける（新しいスクリプトを足しても`qsokufile`の変更が要らない）。**追跡中のものだけ**なので、`git add`してから走らせる
- 対象：`.devcontainer/postCreate.sh`、`.claude/hooks/`のスクリプト、補完のbashスクリプト（`internal/cli/completions/mtqg.bash`）など。zsh・fish・PowerShellのスクリプトはShellCheckの対象外（e2eで本物のシェルが確かめる）
- **`postCreate.sh`の中で`. /etc/os-release`をsourceしない**（ShellCheckのSC1091が、追える形で指定されていないファイルとして、情報の水準で報告し、終了コードが非0になる）。ディストリビューションの版は`lsb_release -rs`で取る
- `# shellcheck disable=…`は、`case`の枝の前には置けない（SC1124 のパースエラー）。`case`の文の前に置くと、全部の枝に効く
- CIでは`ubuntu-latest`だけの専用ジョブにする（スクリプトの中身はOSで変わらず、Windowsランナーに`shellcheck`がある保証もない）

**シェルスクリプト中のコメントを、行頭が小文字の`# shellcheck`で始まる文にしてはいけない。** ShellCheckがインラインディレクティブとして解釈しようとし、`key=value`形式でないとパースエラー（SC1072/SC1073）になって、以降の行がチェックできなくなる。「ShellCheck」のように大文字を混ぜて書く。
> **出所:** 別プロジェクト SanDBox で実際に踏んだ事象。

## シェル向けのもの：補完のスクリプト・シェルとの連携

- devcontainer のシェルは、`postCreate.sh`の`shells`で決める。テンプレートの初めは`(bash)`だけで、**このリポジトリは4つ**（mtqg の補完のスクリプトを配るため。下の行の形）
- 補完のスクリプトなど、自分のシェル向けのものを配るプロジェクトは、**本物のシェルで動かして確かめる**。`shells`を`(bash zsh fish pwsh)`にし、`devcontainer.json`の`features`に`"ghcr.io/devcontainers/features/powershell:2.0.3": {}`を足して、コンテナを作り直す（bash・zsh はベースイメージ、fish は`postCreate.sh`の apt、pwsh は feature）。`pwsh`を挙げて feature が無いと、`postCreate.sh`が止まる
- テストは、入っていないシェルを飛ばす（CI のランナーにあるのは bash と`pwsh`）。飛んだときは、コンテナを作り直したかを確かめる。何を候補にするかは単体テストで見て、本物のシェルのテストは「スクリプトがシェルとつながること」だけを見る（mtqg では「mtqg固有の検証項目」の「シェル補完」）

## `-race`の運用

- devcontainerは`CGO_ENABLED=0`（mtqgは純粋なGo・distribution.md）。`-race`はcgoを要するため、`qsoku race`（`CGO_ENABLED=1 go test -race -count=1 ./...`）として`qsoku check`とは別にする
- ロックまわりは並行性のバグが出やすいので、ジャーナル層を触ったら`qsoku race`も通す
- CIでは`race`を別ジョブにし、`ubuntu-latest`・`macos-latest`に限る（`windows-latest`には標準でCコンパイラがない）
> **出所:** 別プロジェクト SanDBox の運用を引き継いだもの。

## Bashサンドボックスの落とし穴

> devcontainer内でClaude Codeが実行するBashコマンドは、既定でOSレベルのサンドボックス（Linux bubblewrap）にかかる。`.claude/settings.json`の`sandbox`でファイルシステムの書き込み先とネットワーク接続先を許可リストで絞っている（2026-09-30導入）。**設定の経緯・判断は人間が持つ**（CLAUDE.md「権限・自動化（`.claude/settings.json`）」、AGENTS.md「権限と設定」）。Codexは`.codex/config.toml`の`permissions.project`で、同じ範囲を許可している。ここは、その設定の下で`qsoku check`・`qsoku test`・`qsoku race`・`qsoku shellcheck`・`qsoku trivy`を実際に動かして見つかった、mtqg固有の落とし穴の記録。

- **Trivyの脆弱性DBの取得先は`ghcr.io`ではなく`mirror.gcr.io`（`mirror.gcr.io/aquasec/trivy-db:2`）。** 名前から`ghcr.io`（GitHub Container Registry）を許可すればよいと思い込むと、`qsoku trivy`が`sandbox_violations`で失敗する。実際に動かして初めて分かった（サンドボックスが拒否したホスト名がそのままエラーに出る）
- **Trivyの脆弱性DBは`~/.cache/trivy`に書き込む。** サンドボックスの`filesystem.allowWrite`にこれが無いと、ネットワークを許可してもダウンロード後の書き込みで`read-only file system`になる
- **golangci-lintは、Goより古いと標準ライブラリを読めず、`typecheck`で落ちる**（`could not load export data … export data version 5 is greater than maximum supported version 4`）。golangci-lintは、自分が抱えるx/toolsの版までのexport dataしか読めない。コンテナのGoが新しいパッチ・版に上がると、固定した版（ビルド済みの`install.sh`の版も）が突然落ちる。**同じ版をコンテナのGoで作り直しても直らない**（実測）。そのため、版を固定せず`go install …/golangci-lint/v2/cmd/golangci-lint@latest`で入れる（`.devcontainer/postCreate.sh`、CIの`version: latest`）。Goが上がった直後で、対応するlintがまだ無いときは落ちたままになる。`qsoku lint`が、このエラーを見つけたら更新のしかたを案内する（`qsokufile`）。直し方は、`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`を動かす（`proxy.golang.org`と`storage.googleapis.com`への接続が要る）。固定しない代わりに、新しいlintの指摘で赤くなることがある（そのときは設定か指摘を直す）
- **道具のリリースのタグが打たれた直後にコンテナを作り直すと、前の版が入ることがある**（srwr の v0.3.0 で起きた）。Go のモジュールプロキシは`@latest`の答えをしばらく覚えているので、`postCreate.sh`の`go install …@latest`が前の版を入れ、その版に無い補完も警告を出して飛ばす。作り直したら、新しく出た道具の`--version`を見る。古ければ`go install github.com/amisonnet8/<道具>/cmd/<道具>@<新しい版>`で入れ直し（`proxy.golang.org`・`sum.golang.org`・`storage.googleapis.com`への接続が要る）、補完は人間のターミナルで入れ直す（書き先がサンドボックスの外）
- **golangci-lintのキャッシュは`~/.cache/golangci-lint`に書き込む。** `filesystem.allowWrite`にこれが無いと、`qsoku lint`・`qsoku check`が`Failed to persist facts to cache ... read-only file system`の警告を出す。結果（`0 issues`）と終了コードには影響せず、キャッシュが効かなくなるだけ（2026-10-01、`template/`の動作確認中に気づいた。mtqg本体でも`allowWrite`に足した）
- **`allowWrite`に書いたパスは、ディレクトリが既に存在しないと効かない。** リビルド直後の新しいコンテナには`~/.cache/golangci-lint`・`~/.cache/trivy`が無く、`~/.cache`自体は読み取り専用なので、`qsoku lint`・`qsoku check`は`failed to initialize build cache ... mkdir ... read-only file system`で**失敗**し（終了コード1。上の`Failed to persist facts`の警告はディレクトリがある場合だけで、無いとこちらになる）、`qsoku trivy`もDBを保存できず終了コード1になる。`qsoku vet`・`qsoku test`・補完e2eは、`~/.cache/go-build`が`go install`で先にできているので通る。`postCreate.sh`が`.claude/settings.json`の`allowWrite`を`jq`で読み、`~/`と絶対パス（`/go`など。`/dev`・`/proc`・`/sys`と相対パスは除く。作れなければ警告だけ）を`mkdir -p`して先に作る（`allowWrite`を変えても`postCreate.sh`は直さなくてよい。2026-10-01、リビルド後の確認で発見。mtqgのbug `5bc2e001fe`）。**すでにあるコンテナを直すには、サンドボックスの外で`mkdir -p ~/.cache/golangci-lint ~/.cache/trivy`する**
- **Linuxでは`bubblewrap`（`bwrap`）と`socat`が無いと、`sandbox.enabled: true`でも黙って無効のままになる。** エラーも出ないので、サンドボックスが効いているつもりで効いていない状態になる。`postCreate.sh`が、無いものだけ`apt`で入れる（ベースイメージが持っていれば何もしない）
- **Trivyは、版の確認と利用状況の送信のため`check.trivy.dev`へつなぐ。`qsokufile`の`trivy`は`--skip-version-check`・`--disable-telemetry`で、これを止めている。** Claude Codeのサンドボックスでは拒否されても警告だけでスキャンは終わるが、Codexのサンドボックスではそこで止まる（mtqg-vscodeで分かった。2026-12-04）。許可リストには足さない。`trivy`を直接打つときも、この2つを付ける
- **`git fetch`・`git pull`（リモートのgithub.comへの読み取り）と`gh pr create`には`github.com`・`api.github.com`への許可が要る。** mtqgの運用ルールで禁止しているのは`git push`だけなので、fetch/pullはask・denyどちらにも入らず素通りする想定だが、サンドボックスのネットワーク許可が無いと接続自体がブロックされる
- **Codexは、`.codex/config.toml`を起動したときにだけ読む。** 2026-12-04、Codexの`qsoku check`が、最初の`vet`で`~/.cache/go-build`に書けず（`read-only file system`）止まった。設定には`"/home/vscode/.cache/go-build" = "write"`があったが、そのCodexは設定を変える前から起動したままだった。起動し直すと書けるようになった。設定やフックの信頼を変えたら、Codexを起動し直す。同じ日の午後にも、VS Code拡張のセッションで同じことが起き（ネットワークも無効）、拡張を起動し直すと直った（拡張でも設定は効く）。**効いている権限は、`~/.codex/sessions/`のそのセッションのファイルの`sandbox_policy`で確かめられる**（効いていれば`writable_roots`に`config.toml`の書き込み先が並び、`network_access`が`true`。効いていなければ`writable_roots`が無く`network_access:false`）
- **Codexのサンドボックスは、本物の`/tmp`に空のディレクトリ`.git`・`.agents`・`.codex`・`.aws`を作り、Codexを止めても残る。** そのあとは、Codexでも**Claude Codeでも**単体テストが落ちる。mtqgは`.git`があればリポジトリのルートとみなす（仕様。`docs/reference/cli.md`）ので、`/tmp`の下の`t.TempDir()`がすべて「リポジトリの中」になり、リポジトリの外を想定したテスト（`TestInit`・`TestFind`・`TestInitOutsideARepository`など）が落ちる。`TestInit`は`/tmp/.mtqg`を作ってしまう。Goも`/tmp`の下をgitのリポジトリと思い込み、`tools/licenses`のテストが`error obtaining VCS status`で落ちる。mtqgの不具合ではない（2026-12-04）。Claude Codeのサンドボックスは`/tmp`に書けないので消せない。**単体テストがこの形で落ちたら`ls -d /tmp/.git`で確かめ、人間に`rm -rf /tmp/.mtqg && rmdir /tmp/.git /tmp/.agents /tmp/.codex /tmp/.aws`を頼む**（`/tmp/.mtqg`はテストが作ったもので中身があるので`rm -rf`、ほかは空のディレクトリだけを消す`rmdir`）。Codexでは消せず、Codexを動かすとまたできる
- **許可リストに無いものに当たったら、自分で回り道を探し続けない。** `.claude/rules/working-with-human.md` 2章の形で、何をどこに足すかを短く頼む
- **`sudo`は、サンドボックスの中では承認しても失敗する。** サンドボックスのuidの付け替え（特権の無いユーザー名前空間）で、本来rootが持つファイルがnobodyの持ち物に見え、`sudo`自身の所有者の確認に落ちる。`sudo`が要るときは、人間のターミナルで動かすよう頼む（`.claude/rules/working-with-human.md` 2章）
- **サンドボックスの書き込み保護（`filesystem.write.denyWithinAllow`）が、作業ディレクトリ直下に`.bashrc`・`.gitconfig`・`.claude/agents`などのダミーファイルを出現させることがある。** `git status`に大量の未追跡ファイルとして見えて驚くが、`ls -la`で見ると`crw-rw-rw-`のキャラクタデバイス（`/dev/null`相当）で、`mount`で見ると`devtmpfs`由来。本来ホームディレクトリ側のパスを指す保護対象が、作業ディレクトリ基準で解決されてしまったものと見られる。中身は空で、未追跡のままなのでコミットには影響しない（`git add`しない限り無害）。これはサンドボックス内のBashからだけ見える見かけ上のファイルで（`/dev/null`のbind mount）、サンドボックスの外の人間側には存在しない。Claude Codeが`git add -A`で混ぜないよう、`.gitignore`はルート直下のドットファイルを許可リスト方式にした（`/.*`を無視し、追跡するものだけ`!`で戻す。`.claude/`の中も同様。2026-10-01）。**追跡するドットファイル・`.claude/`の下の共有物を新しく足すときは、`.gitignore`に`!`の行を足すこと。**mtqgの実装やこのリポジトリの状態には起因しない、サンドボックス機構側の挙動
- **サブディレクトリで一時的に`git init`して使い、後で`.git`を消す手順（例：サブディレクトリに対して`mtqg init`を走らせるためだけの使い捨てリポジトリ）は、上と同根の保護パス誤解決と衝突することがある。** `~/.gitconfig`保護が作業ディレクトリ相対に解決され、その使い捨てリポジトリの`<サブディレクトリ>/.git/config`がread-onlyでbind mountされてしまい、`rm`・`mv`のどちらでも「デバイスもしくはリソースがビジー状態」で削除できなくなる（2026-09-30、`template/`作成時に遭遇。mtqgのbug `fec4be3f47`）。作業ディレクトリを変えて再試行しても再発する。Bash側では回避策が無く、人間にサンドボックス外での削除を依頼するしかない

## GitHub Actions CIの落とし穴

> **出所:** 別プロジェクト（ExecDB・SanDBox）で、初回push後にCI上でのみ顕在化した事象。mtqgも同じ構成（3OSのホステッドランナー）を採るため、あらかじめ対処しておく。

- **`windows-latest`で`qsoku`を`go install`しても、内部で呼ぶ`sh`がそのままPATHに乗るとは限らない。** `qsokufile`のコマンドは常に`sh`（Git Bash付属）で実行される（qsoku自身の仕様）。CIの`run:`ステップは`shell: bash`を明示し、Git Bashが通ったPATHでqsokuを実行する（`.github/workflows/ci.yml`。Makefile時代の`choco install make -y`は不要になった。qsoku自身のバージョンはCI・devcontainerとも`@latest`（道具の版は固定しない。mtqgの決まり事）
- **`/dev/stderr`等のUnix固有のパスはWindows（Git Bash）で壊れる。** `tee /dev/stderr`などを使わず、標準のリダイレクトだけで書く
- **Windowsのcheckoutで改行がCRLFになると、`gofmt -l`が全ファイルを未整形と誤検知する。** ルートの`.gitattributes`（`* text=auto eol=lf`）で防ぐ。最初のpush前に置く（配置済み）
- **`uses: owner/repo@TAG`はタグ名と厳密に一致しないと失敗する。** `v`の有無を見落としやすい。書く前に実際のタグ名を確かめる
- **Windowsには実行ビットの概念がない。** `os.Chmod`後に実行ビットを確かめるテストは、`runtime.GOOS != "windows"`でガードする
- **実行権限の無いファイルで「起動できない（126）」を作るテストは、Windowsでは「見つからない（127）」になる。** 拡張子の無い名前（`script`・`build.sh`）は`PATHEXT`に合わず、コマンドとして探されないため。Windowsでは`.exe`の名前で、中身が実行形式でないファイルにすると、起動に失敗して126になる
- **テストの中で`go build -o`して起動するバイナリは、Windowsでは名前に`.exe`を付ける**（付けないと`executable file not found in %PATH%`。拡張子の無い名前は`PATHEXT`に合わない。`tools/licenses`の`TestCommand`で、CI の Windows でだけ落ちた）
- mtqg固有の注意：**Windowsでは開いているファイルを置き換え（rename）できないことがある。** 一時ファイル経由の置き換え（`undo`・`archive`）は、Windowsランナーで必ず確かめる
- **Windowsの`os.Symlink`は、リンクの宛先の`/`を`\`にして保存する。** `os.Readlink`は`releases\v2`を返す。宛先を見せる・比べるときは`filepath.ToSlash`で`/`にそろえる。テストの宛先は、区切りを含むもの（`src/auth`）にする。区切りの無い宛先（`src`）では、この食い違いを捕まえられない（crube の`show`の`link`で、CI の Windows でだけ落ちた）
- **OSで分かれる動き（区切りの`\`など）は、手元のLinuxのテストからも確かめる。** `filepath.Separator`のようなOSの値を、パッケージの変数（例：crube の`internal/core`の`osSeparator`）に入れて使い、テストでWindowsの値に差し替える（`t.Cleanup`で戻す。`t.Parallel`にしない）。CIのWindowsまで待たずに、手元で落ちる
- mtqg固有の注意：**Windowsでは、開いているハンドルのあるディレクトリを消せない。** `os.Root`を開いたまま`os.RemoveAll`すると失敗する（`Init`が失敗したときの後片付けで、実際にCIのWindowsだけで起きた）。**先に`Close`してから消す。** 後片付けの失敗を握りつぶさない（握りつぶすと、作りかけが残り、次の実行が「すでにある」と断る連鎖になる）
- mtqg固有の注意：**`docs/reference/`の`--json`の例に`path=`でリポジトリのパスを置き換えるとき、JSONの中のパスはバックスラッシュが二重にエスケープされる（Windows限定）。** `e2e/examples_test.go`の置き換えは、実行時の生のディレクトリパス（`dir`。Windowsではバックスラッシュ区切り）を、コマンドの出力の中で探して置き換える。しかし`--json`の出力では、Windowsのパス（例：`C:\Users\...`）がJSONの文字列としてバックスラッシュが2つに増えた形（`C:\\Users\\...`）で出るため、`dir`のまま探しても一致せず、置き換えが起きない。段階4a（`init --agent ... --json`の例。PR #4）でWindowsのCIだけが落ちて見つかった。**バックスラッシュを2つに増やした形を先に置き換えてから、元の形を置き換える**（2段階の`strings.ReplaceAll`）。Linuxでは`dir`にバックスラッシュが無いので、この処理は何もしない（既存の例に影響なし）
- mtqg固有の注意：**gitリポジトリをファイル単位でコピーすると、git自身が`.git/`の中に作った一時ファイルを、コピーの途中で消してしまうことがある。** `e2e/examples_test.go`の`copyOf`（docsの例をフィクスチャのgitリポジトリごと複製する）が、macOSのCIだけで`lstat .../.git/objects/maintenance.lock: no such file or directory`で落ちた（`filepath.WalkDir`が一覧に載せた直後、gitがそのファイルを消していた。2026-09-25、mtqgのbug `858dd2cafb`）。**一覧に載ってから読むまでに消えたファイルは、コピーごと失敗させずに飛ばす**（`d.Info()`・`os.ReadFile`が`fs.ErrNotExist`を返したら`return nil`）。git管理下の一時ファイルはコピー先に無くても実害が無い。決定的に確かめるテストは`TestCopyEntrySkipsVanishedFiles`・`TestCopyEntrySkipsFilesThatVanishAfterStat`（`os.DirEntry.Info()`は呼ぶたびに再lstatするので、`ReadDir`の後にファイルを消せばこの競合を確実に再現できる）
