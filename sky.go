package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

// The weather comes from Open-Meteo, which needs no account. Only the coordinates are sent.
var skyURL = "https://api.open-meteo.com/v1/forecast"

const (
	skyEvery = 30 * time.Minute
	skyRetry = 2 * time.Minute
	skyOld   = 3 * time.Hour // older than this it is no longer shown
)

// A place is somewhere to show the weather of.
type place struct {
	en, ko string
	at     [2]float64
}

var places = []place{
	{"Seoul", "서울", [2]float64{37.57, 126.98}}, {"Incheon", "인천", [2]float64{37.46, 126.71}},
	{"Suwon", "수원", [2]float64{37.26, 127.03}}, {"Chuncheon", "춘천", [2]float64{37.88, 127.73}},
	{"Gangneung", "강릉", [2]float64{37.75, 128.88}}, {"Cheongju", "청주", [2]float64{36.64, 127.49}},
	{"Daejeon", "대전", [2]float64{36.35, 127.38}}, {"Jeonju", "전주", [2]float64{35.82, 127.15}},
	{"Gwangju", "광주", [2]float64{35.16, 126.85}}, {"Mokpo", "목포", [2]float64{34.81, 126.39}},
	{"Daegu", "대구", [2]float64{35.87, 128.60}}, {"Pohang", "포항", [2]float64{36.02, 129.34}},
	{"Ulsan", "울산", [2]float64{35.54, 129.31}}, {"Busan", "부산", [2]float64{35.18, 129.08}},
	{"Changwon", "창원", [2]float64{35.23, 128.68}}, {"Jeju", "제주", [2]float64{33.50, 126.53}},
	{"Tokyo", "도쿄", [2]float64{35.69, 139.69}}, {"Singapore", "싱가포르", [2]float64{1.35, 103.82}},
	{"Sydney", "시드니", [2]float64{-33.87, 151.21}}, {"London", "런던", [2]float64{51.51, -.13}},
	{"Paris", "파리", [2]float64{48.85, 2.35}}, {"Berlin", "베를린", [2]float64{52.52, 13.41}},
	{"New York", "뉴욕", [2]float64{40.71, -74.01}}, {"Chicago", "시카고", [2]float64{41.88, -87.63}},
	{"Los Angeles", "로스앤젤레스", [2]float64{34.05, -118.24}},
}

const inKorea = 16 // of the places, the first

// skyPlace is where the weather is shown for, or nil until a place is chosen. In Korea it starts with Seoul.
func skyPlace(chosen *[2]float64) *[2]float64 {
	if chosen == nil && korean {
		return &places[0].at
	}
	return chosen
}

type Sky struct {
	Kind int
	Temp float64
	At   time.Time // zero before the first answer
}

const (
	skyClear = iota
	skyNight
	skyPart
	skyCloud
	skyFog
	skyRain
	skySnow
	skyStorm
)

// skyKind picks the picture for a WMO weather code.
func skyKind(code int, day bool) int {
	switch {
	case code <= 2 && !day:
		return skyNight
	case code <= 1:
		return skyClear
	case code == 2:
		return skyPart
	case code == 3:
		return skyCloud
	case code == 45 || code == 48:
		return skyFog
	case code >= 71 && code <= 77 || code == 85 || code == 86:
		return skySnow
	case code >= 95:
		return skyStorm
	case code >= 51:
		return skyRain
	}
	return skyCloud
}

var skyClient = &http.Client{Timeout: 20 * time.Second}

func fetchSky(at [2]float64) (Sky, error) {
	r, err := skyClient.Get(fmt.Sprintf("%s?latitude=%.2f&longitude=%.2f&current=temperature_2m,weather_code,is_day", skyURL, at[0], at[1]))
	if err != nil {
		return Sky{}, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return Sky{}, fmt.Errorf("weather: %s", r.Status)
	}
	var o struct {
		Current struct {
			Temp *float64 `json:"temperature_2m"`
			Code *float64 `json:"weather_code"`
			Day  float64  `json:"is_day"`
		} `json:"current"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&o); err != nil {
		return Sky{}, err
	}
	c := o.Current
	if c.Temp == nil || c.Code == nil {
		return Sky{}, fmt.Errorf("weather: no reading")
	}
	return Sky{skyKind(int(*c.Code), c.Day != 0), *c.Temp, time.Now().Round(0)}, nil // Round: count the time asleep too
}

// sky is the picture and the temperature to show, or nil.
func (v *View) sky() ([]string, string) {
	if v.NoSky || v.Sky.At.IsZero() || v.Now.Sub(v.Sky.At) > skyOld {
		return nil, ""
	}
	return skyIcon[v.Sky.Kind], itoa(int(math.Round(v.Sky.Temp))) + "°"
}

// icon draws g with its right edge at right and its middle at cy.
func (v *View) icon(g []string, right, cy, pitch float64, c RGB) {
	l, h, t, b := len(g[0]), 0, len(g), 0
	for j, row := range g {
		for k, x := range row {
			if x != '.' {
				l, h, t, b = min(l, k), max(h, k), min(t, j), max(b, j)
			}
		}
	}
	r := pitch * .42
	for j, row := range g {
		for k, x := range row {
			if x == '.' {
				continue
			}
			p := c
			if x == 'o' {
				p = dotRed
			}
			v.box(right-2*r-float64(h-k)*pitch, cy+(float64(j)-float64(t+b)/2)*pitch-r, 2*r, 2*r, r, p, 1, nil)
		}
	}
}

// '#' is a dot in the text's colour and 'o' a red one.
var skyIcon = [...][]string{
	skyClear: {
		".......#.......",
		".......#.......",
		"..#.........#..",
		"...#..###..#...",
		".....#####.....",
		"....#######....",
		"##..#######..##",
		"....#######....",
		".....#####.....",
		"...#..###..#...",
		"..#.........#..",
		".......#.......",
		".......#.......",
	},
	skyNight: {
		"......#........",
		"....##.........",
		"...###.........",
		"..###..........",
		"..###..........",
		".####..........",
		".#####.........",
		".#####.........",
		"..#####........",
		"..#######...#..",
		"...#########...",
		"....#######....",
		"......###......",
	},
	skyPart: {
		".........#.....",
		"....#....#....#",
		".....#.......#.",
		"........###....",
		".......#####...",
		"......#######.#",
		"...###.######..",
		"..#####.#####..",
		".#######.##..#.",
		"##########....#",
		"###########....",
		".#########.....",
		"...............",
	},
	skyCloud: {
		"...............",
		"...............",
		".......####....",
		"......######...",
		"..###.#######..",
		".############..",
		".#############.",
		"###############",
		"###############",
		".#############.",
		"...............",
		"...............",
		"...............",
	},
	skyFog: {
		"......####.....",
		".....######....",
		"..##.#######...",
		".############..",
		".#############.",
		"..###########..",
		"...............",
		".###########...",
		"...............",
		"...###########.",
		"...............",
		"...............",
		"...............",
	},
	skyRain: {
		".......#.......",
		".....#####.....",
		"...#########...",
		"..###########..",
		".#############.",
		".#############.",
		".#..##.#.##..#.",
		".......#.......",
		".......#.......",
		".......#.......",
		".......#..#....",
		"........##.....",
		"...............",
	},
	skySnow: {
		".....#####.....",
		"....#######....",
		"....##.#.##....",
		"....###o###....",
		"....#######....",
		".....#####.....",
		"....#######....",
		"...####.####...",
		"..###########..",
		"..#####.#####..",
		"..###########..",
		"...#########...",
		"....#######....",
	},
	skyStorm: {
		"......####.....",
		".....######....",
		"..##.#######...",
		".############..",
		".#############.",
		"..###########..",
		"...............",
		".......##......",
		"......##.......",
		".....####......",
		".......##......",
		"......##.......",
		".....##........",
	},
}
