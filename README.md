# techo5-vasspick

A [TECHO5](https://github.com/HuskerMinion/techo5) add-on that puts a
[vass](https://github.com/adocampo/video-assistant) search on the screen of a
Show, so a voice search that could be several videos is chosen with a finger:
the list goes up with its posters, a tap hands the one chosen back to vass,
and vass plays it as it always did.

It is the picker from [techo5 PR #831](https://github.com/HuskerMinion/techo5/pull/831),
reborn as an add-on on the screen API (`screen1`) after the maintainer
reasonably declined to carry 2,500 lines of it in the firmware.

## What it does

- **`pick`** — a media search goes on the screen as a list with posters; a tap
  plays the chosen one on this device.
- **`channels`** — a channel list as the guide, with what each is airing; with
  `now`, a table of what's on right now.
- **`cont`** — "continue watching", each row with a bar to where it was left;
  a tap resumes from there.

One row dresses every list: image left, name and details right, a progress bar
when there is a clock to run against. The list is the Show's: on a Dot there is
no screen, and the add-on says so rather than answering to a face that would
not change.

## Setup

The add-on's card on the setup page asks for the vass server address, its API
token, and the player number this device has on the server. All of it is
optional; without it the add-on does nothing and says so.

## Status

**The port works.** Search, the channel guide, the "what's on" table and
"continue watching" all draw as scenes, posters fill in as they arrive, and a
tap hands the chosen row back to the vass server — which plays it through the
ordinary video path, exactly as the firmware version did. That is why the
add-on asks for no `media` capability: the picker only chooses, vass still
plays, and the resume position travels in the play call as it always did.

Two honest differences from the firmware version:

- the plain channel list draws as the guide table (logo, name, what it is
  airing) rather than the logo wall: scenes have no grid block, and the
  maintainer confirmed rows are the way — the wall can come back as rows of
  logos once it is seen on real glass;
- the words are in English, Spanish and Catalan; every other screen reads
  English until the tables grow.

## Developing against the fake daemon

TECHO5 ships a fake daemon that serves the add-on API without a device, with
the device's own checks and a PNG of every scene:

```sh
git clone https://github.com/HuskerMinion/techo5 /tmp/techo5
(cd /tmp/techo5/echod && go build -o /tmp/techo5-addon-fake ./cmd/techo5-addon-fake)

go build -o techo5-vasspick .
/tmp/techo5-addon-fake -manifest addon.json -png /tmp/vasspick -settings settings.json -- ./techo5-vasspick
```

(`settings.json` is a JSON file of the settings, e.g.
`{"address":"http://127.0.0.1:8399","token":"x","player":2}`.)

`tools/stub_vass.py` answers like a vass server with canned rows and
solid-colour posters, on port 8399: run it, point the settings at it, and the
whole flow — search, posters, tap, play call — is testable without a media
server.

From its keyboard, the fake daemon sends what a device would:

```
command pick {"query":"dune"}
touch close
scene page
quit
```

The manifest is checked the way a device checks it:

```sh
(cd /tmp/techo5/echod && go run ./cmd/mkcatalog -manifest ../../techo5-vasspick/addon.json)
```

## Releasing

A tag `vX.Y.Z` builds static `arm` and `arm64` binaries, writes `SHA256SUMS`,
attests the build and publishes everything beside `addon.json` as a GitHub
release — what the [add-on catalog](https://github.com/HuskerMinion/techo5-addons)
review asks for. Listing happens through its *Submit an add-on* form.

## License

MIT, see [LICENSE](LICENSE).
