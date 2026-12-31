package audio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestTempoOfTracks follows the tempo found along the tracks remembered by the
// server: TRACKS=data/tracks.
func TestTempoOfTracks(t *testing.T) {
	dir := os.Getenv("TRACKS")
	if dir == "" {
		t.Skip("TRACKS not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	a := NewAnalyzer(100 * hop) // a hundred frames per second, one track after the other
	for _, f := range files {
		var m struct {
			Title string
			Flux  []byte
		}
		b, _ := os.ReadFile(f)
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		a.NewTrack()
		start := a.hops
		line, last := "", 0
		for _, v := range m.Flux {
			a.flux[a.fluxPos] = float64(v)
			a.fluxPos = (a.fluxPos + 1) % len(a.flux)
			a.hops++
			if a.hops > a.tempoFrom && a.hops%50 == 0 {
				a.estimateTempo()
				bpm := int(60/a.period + 0.5)
				if d := bpm - last; d > 3 || d < -3 {
					line += fmt.Sprintf(" %.0fs:%d", float64(a.hops-start)/100, bpm)
				}
				last = bpm
			}
		}
		fmt.Printf("%s |%s | fin %.1f\n", m.Title, line, 60/a.period)
	}
}
