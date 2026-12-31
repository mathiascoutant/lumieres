package nowplaying

import (
	"context"
	"testing"

	"lumieres/backend/internal/model"
)

const reading = "Spotify\tTitre\tArtiste\tAlbum\tplaying\t92,5\t200000\tspotify:track:x\thttps://i.scdn.co/image/a\n"

func TestDisplayAloneAsksNothingOnline(t *testing.T) {
	w := New()
	asked := make(chan bool, 1)
	w.ask = func(context.Context) (string, error) { return reading, nil }
	w.lookup = func(context.Context, model.NowPlaying) Info { asked <- true; return Info{} }
	w.Poll(context.Background())
	np, pos, _, ok := w.Track()
	if !ok || np.Artwork != "https://i.scdn.co/image/a" || np.Duration != 200 || pos < 92 || pos > 94 || np.Looking {
		t.Fatalf("%+v at %v, playing %v", np, pos, ok)
	}
	if len(asked) != 0 {
		t.Fatal("the databases were asked without the automatic show")
	}
	w.SetActive(true)
	w.Poll(context.Background())
	<-asked
}
