**한국어** | [English](README.en.md)

# Glass Widget

바탕화면에 까는 유리 느낌 위젯입니다. 배경화면이 카드 뒤로 비치고 가장자리에서 휘어 보입니다.

![미리보기](docs/preview.png)

**[다운로드](../../releases/latest)** · Windows 10/11 64비트

## 기능

- 시계와 한 달 달력
- CPU, GPU, VRAM, RAM, 드라이브 사용량
- CPU와 GPU의 온도와 전력, 모델명
- 쓰는 만큼 늘어나는 메모장 (자동 저장)
- 박스 배치 바꾸기: 우클릭 > **Arrange boxes** 후 끌어서 이동
- 화면 위치 고르기: 가로 모니터 7곳, 세로 모니터 3곳
- 일시중지: 읽기만 멈추고 마지막 값은 남습니다
- 밝은 배경에서는 글자가 어두운색으로 바뀝니다

![가로 모니터](docs/landscape.png)

### 화면 위치

우클릭 > **Position**에서 고릅니다. 가로 모니터는 7곳, 세로 모니터는 3곳입니다.

![가로 모니터의 7가지 위치](docs/positions-landscape.png)

![세로 모니터의 3가지 위치](docs/positions-portrait.png)

### 박스 옮기기

우클릭 > **Arrange boxes** 후 박스를 끕니다. Shift를 누르고 끌면 전체가 움직입니다.

![박스 옮기기](docs/arrange.png)

### 메모

쓰는 만큼 늘어나고, 더 늘어날 자리가 없으면 스크롤됩니다.

![늘어나는 메모](docs/memo.png)

### 드라이브

드라이브 개수에 맞춰 모양이 바뀝니다. 네 개까지 나옵니다.

![드라이브 1개부터 4개까지](docs/drives.png)

## 시작하기

1. [Releases](../../releases/latest)에서 zip을 받아 압축을 풉니다.
2. `GlassWidget.exe`를 실행합니다. 서명이 없어서 "Windows의 PC 보호" 창이 나오면 **추가 정보 > 실행**을 누릅니다.
3. 카드나 트레이 아이콘을 우클릭하면 박스 배치, 위치, 크기, 모니터 이동, 자동 시작, 종료 메뉴가 나옵니다.

### CPU 온도와 전력

Windows가 이 값을 알려주지 않아서 [PawnIO](https://pawnio.eu/) 드라이버와 관리자 권한이 필요합니다. 우클릭 > **Turn on CPU temperature and power…** 를 누르면 안내가 나옵니다. 설치하지 않아도 나머지 기능은 그대로 쓸 수 있습니다.

## 지원 범위

| 항목 | 지원 |
|---|---|
| CPU 사용률, RAM, 드라이브 | 모든 PC |
| GPU 사용률, VRAM, 온도, 전력 | NVIDIA만 |
| CPU 온도, 전력 | AMD Ryzen만 |

지원하지 않는 값은 "–"로 나옵니다. AMD와 Intel 지원을 도와주시면 환영합니다.

## 개인정보

인터넷으로 보내는 정보는 없습니다. 메모와 설정은 `%APPDATA%\GlassWidget`에만 저장됩니다.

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
| `memo.go` | 메모 편집기 |
| `sensors_windows.go` | CPU, GPU, RAM, 드라이브 읽기, 자동 시작 |
| `wall_windows.go`, `live_windows.go` | 배경화면 읽기, 화면과 대조 |
| `win_windows.go` | Windows API 연결 |
| `tools/` | 글꼴과 시계 숫자를 만든 스크립트 |

## 라이선스

코드는 [MIT](LICENSE)입니다. 마음대로 고치고 다시 배포해도 됩니다.

`assets`의 글꼴(Pretendard, OFL 1.1)과 `AMDFamily17.bin`(PawnIO.Modules, LGPL 2.1)은 각자의 라이선스를 따릅니다. 다시 배포할 때 [`licenses`](licenses) 폴더도 같이 넣어 주세요.

이 앱은 AI(Claude)의 도움으로 만들었습니다.
