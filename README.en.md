[한국어](README.md) | **English**

# Glass Widget

A glass-like widget that sits on your Windows desktop. Your wallpaper shows through the cards and bends at their edges.

![Preview](docs/preview.png)

**[Download](../../releases/latest)** · Windows 10/11, 64-bit

## Features

- Clock and month calendar
- CPU, GPU, VRAM, RAM and drive usage
- CPU and GPU temperature, power and model name
- A memo that grows as you type and saves itself
- Movable boxes: right-click > **Arrange boxes**, then drag
- Screen position: seven places on a landscape screen, three on a portrait one
- Pause: stops the readings but keeps the last values on screen
- Text turns dark on bright wallpapers

![Landscape screen](docs/landscape.png)

### Position

Right-click > **Position**. A landscape screen has seven places, a portrait screen has three.

![Seven places on a landscape screen](docs/positions-landscape.png)

![Three places on a portrait screen](docs/positions-portrait.png)

### Moving boxes

Right-click > **Arrange boxes**, then drag. Hold Shift to move them all.

![Moving boxes](docs/arrange.png)

### Memo

It grows as you write, and scrolls once there is no more room.

![Growing memo](docs/memo.png)

### Drives

The card adapts to the number of drives, up to four.

![One to four drives](docs/drives.png)

## Getting started

1. Download the zip from [Releases](../../releases/latest) and extract it.
2. Run `GlassWidget.exe`. The app isn't signed, so Windows may show "Windows protected your PC". Choose **More info > Run anyway**.
3. Right-click a card or the tray icon for box layout, position, size, screen, start with Windows, and quit.

### CPU temperature and power

Windows doesn't provide these values, so they need the [PawnIO](https://pawnio.eu/) driver and administrator rights. Right-click and choose **Turn on CPU temperature and power…** for the steps. Everything else works without it.

## Hardware support

| Reading | Works on |
|---|---|
| CPU usage, RAM, drives | Any PC |
| GPU usage, VRAM, temperature, power | NVIDIA only |
| CPU temperature, power | AMD Ryzen only |

Unsupported values show as "–". Help with AMD and Intel support is welcome.

## Privacy

The app sends nothing over the internet. Your memo and settings are stored only in `%APPDATA%\GlassWidget`.

## Building

You need [Go](https://go.dev/dl/) 1.26 or later, and nothing else.

```
go build -trimpath -ldflags "-s -w -H windowsgui" -o GlassWidget.exe .
```

| File | What it does |
|---|---|
| `main_windows.go` | Window, memo input, tray menu, pause |
| `glass.go` | Glass effect: blur, refraction, rim light, shadows |
| `view.go` | Card layout and drawing |
| `arrange.go` | Moving, snapping and swapping boxes |
| `text.go` | Text and clock numerals |
| `memo.go` | Memo editor |
| `sensors_windows.go` | CPU, GPU, RAM and drive readings, start with Windows |
| `wall_windows.go`, `live_windows.go` | Reading the wallpaper and checking it against the screen |
| `win_windows.go` | Windows API bindings |
| `tools/` | Scripts that made the fonts and clock numerals |

## License

The code is under the [MIT license](LICENSE). Change it and share it as you like.

The fonts in `assets` (Pretendard, OFL 1.1) and `AMDFamily17.bin` (PawnIO.Modules, LGPL 2.1) keep their own licenses. If you redistribute the app, include the [`licenses`](licenses) folder.

This app was made with the help of AI (Claude).
