[한국어](README.md) | **English**

# Glass Widget

A clock, system monitor and memo for your Windows desktop. Choose dot letters on black boxes, or liquid glass that shows your wallpaper.

![Glass Widget 2.0](docs/en/01-cover.png)

**[Download](../../releases/latest)** · Windows 10/11, 64-bit

## Getting started

1. Download the zip from [Releases](../../releases/latest) and extract it.
2. Run `GlassWidget.exe`. The app isn't signed, so Windows may show "Windows protected your PC". Choose **More info > Run anyway**.
3. Right-click any box or the tray icon for every setting. **How to use**, at the top, opens the pictures below.

To update, quit the widget and overwrite the files. Your memo and settings stay. The menus are in Korean on Korean Windows and in English elsewhere.

## Features

![At a glance: clock and weather, calendar, CPU, graphics card, drives, RAM, four buttons, memo](docs/en/02-overview.png)

![Right-click for every setting: design, position, size, boxes, weather, pause, start with Windows](docs/en/03-settings.png)

### Design

Right-click > **Design**. With the dot designs you can turn **Small text in dots too** on or off. On glass, text turns dark over bright wallpapers.

![Five designs](docs/en/04-designs.png)

### Buttons

![Four buttons: HDR, black screen, two apps](docs/en/05-buttons.png)

| Button | What it does |
|---|---|
| HDR | Turns HDR on or off on the screen that has it and leaves the others alone. Windows 10 1709 or later |
| Moon | Covers every screen in black. Moving the mouse doesn't lift it; a click or Esc does. The PC keeps working |
| Two apps | Start as a +. Click to choose an app. After that a click opens it, or brings it forward if it is already open. Right-click to change it |

### Boxes and position

![Hiding and moving boxes](docs/en/06-boxes.png)

![Seven places on a landscape screen, three on a portrait one](docs/en/07-position.png)

### Weather

![Eight weather pictures and choosing a place](docs/en/08-weather.png)

It shows nothing until you choose a place. Without a connection the last weather stays for three hours. For a place that isn't listed, quit the widget and add `"place":[latitude,longitude]` to `%APPDATA%\GlassWidget\settings.json`. Weather data by Open-Meteo.com (CC BY 4.0).

### Usage and memo

![Gauge colours, drives and memo](docs/en/09-usage.png)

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

For the weather, the app sends the coordinates of the place you chose to [Open-Meteo](https://open-meteo.com/) every 30 minutes. It doesn't look up where you are and sends nothing else. With **Weather** off it doesn't use the internet. Your memo and settings are stored only in `%APPDATA%\GlassWidget`.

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
| `sky.go` | Fetching the weather and its pictures |
| `keys.go` | Drawing the four buttons |
| `corner.go` | The corner curve of cards and buttons |
| `hdr_windows.go`, `black_windows.go`, `apps_windows.go` | What the buttons do |
| `dots.go` | Dot letters and gauges |
| `memo.go` | Memo editor |
| `sensors_windows.go` | CPU, GPU, RAM and drive readings, start with Windows |
| `wall_windows.go`, `live_windows.go` | Reading the wallpaper and checking it against the screen |
| `win_windows.go` | Windows API bindings |
| `assets/guide-*.html` | The guide the app opens |
| `tools/` | Scripts that made the fonts and clock numerals |

## License

The code is under the [MIT license](LICENSE). Change it and share it as you like.

The fonts in `assets` (Pretendard, OFL 1.1) and `AMDFamily17.bin` (PawnIO.Modules, LGPL 2.1) keep their own licenses. If you redistribute the app, include the [`licenses`](licenses) folder.

This app was made with the help of AI (Claude).
