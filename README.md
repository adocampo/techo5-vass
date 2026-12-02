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

**Skeleton.** The commands, the settings and the screen flow (page up on a
command, the screen lit, auto-close after 75 s of nobody, tap out) work and are
testable against the fake daemon. The vass client and the row drawing are being
ported from the firmware version.

## Developing against the fake daemon

TECHO5 ships a fake daemon that serves the add-on API without a device, with
the device's own checks and a PNG of every scene:

```sh
git clone https://github.com/HuskerMinion/techo5 /tmp/techo5
(cd /tmp/techo5/echod && go build -o /tmp/techo5-addon-fake ./cmd/techo5-addon-fake)

go build -o techo5-vasspick .
/tmp/techo5-addon-fake -manifest addon.json -png /tmp/vasspick -settings settings.json -- ./techo5-vasspick
```

(`settings.json` is a JSON object of the settings, e.g.
`{"address":"http://vass.local:8384","token":"x","player":2}`.)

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
