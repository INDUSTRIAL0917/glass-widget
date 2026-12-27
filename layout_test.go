package main

import (
	"math"
	"testing"
	"time"
)

func TestCorner(t *testing.T) {
	// field against the traced curve, orientation, and parallel gap
	defer new(View).SetDesign("")
	for _, d := range designs {
		new(View).SetDesign(d.key)
		worst := 0.0
		for _, p := range corner {
			d, nx, ny := sdCard(p.X*cardR-560, p.Y*cardR-90, 1120, 180)
			worst = math.Max(worst, math.Abs(d))
			if nx*p.NX+ny*p.NY > -.99 {
				t.Error("normal", p, nx, ny)
			}
		}
		for _, p := range corner {
			x, y := p.X*cardR+12*p.NX, p.Y*cardR+12*p.NY
			d, _, _ := sdCard(x-560, y-90, 1120, 180)
			worst = math.Max(worst, math.Abs(d+12))
		}
		if worst > .05 {
			t.Error("the buttons don't run parallel to the card", worst)
		}
		if d, _, _ := sdCard(-570, 0, 1120, 180); math.Abs(d-10) > 1e-6 {
			t.Error("outside", d)
		}
	}
}

func TestToday(t *testing.T) {
	defer new(View).SetDesign("")
	// on every weekday exactly that name is red, and no other text of the row is
	for d := 20; d < 27; d++ {
		v := &View{S: 1, W: 1200, H: 1920, Now: time.Date(2026, 12, d, 3, 0, 0, 0, time.UTC)}
		v.SetDesign("black")
		v.Tiny = true
		v.Home()
		v.Out = newBuf(v.W, v.H)
		v.drawCalendar()
		lo, hi := v.W, 0
		for y := 405; y < 428; y++ {
			for x := 0; x < v.W; x++ {
				if p := v.Out.Pix[(y*v.W+x)*4:]; p[2] > 120 && p[0] < 100 {
					lo, hi = min(lo, x), max(hi, x)
				}
			}
		}
		if c := (float64(lo+hi)/2 - colL) / colW * 7; int(c) != d-20 || hi-lo > 60 {
			t.Error(d, lo, hi)
		}
	}
}

func TestMigrate(t *testing.T) {
	for _, sz := range [][3]float64{{1200, 1920, 1}, {1200, 1872, 1}, {3840, 2112, 1.125}, {1920, 1032, .5625}, {2560, 1392, .75}} {
		v := &View{S: sz[2], W: int(sz[0]), H: int(sz[1]), MemoH: memoMin}
		v.Home()
		s := v.Positions()
		delete(s, "keys")
		s["memo"] = [2]float64{s["memo"][0], 990}
		v.Place(s)
		if !v.valid() || math.Abs(v.Pos[cMemo].Y-v.Pos[cKeys].Y-200) > 1.5 {
			t.Error(sz, v.Pos)
		}
		// memo moved to the top
		o := map[string][2]float64{}
		for k, p := range s {
			o[k] = [2]float64{p[0], p[1] + 280}
		}
		o["memo"] = [2]float64{40, 40}
		v.Place(o)
		if !v.valid() {
			t.Error("top memo")
		}
	}
}

func TestHide(t *testing.T) {
	show := func(v *View) string {
		s := ""
		for i := range v.Pos {
			if !v.Hidden[i] {
				s += cardName[i] + "@" + itoa(int(v.Pos[i].X+.5)) + "," + itoa(int(v.Pos[i].Y+.5)) + " "
			}
		}
		return s
	}
	for _, c := range []struct {
		hide []int
		want string
	}{
		{[]int{cCPU}, "clock@40,40 calendar@40,320 gpu@610,320 drive@40,790 ram@610,590 keys@40,990 memo@40,1190 "},
		{[]int{cClock}, "calendar@40,40 cpu@610,40 gpu@610,240 drive@40,510 ram@610,510 keys@40,710 memo@40,910 "},
		{[]int{cKeys}, "clock@40,40 calendar@40,320 cpu@610,320 gpu@610,520 drive@40,790 ram@610,790 memo@40,990 "},
		{[]int{cDrive, cRAM}, "clock@40,40 calendar@40,320 cpu@610,320 gpu@610,520 keys@40,790 memo@40,990 "},
		{[]int{cClock, cCalendar, cDrive}, "cpu@610,40 gpu@610,240 ram@610,510 keys@40,710 memo@40,910 "},
		{[]int{cClock, cCalendar, cCPU, cGPU, cDrive, cRAM, cKeys}, "memo@40,40 "},
	} {
		v := &View{S: 1, W: 1200, H: 1920}
		for _, i := range c.hide {
			v.Hidden[i] = true
		}
		v.Place(nil)
		if g := show(v); g != c.want {
			t.Errorf("hide %v\n got %s\nwant %s", c.hide, g, c.want)
		}
	}
	// every combination, on every kind of screen, then a drag's worth of saving and showing again
	for _, sz := range [][3]float64{{1200, 1920, 1}, {3840, 2112, 1.125}, {1920, 1032, .5625}} {
		for m := 0; m < 1<<nCards-1; m++ {
			v := &View{S: sz[2], W: int(sz[0]), H: int(sz[1])}
			for i := range v.Hidden {
				v.Hidden[i] = m>>i&1 == 1
			}
			v.Place(nil)
			v.Anchor = v.Fit(Anchor{rowTop, colLeft})
			v.Align()
			if !v.valid() {
				t.Fatal("overlap", sz, m, show(v))
			}
			s := v.Positions()
			v.Hidden = [nCards]bool{}
			v.Place(s)
			if !v.valid() {
				t.Fatal("shown again", sz, m, show(v))
			}
		}
	}
}
