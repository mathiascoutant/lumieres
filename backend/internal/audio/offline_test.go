package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"testing"
)

func loadRaw(t *testing.T, path string) []float32 {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skip(err)
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

func TestOffline(t *testing.T) {
	path := os.Getenv("OFFLINE")
	if path == "" {
		t.Skip()
	}
	x := loadRaw(t, path)
	a := NewAnalyzer(rate)
	a.SetDirectFeed(true)
	onsets := 0
	last := 0.0
	for i := 0; i < len(x); i += 441 {
		a.Write(x[i:min(i+441, len(x))])
		if a.lastOnset != last {
			onsets++
			last = a.lastOnset
		}
		if i%(rate) < 441 {
			st := a.State()
			fmt.Printf("t=%4.1f loud=%6.1f bass=%6.1f lvl=%.2f bassL=%.2f onsets/s=%d age=%.1f bpm=%6.1f cand=%5.1f sec=%s bright=%.2f rough=%.2f pulse=%.2f\n",
				a.now(), a.loud, a.bass, st.Level, st.Bass, onsets, a.now()-a.lastOnset, st.BPM, 60/math.Max(a.candidate, 1e-9), st.Section, st.Bright, st.Rough, st.Pulse)
			onsets = 0
		}
	}
}

func TestOfflineTempo(t *testing.T) {
	path := os.Getenv("OFFLINE")
	if path == "" {
		t.Skip()
	}
	x := loadRaw(t, path)
	a := NewAnalyzer(rate)
	var full []float64
	for i := 0; i+hop <= len(x); i += hop {
		a.hops++
		a.onset(x[i:i+hop], false)
		full = append(full, a.flux[(a.fluxPos+len(a.flux)-1)%len(a.flux)])
	}
	m, _ := meanStd(full)
	for i := range full {
		full[i] -= m
	}
	type pk struct{ bpm, s float64 }
	var res []pk
	for lag := int(a.hopRate * 60 / 200); lag <= int(a.hopRate*60/60); lag++ {
		res = append(res, pk{60 * a.hopRate / float64(lag), autocorr(full, lag)})
	}
	for i := 1; i+1 < len(res); i++ {
		if res[i].s > res[i-1].s && res[i].s > res[i+1].s && res[i].s > 0 {
			fmt.Printf("pic %6.1f BPM  force %.4f\n", res[i].bpm, res[i].s)
		}
	}
}

func TestOfflineRhythm(t *testing.T) {
	path := os.Getenv("OFFLINE")
	if path == "" {
		t.Skip()
	}
	x := loadRaw(t, path)
	a := NewAnalyzer(rate)
	a.SetDirectFeed(true)
	feedAll := func(from, to int) {
		for i := from; i < to; i += 441 {
			a.Write(x[i:min(i+441, to)])
		}
	}
	feedAll(0, len(x))
	m := a.State()
	fmt.Printf("bpm %.1f kicks %d snares %d hats %d downbeat %d bar %d section %s drop %d\n", m.BPM, m.Kicks, m.Snares, m.Hats, m.Downbeat, m.Bar, m.Section, m.DropBeat)
	for i, name := range []string{"kick ", "snare", "hats "} {
		fmt.Printf("%s", name)
		for _, v := range m.Pattern[i] {
			fmt.Printf(" %3.0f", v*100)
		}
		fmt.Println()
	}
}
