package soundboard

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// Fades the real Spotify down and up. Start a track, then:
// SPOTIFY_LIVE=1 go test -run Live -v ./internal/soundboard
func TestLiveSpotify(t *testing.T) {
	if os.Getenv("SPOTIFY_LIVE") == "" {
		t.Skip("SPOTIFY_LIVE absent")
	}
	ctx := context.Background()
	volume := func() string {
		out, err := osascript(ctx, fmt.Sprintf(volumeScript, "Spotify"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	before := volume()
	if before == "" {
		t.Fatal("aucune musique en cours dans Spotify")
	}
	m := newMusic()
	start := time.Now()
	m.lower(ctx)
	t.Logf("%s → %s en %v", before, volume(), time.Since(start))
	time.Sleep(time.Second)
	start = time.Now()
	m.raise(ctx, fadeUp)
	after := volume()
	t.Logf("remonté à %s en %v", after, time.Since(start))
	if after != before {
		t.Fatalf("volume %s, attendu %s", after, before)
	}
}
