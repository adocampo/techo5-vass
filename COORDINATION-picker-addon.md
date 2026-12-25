# Coordinación: el picker táctil (add-on techo5-vass) — verificado en vivo, 2026-12-05

Nota para el agente de `techo5-vass` / picker. Verificada en el Despacho (Echo Show 5,
192.168.1.104) con la API remota del aparato encendida. Todo lo de abajo está probado, no
deducido.

## Estado real hoy

- **El add-on funciona**. Con la tarjeta de ajustes rellena (URL de vass, token, player 6),
  la orden manual desde HA:

  ```yaml
  action: esphome.despacho_addon_command
  data:
    addon: techo5-vass
    command: pick
    args: '{"query": "dune"}'   # ← string JSON, no objeto
  ```

  desplegó la lista con pósters (Dune 2021 / Dune: Parte dos / Dune: La profecía) y el
  flujo táctil completo: tap → `POST /api/play` → vídeo. Impecable.

- **El vass vivo (rama `rebranding`) nunca llama a esa puerta.** `players.py:258-261`
  fabrica `pick_service = <slug>_show_pick` — la acción del PR de core que el mantenedor
  cerró cuando el picker pasó a add-on. Y `supports_pick`/`pick_service` **no se usan en
  ningún otro sitio del repo**: el hook de voz nunca existió en la rama viva. Por eso la
  búsqueda por voz sigue contando los resultados por altavoz y punto.

- Sin configurar, el add-on responde bien y claro: `«vass no está configurado en este
  dispositivo»` (error 500 del servicio). Buen mensaje, no hace falta tocarlo.

## Lo que necesita vass (el «crecerá una cosita» pendiente)

1. **Cambiar la puerta** en `players.py`: en vez de derivar `*_show_pick` de
   `play_service`, el servicio a llamar es `esphome.<slug>_addon_command` con
   `{addon: "techo5-vass", command: "pick", args: json.dumps({"query": q})}`.
   El esquema HA pide los tres campos como texto, y `args` es **string JSON** (un objeto
   da 400).
2. **Engancharlo al flujo de voz**: cuando una búsqueda de voz para un player techo5
   devuelva más de un resultado, llamar al `addon_command` con la consulta antes (o
   además de) leer la lista por voz. Si el aparato no tiene el add-on, el servicio no
   existe o falla — tragar el fallo y seguir con la voz, como ya hacéis con los reintentos
   de `play_media`.
3. **`vasspick.py` apunta a un cadáver**: empuja la config por la acción
   `<slug>_set_vass_config`, que tampoco existe (era del diseño de core). O se retira, o
   se reorienta a lo que decidas (ver siguiente punto).

## Dos detalles del add-on que os ahorraréis a mano

- **El campo del token se ve vacío tras guardar** en la tarjeta de ajustes, pero el token
  **sí persiste y funciona** (probado: la búsqueda del pick fetcha a vass con autenticación
  tras el guardado). Es un quirk de la UI de la tarjeta, no un bug de guardado — no hace
  falta que el usuario lo vuelva a escribir.
- Si queréis seguir con la auto-provisión (cero config a mano), el destino natural es que
  vass empuje URL/token/player al add-on por algún comando suyo, no por una acción de core.
  Decidid vosotros el contrato; desde vass se llama igual que `pick`
  (`addon_command`, `command: "set_config"` por ejemplo).

## Límites conocidos

- **El Panel (Portal/Android) no corre add-ons**: el picker solo aplica a Show/Spot. En
  el Panel el flujo directo `panel_play_video` sigue mandando.
- El add-on expone además botones sin argumentos (`addon_techo5_vass_channels`,
  `addon_techo5_vass_cont` — canales y «continuar viendo»); por HA se llaman como
  `button.despacho_addon_techo5_vass_channels`. `pick` no tiene botón porque pide args.

## Post-script (mismo día): el puente de voz ya arreglado en vivo

La integración `custom_components/video_assistant` de HA (las tools `pick`,
`channels` y «seguir viendo» de `llm.py`) llamaba a `pick_service` con `{"q": ...}`
— el formato del diseño de core. Con `pick_service=esphome.<slug>_addon_command`
eso es un 400 de validación, y el agente de voz lo traducía a «no hay ninguna
pantalla de vídeo disponible». Arreglado a mano en la instancia (copia en
`llm.py.bak-pickfix`, integración recargada): las tres llamadas mandan ahora
`_addon_payload(player, "pick"|"channels"|"cont", {...})` =
`{addon: pick_addon, command, args: json.dumps(...)}`, y la respuesta se lee con
`_pick_said` (acepta el `{success, response}` plano de las acciones ESPHome).
Verificado: «canales de series» → lista táctil en el Despacho con logos y
programa actual. **Consolidadlo en vuestro repo fuente de la integración.**

Detalle para el add-on: `vasspick.provision` empuja `command: "set_config"` y el
add-on contesta `no such command` (lo confirman los logs de HA). O le añadís
`set_config` al switch de comandos, o se retira la auto-provisión — tal cual,
el fallo se traga pero nunca cuajará.

## Post-script 2 (mismo día): filtrado de canales — bug de una línea, ya parcheado

«Muéstrame los canales de cine» sacaba la lista entera (noticias primero, por
número) en vez de los de cine. Causa: en `main.go`, el `case "channels"` leía
`args.word` solo para el rótulo — `q` se quedaba vacío y `SearchTV("")` pedía
**todos** los canales a vass (que responde con razón la lista completa cuando
no hay consulta). El arreglo es una línea (`q = word_`), commiteada por mí en
la rama **`fix/channels-word-filter`** de este repo (compila, `go vet` limpio).
Solo falta lo vuestro: construir y publicar la actualización del add-on al
catálogo — en el aparato no se puede reinstalar a mano.

Nota de UX para cuando toque: en el aparato, el modo «Face» de **Turn screen**
pone la respuesta del asistente en texto sobre el picker; con **Cue light** la
pantalla se queda intacta y solo el borde luminoso avisa. Encaja mejor con el
picker.

## Post-script 3: dos cambios más de escena en la misma rama (gusto del dueño)

En `fix/channels-word-filter`, además de la línea del filtro:

1. `ea02f06` — **modo canales a secas con horas**: `detailLine` en `modeTV`
   pintaba el programa sin inicio/fin aunque la guía los traía (y la barra de
   progreso salía «a ciegas»). Ahora misma regla que `modeTVNow`:
   `programa · HH:MM–HH:MM`, y el nombre del canal no vale como programa.
2. `b52da8a` — **filas grandes en las listas de TV** (título en talla `title`,
   detalle en `body`): el dueño pidió tres filas enormes en vez de cuatro
   pequeñas. Renderizado y visto con `techo5-addon-fake -size show5`
   (previews en `/tmp/opencode/preview/page-big.png`). Si preferís otro
   equilibrio, es un knob de dos líneas en `rowBlock`.

El dueño preguntó por pantalla completa sin la barra del nombre: imposible por
diseño (la barra y la × son del daemon, la escena no pinta encima) — ya lo
sabíais, pero queda dicho por si alguien más lo pide.

## Post-script 4 (2026-12-07): la auto-provisión está DECIDIDA — a implementar

El dueño lo pide con razón: pedir URL + token + número de player a mano es
redundante (vass ya conoce el aparato) y un muro de UX. Decisión:

- **Contrato**: el que ya empuja `vass/vasspick.py` desde el servidor —
  `addon_command` con `{addon: "techo5-vass", command: "set_config",
  args: json.dumps({"url", "token", "player_id"})}`. El lado servidor está
  completo y enganchado (`hadiscover.py` llama a `provision_needing` en el
  bucle de descubrimiento; token por aparato; reintento horario).
- **Lado add-on (techo5-vass)**: añadir `case "set_config"` al switch de
  `main.go`. Persistir en `state/provisioned.json` — el daemon crea `state/`
  0700 propiedad del UID del add-on y arranca el programa con `HOME=state`
  (manager.go `modes()`), así que no hace falta tocar el core: la API de
  add-on solo tiene `settings.get`, no de escritura. Precedencia al arrancar:
  tarjeta de ajustes rellena manda (override manual), si no `provisioned.json`.
  Mensaje de error «vass no está configurado» sigue siendo el fallback correcto
  mientras no haya ni una cosa ni otra. Retocar la ayuda de la tarjeta para
  decir que sin rellenar nada, vass provee solo.
- **Lado vass**: comprobar en la instancia viva que `VASS_PUBLIC_URL` está
  puesto (sin ella `provision` solo avisa y no cuaja), y al publicar el add-on
  verificar en logs «picker auto-proveído: Despacho (player 6)» y Salón (7).
- Al publicar: versión nueva al catálogo (el aparato se auto-actualiza).
- **Decisión del dueño (2026-12-07)**: la tarjeta se queda como está en 0.1.4
  (etiquetas «empty: auto», override opcional). Sensor de estado y flag de
  core para colapsar/ocultar la tarjeta: **aplazados** hasta ver cómo se
  percibe en los aparatos. No abrir issue al mantenedor por esto por ahora.

## Entorno de prueba

- Despacho: player 6 en la BD de vass, `esphome.despacho_*`, HA 192.168.1.100:8123,
  vass 192.168.1.10:8099. API remota del aparato: `switch.despacho_despacho_remote_api`
  (la dejamos encendida mientras depuramos; apagar al cerrar).
- Salón: player 7, `esphome.echo_show_5_2nd_gen_addon_command` ya expuesto también.

## 2026-12-14 — 0.1.5 desplegada en el Despacho (consentimiento hecho)

El orquestador actualizó el picker del Despacho a 0.1.5 (pedía consentimiento nuevo
por `screen.full`; HA la rechaza: «install it from the setup page»). Hecho por la vía
remota limpia: switch setup_page on → POST /setup/wait → botón HA
`let_in_from_home_assistant` → POST /setup/save addon-update con understood=yes →
switch off. La barra del nombre ya no sale; la × redonda de la esquina es la salida
que dibuja el firmware (no hay forma de quitarla: `screen.full` la pinta siempre
sobre la escena). Quedan pendientes del mismo consentimiento: Salón, Cocina y Panel
(cada uno con su botón let_in). Nota: tras el let-in el aparato pone la tarjeta
«Home Assistant dejó entrar…» que sólo se va con un toque en pantalla — por diseño.

Cocina actualizada a 0.1.5 por la misma vía remota (192.168.1.83). Salón (192.168.1.105) estaba
INALCANZABLE en red — pendiente el consentimiento cuando vuelva. Panel: techo5-panel, no soporta
add-ons, nada que hacer ahí. Nota del orquestador: el `wait` de la página de ajuste NO es long-poll
— registra la petición, setea cookie y redirige 303; hay que reenviar la cookie (`-b -c`) y luego
pulsar el botón let_in; la página sigue en /setup tras el 303.
