// Package vass is the add-on's client of a vass server: its media search,
// its channel list with the guide's now, its continue-watching row, the
// poster proxy, and the play call a tap answers with. It is the firmware
// picker's va.go, ported: the protocol did not change, only who calls it.
package vass

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// What one call to the server may take, and what a poster may cost. The
// search is waited for because the voice waits behind it; posters fill the
// list in as they come and nothing waits on one.
const (
	SearchWait = 15 * time.Second
	// ResumeWait is longer than a search's: the resume row walks every
	// library of the server and a live one can take over a quarter minute.
	// The page is already up saying it is searching, so the wait is patient.
	ResumeWait = 30 * time.Second
	posterWait = 12 * time.Second
	playWait   = 12 * time.Second

	// MaxPosterBytes bounds a poster's file. Plex's full posters are under
	// a megabyte; eight is far past anything a media server sends.
	MaxPosterBytes = 8 << 20
)

// Server is one vass server: its address, its token, and the player this
// device is there.
type Server struct {
	URL      string // trimmed, with no trailing slash
	Token    string
	PlayerID int
}

// Ok is whether the three settings are there in some usable form.
func (s Server) Ok() bool {
	return s.URL != "" && s.Token != "" && s.PlayerID > 0
}

var (
	ErrNoServer = fmt.Errorf("vass is not set up on this device")
	errNotHTTP  = fmt.Errorf("the vass address is not an http or https address")
)

// The client's own ceiling is above the longest wait a call gives itself
// (the resume row's thirty seconds), so it is the per-call context that
// decides when a server is too slow, not a blanket timeout underneath.
var client = &http.Client{Timeout: 35 * time.Second}

// rawItem is one search result as the server sends it. Only what the list and
// the play call need are read; year is kept loose because a library that
// stores it as words and one that stores it as a number both answer the same
// search, and an item with no ratingKey or library is something the server
// found but cannot play — an airing on live TV — and is dropped.
type rawItem struct {
	RatingKey       string          `json:"ratingKey"`
	Title           string          `json:"title"`
	Year            json.RawMessage `json:"year"`
	Kind            string          `json:"kind"`
	LibraryID       int             `json:"library_id"`
	Thumb           string          `json:"thumb"`
	GrandparentTtle string          `json:"grandparentTitle"`
	ParentTitle     string          `json:"parentTitle"`
	Index           int             `json:"index"`
	ParentIndex     int             `json:"parentIndex"`

	// A result the server already knows how to play (a Dispatcharr copy, a
	// plugin catalog item) carries its /api/play target ready: the row just
	// replays it, so the picker never has to learn a new kind per provider.
	Target        json.RawMessage `json:"target"`
	ProviderTitle string          `json:"provider_title"`

	// The channel fields are for the TV list: a channel is played by its
	// source and its id there, not by a ratingKey.
	Number    int `json:"number"`
	SrcID     int `json:"src_id"`
	ChannelID int `json:"channel_id"`
	LogoID    int `json:"logo_id"`
}

// Item is one result as the scene is drawn from it: enough to dress a row and
// to name the target back to the server when it is tapped.
type Item struct {
	Kind      string // movie, show, episode, or channel, as the server says it
	Title     string
	Year      string
	Show      string // the series' name, for an episode
	Season    int
	Episode   int
	LibraryID int
	RatingKey string

	// Start is where a continue-watching row was left off, in seconds;
	// Duration is how long the whole thing is, so the row can show how far
	// it got. Cont marks the row as one of those.
	Start    int
	Duration int
	Cont     bool

	// For a channel: its number on the remote, and where to ask for it. Now
	// is what the guide says is on at this moment, with the hours beside it.
	Number    int
	SrcID     int
	ChannelID int
	LogoID    int
	Now       string
	NowSub    string
	NowStart  int64
	NowEnd    int64

	// Thumb is the poster's path on the server, empty for a result with no
	// picture.
	Thumb string

	// Raw is a play target that arrived ready from the server (a plugin
	// catalog item, a Dispatcharr copy): the tap replays it as-is. Provider
	// dresses the row's second line with where the thing can be watched.
	Raw      json.RawMessage
	Provider string
}

// PlayTarget is what a tap sends back: the server's kind of provider, the
// library and the record. A channel names its source and its id instead.
type PlayTarget struct {
	Kind      string `json:"kind"`
	LibraryID int    `json:"lib_id,omitempty"`
	RatingKey string `json:"rating_key,omitempty"`
	SrcID     int    `json:"src_id,omitempty"`
	ChannelID int    `json:"channel_id,omitempty"`
}

func (it Item) Target() PlayTarget {
	if it.Kind == "channel" {
		// The server's name for a live channel target is darr, after the
		// source it streams from; the row's kind is what the list calls it.
		return PlayTarget{Kind: "darr", SrcID: it.SrcID, ChannelID: it.ChannelID}
	}
	return PlayTarget{Kind: "plex", LibraryID: it.LibraryID, RatingKey: it.RatingKey}
}

// Search asks the server for q and returns what can be played, in the order
// it answers. plugins=1 pulls in the plugin catalogs too (Movistar, RTVE…):
// their rows arrive with the play target ready, like the home rows do.
func (s Server) Search(q string) ([]Item, error) {
	u := s.URL + "/api/search?q=" + url.QueryEscape(q) + "&plugins=1"
	body, err := s.fetch(u, SearchWait, "search")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Items []rawItem `json:"items"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("the search answer is not what it should be: %w", err)
	}
	var out []Item
	seen := map[string]bool{}
	for _, r := range reply.Items {
		ready := len(r.Target) > 0 && string(r.Target) != "null"
		if r.Title == "" || (r.RatingKey == "" || r.LibraryID == 0) && !ready {
			continue // the server found it but cannot play it: an airing, a placeholder
		}
		key := r.RatingKey
		if ready && key == "" {
			key = string(r.Target) // a catalog item dedups by its own target
		}
		if seen[key] {
			// The same thing in two libraries of one server is not two
			// choices: the first answer is the one the server ranked higher.
			continue
		}
		seen[key] = true
		out = append(out, Item{
			Kind: r.Kind, Title: r.Title, Year: YearText(r.Year), Show: r.GrandparentTtle,
			Season: r.ParentIndex, Episode: r.Index, LibraryID: r.LibraryID, RatingKey: r.RatingKey,
			Thumb: r.Thumb, Raw: r.Target, Provider: r.ProviderTitle,
		})
	}
	return out, nil
}

// SearchTV asks the server for the channel list and folds in the guide's
// «now» for each channel, so a row can say what it is giving right now. The
// guide is one cheap call per source; when it does not answer the list still
// goes up, just without the line.
func (s Server) SearchTV(q string) ([]Item, error) {
	u := s.URL + "/api/tv/channels?q=" + url.QueryEscape(q)
	body, err := s.fetch(u, SearchWait, "channels")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Items []rawItem `json:"items"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("the channel answer is not what it should be: %w", err)
	}

	type prog struct {
		Title    string `json:"title"`
		SubTitle string `json:"sub_title"`
		Start    string `json:"start"`
		End      string `json:"end"`
	}
	type slot struct {
		Now *prog `json:"now"`
	}
	now := map[[2]int]prog{}
	asked := map[int]bool{}
	for _, r := range reply.Items {
		if r.SrcID != 0 && r.ChannelID != 0 && !asked[r.SrcID] {
			asked[r.SrcID] = true
			guide, err := s.fetch(fmt.Sprintf("%s/api/darr/%d/epg", s.URL, r.SrcID), SearchWait, "guide")
			if err != nil {
				continue // the guide is quiet; the list goes up without it
			}
			var g struct {
				Channels map[string]slot `json:"channels"`
			}
			if json.Unmarshal(guide, &g) != nil {
				continue
			}
			for cid, sl := range g.Channels {
				id, e := strconv.Atoi(cid)
				if e == nil && sl.Now != nil && sl.Now.Title != "" {
					now[[2]int{r.SrcID, id}] = *sl.Now
				}
			}
		}
	}

	var out []Item
	seen := map[[2]int]bool{}
	for _, r := range reply.Items {
		if r.Title == "" || r.SrcID == 0 || r.ChannelID == 0 {
			continue
		}
		k := [2]int{r.SrcID, r.ChannelID}
		if seen[k] {
			continue // one channel, one row, however the server listed it
		}
		seen[k] = true
		out = append(out, Item{Kind: "channel", Title: r.Title, Number: r.Number,
			SrcID: r.SrcID, ChannelID: r.ChannelID, LogoID: r.LogoID,
			Now: now[k].Title, NowSub: now[k].SubTitle,
			NowStart: epoch(now[k].Start), NowEnd: epoch(now[k].End)})
	}
	return out, nil
}

// SearchContinue asks the server for its «continue watching» row: everything
// left half watched, newest first. Each row plays on from where it was left,
// which is why the position travels with it.
func (s Server) SearchContinue() ([]Item, error) {
	body, err := s.fetch(s.URL+"/api/watch/resume", ResumeWait, "continue")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Items []struct {
			Kind      string `json:"kind"`
			Title     string `json:"title"`
			Year      string `json:"year"`
			Show      string `json:"show"`
			Season    *int   `json:"season"`
			Ep        *int   `json:"ep"`
			LibID     *int   `json:"lib_id"`
			RatingKey string `json:"rating_key"`
			Thumb     string `json:"thumb"`
			Position  int    `json:"position"`
			Duration  int    `json:"duration"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("the continue answer is not what it should be: %w", err)
	}
	var out []Item
	for _, r := range reply.Items {
		if r.RatingKey == "" || r.LibID == nil || r.Title == "" {
			continue // the server remembers it but this screen cannot play it
		}
		it := Item{Kind: r.Kind, Title: r.Title, Year: r.Year, Show: r.Show,
			LibraryID: *r.LibID, RatingKey: r.RatingKey, Thumb: r.Thumb,
			Start: r.Position, Duration: r.Duration, Cont: true}
		if r.Season != nil {
			it.Season = *r.Season
		}
		if r.Ep != nil {
			it.Episode = *r.Ep
		}
		out = append(out, it)
	}
	return out, nil
}

// Progress is how far the row has run: where a continue-watching row was
// left, or where an airing program stands between its hours on the guide.
// false when the row has no clock to run against.
func (it Item) Progress() (float64, bool) {
	var frac float64
	switch {
	case it.Cont && it.Duration > 0:
		frac = float64(it.Start) / float64(it.Duration)
	case it.NowStart > 0 && it.NowEnd > it.NowStart:
		frac = float64(time.Now().Unix()-it.NowStart) / float64(it.NowEnd-it.NowStart)
	default:
		return 0, false
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return frac, true
}

// epoch reads one of the guide's ISO instants; zero when it says nothing.
func epoch(iso string) int64 {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// YearText is a year as the library stored it: a number in some, words in
// others, and nothing in most episodes.
func YearText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var n float64
	if json.Unmarshal(raw, &n) == nil {
		return strconv.Itoa(int(n))
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

// Section is one row of the picker's home as GET /api/discover answers it:
// the i18n key the picker puts over it and its items, in the order the
// server assembled them. A section the server could not build is simply
// absent from the answer; the picker paints what arrives and nothing else.
type Section struct {
	ID       string
	TitleKey string
	Items    []DiscItem
}

// DiscItem is one home row: the words and picture that dress it, and the
// action a tap launches.
type DiscItem struct {
	Title    string
	Subtitle string
	Poster   string   // absolute, or a path on the server; "" for no picture
	Progress *float64 // how far it was left off, when the server says
	Action   Action
}

// Action is what a tap on a home row does: play the target through the
// ordinary door, or search a title through the ordinary flow. The target
// travels as it arrived — the server already shapes what /api/play wants,
// kind and all — so the picker never has to know every kind there is.
type Action struct {
	Type   string // "play" or "search"
	Target json.RawMessage
	Start  int
	Query  string
}

// Discover asks the server for the home's sections, already assembled. The
// wait is the resume row's patient one: the server answers at once from its
// caches and, cold, budgets every section itself — a slow trend is the
// server's to cache, never a reason to blank the home.
func (s Server) Discover(lang string) ([]Section, error) {
	u := s.URL + "/api/discover?lang=" + url.QueryEscape(lang)
	body, err := s.fetch(u, ResumeWait, "discover")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Sections []struct {
			ID       string `json:"id"`
			TitleKey string `json:"title_key"`
			Items    []struct {
				Title    string   `json:"title"`
				Subtitle string   `json:"subtitle"`
				Poster   string   `json:"poster_url"`
				Progress *float64 `json:"progress"`
				Action   struct {
					Type   string          `json:"type"`
					Target json.RawMessage `json:"target"`
					Start  int             `json:"start"`
					Query  string          `json:"query"`
				} `json:"action"`
			} `json:"items"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("the discover answer is not what it should be: %w", err)
	}
	var out []Section
	for _, r := range reply.Sections {
		var items []DiscItem
		for _, it := range r.Items {
			a := Action{Type: it.Action.Type, Target: it.Action.Target,
				Start: it.Action.Start, Query: it.Action.Query}
			if it.Title == "" || !a.usable() {
				continue // a row the tap could not launch is no row at all
			}
			if it.Progress != nil {
				f := *it.Progress
				f = math.Min(math.Max(f, 0), 1)
				it.Progress = &f
			}
			items = append(items, DiscItem{Title: it.Title, Subtitle: it.Subtitle,
				Poster: it.Poster, Progress: it.Progress, Action: a})
		}
		if len(items) == 0 {
			continue // an empty section is one the server forgot to withhold
		}
		out = append(out, Section{ID: r.ID, TitleKey: r.TitleKey, Items: items})
	}
	return out, nil
}

// usable is whether a tap on this row can go somewhere: a play needs its
// target whole, a search its title.
func (a Action) usable() bool {
	switch a.Type {
	case "play":
		return len(a.Target) > 0 && string(a.Target) != "null"
	case "search":
		return strings.TrimSpace(a.Query) != ""
	}
	return false
}

// Poster fetches one picture through the server's proxy, which holds the
// media server's own secret: the token here is the only thing that leaves
// the device.
func (s Server) Poster(libraryID int, path string) ([]byte, error) {
	u := fmt.Sprintf("%s/api/plex/image/%d?path=%s", s.URL, libraryID, url.QueryEscape(path))
	return s.fetch(u, posterWait, "poster")
}

// PosterURL fetches one of the home's pictures by the address the server
// gave for it: a path on the server rides the bearer like every other call;
// an absolute address (a CDN's) is fetched as it is, with no token — this
// device's secret never leaves toward a third party.
func (s Server) PosterURL(u string) ([]byte, error) {
	switch {
	case strings.HasPrefix(u, "/"):
		return s.fetch(s.URL+u, posterWait, "poster")
	case strings.HasPrefix(u, "http://"), strings.HasPrefix(u, "https://"):
		ctx, cancel := context.WithTimeout(context.Background(), posterWait)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("the poster could not be reached: %w", err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, MaxPosterBytes))
		if err != nil {
			return nil, fmt.Errorf("the poster answer came apart: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("the server said %s to the poster", reason(body, resp.Status))
		}
		return body, nil
	default:
		return nil, fmt.Errorf("the poster address is neither a path nor a URL: %q", clip(u, 60))
	}
}

// Logo fetches a channel's picture through the server's Dispatcharr proxy.
func (s Server) Logo(srcID, logoID int) ([]byte, error) {
	u := fmt.Sprintf("%s/api/darr/%d/logo/%d", s.URL, srcID, logoID)
	return s.fetch(u, posterWait, "logo")
}

// Play tells the server a row was tapped: it resolves the stream for this
// device and sends it through the ordinary video path, which is not this
// package's business. Start is where to begin playing — zero for a fresh
// pick, the saved position for a continue-watching row.
func (s Server) Play(t PlayTarget, start int) error {
	target, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return s.playWith(target, start)
}

// PlayRaw is Play with a target that arrived ready from the server — a home
// row's — so it travels back to /api/play exactly as it came.
func (s Server) PlayRaw(target json.RawMessage, start int) error {
	return s.playWith(target, start)
}

func (s Server) playWith(target json.RawMessage, start int) error {
	body, err := json.Marshal(map[string]any{"player_id": s.PlayerID, "target": target, "start": start})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), playWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL+"/api/play", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the server could not be reached: %w", err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("the server said no to playing it: %s", reason(reply, resp.Status))
	}
	return nil
}

// fetch gets one address with the bearer on it, bounded by wait and by size.
func (s Server) fetch(u string, wait time.Duration, what string) ([]byte, error) {
	if !strings.HasPrefix(s.URL, "http://") && !strings.HasPrefix(s.URL, "https://") {
		return nil, errNotHTTP
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the server could not be reached: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxPosterBytes))
	if err != nil {
		return nil, fmt.Errorf("the %s answer came apart: %w", what, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server said %s to the %s", reason(body, resp.Status), what)
	}
	return body, nil
}

// reason is what an error answer says: its own words when it has any, the
// status when it does not.
func reason(body []byte, status string) string {
	var j struct {
		Detail string `json:"detail"`
		Error  string `json:"error"`
	}
	if json.Unmarshal(body, &j) == nil {
		if j.Detail != "" {
			return clip(j.Detail, 120)
		}
		if j.Error != "" {
			return clip(j.Error, 120)
		}
	}
	return status
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
