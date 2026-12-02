# MyGo

PC의 폴더를 같은 네트워크의 스마트폰·태블릿 브라우저에서 열어 보고 내려받게 해 주는 단일 바이너리 파일 서버입니다. Go 표준 라이브러리 중심으로 만들었고, 웹 UI는 바이너리에 포함됩니다.

> **작성 범위:** 이 프로젝트에서 직접 설계·구현한 부분은 Go 백엔드(API, 저장소 계층, 경로 탈출 방지, 정렬, 미들웨어, 설정, TLS, QR 출력, 테스트, CI/CD)입니다. 웹 UI(`internal/server/static`의 HTML·CSS·JS)는 AI 도구에 맡겨 작성했습니다. 다만 UI가 서버 보안에 영향을 주는 부분(인라인 보기의 `Sec-Fetch-Dest`·CSP 처리, 파일 요청 방식 등)은 코드를 검수하며 동작 원리를 따로 공부해 서버 쪽 방어에 반영했고, 그 기록은 Notion에 있습니다.

<details>
<summary><b>실행 화면 보기</b> (클릭해서 펼치기)</summary>

**1. 서버 시작: 접속 주소와 QR 코드 출력**

<img width="688" height="394" alt="스크린샷 2026-12-02 170921" src="https://github.com/user-attachments/assets/f77b3616-220c-45bb-9084-90fba2f3a50f" />

**2. 파일 목록: 서버가 자연 정렬한 순서 (`01.jpg` → `2.jpg` → `10.jpg`)**

<img width="715" height="336" alt="스크린샷 2026-12-02 171014" src="https://github.com/user-attachments/assets/f5a0cb84-b00f-41c6-9405-f06ca5744385" />

**3. 이미지 뷰어 (웹 UI는 AI로 작성)**

<img width="715" height="688" alt="스크린샷 2026-12-02 171026" src="https://github.com/user-attachments/assets/c34a853e-1cc5-4c3e-82b3-79fbd05b98cb" />

</details>

## 프로젝트 배경

PC에 저장된 파일을 스마트폰에서 간편하게 열람하고 싶었습니다. 기존에 사용하던 두 가지 방법의 불편함을 해소하고자 직접 만들기로 했습니다.

| 방법 | 장점 | 단점 |
|---|---|---|
| 클라우드 스토리지 | 설정 없이 여러 기기에서 접근 | PC에서 올리고 폰에서 다시 받는 과정과 전송 시간이 필요하고, 서비스에 의존 |
| SMB 파일 공유 | 동기화 없이 PC 파일에 직접 접근 | 네트워크·공유 폴더 설정이 필요하고, 기종에 따라 별도 앱이 필요하며 UI가 불편 |

그래서 PC를 웹 서버로 만들고 스마트폰 브라우저로 접근하는 방식을 택했습니다. 별도 앱 설치 없이 단일 실행 파일 하나로 동작하는 것이 목표입니다.

**설계 원칙**
- 파일 시스템 접근 로직과 API 로직을 분리합니다.
- 모든 파일 접근은 지정한 루트 디렉토리 기준으로 처리하고, PC의 실제 절대 경로는 클라이언트에 노출하지 않습니다.
- DB와 파일 시스템의 일관성을 맞추기 어려우므로 DB를 쓰지 않습니다.
- 필요한 기능만 구현합니다(YAGNI).

**범위를 좁힌 결정:** 처음에는 외부 인터넷에서도 접근할 수 있는 서버를 목표로 했습니다. 하지만 포트포워딩, DDNS, 공인 인증서, 공격 방어 같은 인프라 작업이 앱 기능보다 커지고 "단일 실행 파일, 무설정 실행" 원칙과 충돌해서 **로컬 LAN·개인 사설망 전용**으로 바꿨습니다. 외부에서 접속해야 할 때는 앱 코드를 고치지 않고 Tailscale 같은 사설 VPN을 얹는 방향으로 열어 뒀고, 이를 위해 바인딩 주소(`-host`, `-port`)와 QR에 표시하는 주소(`-public-url`)를 분리하고 선택적 TLS를 지원합니다.

**Go를 고른 이유:** 안 써본 언어에 도전해 보고 싶었고, 프레임워크 없이 표준 라이브러리만으로 서버를 만들 수 있으며, 런타임 없이 실행되는 단일 바이너리로 빌드할 수 있기 때문입니다.

## 로드맵

| 버전 | 상태 | 내용 |
|---|---|---|
| v1.0 | 완료 | 루트 제한 폴더 탐색, 파일 다운로드 |
| v1.1 | 완료 | 미들웨어·타임아웃·정상 종료, 설정 플래그, TLS, QR, 인라인 보기, 자연 정렬, CI/CD |
| v1.2 | 예정 | 다중 선택 다운로드(ZIP 스트리밍), 파일명 검색 |
| v2.0 | 예정 | 로그인 인증, 업로드·이름 변경·삭제 |

## 주요 기능

**서버 (직접 구현)**
- **루트 디렉토리 제한:** 지정한 루트 아래의 폴더와 파일만 조회·다운로드할 수 있습니다. `..`나 심볼릭 링크로 루트를 벗어나는 요청은 거부합니다.
- **디렉토리 조회 API:** 이름순(자연 정렬, 대소문자·유니코드 정규화 처리) 또는 수정 날짜순, 오름차순·내림차순 정렬을 서버에서 처리합니다.
- **파일 다운로드·인라인 보기:** Range 요청을 지원하고, 인라인 응답에는 CSP와 `nosniff` 헤더를 붙입니다.
- **QR 코드 접속:** 서버를 시작하면 콘솔에 접속 URL과 QR 코드를 출력합니다. 같은 네트워크의 사설 IPv4 주소를 찾아 함께 보여 줍니다.
- **설정:** 플래그와 환경변수로 포트, 바인딩 주소, 공개 URL, 로그 경로를 지정합니다.
- **HTTPS:** 인증서와 키를 지정하면 TLS로 실행합니다.
- **로그:** 요청 로그를 콘솔과 파일에 함께 기록하고, panic은 스택 트레이스와 함께 기록한 뒤 500으로 응답합니다.
- **정상 종료:** `Ctrl+C`를 받으면 최대 30초 동안 진행 중인 요청을 마무리하고 종료합니다.
- **배포:** `v*` 태그를 푸시하면 4개 플랫폼 바이너리를 빌드해 GitHub Release에 올립니다.

**웹 UI (AI로 작성)**
- 파일 목록, 정렬 전환, 이미지·영상 뷰어(세로로 보기, 2장씩 보기, 전체화면), 파일 선택 후 다운로드, 다크 모드를 제공합니다. 선택한 정렬은 브라우저에 저장됩니다.

## 빠른 시작

### 릴리스 바이너리 사용

[Releases](https://github.com/kkssss123/mygo/releases)에서 운영체제에 맞는 파일을 받습니다.

| 플랫폼 | 파일 |
|---|---|
| Windows (amd64) | `mygo-<version>-windows-amd64.exe` |
| Linux (amd64) | `mygo-<version>-linux-amd64` |
| Linux (arm64) | `mygo-<version>-linux-arm64` |
| macOS (arm64) | `mygo-<version>-darwin-arm64` |

`SHA256SUMS.txt`로 체크섬을 확인할 수 있습니다.

```bash
./mygo -root ./my-folder
```

### 소스에서 실행

Go 1.26 이상이 필요합니다.

```bash
git clone https://github.com/kkssss123/mygo.git
cd mygo
go run ./cmd/mygo -root ./my-folder
```

실행하면 콘솔에 접속 주소와 QR 코드가 표시됩니다. 같은 Wi-Fi에 연결된 기기에서 QR 코드를 스캔하거나 `Local`(실패 시 `Network`) 주소로 접속하세요.

## 설정

모든 옵션은 플래그 또는 환경변수로 지정합니다. 플래그가 우선합니다.

| 플래그 | 환경변수 | 기본값 | 설명 |
|---|---|---|---|
| `-root` | `MYGO_ROOT_DIR` | 현재 디렉토리 | 공개할 루트 디렉토리 |
| `-port` | `MYGO_PORT` | `8080` | 서버 포트 (1~65535) |
| `-host` | `MYGO_HOST` | 전체 인터페이스 | 바인딩할 호스트 |
| `-public-url` | `MYGO_PUBLIC_URL` | 자동 감지 | QR·콘솔에 표시할 주소. 스킴과 호스트를 포함해야 합니다. |
| `-tls-cert` | `MYGO_TLS_CERT` | 없음 | TLS 인증서 경로 |
| `-tls-key` | `MYGO_TLS_KEY` | 없음 | TLS 키 경로. 인증서와 함께 지정해야 합니다. |
| `-log` | `MYGO_LOG_FILE` | 사용자 캐시 폴더의 `mygo/mygo.log` | 로그 파일 경로 |
| `-dev` | `MYGO_DEV` | `false` | 개발 모드. 정적 파일을 디스크에서 직접 읽습니다. |

예시:

```bash
# 포트 변경
./mygo -root ~/Pictures -port 9000

# HTTPS
./mygo -root ~/Pictures -tls-cert cert.pem -tls-key key.pem

# 리버스 프록시 뒤에서 외부 주소 지정
./mygo -root ~/Pictures -public-url https://files.example.com
```

## API

| 메서드 | 경로 | 설명 |
|---|---|---|
| `GET` | `/api/entries?path=&sort=&order=` | 디렉토리 항목을 JSON으로 반환합니다. `sort`는 `name`·`mod_time`, `order`는 `asc`·`desc`입니다. |
| `GET` | `/api/files?path=&inline=` | 파일을 내려받거나 인라인으로 반환합니다. Range 요청을 지원합니다. |
| `GET` | `/` | 내장 웹 UI |

응답 예시 (`/api/entries`):

```json
[
  { "is_dir": true,  "name": "trip",      "size": 0,      "mod_time": "2026-01-01T09:00:00Z" },
  { "is_dir": false, "name": "photo1.jpg", "size": 482113, "mod_time": "2026-01-01T09:10:00Z" }
]
```

잘못된 `sort`·`order` 값은 `400`, 존재하지 않는 경로는 `404`, 권한 문제는 `403`을 반환합니다.

## 설계

```text
cmd/mygo/            진입점. 설정 로드, 로거·서버 구성, 종료 처리
internal/config/     플래그·환경변수 파싱과 검증
internal/server/     HTTP 핸들러, 미들웨어(로깅·panic 복구), 내장 정적 파일
internal/storage/    파일시스템 접근, 정렬, 경로 정규화
internal/testutil/   테스트 보조 코드
```

- **루트 밖 접근 차단:** `os.OpenRoot`로 루트 디렉토리를 열고 그 `fs.FS`만 사용합니다. `..`나 심볼릭 링크로 루트를 벗어나는 경로는 `400`으로 거부됩니다.
- **일반 파일만 제공:** 디렉토리, 파이프, 장치 파일은 다운로드 대상에서 제외합니다.
- **인라인 보기 제한:** `inline=true` 응답에는 `Content-Security-Policy`와 `X-Content-Type-Options: nosniff`를 붙이고, 주소창에서 직접 문서로 여는 요청(`Sec-Fetch-Dest: document`)은 `403`으로 막습니다.
- **오류 처리:** 저장소 계층의 `fs` 오류를 HTTP 상태 코드로 변환하는 지점을 한 곳(`translateError`)으로 모았습니다.
- **미들웨어:** 요청 로깅과 panic 복구를 분리해 적용합니다.
- **정적 파일 임베딩:** `go:embed`로 웹 UI를 바이너리에 포함하며, 개발 모드에서는 디스크 파일을 직접 읽어 새로고침만으로 확인합니다.
- **외부 의존성:** QR 출력(`qrterminal`)과 유니코드 정규화(`golang.org/x/text`) 두 가지만 사용합니다.

## 테스트와 CI

```bash
go test -race ./...
```

- 설정, 서버, 미들웨어, 로거, 저장소 계층, 진입점에 단위 테스트가 있습니다.
- GitHub Actions에서 모든 브랜치 push와 `main` 대상 PR에 `go test -race`를 실행합니다.
- `v*` 태그를 push하면 테스트 후 4개 플랫폼 바이너리와 `SHA256SUMS.txt`를 빌드해 Release에 올립니다.
- 선택적으로 Discord 웹훅(`DISCORD_WEBHOOK` 시크릿)으로 결과를 알립니다.

## 보안 참고

- 인증 기능이 없습니다. 신뢰할 수 있는 로컬 네트워크에서만 사용하세요.
- 외부에 공개하려면 TLS와 리버스 프록시 인증을 함께 구성하세요.

## 개발하면서 배운 점

개발 과정과 문제 해결 전체는 [Notion 개발 기록](https://app.notion.com/p/story2701/MyGo-41a500aa63c8808fbd87cabd0d872f6c?source=copy_link)에 정리했습니다. 아래는 그중 주요 사례입니다. 처음 써 보는 언어라서 표준 라이브러리 소스를 읽으며 원인을 확인했습니다.

### 1. OS마다 달랐던 `ReadDir` 오류
파일 경로로 디렉토리 조회를 요청하면 `400`을 기대했는데 Windows 테스트에서만 `404`가 나왔습니다. 표준 라이브러리 소스를 확인해 보니, Windows에서는 `ENOTDIR`이 `ERROR_PATH_NOT_FOUND`로 정의되고 이 값이 `fs.ErrNotExist`와 같은 것으로 판정됐습니다. `ReadDir`를 부르기 전에 `fs.Stat`으로 "존재 여부"와 "디렉토리 여부"를 먼저 나눠 확인하도록 바꿔, OS와 상관없이 같은 상태 코드를 반환하게 했습니다.

### 2. `fs.File`에는 `Seek`가 없다
`http.ServeContent`는 `io.ReadSeeker`가 필요한데 `os.Root.FS().Open()`은 `fs.File`을 돌려줍니다. 내부 구현을 따라가 실제 타입이 `*os.File`임을 확인하고, `io.ReadSeekCloser`로 타입 단언을 하도록 했습니다. 단언에 실패하면 파일을 닫고 오류를 반환합니다. 경로 탈출 방지를 위해 `os.OpenRoot`를 쓴 덕분에 이 구조가 가능했습니다.

### 3. 서버가 안정적으로 종료되도록 만들기
- `http.ListenAndServe`는 타임아웃이 없어 Slowloris나 끊어진 연결이 소켓과 goroutine을 붙잡을 수 있습니다. `http.Server`를 직접 만들어 `ReadHeaderTimeout`, `ReadTimeout`, `IdleTimeout`을 설정했습니다. 대용량 다운로드가 끊기지 않도록 `WriteTimeout`은 0으로 뒀습니다.
- `signal.NotifyContext`로 종료 신호를 받아 `Server.Shutdown`을 최대 30초 기다립니다. 종료 중에 서버 오류가 동시에 발생하면 오류 채널을 읽는 쪽이 없어 goroutine이 영구히 막힐 수 있어서, `serverErr` 채널을 버퍼 크기 1로 만들었습니다.
- `log.Fatalf`는 `os.Exit`을 호출해 `defer`를 건너뛰므로, `run()`이 오류를 반환하고 `main`에서만 종료하도록 구조를 바꿨습니다.

### 4. "같은 Wi-Fi인데 폰에서 접속이 안 됨"
원인이 두 겹이었습니다. PC는 유선, 폰은 무선이라 서브넷이 달랐고, 이를 맞춘 뒤에도 Windows 네트워크 프로필이 공용(Public)이라 인바운드가 차단됐습니다. 방화벽 로그(`pfirewall.log`)에서 TCP 8080 SYN 패킷이 DROP되는 것을 확인했습니다. 이 경험으로 매번 `ipconfig`를 치지 않도록 서버 시작 시 사설 IPv4 주소를 자동 탐색해 출력하고 QR 코드를 보여 주는 기능을 만들었습니다.
