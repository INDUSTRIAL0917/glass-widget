package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchSky(t *testing.T) {
	body, status, asked := "", 200, ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RawQuery
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer s.Close()
	old := skyURL
	skyURL = s.URL
	defer func() { skyURL = old }()
	body = `{"latitude":36.65,"current_units":{"temperature_2m":"°C"},"current":{"time":"2026-12-26T01:15","interval":900,"temperature_2m":-1.4,"weather_code":73,"is_day":0}}`
	k, err := fetchSky(places[5].at)
	if err != nil || k.Kind != skySnow || k.Temp != -1.4 || k.At.IsZero() {
		t.Fatal(k, err)
	}
	if want := "latitude=36.64&longitude=127.49&current=temperature_2m,weather_code,is_day"; asked != want {
		t.Fatal(asked)
	}
	for _, b := range []string{"", "<html>", `{"error":true}`, `{"current":{"temperature_2m":null}}`} {
		if body = b; true {
			if _, err := fetchSky(places[5].at); err == nil {
				t.Fatalf("%q was accepted", b)
			}
		}
	}
	status = 503
	if _, err := fetchSky(places[5].at); err == nil {
		t.Fatal("503 was accepted")
	}
}

func TestPlaces(t *testing.T) {
	seen := map[[2]float64]bool{}
	for i, p := range places {
		k := p.at[0] > 33 && p.at[0] < 39 && p.at[1] > 126 && p.at[1] < 130
		if p.en == "" || p.ko == "" || seen[p.at] || k != (i < inKorea) {
			t.Error(p)
		}
		seen[p.at] = true
	}
	defer func(k bool) { korean = k }(korean)
	korean = false
	if skyPlace(nil) != nil {
		t.Error("a place was made up")
	}
	korean = true
	if *skyPlace(nil) != places[0].at || *skyPlace(&places[3].at) != places[3].at {
		t.Error("place")
	}
}

func TestSky(t *testing.T) {
	for code, want := range map[int]int{0: skyClear, 1: skyClear, 2: skyPart, 3: skyCloud, 45: skyFog, 48: skyFog, 51: skyRain, 67: skyRain,
		71: skySnow, 77: skySnow, 80: skyRain, 82: skyRain, 85: skySnow, 86: skySnow, 95: skyStorm, 99: skyStorm} {
		if k := skyKind(code, true); k != want {
			t.Errorf("code %d gives %d, not %d", code, k, want)
		}
	}
	if skyKind(0, false) != skyNight || skyKind(2, false) != skyNight || skyKind(3, false) != skyCloud {
		t.Error("night")
	}
	n := time.Now()
	v := &View{Now: n}
	if g, _ := v.sky(); g != nil {
		t.Error("shown before the first answer")
	}
	v.Sky = Sky{skyClear, -.3, n.Add(-2 * time.Hour)}
	if g, s := v.sky(); g == nil || s != "0°" {
		t.Error(s)
	}
	v.Sky.At = n.Add(-4 * time.Hour)
	if g, _ := v.sky(); g != nil {
		t.Error("old weather is shown")
	}
	for i, g := range skyIcon {
		for _, r := range g {
			if len(g) != 13 || len(r) != 15 {
				t.Error("icon", i)
			}
		}
	}
}
