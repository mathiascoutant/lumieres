// Package spotify reads what plays next in the user's own Spotify account. The
// Spotify app on the Mac says which track is playing, but not what follows: only
// the Web API does, once the user has linked an account (PKCE, no secret).
package spotify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	scope = "user-read-playback-state"
	// The queue can change without the track changing: added track, shuffle…
	refreshEvery = 20 * time.Second
	// Right after a change of track, Spotify's servers still describe the previous one.
	settleDelay = 1200 * time.Millisecond
	retryDelay  = 3 * time.Second
	loginExpiry = 10 * time.Minute
	nextCount   = 2
)

var clientIDFormat = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Track is one of the next tracks.
type Track struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Artwork    string `json:"artwork"`
	DurationMs int    `json:"durationMs"`
}

// Status is what the app shows of the link with the account.
type Status struct {
	Linked      bool   `json:"linked"`
	ClientID    string `json:"clientId"`
	RedirectURL string `json:"redirectUrl"` // to declare on Spotify's site
	Error       string `json:"error,omitempty"`
}

// saved is kept on the Mac only, readable by its user alone.
type saved struct {
	ClientID     string `json:"clientId"`
	RefreshToken string `json:"refreshToken"`
}

type login struct {
	clientID, state, verifier string
	at                        time.Time
}

// Client holds the link with the account.
type Client struct {
	path     string
	redirect string
	accounts string
	api      string
	http     *http.Client

	mu       sync.Mutex
	saved    saved
	login    login
	access   string
	expires  time.Time
	problem  string
	next     []Track
	nextFor  string // track the list follows
	readyAt  time.Time
	fetching bool
}

// New loads the link kept in path. redirect is the callback of this server.
func New(path, redirect string) *Client {
	c := &Client{path: path, redirect: redirect, accounts: "https://accounts.spotify.com", api: "https://api.spotify.com",
		http: &http.Client{Timeout: 8 * time.Second}}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &c.saved); err != nil {
			log.Printf("spotify: %s illisible : %v", path, err)
		}
	}
	return c
}

func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{Linked: c.saved.RefreshToken != "", ClientID: c.saved.ClientID, RedirectURL: c.redirect, Error: c.problem}
}

// Login prepares a sign-in and returns the page of Spotify to open.
func (c *Client) Login(clientID string) (string, error) {
	clientID = strings.ToLower(strings.TrimSpace(clientID))
	if !clientIDFormat.MatchString(clientID) {
		return "", errors.New("le Client ID fait 32 caractères, copie-le depuis le site de Spotify")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.login = login{clientID: clientID, state: random(), verifier: random(), at: time.Now()}
	c.problem = ""
	sum := sha256.Sum256([]byte(c.login.verifier))
	q := url.Values{
		"client_id": {clientID}, "response_type": {"code"}, "redirect_uri": {c.redirect}, "scope": {scope}, "state": {c.login.state},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	return c.accounts + "/authorize?" + q.Encode(), nil
}

// Finish ends the sign-in with what Spotify sent back to the callback.
func (c *Client) Finish(ctx context.Context, q url.Values) error {
	c.mu.Lock()
	l := c.login
	c.mu.Unlock()
	if l.state == "" || q.Get("state") != l.state || time.Since(l.at) > loginExpiry {
		return errors.New("cette demande de connexion a expiré, recommence depuis l'app")
	}
	if q.Get("code") == "" {
		return c.fail(errors.New("connexion refusée sur la page de Spotify"))
	}
	t, err := c.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "redirect_uri": {c.redirect},
		"client_id": {l.clientID}, "code_verifier": {l.verifier}})
	if err != nil {
		return c.fail(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.login, c.problem = login{}, ""
	c.saved = saved{ClientID: l.clientID, RefreshToken: t.RefreshToken}
	c.access, c.expires = t.AccessToken, t.until()
	c.nextFor, c.next, c.readyAt = "", nil, time.Time{}
	return c.save()
}

func (c *Client) fail(err error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.problem = err.Error()
	return err
}

// Unlink forgets the account. The Client ID stays, to link again quickly.
func (c *Client) Unlink() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saved.RefreshToken = ""
	c.access, c.next, c.nextFor, c.problem = "", nil, "", ""
	return c.save()
}

// save is called with the lock held.
func (c *Client) save() error {
	data, err := json.Marshal(c.saved)
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// Next returns the two tracks after the one playing, and refreshes them in the
// background when needed. It is empty until they are known.
func (c *Client) Next(ctx context.Context, trackID string) []Track {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.saved.RefreshToken == "" || trackID == "" {
		return nil
	}
	now := time.Now()
	if c.nextFor != trackID {
		c.nextFor, c.next = trackID, nil
		if at := now.Add(settleDelay); c.readyAt.Before(at) || c.problem == "" {
			c.readyAt = at
		}
	}
	if !c.fetching && now.After(c.readyAt) {
		c.fetching = true
		go c.refresh(ctx, trackID)
	}
	return append([]Track(nil), c.next...)
}

func (c *Client) refresh(ctx context.Context, trackID string) {
	next, current, wait, err := c.queue(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fetching = false
	c.readyAt = time.Now().Add(max(refreshEvery, wait))
	if err != nil {
		log.Printf("spotify: %v", err)
		if c.saved.RefreshToken != "" {
			c.problem = err.Error()
		}
		return
	}
	c.problem = ""
	if c.nextFor != trackID {
		return // the track changed meanwhile, Next has planned the following read
	}
	if !slices.Contains(current, trackID) {
		// Not caught up yet, or the account plays on another device.
		c.next, c.readyAt = nil, time.Now().Add(retryDelay)
		return
	}
	c.next = next
}

type item struct {
	Type       string  `json:"type"`
	Name       string  `json:"name"`
	URI        string  `json:"uri"`
	DurationMs int     `json:"duration_ms"`
	Images     []image `json:"images"` // episodes
	LinkedFrom struct {
		URI string `json:"uri"`
	} `json:"linked_from"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Images []image `json:"images"`
	} `json:"album"`
	Show struct {
		Name string `json:"name"`
	} `json:"show"`
}

type image struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

func (i item) track() Track {
	t := Track{ID: i.URI, Title: i.Name, Artist: i.Show.Name, DurationMs: i.DurationMs}
	if len(i.Artists) > 0 {
		names := make([]string, len(i.Artists))
		for n, a := range i.Artists {
			names[n] = a.Name
		}
		t.Artist = strings.Join(names, ", ")
	}
	// The smallest cover that stays sharp in a list.
	best := 0
	for _, im := range append(i.Album.Images, i.Images...) {
		if t.Artwork == "" || (im.Width >= 150 && im.Width < best) {
			t.Artwork, best = im.URL, im.Width
		}
	}
	return t
}

// queue asks for the next tracks. current holds the addresses of the track they follow, wait the pause
// asked by Spotify when it is called too often.
func (c *Client) queue(ctx context.Context) (next []Track, current []string, wait time.Duration, err error) {
	for attempt := 0; ; attempt++ {
		token, err := c.accessToken(ctx)
		if err != nil {
			return nil, nil, 0, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/v1/me/player/queue", nil)
		if err != nil {
			return nil, nil, 0, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, nil, 0, errors.New("Spotify ne répond pas, vérifie internet")
		}
		defer resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK:
			var body struct {
				Current *item  `json:"currently_playing"`
				Queue   []item `json:"queue"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				return nil, nil, 0, fmt.Errorf("réponse de Spotify illisible : %w", err)
			}
			if body.Current == nil {
				return nil, nil, 0, nil
			}
			// A track replaced by another edition keeps its first address in the Mac app.
			return nextTracks(body.Current.URI, body.Queue), []string{body.Current.URI, body.Current.LinkedFrom.URI}, 0, nil
		case http.StatusUnauthorized:
			if attempt == 0 {
				c.mu.Lock()
				c.access = ""
				c.mu.Unlock()
				continue
			}
			return nil, nil, 0, errors.New("Spotify refuse l'accès, relie ton compte à nouveau")
		case http.StatusForbidden:
			return nil, nil, 0, errors.New("Spotify refuse l'accès : il faut un abonnement Premium, et un compte autorisé dans ton app Spotify")
		case http.StatusTooManyRequests:
			seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			return nil, nil, time.Duration(max(seconds, 30)) * time.Second, errors.New("Spotify demande une pause, nouvel essai plus tard")
		default:
			return nil, nil, 0, fmt.Errorf("Spotify a répondu %s", resp.Status)
		}
	}
}

// nextTracks keeps the first ones. A track played alone comes back as a queue made
// of itself: nothing follows then.
func nextTracks(current string, queue []item) []Track {
	next := []Track{}
	alone := true
	for _, i := range queue {
		alone = alone && i.URI == current
	}
	if alone {
		return next
	}
	for _, i := range queue[:min(nextCount, len(queue))] {
		next = append(next, i.track())
	}
	return next
}

type tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
}

func (t tokens) until() time.Time { return time.Now().Add(time.Duration(t.ExpiresIn-60) * time.Second) }

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	access, expires, link := c.access, c.expires, c.saved
	c.mu.Unlock()
	if access != "" && time.Now().Before(expires) {
		return access, nil
	}
	if link.RefreshToken == "" {
		return "", errors.New("compte Spotify non relié")
	}
	t, err := c.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {link.RefreshToken}, "client_id": {link.ClientID}})
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.saved != link {
		return "", errors.New("le compte Spotify vient de changer")
	}
	if errors.Is(err, errRevoked) { // Spotify ends the link after 180 days
		c.saved.RefreshToken = ""
		_ = c.save()
	}
	if err != nil {
		c.problem = err.Error()
		return "", err
	}
	c.access, c.expires = t.AccessToken, t.until()
	if t.RefreshToken != "" && t.RefreshToken != link.RefreshToken {
		c.saved.RefreshToken = t.RefreshToken // the previous one no longer works
		if err := c.save(); err != nil {
			return "", err
		}
	}
	return c.access, nil
}

var errRevoked = errors.New("la liaison avec Spotify a expiré, relie ton compte à nouveau")

func (c *Client) token(ctx context.Context, form url.Values) (tokens, error) {
	var t tokens
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.accounts+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return t, errors.New("Spotify ne répond pas, vérifie internet")
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(resp.Body).Decode(&t)
	switch {
	case t.Error == "invalid_grant":
		return t, errRevoked
	case t.Error == "invalid_client":
		return t, errors.New("Client ID inconnu de Spotify")
	case resp.StatusCode != http.StatusOK || t.AccessToken == "":
		return t, fmt.Errorf("Spotify a refusé la connexion (%s)", resp.Status)
	}
	return t, nil
}

func random() string {
	b := make([]byte, 48)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
