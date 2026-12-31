package show

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"lumieres/backend/internal/audio"
	"lumieres/backend/internal/model"
)

// TestReplay plays a recorded track through the analysis and the show, as the
// server would, and prints what they say every half second.
// REPLAY=file.f32 (with file.f32.positions from the recorder), LYRICS=file.lrc.
func TestReplay(t *testing.T) {
	path := os.Getenv("REPLAY")
	if path == "" {
		t.Skip("REPLAY not set")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]float32, len(raw)/4)
	for i := range x {
		x[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	// Spotify position against the sample count: a straight line fit.
	var sx, sy, sxx, sxy, n float64
	if f, err := os.Open(path + ".positions"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var smp, pos float64
			if _, err := fmt.Sscan(sc.Text(), &smp, &pos); err == nil && pos > 0.3 && pos-smp/44100 > -3 && pos-smp/44100 < 3 {
				sx, sy, sxx, sxy, n = sx+smp, sy+pos, sxx+smp*smp, sxy+smp*pos, n+1
			}
		}
		f.Close()
	}
	slope := (n*sxy - sx*sy) / (n*sxx - sx*sx)
	icept := (sy - slope*sx) / n
	posOf := func(sample int) float64 { return icept + slope*float64(sample) }
	fmt.Printf("position = %.3f + %.8f × échantillon (%.0f relevés, %.4f s/s)\n", icept, slope, n, slope*44100)

	var lines []model.LyricLine
	if b, err := os.ReadFile(os.Getenv("LYRICS")); err == nil {
		re := regexp.MustCompile(`^\[(\d+):(\d+(?:\.\d+)?)\](.*)$`)
		for _, l := range strings.Split(string(b), "\n") {
			if m := re.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
				mi, _ := strconv.ParseFloat(m[1], 64)
				se, _ := strconv.ParseFloat(m[2], 64)
				lines = append(lines, model.LyricLine{T: mi*60 + se, Text: strings.TrimSpace(m[3])})
			}
		}
	}
	parts, starts := Structure(lines, 236.7)
	for _, p := range parts {
		fmt.Printf("partie %-13s %6.1f → %6.1f\n", p.Kind, p.Start, p.End)
	}
	lead := 0.03
	a := audio.NewAnalyzer(44100)
	a.SetDirectFeed(true)
	if h, _ := strconv.ParseFloat(os.Getenv("HINT"), 64); h > 0 {
		a.SetTempoHint(h)
	}
	s := New()
	s.SetStyle(model.StyleTechno, Styles[0].Defaults)
	fx := fixtures()
	clock := time.Unix(0, 0)
	block := 441
	lastPrint := -1.0
	for i := 0; i+block <= len(x); i += block {
		a.Write(x[i : i+block])
		if i%(block*2) != 0 { // the engine ticks at ~40 Hz: every 2 blocks of 10 ms is close enough (50 Hz)
			continue
		}
		now := clock.Add(time.Duration(float64(i) / 44100 * float64(time.Second)))
		m := a.State()
		if p := a.BeatPosAhead(lead); p >= 0 {
			m.BeatPos = p
		}
		pos := posOf(i + block)
		cues := Cues{}
		if len(parts) > 0 {
			cues = Cues{Known: true, Pos: pos + lead, Parts: parts, Lines: starts}
		}
		before := s.section
		look := s.Look(fx, m, cues, now)
		if s.section != before {
			fmt.Printf(">> %6.2f spectacle %s → %s\n", pos, before, s.section)
		}
		dark := look["p1"]["dimmer"] == 0 && look["laser"]["dimmer"] == 0
		if pos-lastPrint >= 0.5 || (dark && pos-lastPrint >= 0.1) {
			lastPrint = pos
			next := ""
			if s.next.Label != "" {
				next = fmt.Sprintf("%s dans %.1f s", s.next.Label, s.next.In)
			}
			flag := ""
			if dark {
				flag = " NOIR"
			}
			fmt.Printf("t=%6.2f bpm=%5.1f ecart=%4.1fdB chocs=%d ana=%-7s spectacle=%-7s %s%s\n",
				pos, m.BPM, m.BassGap, m.Slams, m.Section, s.section, next, flag)
		}
	}
}

// TestEnergyMap prints the loudness of the bass and of the whole track every
// quarter second, by Spotify position: drops are where the bass comes back.
func TestEnergyMap(t *testing.T) {
	path := os.Getenv("REPLAY")
	if path == "" {
		t.Skip("REPLAY not set")
	}
	raw, _ := os.ReadFile(path)
	n := len(raw) / 4
	var sx, sy, sxx, sxy, k float64
	if f, err := os.Open(path + ".positions"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var smp, pos float64
			if _, err := fmt.Sscan(sc.Text(), &smp, &pos); err == nil && pos > 0.3 && pos-smp/44100 > -3 && pos-smp/44100 < 3 {
				sx, sy, sxx, sxy, k = sx+smp, sy+pos, sxx+smp*smp, sxy+smp*pos, k+1
			}
		}
		f.Close()
	}
	slope := (k*sxy - sx*sy) / (k*sxx - sx*sx)
	icept := (sy - slope*sx) / k
	alpha := 1 - math.Exp(-2*math.Pi*120/44100)
	var l1, l2, sumL, sumA float64
	win := 44100 / 4
	for i := 0; i < n; i++ {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:])))
		l1 += alpha * (v - l1)
		l2 += alpha * (l1 - l2)
		sumL += l2 * l2
		sumA += v * v
		if (i+1)%win == 0 {
			lo := 10 * math.Log10(sumL/float64(win)+1e-12)
			al := 10 * math.Log10(sumA/float64(win)+1e-12)
			bar := strings.Repeat("#", int(math.Max(0, (lo+50)/1.5)))
			fmt.Printf("pos=%6.2f basse=%6.1f dB total=%6.1f dB %s\n", icept+slope*float64(i), lo, al, bar)
			sumL, sumA = 0, 0
		}
	}
}

// TestFineOnsets prints, around given Spotify positions (AROUND=77,154), the
// bass energy every 10 ms, to time the drops to the hundredth.
func TestFineOnsets(t *testing.T) {
	path := os.Getenv("REPLAY")
	if path == "" || os.Getenv("AROUND") == "" {
		t.Skip("REPLAY/AROUND not set")
	}
	raw, _ := os.ReadFile(path)
	n := len(raw) / 4
	icept, slope := -0.363, 1/44100.0
	alpha := 1 - math.Exp(-2*math.Pi*120/44100)
	var l1, l2, sum float64
	win := 441
	var around []float64
	for _, s := range strings.Split(os.Getenv("AROUND"), ",") {
		v, _ := strconv.ParseFloat(s, 64)
		around = append(around, v)
	}
	for i := 0; i < n; i++ {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:])))
		l1 += alpha * (v - l1)
		l2 += alpha * (l1 - l2)
		sum += l2 * l2
		if (i+1)%win == 0 {
			pos := icept + slope*float64(i)
			for _, a := range around {
				if pos > a-1.2 && pos < a+0.6 {
					lo := 10 * math.Log10(sum/float64(win)+1e-12)
					fmt.Printf("%7.2f %6.1f %s\n", pos, lo, strings.Repeat("#", int(math.Max(0, (lo+50)/1.5))))
				}
			}
			sum = 0
		}
	}
}

// TestGridPhase prints where the kicks fall on the beat grid: 0 when the grid
// sits on them.
func TestGridPhase(t *testing.T) {
	path := os.Getenv("REPLAY")
	if path == "" {
		t.Skip("REPLAY not set")
	}
	raw, _ := os.ReadFile(path)
	x := make([]float32, len(raw)/4)
	for i := range x {
		x[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	a := audio.NewAnalyzer(44100)
	a.SetDirectFeed(true)
	a.SetTempoHint(128)
	var kicks int64
	block := 441
	for i := 0; i+block <= len(x); i += block {
		a.Write(x[i : i+block])
		m := a.State()
		if m.Kicks != kicks {
			kicks = m.Kicks
			pos := -0.363 + float64(i+block)/44100
			bp := a.BeatPosAhead(0)
			fr := bp - math.Round(bp)
			if (pos > 20 && pos < 24) || (pos > 75.5 && pos < 79) || (pos > 100 && pos < 103) || (pos > 152.5 && pos < 156) || (pos > 180 && pos < 182) {
				fmt.Printf("kick %7.2f beat %8.2f écart %+.2f temps\n", pos, bp, fr)
			}
		}
	}
}

// TestKickPeaks prints how strong each kick is against the track's bass.
func TestKickPeaks(t *testing.T) {
	path := os.Getenv("REPLAY")
	if path == "" {
		t.Skip("REPLAY not set")
	}
	raw, _ := os.ReadFile(path)
	x := make([]float32, len(raw)/4)
	for i := range x {
		x[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	a := audio.NewAnalyzer(44100)
	a.SetDirectFeed(true)
	var kicks int64
	at, peak := -1.0, -200.0
	block := 441
	for i := 0; i+block <= len(x); i += block {
		a.Write(x[i : i+block])
		pos := -0.363 + float64(i+block)/44100
		m := a.State()
		fast, ref, gap := a.BassDebug()
		if m.Kicks != kicks {
			kicks, at, peak = m.Kicks, pos, fast
		}
		if at >= 0 {
			peak = math.Max(peak, fast)
			if pos-at >= 0.07 {
				for _, w := range [][2]float64{{20, 23}, {58, 77.3}, {77.9, 80}, {136, 154.2}, {154.2, 156}} {
					if at > w[0] && at < w[1] {
						fmt.Printf("kick %7.2f pic %6.1f réf %6.1f pic-réf %+5.1f écart %4.1f chocs %d\n", at, peak, ref, peak-ref, gap, m.Slams)
					}
				}
				at = -1
			}
		}
	}
}
