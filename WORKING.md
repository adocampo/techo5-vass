# Cómo trabajar en el add-on (banco de pruebas y flujo de publicación)

Nota de taller para los dos que mantenemos esto (el autor y el agente del Panel).
Mapa general de repos y carriles: `~/development/REPOS.md`.

## 1. Comprobar sin aparato — el banco de pruebas

El firmware trae un daemon falso (`techo5-addon-fake`) que habla la API real
del add-on sin dispositivo; el daemon solo concede el socket de verdad a
add-ons del catálogo firmado, así que **el catálogo no es vía de prueba, es
aduana de publicación**. Para iterar:

```bash
tools/preview.sh                              # página de saludo
tools/preview.sh 'channels {"word": "cine"}'  # lista de canales (modo TV)
tools/preview.sh 'channels {"word": "", "now": true}' show8
tools/preview.sh 'pick {"query": "dune"}'     # búsqueda con pósters
tools/preview.sh 'cont {}'                    # seguir viendo
# tamaño de pantalla: show5 (por defecto), show8, spot
```

Qué hace, en orden: compila el add-on, arranca `tools/stub_vass.py` (vass de
cartón, puerto 8399, filas y EPG inventados), lanza el daemon falso con los
ajustes de `tools/preview-settings.json`, manda el comando y escribe el PNG
en **`preview/page.png`** (y la tarjeta en `page-card.png`). Unos 10 segundos
por iteración. Requisitos: el checkout de techo5 al lado (`../techo5`, o
`TECHO5=/ruta`), Go, y Python 3.

El daemon falso también es interactivo (teclea `help` dentro): `command`,
`press`, cambiar ajustes… para probar flujos completos (tap → reproducción)
sin tocar un Show. Binarios en `/tmp/opencode/` (se reconstruyen solos).

Cosas que el banco NO cubre: el token/URL reales del aparato, la reproducción
de vídeo de verdad, y el aspecto del tema del firmware en un Show físico.
Para eso, el ciclo de catálogo (§3).

## 2. Dónde tocar qué (add-on)

- Filas, tamaños, horas, escenas → `scene.go` (knob de tamaño en `rowBlock`).
- El **home** (secciones del `GET /api/discover` del servidor: cont/nowon/
  recent/trending con rótulos i18n) → comando `home` en `main.go`
  (`discoverHome`/`discPosters`) y `homeScene` en `scene.go`. Un solo GET
  con el token del aparato; pósters lazy por sección (los absolutos, como
  TMDB, se piden SIN el token); tap `play` manda el target verbatim a
  `/api/play`, tap `search` encadena el flujo de búsqueda de siempre.
  Banco: `tools/preview.sh 'home' show5`.
- Comandos que acepta HA (`pick`, `channels`, `cont`) → `main.go`, switch de
  `command()`. `args` llega como **string JSON** desde
  `esphome.<slug>_addon_command`.
- Trato con el servidor vass (endpoints, tiempos, imágenes) → `internal/vass/`.
- El puente de voz (lo que el asistente dice/hace con estos comandos) vive en
  HA: `custom_components/video_assistant/llm.py` (fuente: repo del otro
  agente). Cambiarlo exige **reiniciar HA** (recargar la entrada no recarga
  el código Python — lo aprendimos a golpes, 2026-12-05).

## 3. Publicar una versión (el único camino al aparato)

1. Commit + tag `vX.Y.Z` en `adocampo/techo5-vass` (el tag es la versión),
   con los binarios `arm`/`arm64` colgados del release.
2. **Submission al catálogo**: abrir el formulario *Submit an add-on* en
   `HuskerMinion/techo5-addons` con la versión (el formulario pide lo de cada
   binario: url, sha256, size; `requires` y `min_techo5` salen del diff).
   **No mandar PRs que editen `catalog.json`**: el mantenedor las cierra —
   escribe él la entrada con `mkcatalog -pin`, sube el `serial` y firma; sin
   firma el aparato no la ve. (Aprendido con la 0.1.3: serial 14.)
3. Los aparatos con actualizaciones automáticas se actualizan solos; el resto,
   desde Ajustes → Complementos.

Agrupar cambios entre releases (una versión con filtro + horas + filas trajo
la 0.1.3, en vez de tres). La revisión de una actualización de un add-on ya
listado es ligera: el mantenedor mira el diff y firma.

## 4. Pendientes cruzados (borrar al cerrarse)

- **0.1.4 (`set_config`) LISTA en el catálogo** (serial 16, con firmware v1.6.67; submission [techo5-addons#25](https://github.com/HuskerMinion/techo5-addons/issues/25)). **Despacho: auto-proveído el 2026-12-10** (log «picker auto-proveído: Altavoz Despacho (player 6)», `vass_pick_ok=1`, add-on 0.1.4 instalado, tarjeta intacta) — y tras aceptar, vass dejó de empujarle (el corte por `vass_pick_ok` cuaja, que era la duda del mantenedor). De propina, **Cocina (player 9, Show 8 recién nacido) quedó proveído el 12** sin que nadie escribiera nada. Falta **Salón: sigue offline** (entidades unavailable desde el 7; vass reintenta cada hora). Vigilado por **`picker-provision-watch`** (cada 30 min; ya no exige 0.1.4 exacto, vale cualquier ≥0.1.4 por si Salón salta a 0.1.5). Cerrar cuando Salón quede proveído.
- Issues del mantenedor: **#886 y #887 shippeadas** en **v1.6.65** (show) / spot v1.4.65, 2026-12-06: nivel `page1` — `"drawer": false` + `screen.full` (× flotante sobre la escena y swipe desde arriba para salir; doc en addon-api.md §The whole screen). **Picker 0.1.5 hecho** (tag `v0.1.5`): `addon.json` declara `screen.full` + `"drawer": false` y nada de código cambia — la salida es del daemon (el add-on ya suelta keep-awake y timer al recibir `screen.state` shown false) y la línea `note` de la escena es el título desde siempre. Con la pantalla entera, el Show 8 muestra **4 filas enormes** y el Show 5 sigue a 3 (visto con el banco: `preview.sh 'channels {"word":"cine"}' show5|show8|spot`); el tamaño de fila elegido por el dueño se queda. **0.1.5 LISTA en el catálogo** (submission [techo5-addons#29](https://github.com/HuskerMinion/techo5-addons/issues/29) firmada; `maintainer-check` la vio). Queda la comprobación física: la Cocina (Show 8, v1.6.73) se auto-actualiza y pierde la barra de nombre — a ojo del dueño.
- **0.1.6 LISTA EN CATÁLOGO** (enviada 24-12 con tag `v0.1.6`; [techo5-addons#46](https://github.com/HuskerMinion/techo5-addons/issues/46) **cerrada el 24-12: serial 48**, para Shows ≥ v1.6.65 y Spot ≥ v1.4.65): el **home** — comando `home` que pinta las secciones del `GET /api/discover` del servidor (cont/tvnow/recent/trending, rótulos i18n del add-on) en una sola lista con encabezados; el tap manda el target verbatim a `/api/play` o encadena la búsqueda de siempre. Sin capacidades nuevas: la entrada del catálogo es idéntica a la 0.1.5 (solo versión y pins). Dentro también las dos sugerencias del §5 (push `set_config` que no repite escritura; `addon.json` en SHA256SUMS + attestation). Banco: `tools/preview.sh 'home' show5|show8` — secciones, barras de progreso, pósteres lazy y los dos tipos de acción verificados contra el stub. Pendiente solo el ojo del owner: que el home se vea en un aparato real (HA llama `esphome.<slug>_addon_command` con `command: home`).

## 5. Sugerencias del mantenedor — **CERRADAS las dos en 0.1.6** (24-12)

Tras validar la 0.1.4 byte a byte (serial 16, 2026-12-08), dejó dos ideas del
lado add-on. Ambas entraron en la 0.1.6 (`cc167e9` y `8e02a63`):

1. **No reescribir `provisioned.json` si el push trae los mismos valores**
   (desgaste de flash): hecho — `setConfig` compara con `p.prov` y contesta el
   ok sin tocar el disco cuando nada cambió.
2. **Meter `addon.json` en `SHA256SUMS` y en la attestation del release**:
   hecho — `release.yml` copia el manifiesto a `dist/`, lo suma con los
   binarios, lo incluye en `subject-path` de la attestation y lo publica desde
   ahí (el pin del manifiesto ya viaja en la submission #46).

## Picker en el Panel (wasm) — vía catálogo sin root; el banco dev sí (24-12)

v1.6.87 (23-dic) ya trae el host wasm + carpeta dev (PR #1058), y el Portal por USB de
malevolo (serial 821LCM03Z0801P17, Android 10) corre la app `app.techo5.panel`
0.1.501704 = build v1.6.87. El 0.1.6 **compila a wasip1 sin tocar nada**:
`GOOS=wasip1 GOARCH=wasm go build -trimpath -ldflags='-s -w'` → 13,4 MB (bajo el tope
de 32 MB; ojo, el intérprete estima ~24× el tamaño en decode — ~320 MB — contra la RAM
libre del aparato al arrancar). **Importante: el Picker en el Panel NO necesita root** —
el host wasm corre dentro de la app; la vía de producto es el catálogo (que publique
artefacto wasm y nombre la familia Panel, carril del mantenedor, aún sin rastro). Lo
único atascado es el **ensayo anticipado por carpeta dev**, que pide escribir en los
ficheros privados de la app y el Portal es producción sin root (`adbd cannot run as
root`, app no debuggable, sin ALLOW_BACKUP — ni el truco del adb restore). Alternativas
para el banco: Panel rooteado o la futura subida desde la página de setup. Cuando haya
acceso: carpeta `addons-dev/techo5-vass/` con `addon.json` + el wasm; si el picker del
catálogo está instalado en ese aparato, el id choca y gana el instalado — bastaría
rebautizar el id de la copia dev y llevarle un `provisioned.json` a mano.
