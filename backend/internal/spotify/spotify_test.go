package spotify

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const clientID = "0123456789abcdef0123456789abcdef"

// fake plays both of Spotify's servers.
type fake struct {
	t         *testing.T
	challenge string
	current   string
	queue     []string
	status    int
	refreshes int
	revoked   bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/token" {
		_ = r.ParseForm()
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
				f.t.Error("the verifier does not match the challenge")
			}
			_, _ = w.Write([]byte(`{"access_token":"a0","refresh_token":"r0","expires_in":3600}`))
		case "refresh_token":
			f.refreshes++
			if f.revoked {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"a1","refresh_token":"r1","expires_in":3600}`))
		}
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	track := func(id string) map[string]any {
		return map[string]any{"type": "track", "name": "Titre " + id, "uri": id, "duration_ms": 1000, "artists": []any{map[string]any{"name": "A"}, map[string]any{"name": "B"}},
			"album": map[string]any{"images": []any{map[string]any{"url": "grand", "width": 640}, map[string]any{"url": "moyen", "width": 300}, map[string]any{"url": "petit", "width": 64}}}}
	}
	queue := []any{}
	for _, id := range f.queue {
		queue = append(queue, track(id))
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"currently_playing": track(f.current), "queue": queue})
}

func linked(t *testing.T) (*Client, *fake) {
	t.Helper()
	f := &fake{t: t, current: "t1", queue: []string{"t2", "t3", "t4"}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := New(filepath.Join(t.TempDir(), "spotify.json"), "http://127.0.0.1:8080/cb")
	c.accounts, c.api = srv.URL, srv.URL
	page, err := c.Login(clientID)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(page)
	f.challenge = u.Query().Get("code_challenge")
	if err := c.Finish(context.Background(), url.Values{"state": {"autre"}, "code": {"x"}}); err == nil {
		t.Fatal("a foreign state was accepted")
	}
	if err := c.Finish(context.Background(), url.Values{"state": {u.Query().Get("state")}, "code": {"x"}}); err != nil {
		t.Fatal(err)
	}
	return c, f
}

// read asks for the next tracks without waiting for the delays.
func read(c *Client, id string) []Track {
	c.Next(context.Background(), id)
	c.mu.Lock()
	c.fetching = true
	c.mu.Unlock()
	c.refresh(context.Background(), id)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.next
}

func TestNextTwo(t *testing.T) {
	c, _ := linked(t)
	next := read(c, "t1")
	if len(next) != 2 || next[0].ID != "t2" || next[1].ID != "t3" || next[0].Artist != "A, B" || next[0].Artwork != "moyen" {
		t.Fatalf("next: %+v", next)
	}
	if got := c.Next(context.Background(), "t2"); len(got) != 0 {
		t.Fatalf("the list of the previous track stayed: %+v", got)
	}
}

func TestOtherDeviceOrAlone(t *testing.T) {
	c, f := linked(t)
	if next := read(c, "autre"); len(next) != 0 {
		t.Fatalf("queue of another track shown: %+v", next)
	}
	f.queue = []string{"t1", "t1", "t1"}
	if next := read(c, "t1"); len(next) != 0 {
		t.Fatalf("a track alone has nothing next: %+v", next)
	}
	f.queue = nil
	if next := read(c, "t1"); len(next) != 0 {
		t.Fatalf("empty queue: %+v", next)
	}
}

func TestTokenRotationIsKept(t *testing.T) {
	c, f := linked(t)
	c.expires = time.Now().Add(-time.Second)
	read(c, "t1")
	if f.refreshes != 1 || c.saved.RefreshToken != "r1" {
		t.Fatalf("refreshes %d, token %q", f.refreshes, c.saved.RefreshToken)
	}
	again := New(c.path, c.redirect)
	if again.saved.RefreshToken != "r1" || !again.Status().Linked {
		t.Fatal("the new token was not saved")
	}
	if info, err := os.Stat(c.path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file readable by others: %v %v", info.Mode(), err)
	}
}

func TestRevokedAndRefused(t *testing.T) {
	c, f := linked(t)
	f.status = http.StatusForbidden
	read(c, "t1")
	if c.Status().Error == "" || !c.Status().Linked {
		t.Fatalf("status: %+v", c.Status())
	}
	f.status, f.revoked, c.expires = 0, true, time.Time{}
	read(c, "t1")
	if s := c.Status(); s.Linked || s.Error == "" {
		t.Fatalf("status after the end of the link: %+v", s)
	}
}

func TestClientIDFormat(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "s.json"), "x")
	if _, err := c.Login("pas un id"); err == nil {
		t.Fatal("accepted")
	}
}
