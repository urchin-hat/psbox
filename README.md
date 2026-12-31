# psbox

BusyBox-inspired CLI & PowerShell module that translates common Bash commands into PowerShell cmdlets—with explainable output and safety guards.

PowerShell に不慣れなエンジニアが、`ls -la` などの Bash で慣れたコマンドをそのまま使えるようにする CLI と PowerShell モジュールです。

現在は設計と開発環境の初期構築の段階です。以下の機能は実装予定であり、コマンドを利用できる状態ではありません。合意事項と検討中の内容は [設計書](docs/design.md) に記録しています。

## 技術スタック

| 技術 | 役割 |
| --- | --- |
| Go | CLI、引数・フラグ解析、PowerShell への変換、リスク分類、テキスト・JSON のプラン表示 |
| JSON / `go:embed` | コマンドの変換ルールと注意事項を CLI に埋め込み |
| PowerShell 7.x (`pwsh`) | 日常利用するコマンドの shim と実行環境。モジュールは `.psm1` / `.psd1` で構成 |
| Go 標準のテスト | 引数解析、引用符・エスケープ、安全ガードなどの振る舞いを検証 |

対象は PowerShell 7.x のみです。Windows PowerShell 5.1 はサポートしません。開発環境は Go 1.27.5 と PowerShell 7.7.1 に固定しています。PowerShell の最低対応バージョンは今後決定します。

## 開発環境の構築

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

| コマンド | 用途 |
| --- | --- |
| `mise run doctor` | Go と PowerShell のバージョンを表示 |
| `mise run fmt` | Go コードを整形 |
| `mise run test` | `go test ./...` を実行 |
| `mise run vet` | `go vet ./...` を実行 |
| `mise run build` | Go パッケージをコンパイル |
| `mise run check` | テスト・静的検査・コンパイルを実行 |

Go を直接呼び出す場合も `mise exec -- go test ./...` のように実行できます。現時点の Go パッケージは足場のみで、動作テストや実行可能な CLI、PowerShell モジュールはまだありません。`doctor` は開発用タスクであり、実装予定の `psbox doctor` とは別です。PowerShell の動作テストはモジュールの実装時に追加します。

### 実行環境ごとの検証方針

| 環境 | 用途 |
| --- | --- |
| ローカル + mise | Go・PowerShell のバージョンを固定した日常開発と基本チェック |
| Microsoft 公式の Linux コンテナ | Linux 上の PowerShell モジュール・CLI 連携の動作検証 |
| Windows + PowerShell 7.x | パス、ファイル属性、エイリアスなど Windows 固有の挙動の検証 |

コンテナ検証には、PowerShell を同梱する Microsoft 公式の .NET SDK イメージ (`mcr.microsoft.com/dotnet/sdk`) を使用する方針です。[Microsoft の案内](https://learn.microsoft.com/en-us/powershell/scripting/install/powershell-in-docker) に従い、従来の PowerShell 専用イメージは採用しません。再現性のため、使用するタグ・ダイジェストと同梱 PowerShell のバージョンはコンテナ検証の実装時に確認・固定します。

現時点ではコンテナ用タスク・CI は未実装です。Linux コンテナでの成功だけで Windows 対応の検証完了とは扱いません。

## 予定している機能

- `ls`、`grep`、`cat`、`head`、`tail`、`find`、`wc`、`which`、`rm` の 9 コマンドに対応。
- `ls -la` のような結合短縮フラグを解釈し、PowerShell の cmdlet に変換。
- 変換先を `# -> <cmdlet>` として表示。説明はパイプライン出力に混ぜず、設定で無効化可能。
- 再帰・強制削除は既定でブロック。利用者が明示的に解禁でき、後から `psbox` コマンドで設定変更可能。
- `plan`、`explain`、`doctor`、`init` と設定管理用の `config` を提供予定。

## Bash との違い

PowerShell はオブジェクトをパイプラインで渡すため、Bash のテキスト処理と出力・接続の意味が異なる場合があります。また、正規表現は .NET の規則に従い、grep の基本・拡張正規表現や PCRE と完全互換ではありません。コマンドごとの対応範囲、文字コード、変換時の注意事項は設計・実装に合わせて明記していきます。

## AI を活用した開発

AI を活用したコーディングを大歓迎します。設計、実装、テスト、レビュー、ドキュメント作成に積極的に活用してください。AI の利用有無によらず、可読性、正確性、テストによる検証を重視します。
