# psbox

BusyBox-inspired CLI & PowerShell module that translates common Bash commands into PowerShell cmdlets—with explainable output and safety guards.

PowerShell に不慣れなエンジニアが、`ls -la` などの Bash で慣れたコマンドをそのまま使えるようにする CLI と PowerShell モジュールです。

現在は設計段階です。以下は実装予定の構成・機能であり、インストールして利用できる状態ではありません。合意事項と検討中の内容は [設計書](docs/design.md) に記録しています。

## 技術スタック

| 技術 | 役割 |
| --- | --- |
| Go | CLI、引数・フラグ解析、PowerShell への変換、リスク分類、テキスト・JSON のプラン表示 |
| JSON / `go:embed` | コマンドの変換ルールと注意事項を CLI に埋め込み |
| PowerShell 7.x (`pwsh`) | 日常利用するコマンドの shim と実行環境。モジュールは `.psm1` / `.psd1` で構成 |
| Go 標準のテスト | 引数解析、引用符・エスケープ、安全ガードなどの振る舞いを検証 |

対象は PowerShell 7.x のみです。Windows PowerShell 5.1 はサポートしません。Go と PowerShell 7.x の最低対応バージョンは今後決定します。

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
