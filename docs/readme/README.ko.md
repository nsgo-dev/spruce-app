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
  <a href="README.ja.md">日本語</a> |
  <strong>한국어</strong>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml"><img alt="릴리스" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml/badge.svg"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/releases"><img alt="최신 릴리스" src="https://img.shields.io/github/v/release/nsgo-dev/spruce-app?sort=semver"></a>
  <a href="../../LICENSE"><img alt="라이선스" src="https://img.shields.io/github/license/nsgo-dev/spruce-app"></a>
  <a href="#지원-플랫폼"><img alt="플랫폼" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey"></a>
</p>

<p align="center">
  Go와 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a>로 만든 macOS 및 Windows용 데스크톱 디스크 클리너·시스템 유지관리 앱. 웹사이트: <a href="https://spruce.yldm.ai">spruce.yldm.ai</a>.
</p>

<p align="center">
  <img src="../../docs/assets/overview-ready.png" alt="Spruce 개요 화면: 확보 가능한 공간과 추천 카드">
</p>

앱과 명령줄은 영어, 중국어 간체, 중국어 번체, 일본어, 한국어를 지원합니다. 「설정 → 일반」에서 언어를 고르지 않으면 시스템 언어를 따릅니다.

## 기능

- **개요 및 추천 카드.** 실행 시와 백그라운드에서 시스템 정크, 개발자 파일, 설치 프로그램을 자동 점검하고, 이유와 결과가 명시된 추천 카드로 제시합니다.
- **실행 취소 및 기록 (macOS).** 휴지통 이동은 토스트에서 즉시 취소하거나, 「작업 기록」에서 30일 이내 항목을 전체 또는 하나씩 기존 파일 덮어쓰기 없이 복원할 수 있습니다.
- **공간 분석 및 증가 추적.** 폴더별 트리맵과 대용량 파일 목록을 제공하며, 90일간 일일 스냅샷을 기록해 24시간·7일·30일 용량 변화를 보여줍니다. [Claude Code](https://claude.com/claude-code), [Codex](https://github.com/openai/codex) 또는 Antigravity CLI가 설치되어 있으면 낯선 폴더가 무엇인지 물어볼 수 있습니다. 버튼을 누르면 화면에 표시된 경로, 종류, 크기, 날짜를 보내며 파일 내용은 보내지 않습니다.
- **개발자 정리.** 유휴 프로젝트의 빌드 산출물(Node, Rust, Maven, Gradle, Python, .NET, SwiftPM, Flutter 등)을 Git 상태와 함께 감지하고, Xcode·Homebrew·npm·Cargo 등 도구 캐시는 각 도구의 명령으로 정리합니다.
- **시스템 정크 및 앱 제거.** 쿠키와 로그인 정보를 건드리지 않고 캐시·로그·충돌 보고서를 정리하며, 앱과 잔여 파일을 함께 제거하며, macOS에서는 실행 중인 앱을 먼저 종료할 수 있습니다(macOS는 휴지통, Windows는 기본 제거 후 휴지통).
- **유지관리 및 상태 모니터링.** DNS 플러시, 아이콘/썸네일 캐시 재구축, Spotlight/Windows Search 점검을 수행하고 실시간 하드웨어 페이지에서 CPU, 메모리, GPU, 디스크, 네트워크, 배터리, 온도 및 프로세스를 모니터링합니다. 프로세스를 검색하고 앱별로 묶어 기록과 연결을 확인할 수 있습니다. 본인 프로세스는 확인 후 개별적으로 종료하거나 강제 종료할 수 있습니다.
- **메뉴 막대(macOS).** CPU는 실시간 그래프로, 메모리는 링으로 표시하며, 클릭하면 최근 4분 동안의 변화와 사용량이 가장 많은 앱을 볼 수 있습니다. GPU, 디스크, 네트워크, 온도, 배터리를 추가할 수 있고, Spruce 아이콘을 켜면 전체 항목 요약, 여유 공간, 검사 및 자동 정리를 이용할 수 있습니다.
- **자동 규칙(macOS).** 기본적으로 꺼진 네 가지 규칙은 오래된 캐시와 미완료 다운로드, 설치가 끝난 설치 파일, Git 변경 사항이 없고 오랫동안 사용하지 않은 빌드 결과물을 휴지통으로만 이동합니다.
- **명령줄.** 동일한 실행 파일로 스캔, 추천 목록, 미리 보기/확인 정리, 기록 조회, 복원을 실행할 수 있습니다([명령줄](#명령줄) 참고).

## 안전성

- **읽기 전용 백그라운드 점검.** 백그라운드 점검은 삭제·명령 실행·권한 요청을 하지 않으며 전원·온도·CPU 조건에서만 실행됩니다(설정에서 비활성화 가능).
- **실행 전 명확한 안내.** 영구 삭제, 도구 명령 실행, 휴지통 비우기는 항상 확인을 거치며 되돌릴 수 없음을 카드에 표시합니다.
- **직전 재검증.** 제거 직전에 각 항목을 다시 확인해 변경되었거나 사용 중이거나 새 변경이 생긴 Git 프로젝트는 건너뜁니다.
- **엄격한 범위와 보호 경로.** 심볼릭 링크를 따라 범위 밖으로 나가지 않으며 제외 규칙을 준수합니다. 시스템 폴더, 키체인, 클라우드, 메일, 메시지, `~/.ssh`, 데스크톱, 문서, 사진은 영구 삭제하지 않고 휴지통만 사용합니다.
- **로컬 전용 데이터.** 계정이 필요 없으며 설정, 기록, 스냅샷은 현재 사용자만 읽을 수 있는 로컬 파일에 저장됩니다([ARCHITECTURE.md](../../ARCHITECTURE.md#data-and-state)).

## 지원 플랫폼

macOS(Apple Silicon 및 Intel)와 Windows(x64 및 arm64)를 지원합니다. Linux x64 및 arm64는 모니터링 화면만 지원하며 `make build TARGET=linux_x64` 또는 `linux_arm64`로 소스에서 빌드합니다. 지표는 드라이버와 권한에 따라 달라집니다. 지원되는 Mac에서는 앱별 전력과 네트워크 속도, 연결별 트래픽과 지연 시간도 확인할 수 있습니다. 호스트 이름을 직접 조회할 때만 시스템 DNS에 주소를 전달합니다.

Windows 버전에서는 무인 실행이나 복구 보장이 어려운 다음 macOS 기능이 제외됩니다.

- 창을 닫으면 Spruce가 종료되고 백그라운드 점검과 공간 부족 알림도 멈춤(설정에서 알림 영역에 남도록 켠 경우 제외)
- 휴지통 이동 시 확인이 필요하며 앱 내 실행 취소 및 `spruce restore` 미지원
- 자동 정리 규칙 및 주간 요약 없음

## 설치

[GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) 또는 [spruce.yldm.ai](https://spruce.yldm.ai)에서 패키지를 내려받으세요.

- **macOS:** Apple Silicon은 `spruce-<version>-macos-arm64.dmg`, Intel은 `spruce-<version>-macos-x64.dmg`(Developer ID 서명 및 Apple 공증 완료). Applications 폴더로 드래그합니다.
- **Windows:** `spruce-<version>-windows-x64-setup.exe` 또는 `spruce-<version>-windows-arm64-setup.exe`(현재 사용자 전용 설치, 코드 서명됨. 새 버전에서 SmartScreen 경고가 나오면 추가 정보 → 실행 선택).
- **Linux** [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases)에서 x64 또는 arm64용 모니터링 전용 버전을 AppImage, Debian 패키지(`.deb`) 또는 Arch 패키지(`.pkg.tar.gz`)로 다운로드할 수 있습니다.

`.sha256` 검증 후 설치하는 스크립트도 사용할 수 있습니다. macOS:

```sh
curl -fsSL https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.ps1 | iex
```

각 릴리스에 `checksums.txt`가 포함됩니다. Spruce는 하루에 한 번 업데이트를 확인하며(「설정 → 정보」에서 끌 수 있음) 동의한 경우에만 설치합니다. 설치 스크립트를 다시 실행하거나 새 버전을 다운로드해도 됩니다. 확인할 때는 GitHub에 최신 버전만 문의하고 디스크 정보는 보내지 않습니다. macOS의 전체 디스크 접근 권한은 선택 사항이며 Safari/메일/메시지 DB 최적화, 휴지통 읽기, 일부 잔여 파일 및 컨테이너 스냅샷에만 필요합니다.

## 명령줄

동일한 실행 파일을 호출합니다(macOS: `Spruce.app/Contents/MacOS/Spruce <command>`, Windows: `Spruce.com <command>`, 콘솔에서 `Spruce.exe`가 끝날 때까지 기다림). 파일을 변경하는 명령은 `clean --yes`와 `restore --yes`뿐입니다.

| 명령 | 설명 |
| --- | --- |
| `scan [--source system-junk\|dev-junk\|installers]... [--json]` | 지정 소스를 점검하고 카테고리별 크기와 항목 수 출력 |
| `recommendations [--json]` (또는 `list`) | 추천 카드의 ID, 제목, 크기, 작업, 이유 출력 |
| `clean [<id>...] [--category <src:cat>]... [--source <id>]... [--older-than 12h\|30d\|2w] [--yes \| --dry-run] [--json]` | 정리 계획 출력; `--yes` 지정 시에만 삭제 수행 |
| `projects [--json]` | 개발자 프로젝트의 빌드 출력 크기와 Git 상태 출력 |
| `history [--limit 20] [--json]` | 최근 실행 기록 및 복원 가능 여부 출력 |
| `restore <run-id> [--yes] [--json]` | macOS 전용: 휴지통 이동 항목 확인 또는 복원(`--yes` 적용) |
| `help [<command>]`, `version` | 도움말 또는 버전 표시 |

`help`를 제외한 모든 명령은 `--json`을 지원하며 stdout에 단일 JSON 객체, stderr에 로그를 출력합니다. 종료 코드는 `0` 성공, `1` 실패, `2` 사용법 오류, `3` 부분 완료, `4` 사용 중(다른 정리 실행 중), `130` 중단입니다.

CLI는 앱과 정리 잠금을 공유하며 Ctrl+C/SIGTERM/SIGHUP 시 안전하게 중단됩니다. macOS에서는 root 실행을 거부하며 전체 스캔을 위해 터미널에 전체 디스크 접근 권한이 필요합니다. Windows에서는 PowerShell 파이프 전에 UTF-8 출력 인코딩을 설정하세요.

## 개발

Go 1.27.5 이상이 필요합니다(`nsgo`는 `apps/spruce/go.mod`에 Go tool 의존성으로 선언되어 있습니다).

```sh
git clone https://github.com/nsgo-dev/spruce-app.git
cd spruce-app
make dev    # 변경 시 자동 재빌드 및 재시작하며 실행
make test   # go test ./apps/spruce/...
make build  # 현재 플랫폼용 빌드(TARGET=windows_x64 등으로 크로스 빌드 가능)
make check  # 전체 CI 검증 스위트 실행(apps/spruce/scripts/check.sh)
```

`make`가 없는 Windows 환경에서는 저장소 루트에서 `go tool nsgo build -target windows_x64 apps/spruce`를 실행하세요. 아키텍처와 검증 세부 사항은 [ARCHITECTURE.md](../../ARCHITECTURE.md), 기여 및 Agent 규칙은 [AGENTS.md](../../AGENTS.md), 릴리스 기록은 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases)를 참고하세요.

## 라이선스

[MIT](../../LICENSE). 포함된 Inter 폰트는 SIL Open Font License 1.1([Inter-LICENSE.txt](../../apps/spruce/resources/fonts/Inter-LICENSE.txt))을 따릅니다. 서드파티 라이브러리 라이선스와 고지는 앱 내 「설정 → 정보 → 오픈 소스 라이선스」 및 각 패키지에 포함된 `THIRD_PARTY_NOTICES.txt`에서 확인할 수 있습니다.
