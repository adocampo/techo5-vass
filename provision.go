package main

// Auto-provisioning. vass already knows this device — it plays through it —
// so it can push its own address, a device token and the player number with
// the set_config command, and the owner never has to type the settings card.
// What vass pushes lives in provisioned.json in the add-on's state directory:
// the daemon creates that directory 0700 for the add-on's own user and
// starts the program with HOME pointing at it, so writing there needs
// nothing more. The card still wins when the owner fills it in: a
// hand-written setting is an override.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/adocampo/techo5-vass/internal/vass"
)

func provisionedPath() string {
	home := os.Getenv("HOME")
	if home == "" {
		home = "." // the real daemon always sets HOME to the state directory
	}
	return filepath.Join(home, "provisioned.json")
}

// stored is the shape provisioned.json keeps: the same keys vass sends.
type stored struct {
	URL      string `json:"url"`
	Token    string `json:"token"`
	PlayerID int    `json:"player_id"`
}

// loadProvisioned reads what vass pushed last, if anything. A file that does
// not parse or that misses a field is ignored: the card alone then decides.
func loadProvisioned() vass.Server {
	b, err := os.ReadFile(provisionedPath())
	if err != nil {
		return vass.Server{}
	}
	var v stored
	if err := json.Unmarshal(b, &v); err != nil {
		log.Printf("provisioned.json: %v: ignoring it", err)
		return vass.Server{}
	}
	s := vass.Server{
		URL:      strings.TrimRight(strings.TrimSpace(v.URL), "/"),
		Token:    strings.TrimSpace(v.Token),
		PlayerID: v.PlayerID,
	}
	if !s.Ok() {
		return vass.Server{}
	}
	return s
}

// saveProvisioned writes the pushed settings at 0600 — a token is in there —
// and atomically: a device that loses power mid-write keeps the old file.
func saveProvisioned(s vass.Server) error {
	b, err := json.Marshal(stored{URL: s.URL, Token: s.Token, PlayerID: s.PlayerID})
	if err != nil {
		return err
	}
	path := provisionedPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
