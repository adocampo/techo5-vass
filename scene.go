package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"

	"github.com/adocampo/techo5-vass/internal/vass"
)

// The lists the picker draws. What changes between them is the data and
// the two lines of each row, never the drawing: image left, words right, a
// progress bar when there is a clock to run against. The home is the odd
// one: the same rows, but grouped under a heading per section.
const (
	modeSearch = "search"
	modeTV     = "tv"
	modeTVNow  = "tvnow"
	modeCont   = "cont"
	modeHome   = "home"
)

// words are the few strings the add-on draws, in the languages it knows;
// every other screen reads English. The device says its language in hello.
var words = map[string]map[string]string{
	"en": {"searching": "Searching…", "tv": "TV", "tvnow": "Now on TV", "cont": "Continue watching",
		"home": "Home", "recent": "Recently added", "trending": "Trending & new",
		"cantstart": "That could not be started. Another row can still be tapped.",
		"empty":     "The server found nothing to choose.",
		"noserver":  "vass is not set up on this device."},
	"es": {"searching": "Buscando…", "tv": "TV", "tvnow": "Ahora en la tele", "cont": "Seguir viendo",
		"home": "Inicio", "recent": "Últimos añadidos", "trending": "Tendencias y estrenos",
		"cantstart": "Eso no ha podido empezar. Aún se puede tocar otra fila.",
		"empty":     "El servidor no encontró nada para elegir.",
		"noserver":  "vass no está configurado en este dispositivo."},
	"ca": {"searching": "Cercant…", "tv": "TV", "tvnow": "Ara a la tele", "cont": "Seguir veient",
		"home": "Inici", "recent": "Últims afegits", "trending": "Tendències i estrenes",
		"cantstart": "Allò no s'ha pogut començar. Encara es pot tocar una altra fila.",
		"empty":     "El servidor no va trobar res per triar.",
		"noserver":  "vass no està configurat en aquest dispositiu."},
}

func word(lang, key string) string {
	if m, ok := words[lang]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	return words["en"][key]
}

// searchingScene is the page while the server thinks. It goes up at once,
// within the five seconds a command leaves to open the screen: a slow server
// must not cost the list its right to the screen.
func searchingScene(disp, lang string) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockColumn, Spacing: "small", Children: []addonapi.Block{
		{Type: addonapi.BlockText, ID: "note", Text: disp, Size: "title", MaxLines: 1},
		{Type: addonapi.BlockText, Text: word(lang, "searching"), Size: "small"},
	}}
}

// listScene is the list itself. The header keeps the id "note" so a refused
// tap can say so in its place: a patch needs an id that is there.
func listScene(disp string, items []vass.Item, mode string) addonapi.Block {
	rows := make([]addonapi.Block, 0, len(items))
	for i, it := range items {
		rows = append(rows, rowBlock(i, it, mode))
	}
	return addonapi.Block{Type: addonapi.BlockColumn, Spacing: "small", Children: []addonapi.Block{
		{Type: addonapi.BlockText, ID: "note", Text: disp, Size: "title", MaxLines: 1},
		{Type: addonapi.BlockList, Sections: []addonapi.Section{{Items: rows}}},
	}}
}

// plainScene is the page for a list that found nothing, or a fault worth the
// whole screen: the header says it all.
func plainScene(disp string) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockColumn, Spacing: "small", Children: []addonapi.Block{
		{Type: addonapi.BlockText, ID: "note", Text: disp, Size: "title", MaxLines: 3},
	}}
}

// homeSectionCap is how many rows a section of the home may carry: the page
// holds maxImages pictures and four sections of seven keep every one of
// them inside the cap, so no poster the home promises is left unpainted.
const homeSectionCap = 7

// homeScene is the picker's home: one scrolling list, one section per
// section of the answer, each heading wearing the add-on's own word for
// its key. The rows are the same picture-and-words rows as every other
// list — it is the tap that differs. A section the server withheld is not
// here, and the scroll runs from one heading to the next.
func homeScene(disp string, secs []vass.Section, lang string) addonapi.Block {
	list := make([]addonapi.Section, 0, len(secs))
	n := 0
	for _, s := range secs {
		rows := make([]addonapi.Block, 0, len(s.Items))
		for _, it := range s.Items {
			rows = append(rows, discRow(n, it))
			n++
		}
		list = append(list, addonapi.Section{Heading: word(lang, s.TitleKey), Items: rows})
	}
	return addonapi.Block{Type: addonapi.BlockColumn, Spacing: "small", Children: []addonapi.Block{
		{Type: addonapi.BlockText, ID: "note", Text: disp, Size: "title", MaxLines: 1},
		{Type: addonapi.BlockList, Sections: list},
	}}
}

// discRow dresses one home row: the poster by the name it will be put under
// (its place stays empty until it is), the two lines the server wrote, and
// the bar when the row carries how far it got.
func discRow(i int, it vass.DiscItem) addonapi.Block {
	lines := []addonapi.Block{
		{Type: addonapi.BlockText, Text: it.Title, Bold: true, MaxLines: 1},
		{Type: addonapi.BlockText, Text: it.Subtitle, Size: "small", MaxLines: 2},
	}
	if it.Progress != nil {
		v := *it.Progress
		lines = append(lines, addonapi.Block{Type: addonapi.BlockProgress, Value: &v})
	}
	row := addonapi.Block{Type: addonapi.BlockRow, ID: rowID(i), Spacing: "small",
		Children: []addonapi.Block{{Type: addonapi.BlockColumn, Weight: 1, Spacing: "none", Children: lines}}}
	if i < maxImages && it.Poster != "" {
		row.Name = imgName(i)
	}
	return row
}

// maxImages is how many rows of a page carry a picture: the daemon allows
// thirty-two images on a page, and a channel list of ninety would spend them
// all on the first screen. Rows past the cap are words alone — still whole,
// still tappable, just without the logo — and the poster fetch never asks
// for what the scene will not show.
const maxImages = 30

// maxRows is how many rows a list may carry: the daemon takes a scene of at
// most 64 KB and a row costs about 310 bytes, so a two-hundred-channel guide
// would be refused whole and the page would sit saying "Searching…". Rows
// past the cap are simply not shown; the voice can always ask narrower.
const maxRows = 150

// rowBlock dresses one row: the picture by the name the poster will be put
// under (its place stays empty until it is), the two lines, and the bar when
// the row has a clock to run against. The whole row is tapped as itself.
func rowBlock(i int, it vass.Item, mode string) addonapi.Block {
	size, detail := "", "small"
	if mode == modeTV || mode == modeTVNow {
		size, detail = "title", "body" // a channel list reads better big: three rows, not four
	}
	lines := []addonapi.Block{
		{Type: addonapi.BlockText, Text: titleLine(it, mode), Bold: true, MaxLines: 1, Size: size},
		{Type: addonapi.BlockText, Text: detailLine(it, mode), Size: detail, MaxLines: 2},
	}
	if frac, ok := it.Progress(); ok {
		v := frac
		lines = append(lines, addonapi.Block{Type: addonapi.BlockProgress, Value: &v})
	}
	row := addonapi.Block{Type: addonapi.BlockRow, ID: rowID(i), Spacing: "small",
		Children: []addonapi.Block{{Type: addonapi.BlockColumn, Weight: 1, Spacing: "none", Children: lines}}}
	if i < maxImages && ((it.Kind == "channel" && it.LogoID > 0) || it.Thumb != "") {
		row.Name = imgName(i)
	}
	return row
}

func titleLine(it vass.Item, mode string) string {
	switch {
	case mode == modeTVNow && it.Now != "":
		return it.Now // the answer to «what's on» is the program, not the brand
	case mode == modeTV && it.Number > 0:
		return fmt.Sprintf("%d · %s", it.Number, it.Title)
	default:
		return it.Title
	}
}

func detailLine(it vass.Item, mode string) string {
	hours := ""
	if it.NowStart > 0 && it.NowEnd > it.NowStart {
		hours = " · " + hm(it.NowStart) + "–" + hm(it.NowEnd)
	}
	switch mode {
	case modeTVNow:
		if it.Now == it.Title {
			return strings.TrimSpace(strings.TrimPrefix(hours, " · ")) // the channel's own name is not a program
		}
		return it.Title + hours
	case modeTV:
		if it.Now == it.Title {
			return strings.TrimSpace(strings.TrimPrefix(hours, " · "))
		}
		return it.Now + hours // what it is giving this minute, with its hours
	case modeCont:
		line := it.Show
		if it.Season > 0 && it.Episode > 0 {
			line = fmt.Sprintf("%s · S%02dE%02d", it.Show, it.Season, it.Episode)
		}
		if line == "" {
			line = it.Year
		}
		if frac, ok := it.Progress(); ok {
			if line != "" {
				line += " · "
			}
			line += fmt.Sprintf("%d%%", int(frac*100+0.5))
		}
		return line
	default: // a search: what each row is
		if it.Show != "" && it.Season > 0 && it.Episode > 0 {
			return fmt.Sprintf("%s · S%02dE%02d", it.Show, it.Season, it.Episode)
		}
		if it.Provider != "" {
			return it.Provider // where it can be watched: «Movistar Plus+ · Movies»
		}
		return it.Year
	}
}

func hm(epoch int64) string { return time.Unix(epoch, 0).Format("15:04") }

func rowID(i int) string   { return fmt.Sprintf("row%d", i) }
func imgName(i int) string { return fmt.Sprintf("p%d", i) }

// rowOf reads the row number back off a touch id; -1 when it is not one.
func rowOf(id string) int {
	n := 0
	if !strings.HasPrefix(id, "row") {
		return -1
	}
	for _, r := range id[3:] {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}
