# psbox 設計メモ

壁打ちで決まった設計をこの文書に追記する。開発環境と CLI の help・version・config・ls、および plan・explain の共通基盤を実装済み。変換コマンド本体は ls のみ実装済み。

## 大前提

このプロジェクトでは、AI を活用したコーディングを大歓迎する。設計、実装、テスト、レビュー、ドキュメント作成に AI を積極的に活用してよい。AI の利用有無によらず、変更には可読性、正確性、テストによる検証を求める。

## 目的

BusyBox-inspired CLI & PowerShell module that translates common Bash commands into PowerShell cmdlets—with explainable output and safety guards.

PowerShell に不慣れなエンジニアが、普段から `ls -la` などの Bash で慣れたコマンドを使えるようにする。

## 合意済みの方針

### 構成

- Go CLI (`cmd/psbox`): 埋め込み JSON のルールカタログ、引数解析、PowerShell への変換、リスク分類、テキスト・JSON のプラン表示を担当する。`psbox ls` は変換済みソースを PowerShell 7.x の子プロセスで実行する。
- PowerShell モジュール (`module/psbox`): `psbox plan` を呼ぶ薄い shim とし、説明表示と PowerShell 側の実行を担当する。
- 対象は PowerShell 7.x (`pwsh`) のみとする。Windows PowerShell 5.1 はサポート対象外とし、互換対応は行わない。
- 最低対応は安定版 PowerShell 7.6 とし、7.6 以上・8.0 未満を対象とする。Windows 実機の開発用バージョンは 7.7.1。
- 引数中の引用符や `$` が Go と PowerShell の境界で意図せず展開されないようにする。

### 日常利用

- 主な利用体験は `psbox ls -la` または PowerShell モジュール読込後の `ls -la` の直接実行とする。`psbox plan -- ls -la` はプレビュー専用とする。
- `psbox ls` は GNU coreutils `ls` の対応範囲（`-a`、`-l`、`-h` と結合指定）における基本動作を目指す。通常は名前が `.` で始まる項目を隠し、名前順で表示する。`-a` では隠し項目と `.`・`..` を表示する。`-l` は詳細テキスト、`-h` は `-l` と併用した場合の人間向けサイズ表示とし、`-h` 単独は表示を変えない。完全な GNU 互換ではなく、権限・所有者・inode などの GNU 固有メタデータ形式や未対応オプションは実装範囲外とし、未対応オプションは使用法エラーにする。
- 色は `--color=auto` 相当で暗黙に有効にする。標準出力が端末の場合だけディレクトリを青、シンボリックリンクをシアン、実行可能ファイルを緑にし、パイプ・リダイレクトでは ANSI エスケープを出さない。
- 通常の `psbox ls` は標準出力が端末の場合に端末幅に合わせて縦方向の複数列で表示し、パイプ・リダイレクトでは1項目1行にする。`-l` の詳細表示は端末でも1項目1行とする。
- 対象の既存エイリアスとの競合を明示的に扱う。
- PowerShell モジュールの自動説明は変換先を `# -> <cmdlet>` として表示し、パイプライン出力には混ぜない。説明表示は既定で有効とし、`PSBOX_EXPLAIN=0` で無効化できるようにする。
- Go CLI の `psbox ls` は変換ソースを表示せず、一覧を stdout、PowerShell の診断を stderr に出す。変換を確認する場合は `plan` または `explain` を使う。
- shim の成功出力はテキストを基本とし、`ls | grep foo` のような Bash 風の連携を優先する。オブジェクトが必要な場合は正式な cmdlet を使う。
- Go の `psbox ls` は既存の PowerShell 変換を使い、生成ソースを標準入力経由で `pwsh` に渡す。ユーザー引数をシェルコマンド文字列へ連結しない。Go ネイティブの ls 実装は持たない。

### Windows インストーラー

- Windows の利用者向けに、PowerShell 7.x から最新リリースの `.exe` を取得して `%LOCALAPPDATA%\psbox\bin\psbox.exe` に配置する。
- インストールは管理者権限を要求せず、配置先だけをユーザー環境変数 `Path` に登録する。システム環境変数は変更しない。
- 再実行時は同じエントリを重複登録せず、最新バイナリで上書きする。実行中のセッションにも配置先を即時反映する。
- アンインストールは `%LOCALAPPDATA%\psbox` とユーザー `Path` の該当エントリを削除する。

### 破壊操作

- `rm -r`、`rm -f`、`rm -rf` はガード対象とし、公開時の既定値はブロックとする。
- ユーザーは破壊操作を解禁できる。解禁後は毎回の確認なしで使う体験を想定する。
- 今回の利用者の好みは解禁。ただし、リポジトリの既定値とは分け、実際の環境設定はまだ変更していない。
- 後から `psbox` コマンドで設定を変更できるようにする。
- テストや既定の shim 動作で、破壊的な削除を暗黙に実行しない。

### MVP のコマンド

| コマンド | 対応予定のオプション・用途 |
| --- | --- |
| `ls` | `-a`, `-l`, `-la`, `-lh` |
| `grep` | `-i`, `-n`, `-v`, `-r` |
| `cat` | `-n`, 複数ファイル |
| `head` | `-n N` |
| `tail` | `-n N`, `-f` |
| `find` | `-name`, `-type f/d` |
| `wc` | `-l`, `-w`, `-c` |
| `which` | コマンドの検索 |
| `rm` | `-r`, `-f`, `-rf` |

`export KEY=VAL` は任意の追加機能とする。

### 開発・公開

- CLI は `help`・`version`・`ls` を提供し、バージョンは `0.0.4` とする。引数なし・--help・-h はヘルプを標準出力へ表示して終了コード 0 とし、引数の誤りは 2、出力失敗は 1 とする。`psbox version` の出力は `psbox 0.0.4` を維持する。
- 配布バイナリは Windows/Linux の amd64・arm64 を対象とする。macOS はローカル開発環境として使い、バイナリ配布には含めない。
- 配布先は GitHub Releases に統一する。バイナリ・モジュール・チェックサムを公開する。開発・検証用の Dockerfile はソースとして公開し、利用者がローカルでビルドする。コンテナイメージの公開と自動公開パイプラインはまだ作成しない。
- `mise run check` と `mise run package` で検証・配布物作成を行い、タグとビルド元を揃えて `gh release` で手動公開する。ORAS 依存と GHCR 用 publish タスクは #50 で廃止する。既存パッケージは削除しない。
- 開発環境は `mise.toml` で管理し、Go 1.27.5 と PowerShell 7.7.1 を固定する。これは開発用のバージョンであり、PowerShell の最低対応バージョンとは分けて扱う。
- Go モジュールは `github.com/urchin-hat/psbox` とし、Go 1.27.5 以上を要求する。
- `mise run doctor` でツールのバージョンを確認し、`mise run check` で Go のテスト・静的検査・コンパイルを行う。
- 作業用の `AGENTS.md` などの指示ファイルやエージェント設定は `.gitignore` の対象とする。
- Go の検証は `go test ./...` を基本とする。
- 結合短縮フラグ、引用符・エスケープ、削除のリスク制御をテストする。
- README に正規表現の方言差（PCRE と .NET）、PowerShell のオブジェクトとテキストのパイプライン差、PowerShell 7.x の文字コード上の注意を記載する。

### 実行環境と検証

- 日常開発はローカル環境で行い、Go・PowerShell のバージョンは mise で管理する。
- 構築手順は Git と mise の事前導入、リポジトリの取得、設定の確認と `mise trust`、`mise install`、`mise run doctor`、`mise run check` の順とする。具体的なコマンドは README に記載する。
- Go・PowerShell を個別に事前導入する必要はない。タスクは `mise run`、任意のツール実行は `mise exec -- <command>` を使用でき、シェルへの mise の有効化設定は必須にしない。
- Linux 上の PowerShell モジュールと Go CLI の連携は、Microsoft 公式の Linux コンテナを使って検証する。
- コンテナには PowerShell 同梱の .NET SDK イメージ (`mcr.microsoft.com/dotnet/sdk`) を採用する。[Microsoft の案内](https://learn.microsoft.com/en-us/powershell/scripting/install/powershell-in-docker) で非推奨への移行が示されている従来の PowerShell 専用イメージは採用しない。
- コンテナは `mcr.microsoft.com/dotnet/sdk:10.0-noble@sha256:20ea3ff66cb468380b277c332b64cf816a385e44179a11f43fbd9385de4b0f60` に固定する。同梱 PowerShell は 7.6.11 で、mise の開発用 7.7.1 とは異なる。イメージ更新時にバージョンを再確認する。
- Go ビルド段階は `golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e` に固定する。ローカルのソースから psbox をビルドし、実行用イメージへコピーする。Packages からの取得・認証は要求しない。
- `mise run docker` でビルド後に PowerShell の対話セッションを起動し、`-- -Command '<command>'` で非対話実行する。非対話では TTY を使わず、コンテナの終了コードを伝播する。
- 作業ディレクトリは `/workspace` とする。Windows・macOS・リモート Docker のホストパス差を避けるため bind mount は使わず、`.dockerignore` で選んだ開発ファイルのスナップショットをイメージへコピーする。変更の反映には再ビルドし、コンテナ内の変更は終了時に破棄する。
- Docker は別途導入・起動し、Windows では Linux containers を使う。未導入・未起動・Windows containers モードのエラーは起動スクリプトで案内する。
- `mise run test:docker` で Docker を起動せずに引数・終了コード・エラー処理をテストし、`mise run check` に含める。実コンテナの検証と CI は分けて扱う。
- Windows 固有のパス、ファイル属性、エイリアスなどは Windows + PowerShell 7.x で別途検証する。Linux コンテナの検証だけでは Windows 対応の保証としない。

## MVP の実行契約

CLI・JSON・設定・ガード・パイプライン・導入の確定事項は [MVP 実行契約](mvp-contract.md) にまとめる。後続 Issue はこの契約を実装基準とする。

カタログと引数解析の仕様・実装範囲は [カタログと引数解析](parser.md) を参照する。カタログへの登録と、CLI で利用可能になった機能は区別する。

### 導入

`psbox init` は設定を表示するだけとし、ユーザーが確認して PowerShell プロファイルに追加する。モジュール読込時に対象の既存エイリアスを shim に置き換え、解除時には psbox が所有しているエイリアスだけを元へ戻す。元の cmdlet は `Get-ChildItem` などの正式名で利用できる。

### 設定コマンド

```sh
psbox config set allow-destructive true
psbox config set allow-destructive false
psbox config set explain false
psbox config list
```

設定は `os.UserConfigDir()` 配下の `psbox/config.json` にユーザー単位で保存する。優先順位は「環境変数 → 永続設定 → 既定値」とし、`PSBOX_ALLOW_DESTRUCTIVE=0` で一時的にガードを戻せる。

### CLI のサブコマンド

当初の `plan`（`--json` 対応）、`explain`、`doctor`、`init` に、永続設定を扱う `config` を加える。

## 後続 Issue で具体化する事項

- 各コマンドの Bash との意味の違い、非対応オプションの扱い。
- 各環境の CI 構成。

## #9 の実装状況

`config set` と `config list` を実装した。設定の読み書きと環境変数の解釈は `internal/config` に集約し、#8 の plan 基盤からも利用する。list は保存先と有効値・取得元（default / file / 環境変数名）を表示する。set は環境変数を解釈せず保存値を変更し、破損した既存ファイルは上書きしない。指定されていない既知キーは保存時も省略を維持する。

保存は同じディレクトリの一時ファイルを書き終えて閉じてから置換し、失敗時は一時ファイルを片付ける。macOS で既存ファイルの置換を検証し、Windows ネイティブでの置換は未検証。設定の読み込みと共通ガードへの適用は #8、実際のコマンド変換と shim による実行は後続 Issue で行う。

## #8 の実装状況

`plan` のテキスト・JSON 出力と `explain` の共通基盤を実装した。CLI はカタログによる解析後に設定を解決し、変換結果へリスクと削除ガードを適用する。JSON は MVP 契約のフィールドを常に出し、エラー時も同じエンベロープを使う。

`internal/render` に文字列リテラル・文字列配列の生成とコマンド変換の入口を置く。PowerShell が引用符として扱う通常の単一引用符と U+2018・U+2019・U+201A・U+201B を二重化し、ユーザー入力をデータとして埋め込む。`plan`・`explain` は PowerShell や対象コマンドを起動しない。`psbox ls` のみ、検証済みの変換ソースを PowerShell 7.x の子プロセスで実行する。

各コマンドの変換は #12〜#20 の範囲とし、現時点の `render.Render` は ls 以外のコマンドに未実装エラーを返す。成功・削除ブロックの出力とガードはテスト用変換処理で検証し、未実装コマンドを実行可能に見せるプランは返さない。詳細と追加方法は [plan・explain の基盤](plan.md) を参照する。

macOS + PowerShell 7.7.1 で文字列の往復と CLI へのネイティブ引数転送を検証した。Windows/UNC パスは文字列保持の検証であり、Windows 実機や Linux コンテナでの動作確認とは区別する。

## #10 の実装状況

`module/psbox` に PowerShell 7.6 以上・8.0 未満の安定版用 shim を追加した。Import-Module の ArgumentList で CLI の実ファイルのパスを受け取り、ProcessStartInfo.ArgumentList で argv を転送する。標準入力を閉じ、stdout と stderr を並行して読み取り、終了コードと JSON の必須型・コマンド・元の引数・リスク・入力方式を検証してから ScriptBlock を生成する。追加フィールドは無視する。

ラッパーは通常の関数とし、Bash の -i/-v などが PowerShell のパラメーターに束縛されないよう $args を維持する。steppable pipeline の begin/process/end/clean で入力を渡し、文字列以外の入力・出力を拒否する。説明は Console.Error に出し、成功ストリームと分離する。失敗は例外として呼出元に伝え、セッションを exit しない。設定の解釈は CLI に任せる。

既存グローバルエイリアスを保存し、読込失敗時と解除時には psbox 所有の定義だけ復元する。ReadOnly/Constant は変更せず拒否する。復元情報がない psbox 定義も拒否する。強制再読込では旧モジュールの解除で復元してから新しい状態を保存する。

mise run test:module でネイティブのテスト用 CLI を一時領域にビルドし、実行境界・JSON 拒否・パイプライン・説明・エイリアス復元を検証する。mise run check に含める。macOS + PowerShell 7.7.1 で確認済み。Windows 実機は #46、Linux コンテナは未検証。各コマンドの変換は引き続き #12〜#20 の範囲。

## #12 の実装状況

`ls` の変換と CLI 実行を実装した。`psbox ls` は変換済みソースを `pwsh` の子プロセスで実行し、PowerShell モジュールの shim は現在のセッションで実行する。既定はドット始まりを除いた項目名の名前順表示、`-a` はドット項目と `.`・`..`、`-l` は固定テキスト形式、`-lh` は読みやすいファイルサイズを出す。色は端末出力の場合だけ暗黙に自動判定し、リダイレクトでは ANSI エスケープを出さない。通常表示は端末出力では端末幅に合わせた縦方向の複数列、パイプ・リダイレクトでは1項目1行とし、`-l` は常に1項目1行にする。成功出力は文字列とし、FileInfo オブジェクトをパイプラインへ返さない。複数パスはディレクトリだけ見出しを付け、ファイル引数はその項目自体を表示する。空ディレクトリは出力しない。`-h` 単独は GNU と同じく一覧表示を変えない。実装範囲は `-a`、`-l`、`-h` と結合指定であり、完全な GNU 互換ではない。明示パスは `-LiteralPath` を使い、空白・日本語・引用符・Windows ドライブ/UNC パスをリテラルとして扱う。dot-file の扱いは Windows の Hidden 属性ではなく名前に基づく。

## v0.0.2 の手動配布

Windows 実機検証 #46 の前に v0.0.2 を公開する。バージョン更新を含む main のコミットにタグを付け、同じコミットから4バイナリをビルドする。モジュールは追加の psbox_0.0.2_module.zip（module/psbox/ 配下の psd1・psm1）として添付する。既存インストーラーは exe のみを配置するため、モジュール ZIP は bin 配下へ展開して明示的に Import-Module する。プロファイルは変更しない。Windows 検証と各コマンドの変換は未完了として公開する。自動公開パイプラインは追加しない。

## v0.0.3 の配布

ls の実装を含む main を検証後、`cmd/psbox/main.go` のバージョンを 0.0.3 に揃えてタグを作成する。`mise run package` は Windows/Linux の amd64・arm64 バイナリ、module/psbox のモジュール ZIP、SHA256SUMS を一つの配布ディレクトリへ作成する。既存タグの付け替えや既存アセットの上書きは行わない。

## v0.0.4 の配布

端末幅に応じた `ls` の複数列表示を含む main を検証し、CLI と PowerShell モジュールのバージョンを 0.0.4 に揃えてタグを作成する。`mise run package` で Windows/Linux の amd64・arm64 バイナリ、module/psbox のモジュール ZIP、SHA256SUMS を作成する。既存タグの付け替えや既存アセットの上書きは行わない。

## #50 の配布先整理

Releases と公開済み Dockerfile を利用する方針へ変更した。GHCR への新規バイナリ公開をやめ、ORAS と専用 publish スクリプトを削除する。package・インストーラー・Dockerfile とローカルの docker タスクは維持する。将来の公開自動化 #43 は Releases のみを対象とし、今回はワークフローを追加しない。
