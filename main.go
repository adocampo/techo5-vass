// techo5-vass puts a vass search on the screen of a TECHO5 Show, so a
// voice search that could be several videos is chosen with a finger: the list
// goes up with its posters, a tap hands the one chosen back to vass, and vass
// plays it as it always did.
//
// It is the picker from techo5 PR #831, reborn as an add-on on the screen
// API. Nothing about how videos play changed on the way: a tap still calls
// the server's play endpoint with this device's player number, and the server
// sends the stream through the ordinary video path. The picker only chooses.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"

	"github.com/adocampo/techo5-vass/internal/pics"
	"github.com/adocampo/techo5-vass/internal/vass"
)

// posterBox and logoBox are what a row's picture is refit to: the poster at
// the row's height, the channel logo at the small square the row gives it.
var (
	posterBox = [2]int{160, 240}
	logoBox   = [2]int{120, 120}
)

// version is stamped by the release build (-X main.version=vX.Y.Z).
var version = "dev"

// listTime is how long the picker waits for a finger before it puts itself
// away: a minute and a half of nobody, as the firmware version had it.
const listTime = 75 * time.Second

// picker is the add-on: its connection, its server, and the one list it has
// up. The generation numbers the lists, so an old poster or an old tap can
// never touch the list after the one it belonged to.
type picker struct {
	c    *addonapi.Client
	srv  vass.Server // the one in force: the card if filled, else what vass pushed
	card vass.Server // the settings card, as the owner last saved it
	prov vass.Server // what vass pushed through set_config
	lang string

	mu    sync.Mutex
	gen   int
	disp  string // the header the current list wears
	mode  string
	items []vass.Item
	disc  []vass.DiscItem // the home's rows, when the home is up
	imgs  []string        // the images the current list put, dropped when it goes

	awake string // the awake.hold handle, while a list is up
	auto  *time.Timer
}

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	c, err := addonapi.Dial(ctx, "")
	if err != nil {
		return err
	}
	defer c.Close()

	w := c.Welcome()
	log.Printf("techo5-vass %s: on a %s %dx%d (%s), capabilities %v",
		version, w.Device.Family, w.Device.Width, w.Device.Height, w.Device.Language, w.Capabilities)
	if w.Device.Width == 0 {
		return errors.New("this device has no screen: the picker is a Show's")
	}

	p := &picker{c: c, lang: langOf(w.Device.Language)}
	p.card = settingsOf(w.Settings)
	p.prov = loadProvisioned()
	p.srv = inForce(p.card, p.prov)
	if p.prov.Ok() && !p.card.Ok() {
		log.Printf("running on what vass pushed: %s (player %d)", p.prov.URL, p.prov.PlayerID)
	}
	p.auto = time.NewTimer(time.Hour)
	if !p.auto.Stop() {
		<-p.auto.C
	}
	screen := c.WatchScreen()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-c.Done():
			return c.Err()
		case ev := <-c.Events():
			p.event(ctx, ev)
		case se := <-screen:
			p.screenEvent(ctx, se)
		case <-p.auto.C:
			log.Printf("nobody tapped: the list was for now")
			p.putAway(ctx)
		}
	}
}

// langOf keeps the subtag the word tables know: "en-GB" reads English, "ca"
// reads Catalan.
func langOf(tag string) string {
	if i := strings.IndexByte(tag, '-'); i >= 0 {
		tag = tag[:i]
	}
	return strings.ToLower(tag)
}

func settingsOf(m map[string]any) vass.Server {
	s := vass.Server{}
	s.URL, _ = m["address"].(string)
	s.URL = strings.TrimRight(strings.TrimSpace(s.URL), "/")
	// A fresh install says hello with no settings saved yet: the token is
	// simply not there, and an unchecked assertion would panic the add-on
	// into the daemon's restart loop before the owner ever reaches the card.
	tok, _ := m["token"].(string)
	s.Token = strings.TrimSpace(tok)
	if n, ok := m["player"].(float64); ok {
		s.PlayerID = int(n)
	}
	return s
}

// inForce is which server the picker talks to: the owner's card wins when it
// is filled — a hand-written setting is an override — and what vass pushed
// with set_config carries the device until then.
func inForce(card, prov vass.Server) vass.Server {
	if card.Ok() {
		return card
	}
	return prov
}

// server reads the settings as they are now. A settings save can land while a
// search or a tap is in flight, and those run on their own goroutines: the
// lock is what keeps a goroutine from reading a half-swapped server.
func (p *picker) server() vass.Server {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.srv
}

// event answers what the daemon sends of its own accord: commands, and the
// owner touching the settings.
func (p *picker) event(ctx context.Context, ev addonapi.Event) {
	switch ev.Event {
	case addonapi.EventCommand:
		var ce addonapi.CommandEvent
		if err := json.Unmarshal(ev.Data, &ce); err != nil {
			log.Printf("command event: %v", err)
			return
		}
		p.command(ctx, ce)
	case addonapi.EventSettings:
		var v addonapi.Values
		if err := json.Unmarshal(ev.Data, &v); err != nil {
			log.Printf("settings event: %v", err)
			return
		}
		s := settingsOf(v.Values)
		p.mu.Lock()
		p.card = s
		p.srv = inForce(p.card, p.prov)
		p.mu.Unlock()
		log.Printf("settings saved: server %q, player %d", s.URL, s.PlayerID)
	case addonapi.EventSettingsTest:
		var st addonapi.SettingsTest
		if err := json.Unmarshal(ev.Data, &st); err != nil {
			log.Printf("settings.test event: %v", err)
			return
		}
		s := settingsOf(st.Values)
		switch {
		case s.Ok():
			p.c.ReplyTest(ctx, st.Call, true, "the fields are set; the server is asked when a search comes")
		case p.server().Ok():
			p.c.ReplyTest(ctx, st.Call, true, "left empty: vass provisions this device itself")
		default:
			p.c.ReplyTest(ctx, st.Call, false, "fill in address, token and player — or leave them all empty and let vass set itself up")
		}
	}
}

// command is a list asked for: by voice through Home Assistant, which counts
// as somebody asking, so the page may come up and light the screen. The page
// goes up at once, saying it is searching: the right to open the screen lasts
// five seconds and a slow server must not spend it.
func (p *picker) command(ctx context.Context, ce addonapi.CommandEvent) {
	// set_config is how vass introduces itself: it has to work before there
	// is any server to talk to, so it answers ahead of the "not configured"
	// gate that every list-running command passes through.
	if ce.Command == "set_config" {
		p.setConfig(ctx, ce)
		return
	}
	if !p.server().Ok() {
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, word(p.lang, "noserver"))
		}
		return
	}
	mode, q, title := "", "", ""
	var disp string
	switch ce.Command {
	case "pick":
		mode = modeSearch
		q, _ = ce.Args["query"].(string)
		disp = q
	case "channels":
		word_, _ := ce.Args["word"].(string)
		now, _ := ce.Args["now"].(bool)
		q = word_ // the word filters: without it the server sends every channel
		title = word_
		if now {
			mode = modeTVNow
		} else {
			mode = modeTV
		}
		disp = word(p.lang, mode)
		if word_ != "" {
			disp += " · " + word_
		}
	case "cont":
		mode = modeCont
		title, _ = ce.Args["title"].(string)
		disp = word(p.lang, "cont")
	case "home":
		mode = modeHome
		disp = word(p.lang, "home")
	default:
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "no such command")
		}
		return
	}

	p.mu.Lock()
	p.gen++
	gen := p.gen
	old := p.imgs
	p.imgs = nil
	p.disp, p.mode, p.items, p.disc = disp, mode, nil, nil
	p.mu.Unlock()

	if err := p.c.SetScene(ctx, addonapi.OnPage, searchingScene(disp, p.lang)); err != nil {
		log.Printf("scene.set: %v", err)
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "the screen refused the page")
		}
		return
	}
	if err := p.c.OpenScreen(ctx); err != nil {
		// busy: nobody asked just now, or another add-on holds the screen.
		log.Printf("screen.open: %v", err)
	}
	p.mu.Lock()
	p.keepAwake(ctx) // awake is shared with a tap's goroutine: under the lock
	p.mu.Unlock()
	p.auto.Reset(listTime)
	go p.dropImages(old)
	if ce.Call != 0 {
		p.c.ReplyCommand(ctx, ce.Call, true, "the list is going up on the screen")
	}
	if mode == modeHome {
		go p.discoverHome(gen)
		return
	}
	go p.search(gen, mode, q, title)
}

// setConfig is vass pushing its address, a device token and the player
// number, so the owner never types a thing: it lands in the state directory
// and takes effect at once — though a filled settings card still outranks
// it. vass retries hourly while a device refuses, so a half-sent config is
// worth a clear no.
func (p *picker) setConfig(ctx context.Context, ce addonapi.CommandEvent) {
	url_, _ := ce.Args["url"].(string)
	tok, _ := ce.Args["token"].(string)
	pid, _ := ce.Args["player_id"].(float64)
	s := vass.Server{
		URL:      strings.TrimRight(strings.TrimSpace(url_), "/"),
		Token:    strings.TrimSpace(tok),
		PlayerID: int(pid),
	}
	if !s.Ok() {
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "url, token and player_id are all needed")
		}
		return
	}
	p.mu.Lock()
	same := s == p.prov
	p.mu.Unlock()
	if same {
		// vass retries hourly while a device stays unknown to it; a push
		// that changes nothing answers the same yes without rewriting the
		// flash for it.
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, true, "saved: this device now knows its vass")
		}
		return
	}
	if err := saveProvisioned(s); err != nil {
		log.Printf("set_config: %v", err)
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "could not save: "+err.Error())
		}
		return
	}
	p.mu.Lock()
	p.prov = s
	p.srv = inForce(p.card, p.prov)
	p.mu.Unlock()
	log.Printf("provisioned by vass: %s (player %d)", s.URL, s.PlayerID)
	if ce.Call != 0 {
		p.c.ReplyCommand(ctx, ce.Call, true, "saved: this device now knows its vass")
	}
}

// search asks the server and puts the list where the searching page was.
func (p *picker) search(gen int, mode, q, title string) {
	ctx := context.Background()
	srv := p.server()
	var items []vass.Item
	var err error
	switch mode {
	case modeTV, modeTVNow:
		items, err = srv.SearchTV(q)
	case modeCont:
		items, err = srv.SearchContinue()
	default:
		items, err = srv.Search(q)
	}
	if err == nil && mode == modeCont && title != "" {
		items = filterTitle(items, title)
	}
	if len(items) > maxRows {
		items = items[:maxRows] // the scene has a byte ceiling; see maxRows
	}

	p.mu.Lock()
	fresh := gen == p.gen
	p.mu.Unlock()
	if !fresh {
		return // a newer search is up; this answer is about nobody's screen
	}
	switch {
	case err != nil:
		log.Printf("search: %v", err)
		p.setPage(ctx, gen, plainScene(err.Error()))
		return
	case len(items) == 0:
		p.setPage(ctx, gen, plainScene(word(p.lang, "empty")))
		return
	}

	p.mu.Lock()
	p.items = items
	disp := p.disp
	p.mu.Unlock()
	if err := p.c.SetScene(ctx, addonapi.OnPage, listScene(disp, items, mode)); err != nil {
		log.Printf("scene.set: %v", err)
		// the page would otherwise sit saying "Searching…" forever
		p.setPage(ctx, gen, plainScene(err.Error()))
		return
	}
	log.Printf("%s: %d rows", mode, len(items))
	p.auto.Reset(listTime) // the list gets its minute and a half from when it is up
	go p.posters(gen, items)
}

// discoverHome asks the server for the home's sections and puts them up.
// The one call is patient — the server caches and budgets every section
// itself — and the page already says it is waiting, so the home is never
// blank. A section that did not come is not painted; a call that did not
// come at all leaves the quiet nothing, not a wall of error.
func (p *picker) discoverHome(gen int) {
	ctx := context.Background()
	srv := p.server()
	secs, err := srv.Discover(p.lang)
	for i := range secs {
		if len(secs[i].Items) > homeSectionCap {
			secs[i].Items = secs[i].Items[:homeSectionCap] // the scene and the taps number rows alike
		}
	}
	var flat []vass.DiscItem
	for _, s := range secs {
		flat = append(flat, s.Items...)
	}

	p.mu.Lock()
	fresh := gen == p.gen
	p.mu.Unlock()
	if !fresh {
		return // a newer list is up; this answer is about nobody's screen
	}
	switch {
	case err != nil:
		log.Printf("discover: %v", err)
		p.setPage(ctx, gen, plainScene(word(p.lang, "empty")))
		return
	case len(secs) == 0:
		p.setPage(ctx, gen, plainScene(word(p.lang, "empty")))
		return
	}

	p.mu.Lock()
	p.disc = flat
	disp := p.disp
	p.mu.Unlock()
	if err := p.c.SetScene(ctx, addonapi.OnPage, homeScene(disp, secs, p.lang)); err != nil {
		log.Printf("scene.set: %v", err)
		p.setPage(ctx, gen, plainScene(err.Error()))
		return
	}
	log.Printf("home: %d sections, %d rows", len(secs), len(flat))
	p.auto.Reset(listTime) // the home gets its minute and a half from when it is up
	go p.discPosters(gen, flat)
}

// discPosters fills the home's pictures in, section by section: the resume
// row first, the trends last, because a trend's picture waits on a CDN
// while a poster on the LAN is already there. Each one appears on its own
// as it is put, and one that will not come leaves its row words alone —
// the row never waits for its picture, and the home never waits for a row.
func (p *picker) discPosters(gen int, items []vass.DiscItem) {
	ctx := context.Background()
	srv := p.server()
	for i, it := range items {
		if i >= maxImages || it.Poster == "" {
			continue // the scene shows no picture past the cap; do not fetch one
		}
		b, err := srv.PosterURL(it.Poster)
		if err != nil {
			log.Printf("poster %d: %v", i, err)
			continue
		}
		// A channel logo rides in the small square; a poster in the tall one.
		box := posterBox
		if strings.Contains(it.Poster, "/logo/") {
			box = logoBox
		}
		b, err = pics.Fit(b, box[0], box[1])
		if err != nil {
			log.Printf("poster %d: %v", i, err)
			continue
		}
		p.mu.Lock()
		fresh := gen == p.gen
		p.mu.Unlock()
		if !fresh {
			return
		}
		if _, err := p.c.PutImage(ctx, imgName(i), b); err != nil {
			log.Printf("image.put %d: %v", i, err)
			continue
		}
		p.mu.Lock()
		if gen == p.gen {
			p.imgs = append(p.imgs, imgName(i))
		}
		p.mu.Unlock()
	}
}

// setPage replaces the page with a plain one, if this list is still the one.
func (p *picker) setPage(ctx context.Context, gen int, scene addonapi.Block) {
	p.mu.Lock()
	fresh := gen == p.gen
	p.mu.Unlock()
	if !fresh {
		return
	}
	if err := p.c.SetScene(ctx, addonapi.OnPage, scene); err != nil {
		log.Printf("scene.set: %v", err)
	}
}

// posters fills the list's pictures in, one at a time, until the list is gone
// or replaced. A poster that will not come is left out: the row shows its
// words alone. The scene named every picture already, so each one appears on
// its own as it is put.
func (p *picker) posters(gen int, items []vass.Item) {
	ctx := context.Background()
	srv := p.server()
	for i, it := range items {
		if i >= maxImages {
			return // the scene shows no picture past the cap; do not fetch one
		}
		var b []byte
		var err error
		switch {
		case it.Kind == "channel" && it.LogoID > 0:
			b, err = srv.Logo(it.SrcID, it.LogoID)
		case it.Thumb != "":
			b, err = srv.Poster(it.LibraryID, it.Thumb)
		default:
			continue // nothing to fetch for this row
		}
		if err != nil {
			log.Printf("poster %d: %v", i, err)
			continue
		}
		// Refit to what the row draws at: a full poster would be refused for
		// size or would eat the budget counting its raw pixels.
		box := posterBox
		if it.Kind == "channel" {
			box = logoBox
		}
		b, err = pics.Fit(b, box[0], box[1])
		if err != nil {
			log.Printf("poster %d: %v", i, err)
			continue
		}
		p.mu.Lock()
		fresh := gen == p.gen
		p.mu.Unlock()
		if !fresh {
			return
		}
		if _, err := p.c.PutImage(ctx, imgName(i), b); err != nil {
			log.Printf("image.put %d: %v", i, err)
			continue
		}
		p.mu.Lock()
		if gen == p.gen {
			p.imgs = append(p.imgs, imgName(i))
		}
		p.mu.Unlock()
	}
}

// dropImages lets go of the pictures the list before the current one put.
func (p *picker) dropImages(names []string) {
	ctx := context.Background()
	for _, n := range names {
		p.c.DropImage(ctx, n)
	}
}

// screenEvent is a finger on the picker's page.
func (p *picker) screenEvent(ctx context.Context, se addonapi.ScreenEvent) {
	switch se.Event {
	case addonapi.EventTouch:
		if i := rowOf(se.Touch.ID); i >= 0 {
			go p.tap(i)
		} else if se.Touch.ID == "close" {
			p.putAway(ctx)
		}
	case addonapi.EventBack:
		p.putAway(ctx)
	case addonapi.EventScreenState:
		if se.State.On == addonapi.OnPage && !se.State.Shown {
			p.auto.Stop()
			p.mu.Lock() // awake is shared with command and with a tap's goroutine
			p.releaseAwake(ctx)
			p.mu.Unlock()
		}
	}
}

// tap is a finger on row i. On a list the target goes back to the server,
// which plays it through the ordinary video path; on the home the row
// carries its own action — play it, or search its title through the
// ordinary flow. Either way the list goes away with the video taking the
// screen. A server that says no leaves the list up with a note, so another
// row can still be chosen.
func (p *picker) tap(i int) {
	ctx := context.Background()
	p.mu.Lock()
	home := p.mode == modeHome
	var (
		a     vass.Action
		t     vass.PlayTarget
		raw   json.RawMessage
		start int
	)
	if home {
		if i < 0 || i >= len(p.disc) {
			p.mu.Unlock()
			return
		}
		a = p.disc[i].Action
	} else {
		if i < 0 || i >= len(p.items) {
			p.mu.Unlock()
			return
		}
		t, start, raw = p.items[i].Target(), p.items[i].Start, p.items[i].Raw
	}
	srv := p.srv
	gen := p.gen
	p.mu.Unlock()

	if home && a.Type == "search" {
		p.startSearch(a.Query)
		return
	}

	var err error
	if home {
		err = srv.PlayRaw(a.Target, a.Start)
	} else if len(raw) > 0 {
		err = srv.PlayRaw(raw, start) // the server shaped this target; replay it
	} else {
		err = srv.Play(t, start)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.gen {
		return // a newer search is up; this tap's answer is about a list nobody sees
	}
	if err != nil {
		log.Printf("the server said no: %v", err)
		note := addonapi.Block{Type: addonapi.BlockText, ID: "note",
			Text: word(p.lang, "cantstart"), Size: "title", MaxLines: 3}
		if perr := p.c.PatchScene(ctx, addonapi.OnPage, "note", note); perr != nil {
			log.Printf("scene.patch: %v", perr)
		}
		return
	}
	p.putAwayLocked(ctx)
}

// startSearch is a home tap turning into the ordinary search flow: the page
// says it is searching, the results replace the home, and from there the
// picker plays a result the way it always has.
func (p *picker) startSearch(q string) {
	ctx := context.Background()
	p.mu.Lock()
	p.gen++
	gen := p.gen
	old := p.imgs
	p.imgs = nil
	p.disp, p.mode, p.items, p.disc = q, modeSearch, nil, nil
	p.mu.Unlock()

	if err := p.c.SetScene(ctx, addonapi.OnPage, searchingScene(q, p.lang)); err != nil {
		log.Printf("scene.set: %v", err)
		return
	}
	p.auto.Reset(listTime)
	go p.dropImages(old)
	go p.search(gen, modeSearch, q, "")
}

// putAway closes the page and lets the screen dim again.
func (p *picker) putAway(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.putAwayLocked(ctx)
}

func (p *picker) putAwayLocked(ctx context.Context) {
	p.auto.Stop()
	p.releaseAwake(ctx)
	if err := p.c.CloseScreen(ctx); err != nil {
		log.Printf("screen.close: %v", err)
	}
	// The daemon keeps every image.put until told otherwise: a closed list
	// would otherwise hold its posters — up to a few megabytes — for nothing.
	if names := p.imgs; len(names) > 0 {
		p.imgs = nil
		go p.dropImages(names)
	}
}

// keepAwake holds the screen lit while a list waits for a finger, renewing
// the same handle every time a list goes up. It runs under p.mu: a tap's
// goroutine releases the same handle when the list goes away.
func (p *picker) keepAwake(ctx context.Context) {
	d := listTime + 15*time.Second
	if p.awake != "" {
		if a, err := p.c.RenewAwake(ctx, p.awake, d); err == nil {
			p.awake = a.Handle
			return
		}
	}
	a, err := p.c.HoldAwake(ctx, d)
	if err != nil {
		log.Printf("awake.hold: %v", err)
		return
	}
	p.awake = a.Handle
}

// releaseAwake lets the screen dim again. Like keepAwake, it runs under p.mu.
func (p *picker) releaseAwake(ctx context.Context) {
	if p.awake == "" {
		return
	}
	p.c.ReleaseAwake(ctx, p.awake)
	p.awake = ""
}

// filterTitle keeps the continue rows whose title or series carries what the
// user said, as a voice would name it: loose and case-blind.
func filterTitle(items []vass.Item, title string) []vass.Item {
	want := strings.ToLower(strings.TrimSpace(title))
	var out []vass.Item
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Title), want) || strings.Contains(strings.ToLower(it.Show), want) {
			out = append(out, it)
		}
	}
	return out
}
