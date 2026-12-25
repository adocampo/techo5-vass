#!/usr/bin/env bash
# preview.sh — see a scene without a device: build the add-on, run it against
# the fake daemon (the techo5 checkout beside this one) and the stub vass, and
# write a PNG of the page. Usage:
#
#   tools/preview.sh                          # the hello page
#   tools/preview.sh 'channels {"word": "cine"}'
#   tools/preview.sh 'pick {"query": "dune"}' [show5|show8|spot]
#
# The PNG lands in preview/page.png (the card beside it, page-card.png).
set -euo pipefail
cd "$(dirname "$0")/.."
TECHO5=${TECHO5:-../techo5}
FAKE=/tmp/opencode/techo5-addon-fake
SIZE=${2:-show5}
[ -x "$FAKE" ] || (cd "$TECHO5/echod" && env -u GOROOT go build -o "$FAKE" ./cmd/techo5-addon-fake)
env -u GOROOT go build -o /tmp/opencode/techo5-vass-preview .
mkdir -p preview && rm -f preview/page.png preview/page-card.png
python3 tools/stub_vass.py >/tmp/opencode/stub.log 2>&1 & STUB=$!
trap 'kill $STUB 2>/dev/null || true' EXIT
sleep 1
{ sleep 3; [ $# -gt 0 ] && echo "command $1"; sleep 6; } |
  "$FAKE" -manifest addon.json -png preview/page.png \
         -settings tools/preview-settings.json -size "$SIZE" \
         -- /tmp/opencode/techo5-vass-preview >/tmp/opencode/fake.log 2>&1
echo "→ preview/page.png"
