// techo5-vasspick puts a vass search on the screen of a TECHO5 Show, so a
// voice search that could be several videos is chosen with a finger: the list
// goes up with its posters, a tap hands the one chosen back to vass, and vass
// plays it as it always did.
//
// This is the skeleton: the commands, the settings and the whole screen flow
// are here and testable against the fake daemon; the vass client (search,
// channels, the guide, continue-watching) and the row drawing come next,
// ported from the picker's firmware version (techo5 PR #831).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// version is stamped by the release build (-X main.version=vX.Y.Z).
var version = "dev"

// listTime is how long the picker waits for a finger before it puts itself
// away: a minute and a half of nobody, as the firmware version had it.
const listTime = 75 * time.Second

// server is what the owner set up: where vass lives and who this device is there.
type server struct {
	address string
	token   string
	player  float64
}

func (s server) configured() bool { return s.address != "" }

func settingsOf(m map[string]any) server {
	s := server{}
	s.address, _ = m["address"].(string)
	s.token, _ = m["token"].(string)
	s.player, _ = m["player"].(float64)
	return s
}

// picker is the add-on: its connection, its settings, and the one list it has
// up. The auto-close timer and the awake hold live and die with the list.
type picker struct {
	c   *addonapi.Client
	srv server

	awake string    // the awake.hold handle, while a list is up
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
	log.Printf("techo5-vasspick %s: on a %s %dx%d (%s), capabilities %v",
		version, w.Device.Family, w.Device.Width, w.Device.Height, w.Device.Language, w.Capabilities)
	if w.Device.Width == 0 {
		return errors.New("this device has no screen: the picker is a Show's")
	}

	p := &picker{c: c, srv: settingsOf(w.Settings)}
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
		p.srv = settingsOf(v.Values)
		log.Printf("settings saved: server %q, player %.0f", p.srv.address, p.srv.player)
	case addonapi.EventSettingsTest:
		var st addonapi.SettingsTest
		if err := json.Unmarshal(ev.Data, &st); err != nil {
			log.Printf("settings.test event: %v", err)
			return
		}
		s := settingsOf(st.Values)
		if !s.configured() {
			p.c.ReplyTest(ctx, st.Call, false, "no vass server address")
			return
		}
		// TODO: ask the server who this player is, once the client is ported.
		p.c.ReplyTest(ctx, st.Call, true, "the address is set; the live check comes with the client")
	}
}

// command is a search asked for: by voice through Home Assistant, which counts
// as somebody asking, so the page may come up and light the screen.
func (p *picker) command(ctx context.Context, ce addonapi.CommandEvent) {
	if !p.srv.configured() {
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "vass is not set up on this device")
		}
		return
	}
	var what string
	switch ce.Command {
	case "pick":
		what, _ = ce.Args["query"].(string)
	case "channels":
		word, _ := ce.Args["word"].(string)
		what = "channels: " + word
	case "cont":
		title, _ := ce.Args["title"].(string)
		what = "continue: " + title
	default:
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "no such command")
		}
		return
	}
	log.Printf("%s: %q", ce.Command, what)

	// TODO: ask the vass server for the rows and draw them; for now the page
	// proves the flow end to end: command in, page up, tap out.
	if err := p.c.SetScene(ctx, addonapi.OnPage, placeholderScene(what)); err != nil {
		log.Printf("scene.set: %v", err)
		if ce.Call != 0 {
			p.c.ReplyCommand(ctx, ce.Call, false, "the screen refused the list")
		}
		return
	}
	if err := p.c.OpenScreen(ctx); err != nil {
		// busy: nobody asked just now, or another add-on holds the screen.
		log.Printf("screen.open: %v", err)
	}
	p.keepAwake(ctx)
	p.auto.Reset(listTime)
	if ce.Call != 0 {
		p.c.ReplyCommand(ctx, ce.Call, true, "the list is on the screen")
	}
}

// screenEvent is a finger on the picker's page.
func (p *picker) screenEvent(ctx context.Context, se addonapi.ScreenEvent) {
	switch se.Event {
	case addonapi.EventTouch:
		switch se.Touch.ID {
		case "close":
			p.putAway(ctx)
		default:
			// TODO: the id of a row hands its video back to vass.
			log.Printf("touch: %s", se.Touch.ID)
		}
	case addonapi.EventBack:
		p.putAway(ctx)
	case addonapi.EventScreenState:
		if se.State.On == addonapi.OnPage && !se.State.Shown {
			p.auto.Stop()
			p.releaseAwake(ctx)
		}
	}
}

// putAway closes the page and lets the screen dim again.
func (p *picker) putAway(ctx context.Context) {
	p.auto.Stop()
	p.releaseAwake(ctx)
	if err := p.c.CloseScreen(ctx); err != nil {
		log.Printf("screen.close: %v", err)
	}
}

// keepAwake holds the screen lit while a list waits for a finger, renewing the
// same handle every time a list goes up.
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

func (p *picker) releaseAwake(ctx context.Context) {
	if p.awake == "" {
		return
	}
	p.c.ReleaseAwake(ctx, p.awake)
	p.awake = ""
}

// placeholderScene is the page until the vass client arrives: the words of
// what was asked, and the way out.
func placeholderScene(what string) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockColumn, Spacing: "normal", Children: []addonapi.Block{
		{Type: addonapi.BlockText, Text: "vass", Size: "small", Bold: true},
		{Type: addonapi.BlockText, Text: what, Size: "title", MaxLines: 2},
		{Type: addonapi.BlockText,
			Text:     "the list of results comes with the vass client. this page proves the flow: command in, page up, tap out.",
			Size:     "small",
			MaxLines: 4},
		{Type: addonapi.BlockSpacer},
		{Type: addonapi.BlockButton, ID: "close", Label: "Close", Icon: "mdi:close"},
	}}
}
