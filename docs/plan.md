# plan・explain の基盤

#8 は共通の解析・設定適用・表示を担当し、各コマンドの変換は #12〜#20 で追加する。現時点では ls のみ変換が実装済みで、`psbox ls` は変換結果を実行する。`plan` と `explain` は引き続きプレビュー専用であり、PowerShell を起動しない。

## 使用例

```sh
psbox help plan
psbox plan --json -- ls -a
psbox explain -- ls -a
```

`plan --json -- ls -a` は終了コード 0 で変換結果を JSON に返すが、対象操作は実行しない。ls 以外の未実装コマンドは終了コード 2 で `error.code` に usage を返す。例えば `psbox plan --json -- grep pattern` の powershell は null、ok は false、blocked は true となる。`explain -- grep pattern` も終了コード 2 で、stderr に以下を表示する。

```text
psbox: usage: grep: command conversion is not implemented
```

対象コマンドを省略した場合も JSON で診断する。

```sh
psbox plan --json --
```

終了コードは 2、stderr は空、stdout は以下のオブジェクト1つと末尾改行になる。

```json
{"schema_version":1,"ok":false,"command":null,"args":[],"powershell":null,"input_mode":null,"explain":null,"risk":null,"requires_opt_in":false,"blocked":true,"caveats":[],"error":{"code":"usage","message":"a target command is required"}}
```

## 処理と出力

1. CLI のオプションを対象コマンドより前で解釈する。`--json` は plan だけが受け付ける。ヘルプは `plan -h` / `explain --help` のように単独で指定する。
2. 対象コマンドと残りの argv をカタログ・パーサーへ渡す。対象側の `--` と CLI 側の `--` は別々に扱い、対象以降の `-h`・`--json` を CLI のオプションにはしない。
3. 設定を読み込み、環境変数 → 保存値 → 既定値の順で解決する。不正な設定は変換前に拒否する。
4. `render.Render` に解析済みの要求を渡す。未実装なら usage、不明な変換エラーや空のソース・未知の入力方式なら internal として拒否する。
5. 完成した変換にはリスクと明示許可のガードを適用する。rm は常に destructive、再帰・強制指定は requires_opt_in が true。許可されてもこの分類は変えない。
6. JSON またはテキストを出力する。`explain` は同じ処理を使い、テキストに対応オプションを加える。明示表示は explain 設定が false でも出力する。

JSON のフィールド・終了コードは [MVP 実行契約](mvp-contract.md) に従う。args と caveats は空でも配列とし、不明な値は規定の null を使う。CLI の不正オプションがあっても、対象コマンド前で `--json` を認識できた場合は JSON のエラーを返す。対象以降の `--json` は JSON モードを有効にしない。

変換成功時、テキストは変換先・リスク・入力方式・ブロック状態・注意事項を stdout に表示する。ガードによるブロックでもプレビューを保持し、理由を stderr に表示して終了コード 3 を返す。JSON の診断は error に集約し、stdout の書込失敗時のみ stderr に診断して終了コード 1 を返す。stdout が壊れている場合は完全な JSON を保証しない。

## 後続コマンドの追加

`internal/render.Render` のディスパッチに、実装・検証済みの変換だけを追加する。カタログの cmdlet と Bash の引数を単純に連結するフォールバックは設けない。

コマンド固有の使用法エラーは `render.ErrUsage`、未実装は `render.ErrUnsupported` をラップして返す。それ以外のエラーは internal として扱う。

変換は `render.Translation` として以下を返す。

- Source: 成功出力のテキスト化まで含む、実行全体の PowerShell ソース。
- InputMode: ファイル・引数入力なら none、文字列パイプラインなら text。コマンド固有の組み合わせも変換実装側で検証する。
- Caveats: カタログの注意事項に追加する、変換固有の注意事項。

ユーザーの文字列は `render.Literal`、文字列配列は `render.StringArray` で埋め込む。コマンド名・パラメーター名・スクリプト構文は実装側の固定テンプレートから選び、ユーザー入力を構文に挿入しない。明示パスには LiteralPath、cmdlet にはモジュール修飾名を使う。改行・空白・ドル記号・バッククォート・Windows/UNC の区切り文字を再解釈や正規化しない。

## 検証範囲

Go テストで成功・ブロック・使用法・設定・内部・出力エラー、JSON の単一オブジェクトと必須フィールド、CLI/対象のオプション境界を検証する。成功・ブロックの共通処理にはテスト用変換関数を注入し、製品の CLI には登録しない。削除テストは実行せず、一時ファイルが残り、ソースに含む書込処理も実行されないことを検証する。

`pwsh` が利用可能なら、Go テストから PowerShell 7.x を起動して次も検証する。`psbox ls` の統合テストは一時領域のディレクトリだけを対象にし、正常出力・引数リテラル化・コマンドレットエラーを確認する。

- 空文字・Unicode・引用符（通常および typographic）・改行・ドル記号・バッククォート・Windows/UNC パスの往復。
- 一時領域への書込みを試みる文字列を埋め込んでも、コードとして実行されないこと。
- PowerShell から実際の CLI に渡した argv が、JSON の args と一致すること。

これらはタイムアウト付きで実行し、pwsh がなければ明示的にスキップする。固定された開発ツールを使う `mise run check` で検証する。macOS + PowerShell 7.7.1 では確認済み。Windows 実機と Linux コンテナでの実行は未検証。
