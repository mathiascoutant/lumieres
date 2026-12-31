package audio

import (
	"math"
	"os"
	"sync"
	"testing"
	"time"
)

// TestAppTap listens to one app for a few seconds: TAP_APP=com.spotify.client.
func TestAppTap(t *testing.T) {
	bundle := os.Getenv("TAP_APP")
	if bundle == "" {
		t.Skip("TAP_APP not set")
	}
	var mu sync.Mutex
	var count, sounding int
	var peak float64
	rate, stop, err := openApp(bundle, func(in []float32) {
		mu.Lock()
		defer mu.Unlock()
		count += len(in)
		for _, v := range in {
			if v != 0 {
				sounding++
			}
			peak = math.Max(peak, math.Abs(float64(v)))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	time.Sleep(4 * time.Second)
	stop()
	t.Logf("rate %d, output %+v, %d samples (%.0f/s), %d not zero, peak %.3f",
		rate, currentOutput(), count, float64(count)/time.Since(start).Seconds(), sounding, peak)
}
