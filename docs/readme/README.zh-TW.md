<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="../../.github/banner/zh-light.webp">
    <img alt="Spruce — 先看清，再清理。" src="../../.github/banner/zh-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <a href="README.zh-CN.md">简体中文</a> |
  <strong>繁體中文</strong> |
  <a href="README.ja.md">日本語</a> |
  <a href="README.ko.md">한국어</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml"><img alt="發布" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml/badge.svg"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/releases"><img alt="最新版本" src="https://img.shields.io/github/v/release/nsgo-dev/spruce-app?sort=semver"></a>
  <a href="../../LICENSE"><img alt="授權條款" src="https://img.shields.io/github/license/nsgo-dev/spruce-app"></a>
  <a href="#支援的平台"><img alt="平台" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey"></a>
</p>

<p align="center">
  面向 macOS 和 Windows 的桌面磁碟清理與系統維護工具，使用 Go 與 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 編寫。官網：<a href="https://spruce.yldm.ai">spruce.yldm.ai</a>。
</p>

<p align="center">
  <img src="../../docs/assets/overview-ready.png" alt="Spruce 概覽：顯示可釋放空間與清理建議卡片">
</p>

應用程式和命令列支援英文、簡體中文、繁體中文、日文與韓文，預設跟隨系統語言，也可以在「設定 → 一般」選擇。

## 功能

- **概覽與清理建議。** 啟動時與背景自動檢查系統垃圾、開發者檔案與安裝套件，直接提供附帶原因與後果的建議卡片，而非冗長的核取方塊清單。
- **復原與操作紀錄（macOS）。** 移至垃圾桶後可於提示列立即復原，或在「操作記錄」中整批或逐項還原 30 天內仍在垃圾桶的項目，且不會覆蓋原位置既有檔案。
- **空間透視與成長追蹤。** 以樹狀圖與最大檔案清單檢視任意資料夾空間占用，並每日記錄主要位置快照（保留 90 天），追蹤 24 小時、7 天與 30 天變化。裝有 [Claude Code](https://claude.com/claude-code)、[Codex](https://github.com/openai/codex) 或 Antigravity CLI 時，可以詢問不認識的資料夾是什麼。按下按鈕時會傳送畫面上顯示的路徑、類型、大小和日期，不會傳送檔案裡的內容。
- **開發者清理。** 偵測閒置專案建置產物（Node、Rust、Maven、Gradle、Python、.NET、SwiftPM、Flutter 等）並核查 Git 狀態；工具快取（Xcode、Homebrew、npm、Cargo 等）優先呼叫工具內建指令。
- **系統垃圾與應用程式移除。** 清理應用程式與瀏覽器快取、紀錄與當機報告，不碰觸 Cookie 與登入資料。移除應用程式時可勾選殘留檔案，macOS 上應用程式執行中時可先讓它結束（macOS 移至垃圾桶；Windows 執行原解除安裝程式後將殘留移至資源回收筒）。
- **系統維護與健康監測。** 執行平台維護任務（清除 DNS、重建圖示/縮圖快取、檢查 Spotlight 或 Windows 搜尋），並在即時硬體頁面中監測 CPU、記憶體、GPU、磁碟、網路、電池、溫度和處理程序。可搜尋、依應用程式分組、查看歷程和連線，確認後可結束或強制結束自己的單一處理程序。
- **選單列（macOS）。** CPU 以即時長條圖顯示，記憶體以圓環顯示，按一下可查看最近四分鐘的變化和用量最高的 App。可加入 GPU、磁碟、網路、溫度和電池，也可開啟 Spruce 圖示，查看所有項目的總覽、可用空間，並開啟檢查和自動清理。
- **自動清理（macOS）。** 四條預設關閉的背景規則僅將舊快取、已安裝的安裝檔、閒置且 Git 乾淨的建置產物及未完成的下載移至垃圾桶。
- **命令列。** 同一執行檔支援掃描、建議清單、試跑或確認清理、紀錄與還原，見[命令列](#命令列)。

## 安全性

- **背景檢查僅唯讀。** 背景檢查絕不刪除檔案、不執行指令、不跳出權限提示，僅在電源、溫度與 CPU 條件允許下執行，可於設定中關閉。
- **執行前標明後果。** 永久刪除、執行工具指令與清空垃圾桶一律先確認，並於卡片上清楚標示無法復原。
- **移除前再次驗證。** 移除前重新檢查每一項目；期間有變動、使用中或新增未提交變更的 Git 專案皆會略過。
- **嚴格範圍與受保護路徑。** 絕不跟隨符號連結越界，遵守排除設定；系統目錄、鑰匙圈、雲端硬碟、郵件、訊息、`~/.ssh`、桌面、文件與圖片內項目絕不永久刪除，僅能移至垃圾桶。
- **資料留在本地。** 無須帳號，所有設定、紀錄與快照皆以僅限目前使用者讀取的權限儲存在本機（見 [ARCHITECTURE.md](../../ARCHITECTURE.md#data-and-state)）。

## 支援的平台

Spruce 支援 macOS（Apple 晶片與 Intel）及 Windows（x64 與 arm64）。Linux x64 和 arm64 僅提供監控介面，可用 `make build TARGET=linux_x64` 或 `linux_arm64` 從原始碼建置。可用指標取決於驅動程式和權限。支援的 Mac 還能查看應用程式耗能、網速、連線流量與延遲。僅在手動查詢主機名稱時才會將位址交給系統 DNS。

受限於 Windows 平台對無人值守與可復原流程的保證，Windows 版暫缺下列 macOS 功能：

- 關閉視窗即結束 Spruce，背景檢查與低空間提醒隨之停止，除非在設定中開啟關閉視窗後繼續在通知區域執行；
- 移至資源回收筒前需確認，不支援應用內復原或 `spruce restore`；
- 沒有自動清理規則與每週摘要。

## 安裝

從 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) 或 [spruce.yldm.ai](https://spruce.yldm.ai) 下載安裝套件：

- **macOS：** Apple 晶片選 `spruce-<version>-macos-arm64.dmg`，Intel 選 `spruce-<version>-macos-x64.dmg`（已以 Developer ID 簽章並經 Apple 公證），拖入「應用程式」即可。
- **Windows：** 選 `spruce-<version>-windows-x64-setup.exe` 或 `spruce-<version>-windows-arm64-setup.exe`（僅為目前使用者安裝，已程式碼簽章；新版本仍可能觸發 SmartScreen 警告，請選「其他資訊 → 仍要執行」）。
- **Linux** 從 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) 下載 x64 或 arm64 的監控版，可選 AppImage、Debian 套件（`.deb`）或 Arch 套件（`.pkg.tar.gz`）。

也可使用版本隨附的安裝腳本（會驗證 `.sha256` 後安裝）。macOS：

```sh
curl -fsSL https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.ps1 | iex
```

每個版本皆附 `checksums.txt`。Spruce 每天檢查一次更新，可在「設定 → 關於」關閉，只在你確認後安裝；也可重新執行安裝腳本或下載新版。檢查時只向 GitHub 查詢最新版本，不傳送任何磁碟資訊。macOS 的完全磁碟存取權限為選用，僅在最佳化 Safari/郵件/訊息資料庫、讀取垃圾桶、尋找部分應用殘留及容器大小快照時需要。

## 命令列

直接執行同一執行檔：macOS 為 `Spruce.app/Contents/MacOS/Spruce <指令>`，Windows 為 `Spruce.com <指令>`（它會在主控台中等待 `Spruce.exe` 完成）。僅 `clean --yes` 與 `restore --yes` 會修改檔案。

| 指令 | 說明 |
| --- | --- |
| `scan [--source system-junk\|dev-junk\|installers]... [--json]` | 檢查指定來源並列出各類別大小與項目數 |
| `recommendations [--json]`（或 `list`） | 列出建議卡片的 ID、標題、大小、動作與原因 |
| `clean [<id>...] [--category <src:cat>]... [--source <id>]... [--older-than 12h\|30d\|2w] [--yes \| --dry-run] [--json]` | 輸出清理計畫；僅傳入 `--yes` 時執行刪除 |
| `projects [--json]` | 列出掃描到的開發者專案、建置產物大小與 Git 狀態 |
| `history [--limit 20] [--json]` | 列出近期紀錄及是否可還原 |
| `restore <run-id> [--yes] [--json]` | 僅限 macOS：檢視或還原該次移至垃圾桶的項目（`--yes` 執行） |
| `help [<command>]`、`version` | 顯示說明或版本 |

除 `help` 外均支援 `--json`，標準輸出為單一 JSON 物件，紀錄寫入標準錯誤。結束碼：`0` 成功，`1` 失敗，`2` 用法錯誤，`3` 部分完成，`4` 忙碌（另有清理執行中），`130` 中斷。

命令列與應用程式共用清理鎖，收到 Ctrl+C/SIGTERM/SIGHUP 時會在完成目前項目後安全停止，且 macOS 拒絕以 root 執行。macOS 終端機需授予完全磁碟存取權限以完整掃描；Windows 下 PowerShell 管線前請先設定 UTF-8 輸出編碼。

## 開發

需要 Go 1.27.5 或以上版本（`nsgo` 以 Go tool 依賴宣告於 `apps/spruce/go.mod`）。

```sh
git clone https://github.com/nsgo-dev/spruce-app.git
cd spruce-app
make dev    # 執行應用程式並於變更時自動重建重啟
make test   # go test ./apps/spruce/...
make build  # 為目前平台建置（可設定 TARGET=windows_x64 等交叉編譯）
make check  # 執行完整 CI 驗收檢查（apps/spruce/scripts/check.sh）
```

在沒有 `make` 的 Windows 環境，請於儲存庫根目錄執行 `go tool nsgo build -target windows_x64 apps/spruce`。架構與驗證細節請見 [ARCHITECTURE.md](../../ARCHITECTURE.md)，貢獻與 Agent 協作規則請見 [AGENTS.md](../../AGENTS.md)。發布紀錄見 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases)。

## 授權條款

[MIT](../../LICENSE)。內建 Inter 字型採用 SIL Open Font License 1.1（[Inter-LICENSE.txt](../../apps/spruce/resources/fonts/Inter-LICENSE.txt)）。第三方函式庫授權與聲明可於應用程式內「設定 → 關於 → 開放原始碼授權」查閱，並隨安裝套件附於 `THIRD_PARTY_NOTICES.txt`。
