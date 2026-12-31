package nowplaying

import (
	"context"
	"os"
	"testing"

	"lumieres/backend/internal/model"
)

func TestLiveLookup(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("LIVE not set")
	}
	w := New()
	for _, c := range [][2]string{{"run", "Amelie Lens"}, {"Enter Sandman (Remastered 2021)", "Metallica"}, {"Je l'aime à mourir", "Francis Cabrel"}, {"Money Made Me A Savage - Calabria", "Ely Oaks, LAVINIA"}, {"Highway to Hell", "AC/DC"}} {
		info := w.lookup(context.Background(), model.NowPlaying{Title: c[0], Artist: c[1]})
		t.Logf("%s — %s : %v %.0f BPM, %d lignes", c[1], c[0], info.Genres, info.BPM, len(info.Lines))
	}
	w.Poll(context.Background())
	np, pos, lines, ok := w.Track()
	t.Logf("en cours : %s — %s, %.1f s / %.1f s, %d lignes, lecture %v", np.Artist, np.Title, pos, np.Duration, len(lines), ok)
}
