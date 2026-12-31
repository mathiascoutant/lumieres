package audio

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestRecordSpotify captures what Spotify plays to a raw float32 file, for offline
// tuning, without touching the playback: RECORD_TO=/path RECORD_SECONDS=30. It logs
// next to the file "sample position state id title", to line the two up.
func TestRecordSpotify(t *testing.T) {
	out := os.Getenv("RECORD_TO")
	if out == "" {
		t.Skip("RECORD_TO not set")
	}
	seconds, _ := strconv.Atoi(os.Getenv("RECORD_SECONDS"))
	if seconds == 0 {
		seconds = 30
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	log, _ := os.Create(out + ".positions")
	defer log.Close()
	var mu sync.Mutex
	var samples int64
	var last time.Time
	rate, stop, err := openApp(spotifyBundle, func(in []float32) {
		mu.Lock()
		defer mu.Unlock()
		var b [4]byte
		for _, v := range in {
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
			_, _ = w.Write(b[:])
		}
		samples += int64(len(in))
		last = time.Now()
	})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(log, "# rate %d\n", rate)
	const ask = `tell application "Spotify" to return (player position as string) & tab & (player state as string) & tab & (id of current track) & tab & (artist of current track) & " - " & (name of current track)`
	for end := time.Now().Add(time.Duration(seconds) * time.Second); time.Now().Before(end); time.Sleep(700 * time.Millisecond) {
		start := time.Now()
		b, err := exec.Command("osascript", "-e", ask).Output()
		took := time.Since(start)
		if err != nil {
			continue
		}
		mu.Lock()
		at := float64(samples) + (start.Add(took/2).Sub(last)).Seconds()*float64(rate)
		mu.Unlock()
		pos, rest, _ := strings.Cut(strings.TrimSpace(string(b)), "\t")
		fmt.Fprintf(log, "%.0f\t%s\t%s\t%.0f\n", at, strings.Replace(pos, ",", ".", 1), rest, took.Seconds()*1000)
	}
	stop()
	_ = w.Flush()
	t.Logf("%d samples at %d Hz", samples, rate)
}
