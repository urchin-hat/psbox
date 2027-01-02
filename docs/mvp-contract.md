# MVP 実行契約

Issue #5 で、後続の実装が共有する CLI・設定・モジュールの境界を定義する。現時点の CLI は `help`・`version`・`config`・`ls` と `plan`・`explain` を実装している。ls の変換・実行以外のコマンド変換は未実装である。

最低対応は PowerShell 7.6。導入は設定表示方式、shim は Bash 風のテキスト出力を基本とする。以下を後続 Issue の実装基準とする。

## 対応環境

- PowerShell は安定版の 7.6 以上、8.0 未満を対象とする。Windows PowerShell 5.1 とプレビュー版は対象外。
- 配布対象は Windows/Linux の amd64・arm64。macOS はローカル開発・補助検証に使用する。
- Windows ネイティブの PowerShell で構築・利用できることを要件とし、WSL・Bash は必須にしない。
- 現在の開発用は PowerShell 7.7.1、固定コンテナは 7.6.11。Windows 実機と Linux コンテナの検証を分け、クロスビルドだけで動作確認済みとは扱わない。
- モジュール読込時と doctor で PowerShell の対象バージョンを確認する。Go CLI による plan の生成は PowerShell を起動せずに行える。`psbox ls` は対象バージョンの `pwsh` を起動する。

## CLI の責務

| サブコマンド | 責務 |
| --- | --- |
| `version` | バージョン表示。既存の `psbox 0.0.3` を維持 |
| `help [command]` | 全体または実装済みサブコマンドのヘルプを表示 |
| `ls [args...]` | ls の引数を解析・変換し、生成した PowerShell を `pwsh` で実行 |
| `plan [--json] [--] <command> [args...]` | 解析・設定適用・変換・リスク判定。対象操作は実行しない |
| `explain [--] <command> [args...]` | 同じプランを使い、変換先・対応オプション・注意事項・ガードの理由を表示。実行しない |
| `config set <key> <true\|false>` | ユーザー設定の変更 |
| `config list` | 有効値、取得元、保存先を表示 |
| `init [--module-path <path>]` | プロファイルへ追加する Import-Module 設定を出力。ファイルは書き換えない |
| `doctor` | CLI・PowerShell・モジュール・設定・競合の診断。設定を修復したりプロファイルを書き換えたりしない |

CLI のオプションは変換対象コマンドより前に置く。対象コマンド以降の引数は対象コマンドのパーサーに渡す。例: `psbox plan --json -- ls -la`。

### ヘルプ

- 引数なし、`psbox help`、`psbox --help`、`psbox -h` は同じ全体ヘルプを stdout に表示し、終了コード 0 を返す。
- `psbox help version` と `psbox version --help`・`psbox version -h` は version のヘルプを表示する。help 自身にも同じ形式でヘルプを提供する。
- 未知・未実装のコマンドやヘルプ対象、余分な引数は終了コード 2 とし、診断を stderr に出す。引数の一部に --help があるだけで誤りを無視しない。
- カタログの登録と CLI の実装完了を区別し、全体ヘルプには実装済みのサブコマンドだけを表示する。
- -h は CLI が所有する位置でのみヘルプとして解釈する。将来の `psbox plan ls -h` は ls のサイズ表示フラグであり、全体ヘルプへ置き換えない。

### 引数

- 引数は OS から受け取った argv として扱い、空白で再分割したりシェル文字列として再解釈したりしない。
- `-la` の結合はカタログに定義された短縮フラグだけに適用する。値を取るフラグ、find の `-name`・`-type` を区別する。
- `--flag=value` は定義済みの値付き長形式オプションだけで受け付ける。長形式オプションを自動的に追加する意味ではない。
- 対象コマンドの `--` 以降は位置引数とする。例: `psbox plan -- rm -- -draft.txt`。
- 未対応のコマンド・オプション、値の不足、不正な値、曖昧な組み合わせは使用法エラーとする。無視やネイティブコマンドへのフォールバックはしない。
- パス中の空白・日本語・単一引用符・ドル記号を維持する。Windows のドライブパスと UNC パスを考慮し、入力された区切り文字を一律に書き換えない。
- ホストの PowerShell が先に行った変数展開は復元しない。リテラルの `$` が必要な入力には PowerShell の単一引用符を使う。

## plan の JSON

`--json` の標準出力は UTF-8 の JSON オブジェクト1つと末尾改行だけにする。BOM、色、説明行、Go のログを混ぜない。

```json
{
  "schema_version": 1,
  "ok": true,
  "command": "ls",
  "args": ["-a", "."],
  "powershell": "Microsoft.PowerShell.Management\\Get-ChildItem -Force -LiteralPath '.' | Microsoft.PowerShell.Core\\ForEach-Object { $_.Name }",
  "input_mode": "none",
  "explain": true,
  "risk": "read",
  "requires_opt_in": false,
  "blocked": false,
  "caveats": [],
  "error": null
}
```

この例は、名前を文字列として返す ls -a の実行全体を示す。powershell にはテキスト化まで含め、shim は成功出力に追加の表示整形を行わない。

| フィールド | 契約 |
| --- | --- |
| `schema_version` | 整数の 1。互換性を壊す変更では増やす |
| `ok` | 解析・変換・ガード判定を完了したか。ブロックされた正常なプランでも true |
| `command` | 対象コマンド名。取得できない場合は null |
| `args` | 受け取った対象コマンドの引数の文字列配列。空文字と順序を維持 |
| `powershell` | 変換した PowerShell ソース文字列。失敗時は null。ブロック時もプレビューのため保持 |
| `input_mode` | `none` または `text`。入力方式の決定に失敗した場合は null |
| `explain` | 自動説明の有効値。設定を解釈できない場合は null |
| `risk` | `read` または `destructive`。rm はフラグにかかわらず destructive。判定不能時は null |
| `requires_opt_in` | rm の再帰・強制指定など、明示許可が必要か |
| `blocked` | 実行を拒否するか。変換失敗・設定エラーも true |
| `caveats` | 人向けの注意事項の文字列配列。ない場合も空配列 |
| `error` | null または `code`・`message` を持つオブジェクト |

ブロックされたプランは `ok: true`、`blocked: true`、`error: {"code":"destructive_blocked","message":"..."}`、終了コード 3 とする。許可設定により実行可能になっても、risk と requires_opt_in は変えない。

使用法エラーは `ok: false`、`blocked: true`、`powershell: null`、`error.code: "usage"` として終了コード 2。設定・入出力・内部エラーは終了コード 1 とし、code は `config`・`io`・`internal` を使う。JSON モードを認識できた場合はエラーも同じエンベロープを返す。ただし標準出力の書込失敗時は完全な JSON を保証できない。

モジュールは終了コードと JSON の両方を検証する。終了コード 0、schema_version 1、ok true、blocked false、error null、必要な型がすべて正しい場合だけ実行する。command・args が元の要求と一致することも確認する。欠落・未知のスキーマ・不正 JSON・終了コードとの矛盾は実行拒否とする。追加フィールドは無視できるが、未知の risk・input_mode は拒否する。

### 標準出力・標準エラーと終了コード

| 終了コード | 意味 |
| --- | --- |
| 0 | 成功、ヘルプ表示、実行可能なプラン |
| 1 | 設定・入出力・内部・診断の失敗 |
| 2 | 使用法、未対応のコマンド・フラグ、不正値 |
| 3 | 破壊操作ガードによるブロック |

- テキストの plan と explain はプランを stdout に出し、エラー理由は stderr に出す。ブロック時もプレビューは stdout に出せる。
- JSON モードの診断は error に集約し、stderr は原則空。stdout 自体の書込失敗時のみ stderr へ診断する。
- `psbox ls` は PowerShell の標準出力・標準エラーをそのまま転送し、PowerShell の終了コードを返す。pwsh が見つからない場合は終了コード 1 とする。
- `PSBOX_EXPLAIN=0` は shim の自動説明を抑止する。明示的な plan/explain の表示は抑止しない。
- shim の自動説明は、plan の explain が true の場合に `# -> <powershell>` として表示する。成功出力やパイプライン入力には混ぜず、stderr に出す。元の引数をそのまま含むため、秘密値を引数に指定すると説明にも現れる。
- shim は呼出しの成功・失敗を PowerShell の `$?` に反映する。失敗はエラーレコードとして伝え、呼出元のセッションを `exit` で終了しない。
- `$LASTEXITCODE` は Go の plan 呼出しによって変わるため、shim の結果としては保証しない。スクリプトからプロセス終了コードが必要なら呼出元が明示的に決める。
- grep のマッチなし、which の未検出は実装 Issue で定義する。Bash と同じプロセス終了コードを PowerShell 関数で一律に提供することは約束しない。

## 設定

保存先は Go の `os.UserConfigDir()` が返すディレクトリ配下の `psbox/config.json` とする。

| OS | 通常の保存先 |
| --- | --- |
| Windows | `%AppData%\psbox\config.json` |
| Linux | `$XDG_CONFIG_HOME/psbox/config.json`。未設定なら `$HOME/.config/psbox/config.json` |
| macOS | `$HOME/Library/Application Support/psbox/config.json` |

```json
{
  "schema_version": 1,
  "explain": true,
  "allow_destructive": false
}
```

- CLI のキー名は `explain` と `allow-destructive`。JSON 内は `explain` と `allow_destructive`。
- 優先順位は環境変数 → 保存設定 → 既定値。既定値は explain true、allow_destructive false。
- 環境変数は `PSBOX_EXPLAIN` と `PSBOX_ALLOW_DESTRUCTIVE`。未定義・空文字は指定なし、値は `0` または `1` のみ。それ以外は設定エラーとして実行を拒否する。
- `config set` の値は true/false のみ。未知のキー・不正値は使用法エラー。環境変数が設定されていても保存値は変更でき、list で上書きされていることを表示する。
- config が存在しない場合と、既知キーが欠けている場合は既定値を使う。存在する config の schema_version 欠落・不一致、不正 JSON、未知のキー、型不一致、読取失敗は設定エラー。破損を黙って初期化しない。
- 設定の解釈は Go 側に集約する。モジュールはファイルを直接読まず、plan に反映された判定を使う。
- 書込時は親ディレクトリを必要に応じて作り、同じディレクトリの一時ファイルから置換する。失敗時に元ファイルを先に削除しない。Windows でも検証する。
- MVP にシステム全体・リポジトリ単位の設定や独自の設定パス環境変数は追加しない。並行する config set の更新競合は対象外とし、単一ライターでの利用を前提とする。

## 削除のガード

- rm はすべて destructive。`-r` または `-f` があれば requires_opt_in true とする。結合・順不同の指定も同じ判定にする。
- 明示許可がない再帰・強制削除は、対話・非対話を問わずブロックする。確認プロンプトは出さない。
- `psbox config set allow-destructive true` または `PSBOX_ALLOW_DESTRUCTIVE=1` で解禁し、解禁後は毎回の確認なしで実行できる。
- `PSBOX_ALLOW_DESTRUCTIVE=0` は保存設定の true より優先し、一時的にガードへ戻す。
- フラグなしの rm はファイル削除のみを扱う。ディレクトリは再帰フラグなしでは拒否し、Remove-Item による意図しない対話確認へ移行させない。
- plan/explain はファイルを変更しない。ブロック状態のプランを shim が実行してはならない。
- テストではブロック時にファイルが残ることを確認する。実行する削除は明示許可したテスト専用の一時領域に限定する。

## PowerShell との境界

- `plan`・`explain` は cmdlet を実行しない。`psbox ls` は生成済みの ls ソースを PowerShell 7.6 以上・8.0 未満の子プロセスで実行する。PowerShell モジュールは従来どおり現在の PowerShell セッションで実行する。
- `psbox ls` は pwsh を `-NoProfile -NonInteractive -Command` で起動し、レンダラーが生成したソースを単一のプロセス引数として渡す。ユーザー引数をシェルコマンド文字列として結合せず、PowerShell の単一引用符リテラルとしてレンダリングする。
- モジュールから Go CLI を呼ぶときは引数配列を渡す。CLI のパスと argv をコマンド文字列へ連結しない。Standard 相当のネイティブ引数転送を呼出し範囲で使い、利用者の設定を永続的に変更しない。
- PowerShell ソースへの埋め込みは単一引用符リテラルを基本とし、単一引用符を2つに重ねてエスケープする。ユーザー入力を式・変数・スクリプトとして挿入しない。
- 実行には検証したソースから生成した ScriptBlock を使う。Invoke-Expression は使わない。ScriptBlock 化だけで入力が安全になるわけではなく、Go 側のレンダリングとテストで境界を保証する。
- cmdlet はモジュール修飾名で呼び、shim・エイリアスへ再帰しない。ファイルの明示パスには LiteralPath を使い、引数を構文として解釈させない。
- plan は現在のローカル環境向けに生成する。実行までにファイルが変化する可能性があり、プランは対象の固定・存在・削除成功を保証しない。

## テキストとパイプライン

- shim の成功出力は .NET の文字列とし、Bash 風の `ls | grep foo` を優先する。FileInfo、MatchInfo、計数用オブジェクト、Format-* の表示用オブジェクトは外へ出さない。rm は通常、成功出力なしとする。
- ls の既定出力は1項目1行の名前、find は検索結果のパス、which は検索結果のテキストとする。ls の `-l` は固定テキスト形式、`-lh` は読みやすいサイズを出し、`-h` 単独と空の詳細ディレクトリは使用法エラーまたは出力なしとして扱う。端末幅に依存する Format-Table や、暗黙の Out-String に頼らない。
- input_mode none はファイル・引数から処理するプラン。パイプライン入力がある場合は入力を黙って捨てずに使用法エラーとする。ls・find・which・rm はこの方式を使う。
- input_mode text は文字列パイプラインから処理するプラン。cat・head・tail・grep・wc でファイル指定がない場合に使う。パイプライン入力もファイル指定もない場合は使用法エラーとし、対話的な stdin 読取は MVP に含めない。grep -r と tail -f の入力条件は各コマンド Issue で具体化する。
- input_mode text の入力に文字列以外のオブジェクトがあれば、暗黙の ToString 変換をせず使用法エラーにする。ファイル指定とパイプライン入力の同時利用も拒否する。
- 文字列中の改行はデータとして扱い、CRLF と LF を行境界として処理する。通常の行出力は改行文字を含まない文字列を1行ごとに出し、空行も空文字列として維持する。幅による折返しやヘッダーは挿入しない。
- wc -c のファイル入力は実バイト数とする。文字列パイプライン入力には元のバイト列が残らないため、各文字列を UTF-8・BOM なしで符号化し、各入力要素の末尾に LF を1つ追加した場合のバイト数とする。元ファイルと同じ値になるとは限らない。
- Go の plan は対象データのパイプラインを受け取らない。モジュールはプランを得た後、文字列の入力を実行用 ScriptBlock へ渡す。head や tail -f を考慮し、入力全体を配列へ蓄積する前提にはしない。
- PowerShell のオブジェクトが必要なら、Get-ChildItem・Select-String などの正式な cmdlet を直接使う。MVP にオブジェクト出力への切替設定は設けない。

## 導入・エイリアスの有効化と復元

- `psbox init` はプロファイルへ追加する PowerShell の設定を stdout に表示する。ユーザーが確認して自分の `$PROFILE` に追加する。プロファイルの作成・追記・実行ポリシー変更は自動で行わない。
- モジュールは実行ファイルの隣の `module/psbox/psbox.psd1` を基本の配置とする。開発用の bin/ からは、その親ディレクトリの module/psbox/psbox.psd1 も候補にする。それ以外の場所は `init --module-path <path>` で指定する。カレントディレクトリは暗黙に検索しない。
- 解決した絶対パスを、単一引用符を適切にエスケープした Import-Module 設定として出力する。CLI の絶対パスもモジュール引数として渡し、モジュールはその実行ファイルを呼ぶ。パス未解決・モジュール不存在の場合は終了コード 1 とし、壊れた設定を出力しない。
- モジュールの読込で ls・grep・cat・head・tail・find・wc・which・rm を有効化する。対話利用するグローバルスコープのエイリアスをモジュール修飾された shim 関数へ向け、既存の同名エイリアスを置き換える。元の関数・cmdlet・実行ファイルは削除しない。
- 置換前のエイリアスの有無・定義・オプション・説明を保存する。書換不能なエイリアスがあれば、それを強制変更せずモジュール読込を失敗させる。途中まで有効化した場合も元の状態に戻す。
- `Remove-Module psbox` で有効化したエイリアスを解除する。現在の定義が psbox 所有のままであれば保存したエイリアスを復元し、元がなければ削除する。読込後にユーザーが変更した定義は上書きしない。
- 再読込・強制再読込で、psbox 自身のエイリアスを復元先として保存し直さない。復元情報を失う場合は変更前に拒否する。独自のローカルスコープにある競合はグローバルな変更では解決しないため doctor で案内する。
- Get-ChildItem などの正式な cmdlet 名は利用可能なままとする。init 出力をプロファイルから外せば、新しいセッションでは psbox を有効化しない。
- CLI バイナリだけでモジュールが同梱済みとは扱わない。将来のモジュール取得・配置手順は #11・#22 で文書化する。

## 後続 Issue で具体化する範囲

- #7: カタログとパーサーの型、各コマンドの許容引数。
- #8: JSON 契約、引用符・エスケープ、CLI エラー処理。
- #9: ユーザー設定と永続化。
- #10・#11: モジュールの入出力、エイリアスの有効化・復元、init/doctor。
- #12〜#20: 各コマンドの具体的な Bash との差、非対応の組み合わせ、ワイルドカード、文字コード、リンク・ジャンクションの扱い。
- #6・#21: Windows 実機と CI。ここに記載した対応環境と、実際に検証済みの環境を混同しない。
