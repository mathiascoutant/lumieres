package audio

import (
	"os"
	"testing"
	"time"
)

// TestListenSpotify runs the analysis on what Spotify plays right now: LISTEN=1.
func TestListenSpotify(t *testing.T) {
	if os.Getenv("LISTEN") == "" {
		t.Skip("LISTEN not set")
	}
	l := NewListener(func() bool { return true }, func() bool { return false }, nil)
	// What the first version of the app asks for must not open the microphone.
	if err := l.Start("auto"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		time.Sleep(2 * time.Second)
		m := l.Music()
		t.Logf("%s listening %v bpm %.1f level %.2f bass %.2f %s error %q", m.Device, m.Listening, m.BPM, m.Level, m.Bass, m.Section, m.Error)
	}
	l.Stop()
	if m := l.Music(); m.Listening {
		t.Error("still listening once stopped")
	}
	if err := l.Start("spotify"); err != nil {
		t.Fatal(err)
	}
	l.Stop()
}
