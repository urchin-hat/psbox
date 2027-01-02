# psbox

<img src="assets/psbox-icon.png" alt="psbox のマルチツール型 PowerShell アイコン" width="160">

[![Version: 0.0.4](https://img.shields.io/badge/version-0.0.4-blue)](https://github.com/urchin-hat/psbox/releases/latest)
[![Deploy: published manually](https://img.shields.io/badge/deploy-published%20manually-brightgreen)](https://github.com/urchin-hat/psbox/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/urchin-hat/psbox)](go.mod)
[![PowerShell: 7.x](https://img.shields.io/badge/PowerShell-7.x-blue)](docs/design.md)
[![License: MIT](https://img.shields.io/github/license/urchin-hat/psbox)](LICENSE)

> [!IMPORTANT]
> **開発中です。** 現時点で利用できる CLI は `help`・`version`・`config`・`ls`・`plan`・`explain` です。Bash コマンドのうち `ls` の変換・実行を実装済みで、その他は未実装です。PowerShell モジュールの共通基盤は開発用に読込できます。

BusyBox-inspired CLI & PowerShell module that translates common Bash commands into PowerShell cmdlets—with explainable output and safety guards.

PowerShell に不慣れなエンジニアが、`ls -la` などの Bash で慣れたコマンドをそのまま使えるようにする CLI と PowerShell モジュールです。

`psbox version` は `psbox 0.0.4` を表示します。合意事項と検討中の内容は [設計書](docs/design.md) に記録しています。

## CLI の使い方

引数なしで起動するとヘルプを表示します。ヘルプは標準出力へ表示し、終了コード 0 を返します。

```powershell
psbox
psbox help
psbox --help
psbox -h
psbox help version
psbox version --help
psbox version
psbox ls --help
psbox ls -la ./src
```

ソースからは `mise run run -- help` で試せます。ヘルプには実装済みのコマンドだけを掲載し、カタログ登録済みでも未実装の変換コマンドは利用できません。

## 変換プランの確認

```sh
psbox help plan
psbox help explain
psbox plan --json -- ls -a
psbox explain -- ls -a
```

`plan` は変換プランをテキストまたは JSON で、`explain` は同じプランと対応オプションを表示するためのコマンドです。対象操作を実行せず、PowerShell も起動しません。`PSBOX_EXPLAIN=0` でも明示的な表示は抑止しません。

**現在は `ls` の変換を実装済みで、残りの8コマンドは未実装です。** 未実装コマンドの `plan`・`explain` は終了コード 2 となります。JSON モードでは `ok: false`、`blocked: true`、`powershell: null`、`error.code: "usage"` を返し、stderr は空です。テキストモードでは stderr に未実装の理由を表示します。成功プランと削除ブロック（終了コード 3）の出力は、テスト用変換処理で検証しています。

## `ls` の実行とプレビュー

```sh
psbox ls
psbox ls -a
psbox ls -l
psbox ls -la
psbox ls -lh ./src ./docs
```

`psbox ls` は GNU `ls` に近い既定動作で名前順に一覧を出し、ドット始まりの項目は通常隠します。対応するオプションは `-a`、`-l`、`-h` と結合指定です。`-a` は隠し項目と `.`・`..` を表示し、`-l` は詳細表示、`-h` は `-l` と併用したときにサイズを読みやすく表示します（単独では表示を変えません）。色は端末出力で暗黙に自動判定し、パイプやリダイレクトには ANSI エスケープを出しません。その他の GNU `ls` オプションや、GNU 固有の権限・所有者・inode 表示などは未対応で、完全互換ではありません。未対応オプションは実行せず、使用法エラーにします。引数は既存の PowerShell 変換へ渡し、`pwsh` の子プロセス内で実行します。PowerShell 7.6 以上・8.0 未満が必要です。変換ソースを確認する場合は `plan` または `explain` を使います。

プレビューだけを行う場合は `plan` または `explain` を使います。これらは対象操作を実行しません。

```sh
psbox plan -- ls
psbox plan -- ls -a
psbox plan -- ls -l
psbox plan -- ls -la
psbox plan -- ls -lh ./src ./docs
```

`ls` は `Get-ChildItem -LiteralPath` を使い、-a は隠し項目と `.`・`..` を含め、-l は詳細テキスト、-lh は詳細表示と読みやすいサイズを出します。通常表示は端末では端末幅に応じた縦方向の複数列、パイプ・リダイレクトでは1項目1行です。`-l` は端末でも1項目1行です。FileInfo オブジェクトはパイプラインへ返しません。複数パスではディレクトリに見出しを付け、ファイル引数はその項目自体を表示します。-h 単独では表示を変えず、空ディレクトリでは出力なしです。空白・日本語・Windows のドライブ/UNC パスはリテラルパスとして扱います。

CLI のオプションは対象コマンドより前に置きます。`psbox plan ls -h` の `-h` は ls のフラグです。`psbox plan --json -- rm -- -draft.txt` では、最後の `--` によって `-draft.txt` をパスとして扱います。argv の空文字や順序は維持しますが、ホストの PowerShell が先に展開した変数は復元しません。リテラルの `$` が必要なら PowerShell の単一引用符を使ってください。

JSON・エラー処理と後続実装への接続は [plan・explain の基盤](docs/plan.md) を参照してください。

## ユーザー設定

```sh
psbox config list
psbox config set explain false
psbox config set allow-destructive true
psbox config set allow-destructive false
```

`config list` は保存先と、有効値・取得元（`default`、`file`、環境変数名）を表示します。既定値は説明表示あり・破壊操作の許可なしです。設定の優先順位は環境変数 → 保存設定 → 既定値です。`PSBOX_EXPLAIN` と `PSBOX_ALLOW_DESTRUCTIVE` は `0` / `1` のみ受け付け、空文字は指定なしとして扱います。例えば `PSBOX_ALLOW_DESTRUCTIVE=0` は保存された許可を一時的に無効にします。

保存先は `os.UserConfigDir()` 配下の `psbox/config.json` です。通常、Windows は `%AppData%`、macOS は `~/Library/Application Support`、Linux は `$XDG_CONFIG_HOME`（未設定なら `~/.config`）の配下です。`config set` は環境変数による上書き中でも保存値を変更できます。設定の破損・不正な値・読み書きの失敗は終了コード 1、不正な引数は 2 とし、破損ファイルを初期化しません。

設定の保存・表示に加え、`ls` の実行時は説明設定を適用します。削除ガード付き実行とほかのコマンドの実行は、後続の変換実装で利用できるようになります。

## 技術スタック

| 技術 | 役割 |
| --- | --- |
| Go | CLI、引数・フラグ解析、PowerShell への変換、`ls` の実行、リスク分類、テキスト・JSON のプラン表示 |
| JSON / `go:embed` | コマンドの変換ルールと注意事項を CLI に埋め込み |
| PowerShell 7.x (`pwsh`) | `ls` 変換の実行環境と日常利用するコマンドの shim。モジュールは `.psm1` / `.psd1` で構成 |
| Go 標準のテスト | 引数解析、引用符・エスケープ、安全ガードなどの振る舞いを検証 |

対象は安定版 PowerShell 7.6 以上・8.0 未満です。Windows PowerShell 5.1 はサポートしません。開発環境は Go 1.27.5 と PowerShell 7.7.1 に固定しています。CLI・設定・導入・パイプラインの実装基準は [MVP 実行契約](docs/mvp-contract.md) を参照してください。

## 開発環境の構築

### Windows（PowerShell 7.x）

Windows Terminal などで **PowerShell 7.6 以上・8.0 未満の安定版**を開いて作業します。すでに 7.7.1 が入っていれば利用できます。WSL・Git Bash は不要です。

Git・mise・PowerShell 7 が未導入の場合は、WinGet が使える環境で不足分をインストールしてください。導入済みのものはスキップします。

```powershell
winget install --exact --id Git.Git --source winget
winget install --exact --id jdx.mise --source winget
winget install --exact --id Microsoft.PowerShell --source winget
```

導入後はターミナルを開き直し、PowerShell 7 のタブで以下を確認します。`powershell.exe`（Windows PowerShell 5.1）ではなく、`pwsh.exe` を使用してください。

```powershell
$PSVersionTable.PSVersion
[System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
Get-Command git, mise, pwsh
git --version
mise --version
```

[mise の Windows 導入手順](https://mise.jdx.dev/installing-mise.html)と [PowerShell の公式導入手順](https://learn.microsoft.com/en-us/powershell/scripting/install/installing-powershell-on-windows)も参照できます。

次にリポジトリを取得します。すでに取得済みなら、そのディレクトリへ移動して以降の手順を実行してください。保存先は変更できます。

```powershell
$workspace = Join-Path $HOME 'source'
New-Item -ItemType Directory -Path $workspace -Force | Out-Null
Set-Location $workspace
git clone https://github.com/urchin-hat/psbox.git
Set-Location .\psbox

Get-Content .\mise.toml
mise trust
mise install
mise run doctor
mise run fmt
mise run check
mise run run -- version
.\bin\psbox.exe version
```

`mise.toml` を確認してから `mise trust` を実行します。Go・PowerShell は固定バージョンで導入されます。プロファイルへの mise の有効化設定や、psbox の PATH への追加は、この確認には必要ありません。

`mise run check` が成功し、最後の2コマンドがどちらも `psbox 0.0.4` を表示すれば、ローカルのビルドと実行を確認できます。途中でエラーが出た場合は、その段階を解消してから進めてください。Bash コマンド変換は `ls` のみ実装済みです。モジュールの確認は後述の `mise run test:module` を使用します。

`mise run check` の Docker 起動スクリプトテストは模擬コマンドを使うため、Docker のインストール・起動は不要です。コンテナも試す場合だけ Docker Desktop を導入し、Linux containers モードで以下を実行してください。

```powershell
mise run docker -- -Command 'psbox version'
```

Windows で困ったとき:

- `git`・`mise`・`pwsh` が見つからない場合はターミナル全体を開き直し、`Get-Command git, mise, pwsh` で PATH を確認します。
- `go` を直接呼べない場合でも、`mise exec -- go version` で使用できます。`mise run doctor` は mise が選択した開発用ツールを表示します。
- `.ps1` の実行ポリシーで拒否された場合は `Get-ExecutionPolicy -List` で確認します。ローカルスクリプトの実行を許可する場合は、現在のセッションだけに `Set-ExecutionPolicy -Scope Process -ExecutionPolicy RemoteSigned` を適用してから再実行できます。組織の管理ポリシーが設定されている場合はそちらが優先されます。
- 空白・日本語を含むパスでも確認する場合は、保存先を変更したチェックアウトで同じ手順を実行してください。パスを引数に直接書くときは引用符で囲みます。

Windows 実機での検証結果は [Issue #6](https://github.com/urchin-hat/psbox/issues/6) で追跡します。OS・CPU、PowerShell と mise のバージョン、チェックアウト先に空白・日本語があるか、改行設定（`git config --show-origin --get core.autocrlf`）、失敗したコマンドとエラーを記録してください。macOS の構文確認やクロスビルドの成功だけでは Windows の動作確認済みとは扱いません。

### macOS / Linux

Git と [mise](https://mise.jdx.dev/getting-started.html) を事前にインストールしてください。Go と PowerShell は `mise.toml` の指定に従って導入します。

```sh
git clone https://github.com/urchin-hat/psbox.git
cd psbox
mise trust
mise install
mise run doctor
mise run check
```

上記のコマンドは既存のシェルから実行できます。`mise run` と `mise exec` は mise が導入したツールを使用するため、シェルへの mise の有効化設定は必須ではありません。`mise trust` は、このリポジトリの設定を確認したうえで実行してください。

### Windows へのインストール

PowerShell 7.x で次の1行を実行します。管理者権限は不要です。最新リリースの Windows amd64 または arm64 バイナリを `%LOCALAPPDATA%\psbox\bin\psbox.exe` に配置し、ユーザー環境変数 `Path` に配置先を追加します。

```powershell
irm https://raw.githubusercontent.com/urchin-hat/psbox/main/scripts/install.ps1 | iex
```

再実行するとバイナリを更新し、`Path` の重複登録は避けます。実行中のターミナルでもすぐに `psbox.exe` を使用できます。

アンインストールする場合は次の1行を実行します。`%LOCALAPPDATA%\psbox` とユーザー `Path` の該当エントリを削除します。

```powershell
irm https://raw.githubusercontent.com/urchin-hat/psbox/main/scripts/uninstall.ps1 | iex
```

PowerShell 7.6 以上を対象とし、Windows PowerShell 5.1 はサポートしません。

### 共通の開発タスク

| コマンド | 用途 |
| --- | --- |
| `mise run doctor` | Go と PowerShell のバージョンを表示 |
| `mise run fmt` | Go コードを整形 |
| `mise run test` | `go test ./...` を実行 |
| `mise run vet` | `go vet ./...` を実行 |
| `mise run build` | `bin/psbox`（Windows では `bin/psbox.exe`）をビルド |
| `mise run run -- version` | ソースから `psbox version` を実行 |
| `mise run check` | テスト・静的検査・コンパイルを実行 |
| `mise run package` | Windows/Linux の amd64・arm64 バイナリと SHA256SUMS を作成 |
| `mise run docker` | 開発用イメージをビルドし、PowerShell の対話セッションを起動 |
| `mise run test:docker` | Docker を起動せず、起動スクリプトの引数・エラー処理をテスト |
| `mise run test:installer` | ユーザー PATH 永続化を模擬してインストーラー・アンインストーラーをテスト |

Go を直接呼び出す場合も `mise exec -- go test ./...` のように実行できます。CLI は `help`・`version`・`config`・`ls`・`plan`・`explain` に対応し、未知のコマンド・ヘルプ対象・余分な引数は標準エラーに診断を表示して終了コード 2 を返します。`doctor` は開発用タスクであり、実装予定の `psbox doctor` とは別です。Go テスト内で PowerShell の文字列リテラルとネイティブ引数転送を検証します。`pwsh` がない環境では該当テストをスキップするため、固定ツールが揃う `mise run check` を推奨します。モジュールの実行境界は `mise run test:module` で検証します。

`test:installer` は実際のユーザー PATH を変更せず、メモリ上の値で追加・重複防止・削除を検証します。パス解決・配布アセット選択も各 OS で実行します。Windows では一時ディレクトリ内のアンインストールを確認し、macOS/Linux ではその統合確認をスキップして非対応 OS の拒否を検証します。成功しても Windows のユーザー PATH 永続化そのものを実機確認したことにはなりません。

### バイナリの手動配布

配布対象は Windows と Linux の amd64・arm64 です。macOS はローカル開発に使用しますが、配布バイナリには含めません。

```sh
mise run package
```

`dist/0.0.4/` に OS・CPU 名を含む4つの実行ファイル、モジュール ZIP、`SHA256SUMS` を作成します。バージョンの既定値は `cmd/psbox/main.go` の `0.0.4` です。手動の Go ビルドでは `-ldflags "-X main.version=..."` で上書きできますが、配布タスクはソースの既定値を使用します。

配布先は [GitHub Releases](https://github.com/urchin-hat/psbox/releases) です。CLI のバージョン・公開タグ・ビルド元コミットを揃え、検証したコミットにタグを付けて手動公開します。既存タグの付け替えや同一バージョンのアセット上書きは行いません。自動公開パイプラインはまだ用意していません。

バイナリ、モジュール、チェックサムの公開例:

```sh
gh release create v0.0.4 --verify-tag --draft --title "psbox 0.0.4" --notes-file release-notes.md
gh release upload v0.0.4 dist/0.0.4/*
gh release edit v0.0.4 --draft=false --latest
```

公開前に配布物・チェックサム・リリースノートを確認します。モジュール ZIP は `module/psbox/` の `psd1`・`psm1` を含みます。配置方法はリリースノートを参照してください。

冒頭のバージョン・配布状況のバッジは手動更新です。CI/CD の実行結果を示すものではありません。

利用者はリリースページまたは GitHub CLI で取得できます。

```sh
gh release download v0.0.4 --repo urchin-hat/psbox --dir ./psbox-download
```

Windows PowerShell 7.x（amd64）の例:

```powershell
Get-Content ./psbox-download/SHA256SUMS
Get-FileHash ./psbox-download/psbox_0.0.4_windows_amd64.exe -Algorithm SHA256
./psbox-download/psbox_0.0.4_windows_amd64.exe version
```

Linux（amd64）の例:

```sh
cd psbox-download
sha256sum --check SHA256SUMS
chmod +x psbox_0.0.4_linux_amd64
./psbox_0.0.4_linux_amd64 version
```

Windows ではハッシュが `SHA256SUMS` の対応行と一致することを確認してください。arm64 の環境ではファイル名の `amd64` を `arm64` に読み替えます。

### 実行環境ごとの検証方針

| 環境 | 用途 |
| --- | --- |
| ローカル + mise | Go・PowerShell のバージョンを固定した日常開発と基本チェック |
| Microsoft 公式の Linux コンテナ | Linux 上の PowerShell モジュール・CLI 連携の動作検証 |
| Windows + PowerShell 7.x | パス、ファイル属性、エイリアスなど Windows 固有の挙動の検証 |

コンテナ検証には、PowerShell を同梱する Microsoft 公式の .NET SDK イメージを使用します。[Microsoft の案内](https://learn.microsoft.com/en-us/powershell/scripting/install/powershell-in-docker) に従い、従来の PowerShell 専用イメージは採用しません。

Dockerfile は `mcr.microsoft.com/dotnet/sdk:10.0-noble` をダイジェストで固定し、同梱 PowerShell は 7.6.11 です。ローカルの mise は 7.7.1 を使用するため、異なる 7.x の環境で確認できます。ビルド用の `golang:1.27.5-bookworm` もダイジェストで固定しています。ベースイメージを更新する際は同梱バージョンも再確認します。

### Docker で試す

Docker Desktop または Docker Engine を別途導入・起動し、`docker info` が成功することを確認してください。Windows では **Linux containers** モードを使用します。Docker 自体は mise では導入しません。

```sh
mise run docker
```

起動した PowerShell 内で次を実行できます。

```powershell
psbox version
Get-Location
exit
```

非対話で実行する場合は `-Command` を渡します。コマンド全体を引用符で囲み、ホスト側での展開を避けてください。

```sh
mise run docker -- -Command 'psbox version'
mise run docker -- -Command 'Get-Host; psbox version'
```

タスクは毎回 `psbox-dev:local` をビルドしてから起動します。初回はベースイメージのダウンロードが必要です。Go はビルド段階だけに含め、実行用コンテナにはビルド済み `psbox` を配置します。

作業ディレクトリは `/workspace` です。`.dockerignore` で選んだソース・ドキュメントをイメージへコピーし、ホストのディレクトリはマウントしません。ホストで変更したらタスクを再実行してください。コンテナ内の変更は終了時に破棄され、ホストへは反映されません。`.git`、エージェント設定、`bin/`、`dist/` はビルドコンテキストに含めません。

非対話実行には TTY を割り当てず、コンテナの終了コードをタスクへ返します。対話セッションは端末から起動してください。`mise run check` に含まれる起動スクリプトのテストは Docker 不要ですが、実際のコンテナ起動は別途上記コマンドで確認します。

CI は未実装です。Linux コンテナでの成功だけで Windows 対応の検証完了とは扱いません。

## 予定している機能

- `ls` の変換・実行を実装済み。残りの `grep`、`cat`、`head`、`tail`、`find`、`wc`、`which`、`rm` は未実装。
- `ls -la` のような結合短縮フラグを解釈し、PowerShell の cmdlet に変換して実行。
- 変換先を `# -> <cmdlet>` として表示。説明はパイプライン出力に混ぜず、設定で無効化可能。
- 再帰・強制削除は既定でブロック。利用者が明示的に解禁でき、後から `psbox` コマンドで設定変更可能。
- `plan`・`explain` の共通基盤を実装済み。残りのコマンド変換、`doctor`・`init` は提供予定。

## Bash との違い

PowerShell 自体はオブジェクトをパイプラインで渡しますが、psbox の shim は Bash 風の連携を優先し、成功出力をテキストへ揃える設計です。オブジェクトが必要な場合は Get-ChildItem・Select-String などの正式な cmdlet を使います。正規表現は .NET の規則に従い、grep の基本・拡張正規表現や PCRE と完全互換ではありません。コマンドごとの対応範囲、文字コード、変換時の注意事項は設計・実装に合わせて明記していきます。

## AI を活用した開発

AI を活用したコーディングを大歓迎します。設計、実装、テスト、レビュー、ドキュメント作成に積極的に活用してください。AI の利用有無によらず、可読性、正確性、テストによる検証を重視します。

## PowerShell shim の開発用読込

プロファイルを読み込まない独立した PowerShell 7.x セッションで実行します。モジュールはまだ配布バイナリに同梱されていません。

```powershell
mise run build
Import-Module ./module/psbox/psbox.psd1 -ArgumentList (Resolve-Path ./bin/psbox.exe).Path
ls -la
Remove-Module psbox
```

Windows の例です。macOS/Linux の開発用バイナリは `./bin/psbox` を指定します。モジュールを読み込むと `ls -la` は現在の PowerShell セッション内で実行されます。直接 CLI を使う場合は `psbox ls -la` を実行します。既存エイリアスは読込時に切り替え、解除時には元へ戻します。読込後にユーザーが変更した定義は上書きしません。正式な `Get-ChildItem` などは利用可能です。

```powershell
mise run test:module
mise run check
```

テストは一時領域のネイティブ CLI を使い、成功プラン・拒否・引数転送・パイプライン・エイリアス復元を検証します。実際の削除・プロファイル更新・永続設定の変更は行いません。Windows 実機での確認は [Issue #46](https://github.com/urchin-hat/psbox/issues/46) で追跡します。
