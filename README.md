**한국어** | [English](README.en.md)

# Glass Widget

바탕화면에 까는 시계, 사용량, 메모 위젯입니다. 검은 박스에 도트로 나오는 디자인과, 배경화면이 비치는 리퀴드 글래스 디자인 중에 고를 수 있습니다.

![Glass Widget 2.0](docs/ko/01-cover.png)

**[다운로드](../../releases/latest)** · Windows 10/11 64비트

## 시작하기

1. [Releases](../../releases/latest)에서 zip을 받아 압축을 풉니다.
2. `GlassWidget.exe`를 실행합니다. 서명이 없어서 "Windows의 PC 보호" 창이 나오면 **추가 정보 > 실행**을 누릅니다.
3. 박스나 트레이 아이콘을 우클릭하면 모든 설정이 나옵니다. 맨 위 **사용법 보기**를 누르면 아래 그림 설명이 열립니다.

이전 버전을 쓰고 있다면 위젯을 종료하고 새 파일로 덮어쓰면 됩니다. 메모와 설정은 그대로 남습니다.

## 기능

![한눈에 보기: 시계와 날씨, 달력, CPU, 그래픽카드, 드라이브, RAM, 버튼 4개, 메모](docs/ko/02-overview.png)

![설정은 우클릭 하나로: 디자인, 위치, 크기, 박스, 날씨, 일시중지, 자동 실행](docs/ko/03-settings.png)

### 디자인

우클릭 > **디자인**에서 고릅니다. 도트 디자인에서는 **작은 글씨도 도트**를 켜고 끌 수 있습니다. 유리 디자인은 밝은 배경에서 글자가 어두운색으로 바뀝니다.

![디자인 5가지](docs/ko/04-designs.png)

### 버튼

![버튼 4개: HDR, 검은 화면, 앱 2개](docs/ko/05-buttons.png)

| 버튼 | 동작 |
|---|---|
| HDR | HDR을 지원하는 모니터의 HDR만 켜고 끕니다. 다른 화면은 그대로 둡니다. Windows 10 1709 이상 |
| 달 | 모든 모니터를 검게 덮습니다. 마우스를 움직여도 풀리지 않고, 클릭하거나 Esc를 누르면 풀립니다. PC는 계속 돌아갑니다 |
| 앱 두 개 | 처음에는 + 로 나옵니다. 누르면 앱을 고를 수 있고, 고른 뒤에는 앱을 열거나 이미 열린 창을 앞으로 가져옵니다. 바꾸려면 우클릭합니다 |

### 박스와 위치

![박스 숨기기와 옮기기](docs/ko/06-boxes.png)

![화면 위치 7곳과 3곳](docs/ko/07-position.png)

### 날씨

![날씨 그림 8가지와 지역 고르기](docs/ko/08-weather.png)

처음에는 서울입니다. 인터넷이 끊기면 마지막 날씨를 세 시간까지 보여 주고 숨깁니다. 목록에 없는 곳은 위젯을 끄고 `%APPDATA%\GlassWidget\settings.json`에 `"place":[위도,경도]`를 넣으면 됩니다. 날씨 데이터는 Open-Meteo.com (CC BY 4.0)입니다.

### 사용량과 메모

![사용량 게이지 색, 드라이브, 메모](docs/ko/09-usage.png)

### CPU 온도와 전력

Windows가 이 값을 알려주지 않아서 [PawnIO](https://pawnio.eu/) 드라이버와 관리자 권한이 필요합니다. 우클릭 > **CPU 온도와 전력 켜기…** 를 누르면 안내가 나옵니다. 설치하지 않아도 나머지 기능은 그대로 쓸 수 있습니다.

## 지원 범위

| 항목 | 지원 |
|---|---|
| CPU 사용률, RAM, 드라이브 | 모든 PC |
| GPU 사용률, VRAM, 온도, 전력 | NVIDIA만 |
| CPU 온도, 전력 | AMD Ryzen만 |

지원하지 않는 값은 "–"로 나옵니다. AMD와 Intel 지원을 도와주시면 환영합니다.

## 개인정보

날씨를 받으려고 30분마다 [Open-Meteo](https://open-meteo.com/)에 고른 지역의 좌표를 보냅니다. 내 위치는 알아내지 않습니다. 다른 정보는 보내지 않고, 날씨를 **표시 안 함**으로 바꾸면 인터넷을 쓰지 않습니다. 메모와 설정은 `%APPDATA%\GlassWidget`에만 저장됩니다.

## 직접 빌드하기

[Go](https://go.dev/dl/) 1.26 이상이 필요합니다. 다른 도구는 필요 없습니다.

```
go build -trimpath -ldflags "-s -w -H windowsgui" -o GlassWidget.exe .
```

| 파일 | 내용 |
|---|---|
| `main_windows.go` | 창, 메모 입력, 트레이 메뉴, 일시중지 |
| `glass.go` | 유리 효과 (흐림, 굴절, 테두리 빛, 그림자) |
| `view.go` | 카드 배치와 그리기 |
| `arrange.go` | 박스 옮기기, 자석 정렬, 자리 바꾸기 |
| `text.go` | 글자와 시계 숫자 |
| `sky.go` | 날씨 받기와 날씨 그림 |
| `keys.go` | 버튼 네 개 그리기 |
| `corner.go` | 카드와 버튼의 모서리 곡선 |
| `hdr_windows.go`, `black_windows.go`, `apps_windows.go` | 버튼이 하는 일 |
| `dots.go` | 도트 글자와 게이지 |
| `memo.go` | 메모 편집기 |
| `sensors_windows.go` | CPU, GPU, RAM, 드라이브 읽기, 자동 시작 |
| `wall_windows.go`, `live_windows.go` | 배경화면 읽기, 화면과 대조 |
| `win_windows.go` | Windows API 연결 |
| `assets/guide-*.html` | 앱 안에서 여는 사용법 |
| `tools/` | 글꼴과 시계 숫자를 만든 스크립트 |

## 라이선스

코드는 [MIT](LICENSE)입니다. 마음대로 고치고 다시 배포해도 됩니다.

`assets`의 글꼴(Pretendard, OFL 1.1)과 `AMDFamily17.bin`(PawnIO.Modules, LGPL 2.1)은 각자의 라이선스를 따릅니다. 다시 배포할 때 [`licenses`](licenses) 폴더도 같이 넣어 주세요.

이 앱은 AI(Claude)의 도움으로 만들었습니다.
