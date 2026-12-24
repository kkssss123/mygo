# MyGo
**한국어** | [日本語](README.ja.md) · [Notion 개발 기록](https://app.notion.com/p/story2701/MyGo-41a500aa63c8808fbd87cabd0d872f6c)

PC의 폴더를 같은 네트워크의 스마트폰·태블릿 브라우저에서 열어 보고 내려받게 해 주는 단일 바이너리 파일 서버입니다. Go 표준 라이브러리 중심으로 만들었고, 웹 UI는 바이너리에 포함됩니다.

> **작성 범위:** 이 프로젝트에서 직접 설계·구현한 부분은 Go 백엔드(API, 저장소 계층, 경로 탈출 방지, 정렬, 미들웨어, 설정, TLS, QR 출력, 테스트, CI/CD)입니다. 웹 UI(`internal/server/static`의 HTML·CSS·JS)는 AI 도구에 맡겨 작성했습니다. 다만 UI가 서버 보안에 영향을 주는 부분(인라인 보기의 `Sec-Fetch-Dest`·CSP 처리, 파일 요청 방식 등)은 코드를 검수하며 동작 원리를 따로 공부해 서버 쪽 방어에 반영했습니다.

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

## 주요 기능 및 아키텍처

폴더 탐색(자연 정렬·수정일 정렬), Range 지원 다운로드와 인라인 보기, 스트리밍 ZIP 다중 다운로드, 파일명 검색(최대 200개), 비밀번호 로그인, 콘솔 QR 접속을 제공합니다.

```text
cmd/mygo/            진입점. 설정 로드, 로거·서버 구성, 종료 처리
internal/config/     플래그·환경변수 파싱과 검증
internal/auth/       비밀번호 해시 저장, 세션 발급·검증·폐기
internal/server/     HTTP 핸들러, 인증 미들웨어, 로깅·panic 복구, 내장 정적 파일(go:embed)
internal/storage/    파일시스템 접근, 정렬, 경로 정규화
internal/testutil/   테스트 보조 코드
```

**보안·인증 메커니즘**
- **루트 밖 접근 차단:** `os.OpenRoot`로 루트를 열고 그 `fs.FS`만 사용합니다. `..`나 심볼릭 링크로 루트를 벗어나는 경로는 `400`으로 거부하고, 일반 파일만 제공합니다.
- **인라인 보기 제한:** `inline=true` 응답에 CSP와 `X-Content-Type-Options: nosniff`를 붙이고, 주소창에서 직접 여는 요청(`Sec-Fetch-Dest: document`)은 `403`으로 막습니다.
- **비밀번호 저장:** bcrypt 해시만 `-auth` 파일에 저장합니다. 임시 파일에 쓴 뒤 `rename`으로 교체(원자적 저장)해 쓰기 도중 파일이 깨지지 않게 했습니다. 분실 시 `mygo reset-password`로 해시 파일을 지우고 웹 UI에서 다시 설정합니다.
- **세션:** `crypto/rand.Text()` 토큰을 만료 시각과 함께 서버 메모리에만 보관합니다. 재시작하면 모든 세션이 사라지고, 비밀번호를 바꾸면 기존 세션을 모두 폐기합니다. 쿠키는 `HttpOnly`, `SameSite=Lax`이며 TLS 또는 `X-Forwarded-Proto: https`일 때 `Secure`를 붙입니다.
- **클라이언트 IP:** 요청이 루프백(리버스 프록시)에서 올 때만 `X-Forwarded-For`·`X-Real-IP`를 신뢰해 감사 로그에 기록합니다.
- **오류 변환:** 저장소·인증 오류를 HTTP 상태 코드로 바꾸는 지점을 각각 한 곳(`translateError`, `translateAuthError`)으로 모았습니다.
- **외부 의존성:** `qrterminal`(QR 출력), `golang.org/x/text`(유니코드 정규화), `golang.org/x/crypto`(bcrypt) 세 가지만 사용합니다.

**보안 참고:** 신뢰할 수 있는 로컬 네트워크나 사설 VPN에서 쓰는 것을 전제로 합니다. 비밀번호를 설정하기 전에는 먼저 접속한 사람이 정할 수 있고, 로그인 시도 횟수 제한은 없습니다. HTTP에서는 비밀번호와 쿠키가 평문으로 오가므로 공용 네트워크에서는 TLS, 사설 VPN, TLS 리버스 프록시를 함께 써야 합니다.

**핵심 API:** 인증 경로를 제외한 `/api/*`는 세션 쿠키(`mygo_session`)가 없으면 `401`을 반환합니다.
- `GET /api/entries?path=&sort=&order=&q=`: 디렉토리 항목 JSON 반환. `q`를 주면 하위 전체에서 이름을 검색합니다.
- `GET /api/files?path=&inline=`: 파일 다운로드·인라인 반환(Range 지원)
- `POST /api/download-zip`: 폼 필드 `paths`로 선택한 항목을 ZIP으로 스트리밍
- `/api/setup`, `/api/login`, `/api/logout`, `/api/change-password`: 비밀번호 설정과 세션 관리

## 빠른 시작과 설정

[Releases](https://github.com/kkssss123/mygo/releases)에서 운영체제(Windows amd64, Linux amd64·arm64, macOS arm64)에 맞는 바이너리를 받거나, Go 1.26 이상에서 `go run ./cmd/mygo`로 실행합니다. 실행하면 콘솔에 접속 주소와 QR 코드가 표시됩니다.

```bash
# 기본 실행
./mygo -root ./my-folder

# HTTPS 또는 리버스 프록시 뒤에서 외부 주소 지정
./mygo -root ./my-folder -tls-cert cert.pem -tls-key key.pem
./mygo -root ./my-folder -public-url https://files.example.com
```

모든 옵션은 플래그 또는 환경변수(`MYGO_` 접두어)로 지정하며 플래그가 우선합니다.

| 플래그 | 환경변수 | 기본값 | 설명 |
|---|---|---|---|
| `-root` | `MYGO_ROOT_DIR` | 현재 디렉토리 | 공개할 루트 디렉토리 |
| `-port`, `-host` | `MYGO_PORT`, `MYGO_HOST` | `8080`, 전체 인터페이스 | 바인딩 주소 |
| `-public-url` | `MYGO_PUBLIC_URL` | 자동 감지 | QR·콘솔에 표시할 주소 (스킴·호스트 포함) |
| `-tls-cert`, `-tls-key` | `MYGO_TLS_CERT`, `MYGO_TLS_KEY` | 없음 | 둘 다 지정하면 TLS로 실행 |
| `-log`, `-auth` | `MYGO_LOG_FILE`, `MYGO_AUTH_FILE` | 사용자 캐시 폴더 | 로그 파일, 비밀번호 해시 파일 경로 |
| `-session-ttl` | `MYGO_SESSION_TTL` | `24h` | 로그인 세션 유효 시간 |
| `-dev` | `MYGO_DEV` | `false` | 정적 파일을 디스크에서 직접 읽음 |

## 테스트와 CI

`go test -race ./...`로 설정, 인증, 서버, 미들웨어, 저장소 계층 등의 단위 테스트를 실행합니다. GitHub Actions가 push와 `main` 대상 PR에서 같은 테스트를 돌리고, `v*` 태그를 push하면 4개 플랫폼 바이너리와 `SHA256SUMS.txt`를 빌드해 GitHub Release에 올립니다.

## 주요 설계 결정과 문제 해결

개발 과정과 문제 해결 전체는 [Notion 개발 기록](https://app.notion.com/p/story2701/MyGo-41a500aa63c8808fbd87cabd0d872f6c)에 정리했습니다. 아래는 그중 주요 사례입니다.

### 1. OS마다 달랐던 `ReadDir` 오류
파일 경로로 디렉토리 조회를 요청하면 `400`을 기대했는데 Windows 테스트에서만 `404`가 나왔습니다. 표준 라이브러리 소스를 확인해 보니, Windows에서는 `ENOTDIR`이 `ERROR_PATH_NOT_FOUND`로 정의되고 이 값이 `fs.ErrNotExist`와 같은 것으로 판정됐습니다. `ReadDir`를 부르기 전에 `fs.Stat`으로 "존재 여부"와 "디렉토리 여부"를 먼저 나눠 확인하도록 바꿔, OS와 상관없이 같은 상태 코드를 반환하게 했습니다.

### 2. `fs.File`에는 `Seek`가 없다
`http.ServeContent`는 `io.ReadSeeker`가 필요한데 `os.Root.FS().Open()`은 `fs.File`을 돌려줍니다. 내부 구현을 따라가 실제 타입이 `*os.File`임을 확인하고, `io.ReadSeekCloser`로 타입 단언을 하도록 했습니다. 단언에 실패하면 파일을 닫고 오류를 반환합니다. 경로 탈출 방지를 위해 `os.OpenRoot`를 쓴 덕분에 이 구조가 가능했습니다.

### 3. 서버가 안정적으로 종료되도록 만들기
- `http.ListenAndServe`는 타임아웃이 없어 Slowloris나 끊어진 연결이 소켓과 goroutine을 붙잡을 수 있습니다. `http.Server`를 직접 만들어 `ReadHeaderTimeout`, `ReadTimeout`, `IdleTimeout`을 설정했습니다. 대용량 다운로드가 끊기지 않도록 `WriteTimeout`은 0으로 뒀고, 대신 `net.Conn`을 감싸 `Write`마다 2분짜리 쓰기 데드라인을 갱신해 응답을 일부러 느리게 받는 클라이언트를 끊습니다.
- `signal.NotifyContext`로 종료 신호를 받아 `Server.Shutdown`을 최대 30초 기다립니다. 종료 중에 서버 오류가 동시에 발생하면 오류 채널을 읽는 쪽이 없어 goroutine이 영구히 막힐 수 있어서, `serverErr` 채널을 버퍼 크기 1로 만들었습니다.
- `log.Fatalf`는 `os.Exit`을 호출해 `defer`를 건너뛰므로, `run()`이 오류를 반환하고 `main`에서만 종료하도록 구조를 바꿨습니다.

### 4. "같은 Wi-Fi인데 폰에서 접속이 안 됨"
원인이 두 겹이었습니다. PC는 유선, 폰은 무선이라 서브넷이 달랐고, 이를 맞춘 뒤에도 Windows 네트워크 프로필이 공용(Public)이라 인바운드가 차단됐습니다. 방화벽 로그(`pfirewall.log`)에서 TCP 8080 SYN 패킷이 DROP되는 것을 확인했습니다. 이 경험으로 매번 `ipconfig`를 치지 않도록 서버 시작 시 사설 IPv4 주소를 자동 탐색해 출력하고 QR 코드를 보여 주는 기능을 만들었습니다.

### 5. 스트리밍 ZIP에서 오류 상태 코드 지키기
ZIP을 디스크나 메모리에 먼저 만들면 오류를 `4xx`·`5xx`로 줄 수 있지만, 서버 자원이 더 들고 첫 바이트가 늦어집니다. 스트리밍은 첫 바이트를 쓰는 순간 `200 OK`가 확정됩니다. 그래서 `ResponseWriter`를 감싸 첫 `Write`가 일어날 때까지 헤더 작성을 미루고, 그 전에 경로 검증과 파일 확인을 끝냅니다. 검증에 실패하면 정상적인 오류 코드를 보내고, 스트리밍을 시작한 뒤의 오류는 로그에만 남깁니다. 다운로드는 `fetch()` 대신 `<form>` 전송으로 요청해, 브라우저가 응답을 메모리에 쌓지 않고 바로 파일로 저장하게 했습니다.

### 6. 세션 인증에서 정한 것들
- DB를 쓰지 않는 원칙에 맞춰 비밀번호 해시는 파일 하나로, 세션은 메모리에 둡니다. 서버를 재시작하면 다시 로그인해야 하지만 저장소와 만료 정리 로직이 필요 없습니다.
- `setPassword`는 해시 계산(느림)을 락 밖에서 하고, 락을 잡은 뒤 초기화 여부를 한 번 더 확인합니다. 동시에 `/api/setup`이 들어와도 한 요청만 성공합니다.
- 비밀번호가 틀리면 어떤 경우든 `401`과 같은 문구만 돌려주고, 서버 내부 오류는 응답에 드러내지 않습니다.
- 리버스 프록시 뒤에서 실제 클라이언트 IP를 기록하되 헤더 위조를 막기 위해, `RemoteAddr`이 루프백일 때만 `X-Forwarded-For`의 마지막(프록시가 추가한) IP를 신뢰합니다.
