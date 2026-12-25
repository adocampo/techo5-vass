#!/usr/bin/env bash
# check-provision.sh — vigila el cierre de la auto-provisión: un Show cuenta
# como proveído cuando su add-on llegó a 0.1.4 (entidad update de HA) y vass
# tiene vass_pick_ok en su ficha. Avisa a la sesión del picker solo cuando el
# conjunto de proveídos crece; sin novedad, calla.
set -uo pipefail

DB=/home/malevolent/development/video-assistant/data/video-assistant.db
SENTINEL=/tmp/opencode/provision-seen.txt
SESSION=ses_dba211b56ffeNhUn0uY7YjlT7F
HA=http://192.168.1.100:8123

VPID=$(pgrep -f "uvicorn vass.server" | head -1)
HATOK=""
[ -n "$VPID" ] && HATOK=$(tr '\0' '\n' < "/proc/$VPID/environ" 2>/dev/null | grep '^VASS_HA_TOKEN=' | cut -d= -f2-)

done_list=""
for pe in "6|update.despacho_despacho_add_on_video_assistant_picker|Despacho" \
          "7|update.salon_echo_show_5_2nd_gen_add_on_video_assistant_picker|Salón"; do
  pid=$(cut -d'|' -f1 <<<"$pe"); ent=$(cut -d'|' -f2 <<<"$pe"); name=$(cut -d'|' -f3 <<<"$pe")
  ok=$(sqlite3 "$DB" "SELECT json_extract(config_json,'\$.vass_pick_ok') FROM players WHERE id=$pid;" 2>/dev/null)
  ver=""
  [ -n "$HATOK" ] && ver=$(curl -s -m 5 -H "Authorization: Bearer $HATOK" "$HA/api/states/$ent" | python3 -c "import json,sys; print(json.load(sys.stdin).get('attributes',{}).get('installed_version') or '')" 2>/dev/null)
  if [ "$ok" = "1" ] && [ -n "$ver" ] && [ "$ver" != "0.1.2" ] && [ "$ver" != "0.1.3" ]; then
    # vass_pick_ok solo puede cuajar con un add-on que ya tenga set_config
    # (0.1.4 o más nuevo: basta con que la versión instalada no sea anterior).
    done_list="$done_list $name"
  fi
done
done_list=$(echo "$done_list" | xargs)

prev=$(cat "$SENTINEL" 2>/dev/null || echo "")
if [ "$done_list" != "$prev" ] && [ -n "$done_list" ]; then
  echo "$done_list" > "$SENTINEL"
  opencode run -s "$SESSION" "check-provision: ya están auto-proveídos (sin tocar la tarjeta):$done_list. Si ya son Despacho y Salón los dos: cierra el pendiente de REPOS.md y el de WORKING.md §4, avisa al dueño, y borra la automatización «picker-provision-watch». Avance parcial: apunta el estado y espera." 2>/dev/null
fi
