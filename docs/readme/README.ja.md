<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/en-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="../../.github/banner/en-light.webp">
    <img alt="Spruce — Know what you can delete, before you delete it." src="../../.github/banner/en-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <a href="README.zh-CN.md">简体中文</a> |
  <a href="README.zh-TW.md">繁體中文</a> |
  <strong>日本語</strong> |
  <a href="README.ko.md">한국어</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml"><img alt="リリース" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml/badge.svg"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/releases"><img alt="最新リリース" src="https://img.shields.io/github/v/release/nsgo-dev/spruce-app?sort=semver"></a>
  <a href="../../LICENSE"><img alt="ライセンス" src="https://img.shields.io/github/license/nsgo-dev/spruce-app"></a>
  <a href="#対応プラットフォーム"><img alt="プラットフォーム" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey"></a>
</p>

<p align="center">
  macOS と Windows 向けのデスクトップディスククリーナー・システム保守アプリ。Go と <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> で実装。公式サイト: <a href="https://spruce.yldm.ai">spruce.yldm.ai</a>。
</p>

<p align="center">
  <img src="../../docs/assets/overview-ready.png" alt="Spruce の概要画面：解放可能な容量と推奨カード">
</p>

アプリとコマンドラインは英語、簡体字中国語、繁体字中国語、日本語、韓国語に対応しています。「設定 → 一般」で言語を選ばない限り、システムの言語に従います。

## 機能

- **概要と推奨カード。** 起動時とバックグラウンドでシステム不要ファイル、開発者ファイル、インストーラーを自動チェックし、理由と結果を明示したカードで提案します。
- **取り消しと操作履歴（macOS）。** ゴミ箱移動はトーストから即座に取り消せるほか、「履歴」から 30 日以内の項目をまとめて、または 1 件ずつ既存ファイルを上書きせず元に戻せます。
- **スペース解析と増加推移。** 任意のフォルダーをツリーマップと大容量ファイル一覧で可視化し、90 日間の日次スナップショットで 24 時間・7 日・30 日の増加を表示します。[Claude Code](https://claude.com/claude-code)、[Codex](https://github.com/openai/codex)、Antigravity CLI のいずれかがあれば、見慣れないフォルダーが何かを尋ねられます。ボタンを押すと画面に表示されたパス、種類、サイズ、日付が送信されます。ファイルの中身は送信されません。
- **開発者向けクリーンアップ。** 休止プロジェクトのビルド出力（Node、Rust、Maven、Gradle、Python、.NET、SwiftPM、Flutter など）を Git 状態付きで検出し、Xcode や Homebrew などのツールキャッシュは専用コマンドで削除します。
- **システム不要ファイルとアンインストール。** Cookie やログイン情報に触れずキャッシュやログを削除。アプリ本体と関連ファイルもまとめて削除でき、macOS では起動中のアプリを先に終了できます（macOS はゴミ箱、Windows は標準アンインストーラー後にごみ箱）。
- **メンテナンスとヘルス監視。** DNS フラッシュやアイコンキャッシュ再構築、Spotlight / Windows 検索チェックを実行し、リアルタイムのハードウェアページで CPU、メモリ、GPU、ディスク、ネットワーク、バッテリー、温度、プロセスを監視します。プロセスを検索してアプリ別にまとめ、履歴や接続を確認できます。自分のプロセスは確認後に個別に終了または強制終了できます。
- **メニューバー（macOS）。** CPU をリアルタイムのグラフ、メモリをリングで表示し、クリックすると直近 4 分間の推移と使用量の多いアプリを確認できます。GPU、ディスク、ネットワーク、温度、バッテリーも追加できます。Spruce アイコンをオンにすると、全項目の概要、空き容量、チェック、自動クリーンアップを利用できます。
- **自動ルール（macOS）。** 初期状態では無効の 4 つのルールで、古いキャッシュ、インストール済みのインストーラー、Git に変更がなく長期間使われていないビルド成果物、古い未完了のダウンロードをゴミ箱に移動します。
- **コマンドライン。** 同じ実行ファイルからスキャン、推奨一覧、確認付きクリーン、履歴、復元を実行できます（[コマンドライン](#コマンドライン)を参照）。

## 安全性

- **読み取り専用のバックグラウンドチェック。** バックグラウンドでは削除・コマンド実行・権限要求を一切行わず、電源・温度・CPU の制約下で動作します（設定で無効化可能）。
- **実行前の明確な表示。** 完全削除、ツールコマンド実行、ゴミ箱を空にする操作は必ず確認を求め、取り消せない旨をカードに明記します。
- **直前の再検証。** 削除直前に各項目を再チェックし、変更済み・使用中・未コミット変更が増えた Git プロジェクトはスキップします。
- **厳格な範囲と保護パス。** シンボリックリンク先へ越境せず、除外設定を遵守します。システム領域、キーチェーン、クラウド、メール、メッセージ、`~/.ssh`、デスクトップ、書類、ピクチャは完全削除せずゴミ箱のみを使用します。
- **ローカル完結。** アカウント不要で、設定・履歴・スナップショットはユーザー専用権限のローカルファイルに保存されます（[ARCHITECTURE.md](../../ARCHITECTURE.md#data-and-state)）。

## 対応プラットフォーム

macOS（Apple Silicon / Intel）と Windows（x64 / arm64）に対応しています。Linux x64 と arm64 は監視画面のみで、`make build TARGET=linux_x64` または `linux_arm64` でソースからビルドできます。取得できる項目はドライバーと権限に依存します。対応する Mac ではアプリ別の消費電力と通信速度、接続ごとの通信量と遅延も表示します。ホスト名を手動で調べる場合のみ、システム DNS にアドレスを渡します。

Windows 版では、無人実行や取り消し保証が難しい以下の macOS 機能が未対応です。

- ウィンドウを閉じると終了し、バックグラウンドチェックと容量低下通知も止まります（設定で通知領域に残すようにした場合を除く）；
- ごみ箱移動は確認が必要で、アプリ内取り消しおよび `spruce restore` 非対応；
- 自動クリーンルールと週次サマリーなし。

## インストール

[GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) または [spruce.yldm.ai](https://spruce.yldm.ai) からダウンロードします。

- **macOS:** Apple Silicon は `spruce-<version>-macos-arm64.dmg`、Intel は `spruce-<version>-macos-x64.dmg`（Developer ID 署名・Apple 公証済み）。Applications へドラッグしてください。
- **Windows:** `spruce-<version>-windows-x64-setup.exe` または `spruce-<version>-windows-arm64-setup.exe`（ユーザー単位インストール、コード署名済み。新しいバージョンで SmartScreen の警告が出た場合は詳細情報から実行）。
- **Linux** [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) から x64 または arm64 用の監視専用版を AppImage、Debian（`.deb`）、Arch（`.pkg.tar.gz`）形式でダウンロードできます。

`.sha256` を検証して導入するスクリプトも利用できます。macOS：

```sh
curl -fsSL https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.ps1 | iex
```

各リリースに `checksums.txt` が含まれます。Spruce は 1 日 1 回アップデートを確認し（「設定 → 情報」でオフにできます）、インストールは承認後にのみ行います。インストーラーの再実行や新版のダウンロードでも更新できます。確認時は GitHub に最新版を問い合わせるだけで、ディスクの情報は送信しません。macOS のフルディスクアクセスは任意で、Safari/メール/メッセージ DB 最適化、ゴミ箱読み取り、一部残存ファイル検出にのみ必要です。

## コマンドライン

同じ実行ファイルを呼び出します（macOS: `Spruce.app/Contents/MacOS/Spruce <command>`、Windows: `Spruce.com <command>`。コンソールで `Spruce.exe` の終了を待ちます）。ファイルを変更するのは `clean --yes` と `restore --yes` のみです。

| コマンド | 説明 |
| --- | --- |
| `scan [--source system-junk\|dev-junk\|installers]... [--json]` | 指定ソースをチェックしカテゴリ別の容量と件数を表示 |
| `recommendations [--json]`（または `list`） | 推奨カードの ID、タイトル、容量、操作、理由を表示 |
| `clean [<id>...] [--category <src:cat>]... [--source <id>]... [--older-than 12h\|30d\|2w] [--yes \| --dry-run] [--json]` | クリーン計画を表示し、`--yes` 指定時のみ削除 |
| `projects [--json]` | 開発者プロジェクトのビルド出力容量と Git 状態を表示 |
| `history [--limit 20] [--json]` | 最近の実行履歴と復元可否を表示 |
| `restore <run-id> [--yes] [--json]` | macOS のみ：ゴミ箱移動項目の確認・復元（`--yes` で実行） |
| `help [<command>]`, `version` | ヘルプまたはバージョン表示 |

`help` 以外は `--json` に対応し、標準出力に単一 JSON、標準エラーにログを出力します。終了コードは `0` 成功、`1` 失敗、`2` 引数エラー、`3` 一部完了、`4` ビジー（他プロセスが実行中）、`130` 中断です。

CLI はアプリとクリーンロックを共有し、Ctrl+C/SIGTERM/SIGHUP で安全に停止します。macOS では root 実行を拒否し、完全スキャンにはターミナルへのフルディスクアクセスが必要です。Windows の PowerShell ではパイプ前に UTF-8 出力エンコーディングを設定してください。

## 開発

Go 1.27.5 以降が必要です（`nsgo` は `apps/spruce/go.mod` の Go tool 依存として管理されています）。

```sh
git clone https://github.com/nsgo-dev/spruce-app.git
cd spruce-app
make dev    # 変更時に自動再ビルド・再起動して実行
make test   # go test ./apps/spruce/...
make build  # 現在のプラットフォーム向けにビルド（TARGET=windows_x64 等でクロスビルド可）
make check  # CI の全検証スイートを実行（apps/spruce/scripts/check.sh）
```

`make` がない Windows 環境では、リポジトリルートから `go tool nsgo build -target windows_x64 apps/spruce` を実行します。設計と検証詳細は [ARCHITECTURE.md](../../ARCHITECTURE.md)、開発・Agent ルールは [AGENTS.md](../../AGENTS.md)、リリース履歴は [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) を参照してください。

## ライセンス

[MIT](../../LICENSE)。同梱の Inter フォントは SIL Open Font License 1.1（[Inter-LICENSE.txt](../../apps/spruce/resources/fonts/Inter-LICENSE.txt)）です。サードパーティのライセンスと通知はアプリ内「設定 → 情報 → オープンソースライセンス」および各パッケージ同梱の `THIRD_PARTY_NOTICES.txt` に記載されています。
