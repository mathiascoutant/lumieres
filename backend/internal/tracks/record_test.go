package tracks

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"lumieres/backend/internal/audio"
)

// recording is one track of a file made by audio.TestRecordSpotify.
type recording struct {
	id, title string
	samples   []float32
	from      float64      // position of the first sample
	readings  [][2]float64 // seconds since the first sample, position
}

const recordRate = 48000

func loadRecording(t *testing.T, path string) []recording {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path + ".positions")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type row struct{ at, pos float64 }
	rows := map[string][]row{}
	titles := map[string]string{}
	var order []string
	for sc := bufio.NewScanner(f); sc.Scan(); {
		p := strings.Split(sc.Text(), "\t")
		if len(p) < 5 || p[2] != "playing" {
			continue
		}
		at, _ := strconv.ParseFloat(p[0], 64)
		pos, _ := strconv.ParseFloat(p[1], 64)
		if len(order) == 0 || order[len(order)-1] != p[3] {
			order = append(order, p[3])
		}
		rows[p[3]] = append(rows[p[3]], row{at / recordRate, pos})
		titles[p[3]] = p[4]
	}
	var out []recording
	for _, id := range order {
		var off []float64
		for _, r := range rows[id] {
			off = append(off, r.pos-r.at)
		}
		sort.Float64s(off)
		o := off[len(off)/2]
		first, last := rows[id][0], rows[id][len(rows[id])-1]
		from := math.Max(0, first.at)
		if first.pos < 3 {
			from = math.Max(0, -o)
		}
		a, b := int(from*recordRate), min(len(raw)/4, int(last.at*recordRate))
		if b-a < 10*recordRate {
			continue
		}
		rec := recording{id: id, title: titles[id], from: from + o, samples: make([]float32, b-a)}
		for i := range rec.samples {
			rec.samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[(a+i)*4:]))
		}
		for _, r := range rows[id] {
			rec.readings = append(rec.readings, [2]float64{r.at - from, r.pos})
		}
		fmt.Printf("%s : %.1f → %.1f s, écart des relevés %.3f..%.3f\n", rec.title, rec.from, last.pos, off[0]-o, off[len(off)-1]-o)
		out = append(out, rec)
	}
	return out
}

// TestLandmarks compares, on real tracks, the landmarks found with the whole track
// known and what the live analysis hears: RECORDING=file.f32.
func TestLandmarks(t *testing.T) {
	path := os.Getenv("RECORDING")
	if path == "" {
		t.Skip("RECORDING not set")
	}
	for _, rec := range loadRecording(t, path) {
		a := audio.NewAnalyzer(recordRate)
		a.SetDirectFeed(true)
		var hops []audio.Hop
		a.OnHop(func(h audio.Hop) { hops = append(hops, h) })
		var live []string
		var slams int64
		section := ""
		for i := 0; i+512 <= len(rec.samples); i += 512 {
			a.Write(rec.samples[i : i+512])
			m := a.State()
			at := rec.from + float64(i+512)/recordRate
			if m.Slams != slams {
				slams = m.Slams
				live = append(live, fmt.Sprintf("CHOC %.2f", at))
			}
			if m.Section != section {
				section = m.Section
				live = append(live, fmt.Sprintf("%s %.1f", section, at))
			}
		}
		m := build(rec.id, rec.title, hops, rec.from, 1e9)
		st := Analyse(m)
		fmt.Printf("\n=== %s (%.0f s, %.0f BPM)\n", rec.title, m.seconds(), a.State().BPM)
		bass, loud := newPower(m.Bass), newPower(m.Loud)
		for i := 0; i < len(m.Flux); i += 2 * binRate {
			b, l := bass.mean(i, i+2*binRate), loud.mean(i, i+2*binRate)
			fmt.Printf("%6.1f %6.1f %6.1f %s\n", m.at(i), b, l, strings.Repeat("#", int(math.Max(0, b+55))))
		}
		fmt.Printf("DROPS %.2f\nMONTEES EN PUISSANCE %.2f\n", st.Drops, st.Lifts)
		for _, s := range st.Sections {
			fmt.Printf("  %6.1f → %6.1f %s %v\n", s.Start, s.End, s.Kind, s.Chorus)
		}
		fmt.Println("DIRECT", strings.Join(live, " | "))
	}
}

// TestAround prints the bass and the attacks hop by hop: AROUND="title part@148.2".
func TestAround(t *testing.T) {
	path, around := os.Getenv("RECORDING"), os.Getenv("AROUND")
	if path == "" || around == "" {
		t.Skip("RECORDING or AROUND not set")
	}
	recs := loadRecording(t, path)
	for _, want := range strings.Split(around, ",") {
		title, at, _ := strings.Cut(want, "@")
		center, _ := strconv.ParseFloat(at, 64)
		for _, rec := range recs {
			if !strings.Contains(rec.title, title) {
				continue
			}
			a := audio.NewAnalyzer(recordRate)
			a.SetDirectFeed(true)
			a.OnHop(func(h audio.Hop) {
				if p := h.At + rec.from; p > center-0.5 && p < center+0.4 {
					fast, ref, gap := a.BassDebug()
					fmt.Printf("%8.3f basse %6.1f suivie %6.1f réf %6.1f écart %4.1f tout %6.1f attaque %5.0f %s\n", p, h.Bass, fast, ref, gap, h.Loud, h.Flux, strings.Repeat("#", int(math.Max(0, h.Bass+55))))
				}
			})
			for i := 0; i+512 <= len(rec.samples); i += 512 {
				a.Write(rec.samples[i : i+512])
			}
		}
	}
}

// TestRecognised plays each recorded track a second time from its middle, the frames
// falling elsewhere, and checks how surely and how closely it is recognised.
func TestRecognised(t *testing.T) {
	path := os.Getenv("RECORDING")
	if path == "" {
		t.Skip("RECORDING not set")
	}
	analyse := func(samples []float32) (hops []audio.Hop) {
		a := audio.NewAnalyzer(recordRate)
		a.SetDirectFeed(true)
		a.OnHop(func(h audio.Hop) { hops = append(hops, h) })
		for i := 0; i+512 <= len(samples); i += 512 {
			a.Write(samples[i : i+512])
		}
		return hops
	}
	recs := loadRecording(t, path)
	maps := make([]*Map, len(recs))
	for i, rec := range recs {
		maps[i] = build(rec.id, rec.title, analyse(rec.samples), rec.from, 1e9)
	}
	for i, rec := range recs {
		start := len(rec.samples)/3 + 237
		quiet := append([]float32(nil), rec.samples[start:]...)
		for k := range quiet {
			quiet[k] *= 0.5
		}
		again := analyse(quiet)
		from := rec.from + float64(start)/recordRate
		var worst, other float64
		low, n := 1.0, 0
		for k := 1100; k < len(again); k += 300 {
			lag, score := match(maps[i], again[k-1100:k], from+0.08) // the player is 80 ms off
			worst, low, n = math.Max(worst, math.Abs(lag+0.08)), math.Min(low, score), n+1
			_, wrong := match(maps[(i+1)%len(maps)], again[k-1100:k], from)
			other = math.Max(other, wrong)
		}
		fmt.Printf("%-50s %3d essais, ressemblance min %.2f, écart max %.4f s, autre morceau max %.2f\n", rec.title, n, low, worst, other)
	}
}

// TestLearn remembers the tracks of a recording: RECORDING=file.f32 LEARN_TO=data/tracks.
func TestLearn(t *testing.T) {
	path, dir := os.Getenv("RECORDING"), os.Getenv("LEARN_TO")
	if path == "" || dir == "" {
		t.Skip("RECORDING or LEARN_TO not set")
	}
	tr := New(dir)
	for _, rec := range loadRecording(t, path) {
		a := audio.NewAnalyzer(recordRate)
		a.SetDirectFeed(true)
		a.OnHop(tr.Hop)
		k := 0
		for i := 0; i+512 <= len(rec.samples); i += 512 {
			a.Write(rec.samples[i : i+512])
			for ; k < len(rec.readings) && rec.readings[k][0] <= float64(i+512)/recordRate; k++ {
				tr.Reading(rec.id, rec.title, 0, rec.readings[k][1], rec.readings[k][0], true)
			}
		}
		tr.Reset()
	}
	tr.Wait()
}
