# Inventario de funciones — IFB de TallyBridge 1.5.15 (retorno Program-Minus y Cue del Director)

Inventario completo del módulo IFB de TallyBridge 1.5.15, para rehacerlo en la app nativa (SwiftUI + AVAudioEngine +
SDK de LiveKit para Swift, y después Windows). **La parte IFB de la app nativa está terminada cuando cada casilla de este
archivo está hecha y probada.** Lo que no figura acá se pierde.

## Fuentes

Leídas el 17 dic 2026. TallyBridge en el commit `860c554` (1.5.15); TallyComm en `7fd24f7`. Los `(L123)` son líneas de
estas versiones; si el md5 ya no coincide, los números pueden haberse corrido.

| Archivo | Líneas | md5 | Cómo se leyó |
|---|---|---|---|
| `TallyComm-Bridge/ifb-return.js` | 884 | `425b558c5c561006a6504902c2ecfdb9` | Entero |
| `TallyComm-Bridge/ifb-cue.js` | 186 | `f66af6e2785c088fa995e84c05003192` | Entero |
| `TallyComm-Bridge/spike/ifb-capture-spike.js` | 196 | `63183b40a3d906efc3a6bf54d74514ba` | Entero |
| `TallyComm-Bridge/bridge.js` | 2442 | `8a851728adeb70d941313aedd03fef82` | Solo lo que toca al IFB (L30-L82, L84-L120, L159-L165, L1662-L1667, L1695-L1725, L1970-L1978, L2065-L2099, L2165-L2254). El resto lo inventaría otra persona. |
| `TallyComm-Bridge/bridge-ui.html` | 1672 | `a47c8534e9f4d77cd1038f0adec77333` | Solo lo que toca al IFB (CSS L59-L60, L186-L205, L256-L296, L320-L355; textos L402-L406, L506-L562, L680-L690; puente L735-L785; estado L787-L841; pantallas L940-L976, L1351-L1411, L1573-L1577; registro L1606-L1633; carga L1661-L1671). |
| `TallyComm-Bridge/electron-main.js` | 383 | `32716436a1e06bb40bd4b2463ecf20de` | Permisos y ventana (L20-L40, L183-L260, L335-L350) |
| `TallyComm-Bridge/package.json` | 110 | `149b0f7fd1cc7c3fa0f100a77221b60c` | Entero |
| `TallyComm-Bridge/build/entitlements.mac.plist` | 38 | `a302ea1b6b2458186381e14eeba77fe9` | Entero |
| `TallyComm/index.js` (servidor) | 3933 | `53ebf90f2231c8195c877ea086dbb4d7` | Rutas y funciones del IFB (L135-L141, L1095-L1424, L2800-L2850) |
| `TallyComm/public/talent.html` | 594 | `223260d939d4608e9b3aaf02a57f744d` | Solo el filtro del retorno (L278-L290, L421-L424) |
| `TallyComm/public/director.html` | 2131 | `37569948220d1b23739d1fbff7395237` | Solo el keepalive del Cue (L1040-L1060) |
| `livekit-client` 2.15.0 (en `node_modules`) | — | — | Valores por defecto: `src/room/defaults.ts`, `DefaultReconnectPolicy.ts`, `participant/LocalParticipant.ts` L838-L1060 y L1150-L1160, `track/LocalAudioTrack.ts` L36-L46, `track/options.ts` L440-L459, `Room.ts` L965-L976 y L1164-L1167 |

- **Contexto de diseño:** `TallyComm/CLAUDE.md` §6 («IFB Program-Minus para Talent») y §14 («F1.1 — Cue privado hacia
  Talent»), y `TallyComm/docs/TALLYBRIDGE.md` (F1.2 Signal Console, API remota del IFB). Donde no coinciden con el código,
  manda el código; las diferencias van en el Anexo D.
- **Secretos:** la API key del evento (`tallyApiKey` / `ifbApiKey`, viaja en el encabezado `x-tallycomm-key`) y los tokens
  JWT de LiveKit. Acá solo se dice para qué sirven, nunca su valor.
- **Textos:** lo que ve el operador sale del diccionario de `bridge-ui.html` (`_i`, L506-L562) a través de
  `window.TallyBridgeText`, en castellano o inglés. Los textos de respaldo escritos en `ifb-return.js` e `ifb-cue.js` solo se
  ven si falta el diccionario, y varios no coinciden (IFBST-35). Acá se citan los del diccionario: castellano / inglés.
- **Lo que no existe todavía** (no cuenta como función perdida): `MONITOR IFB`, `MUTE` configurable en lugar del duck,
  mostrar cuántos Talent reciben el retorno, y un estado «reconectando» o «entrada perdida». La documentación los nombra
  como pendientes (Anexo D, D-20).

## Cómo leer las marcas

| Marca | Qué significa |
|---|---|
| `- [ ] **XX-00**` | Una función. El ID sirve para citarla (p. ej. «falta AUD-05»). |
| `- [x] **XX-00**` | Hecha en la app nativa y probada. La nota «Nativo:» al final dice cómo y cuándo. |
| `- [x]` con **No va en la app** | Se decidió no hacerla en la app: la nota dice por qué y qué la reemplaza. |
| **Parche web** | Existe por una limitación de Electron o Chromium. La app nativa probablemente no necesita el *mecanismo*, pero sí la **función que ve el operador**, que el ítem nombra. |
| **Parcialmente parche web** | El mecanismo es de navegador, pero el problema de fondo sigue existiendo fuera de él. |
| **Posible bug** / **Duda** | El código hace algo raro o que no pude confirmar leyendo. Hay que decidir si se replica. Detalle en el Anexo D. |

## Resumen

| Sección | Prefijo | Ítems |
|---|---|---|
| 1. Retorno Program-Minus | IFB | 40 |
| 2. Audio (parámetros) | AUD | 11 |
| 3. Cue del Director | CUE | 19 |
| 4. Tokens, credenciales y servidor | TOK | 14 |
| 5. Estados y mensajes | IFBST | 36 |
| 6. Prueba de captura (spike) | SPK | 2 |
| **Funciones** | | **122** |
| Anexo A · Cadena de audio (diagrama) | — | — |
| Anexo B · Tiempos y números | — | 46 filas |
| Anexo C · Web Audio → AVAudioEngine + LiveKit Swift | C | 18 |
| Anexo D · Posibles bugs y dudas | D | 28 |

---

## 1. Retorno Program-Minus (IFB)

### 1.1 Lugar en la app y tarjeta

- [x] **IFB-01 · Módulo opcional e independiente del tally.** Vive en la ventana (no en el proceso de fondo) porque es lo único que puede abrir la entrada de audio elegida. Nunca arranca solo y solo se conecta a la sala aislada del IFB que entrega TallyComm; nunca a la sala de cámaras y crew. Se muestra y funciona igual sin switcher, con switcher conectado o con el switcher caído. (ifb-return.js L1-L9; bridge-ui.html L957-L967, L1398, L1411) **Nativo (17 dic 2026):** columna «IFB TALENT» propia; probado publicando sin ninguna switcher conectada.
- [ ] **IFB-02 · Desconectar el switcher no corta el IFB.** El botón de desconectar del tally solo llama a `/api/disconnect`; el retorno sigue publicando. Conectar un switcher reemplaza toda la configuración del tally pero conserva la sala y la key del IFB (antes las borraba del disco en cada conexión). (bridge-ui.html L1573-L1577; bridge.js L2094-L2097)
- [ ] **IFB-03 · Panel «IFB PARA TALENT» en la consola.** Columna derecha de la consola de dos rutas (el tally a la izquierda), con cabecera «IFB PARA TALENT» y etiqueta «AUDIO DE PROGRAMA + CUE», escritas fijas en castellano (no se traducen). Borde y fondo azulados. Adentro va la tarjeta del módulo. Está en la pantalla de conexión y en la de conectado. (bridge-ui.html L59-L60, L957-L960, L1398)
- [ ] **IFB-04 · Tarjeta del módulo.** De arriba abajo: subtítulo «RUTA DE AUDIO PARA TALENT» / «AUDIO ROUTE FOR TALENT» (azul), título «IFB PARA TALENT» / «IFB FOR TALENT», chip de la ruta a la derecha (IFB-05), nota (IFB-06), línea del Cue con su estado y el medidor «CUE RX» (IFBST-24, AUD-08), selector «ENTRADA DE PROGRAMA» / «PROGRAM AUDIO INPUT» con «ACTUALIZAR ENTRADAS» debajo, medidor «AUDIO DE PROGRAMA» / «PROGRAM AUDIO» (AUD-07), tres botones («INICIAR RUTA IFB» ancho, «ACTUALIZAR TALENT», «DETENER RUTA») y la línea de estado (IFBST-01). (ifb-return.js L110-L144; bridge-ui.html L259-L296, L506-L529)
- [ ] **IFB-05 · Chip de la ruta.** «RUTA ACTIVA» / «ROUTE ACTIVE» en verde mientras publica; «RUTA DETENIDA» / «ROUTE STOPPED» en gris; el mismo «RUTA DETENIDA» pero en rojo si el último estado fue un error. No tiene color para «conectando». (ifb-return.js L119-L120, L152-L156; bridge-ui.html L266-L268, L524-L525)
- [ ] **IFB-06 · Nota.** «Envía el audio de programa seleccionado a Talent. El Cue del Director entra de forma privada sobre la misma ruta.» / «Sends the selected program audio to Talent. The Director Cue enters privately over the same route.» Se oculta si la ventana mide 700 px de alto o menos. (ifb-return.js L122; bridge-ui.html L509, L334-L349)
- [ ] **IFB-07 · Montar sin borrar lo que eligió el operador.** La pantalla llama a `mount()` en cada dibujo (cada estado que manda el Bridge, cada cambio de idioma y al cargar). Si la tarjeta ya existe no se vuelve a dibujar, así no se pierden el foco ni la entrada elegida; si la pantalla creó un hueco nuevo, se dibuja con el estado actual (con la ruta activa, el selector muestra solo la entrada en uso). Después pinta estado y botones y, si la ruta no corre y el selector está vacío, busca entradas. (ifb-return.js L816-L868; bridge-ui.html L967, L1411, L1665-L1667) **Posible bug** (D-10).
- [ ] **IFB-08 · Tarjeta adaptable.** Hasta 900 px de ancho: botones en dos columnas e «INICIAR» a todo el ancho. Hasta 700 px de ancho: selector y medidor uno debajo del otro, y la línea del Cue también. Hasta 700 px de alto: sin la nota y con menos espacio entre partes. (bridge-ui.html L320-L355)

### 1.2 Entrada de audio

- [x] **IFB-09 · Lista de entradas.** Todas las entradas de audio del sistema (`kind === 'audioinput'`), en el orden en que las da el sistema, con su nombre o «Entrada de audio N» / «Audio input N» (N desde 1) si el nombre viene vacío. Chromium agrega las entradas virtuales «Predeterminado» (`default`) y, en Windows, «Comunicaciones». Queda elegida la que ya estaba elegida (por id) o, si no había ninguna, la primera de la lista. (ifb-return.js L203-L277, L255-L263; bridge-ui.html L543) **Nativo (17 dic 2026):** menú «Entradas de audio de esta Mac» (CoreAudio): interfaces de más de 2 canales de a pares, virtuales y micrófonos personales marcados.
- [x] **IFB-10 · Cómo se recuerda la entrada.** Solo en memoria mientras la app está abierta (id y nombre). Sobrevive a los redibujos de la tarjeta y a nuevas búsquedas porque se busca por id. No se guarda en disco: al volver a abrir la app queda elegida la primera de la lista. (ifb-return.js L5-L6, L54-L55, L259-L263, L669-L672, L843-L846) **Duda** (D-16). **Nativo (17 dic 2026):** se recuerda por UID del dispositivo y par de canales (D-16); al reabrir la app volvió a usar la misma.
- [x] **IFB-11 · Elegir otra entrada.** Guarda id y nombre; si el estado era un error, vuelve a «LISTO PARA INICIAR RUTA IFB». El selector queda bloqueado mientras la ruta arranca o corre. (ifb-return.js L843-L853, L126, L186) **Nativo (17 dic 2026):** elegir en el menú; con la ruta activa reabre la captura sin cortar la sala.
- [ ] **IFB-12 · La entrada en uso no desaparece al redibujar.** Si la tarjeta se redibuja mientras la ruta arranca o corre y el selector quedó vacío, agrega la entrada en uso (o «Entrada de audio seleccionada» / «Selected audio input» si no tiene nombre) y la deja elegida, para que no parezca que la ruta perdió su entrada. (ifb-return.js L127, L166-L176)
- [ ] **IFB-13 · Botón «ACTUALIZAR ENTRADAS» / «REFRESH INPUTS».** Vuelve a buscar entradas y, si la lista viene vacía, vuelve a pedir acceso aunque ya se haya pedido. Bloqueado mientras la ruta arranca o corre y mientras ya está buscando. Se ve como un texto chico gris que se pone azul al pasar el mouse. (ifb-return.js L129, L187, L861-L864; bridge-ui.html L278-L280)
- [ ] **IFB-14 · Búsqueda automática de entradas.** Al montar con el selector vacío; cuando el sistema avisa que cambió un dispositivo (`devicechange`), solo si la ruta no corre ni arranca; después de detener, de un arranque fallido y de perder la conexión. Con la ruta activa no mira los cambios de dispositivos. (ifb-return.js L646, L662, L731, L828, L867, L872-L876)
- [ ] **IFB-15 · Pedir acceso cuando la lista viene vacía.** Si no hay entradas y es el primer intento (o se apretó «ACTUALIZAR ENTRADAS»): estado «SOLICITANDO ACCESO A ENTRADAS…» en amarillo, abre un instante el micrófono (`getUserMedia({audio:true, video:false})`), lo cierra enseguida sin transmitir nada y vuelve a buscar. Si falla, guarda el error para mostrarlo. **Parche web** (Electron no entrega la lista hasta que hay permiso); la función que queda es: si no hay permiso, pedirlo y decir por qué no hay lista. (ifb-return.js L190-L201, L219-L236)
- [ ] **IFB-16 · Sin entradas.** El selector muestra «No hay entradas de audio disponibles» / «No audio inputs available» (sin valor, así «INICIAR» queda bloqueado) y el estado pasa a error con el motivo del permiso (p. ej. «PERMISO DE ENTRADA DENEGADO») o, si no hubo error, «SIN ENTRADA DE AUDIO» / «NO AUDIO INPUT». (ifb-return.js L244-L253)
- [ ] **IFB-17 · No se pudo leer la lista.** Error «NO SE PUDIERON LEER LAS ENTRADAS DE AUDIO» / «COULD NOT READ AUDIO INPUTS». Si el sistema no ofrece la función de dispositivos: «ESTA VERSIÓN NO ADMITE ENTRADAS DE AUDIO» / «THIS VERSION DOES NOT SUPPORT AUDIO INPUTS». (ifb-return.js L191-L195, L206-L212, L269-L271)
- [ ] **IFB-18 · Permiso de micrófono de macOS.** Antes de abrir la ventana, si el permiso todavía no se decidió, la app lo pide (`askForMediaAccess('microphone')`); si ya estaba dado, lo usa sin preguntar; si se negó, el error aparece en la tarjeta al buscar entradas o al iniciar (la app no insiste). Texto del permiso en Info.plist: «TallyBridge uses the selected console audio input to send Program-Minus only to authorized on-camera talent.» Necesita la entitlement `com.apple.security.device.audio-input` del runtime endurecido. (electron-main.js L25-L40, L345; package.json L56; build/entitlements.mac.plist L33-L36)
- [ ] **IFB-19 · Permiso solo para audio y solo para la propia página.** La ventana solo concede «media» de audio a `http://127.0.0.1:<puerto>`; niega video y cualquier otro origen. **Parche web**; en nativo equivale a pedir solo el micrófono. (electron-main.js L202-L223)

### 1.3 Arrancar la ruta

- [x] **IFB-20 · Botón «INICIAR RUTA IFB» / «START IFB ROUTE».** Habilitado solo si la ruta no corre ni arranca, hay una entrada elegida con id y hay sala y API key. Mientras arranca dice «PREPARANDO RUTA…» / «PREPARING ROUTE…». (ifb-return.js L136, L177-L180, L858) **Posible bug** (D-12). **Nativo (17 dic 2026):** «Iniciar IFB»; deshabilitado sin evento o sin entrada.
- [ ] **IFB-21 · Validaciones al iniciar**, en este orden y sin tocar la red: sin entrada → «ELEGÍ UNA ENTRADA DE CONSOLA»; sin sala → «Ingresá la sala de TallyComm para el retorno IFB»; sin API key → «Ingresá la API key del evento para el retorno IFB»; sin el SDK de LiveKit → «EL MÓDULO DE RETORNO NO ESTÁ DISPONIBLE». Todas en rojo (IFBST-07 a IFBST-10). (ifb-return.js L666-L706) **Nativo (17 dic 2026):** cambia (D-29, decidido por Javier): sin entrada, el IFB arranca con solo el Cue del Director.
- [x] **IFB-22 · Orden del arranque.** (1) guarda sala y key sin esperar la respuesta (si falla, sigue igual; TOK-02); (2) crea el motor de audio dentro del clic (AUD-01); (3) «VALIDANDO RETORNO IFB…»; (4) pide el token (TOK-04); (5) «CONECTANDO RETORNO IFB…» y se conecta a la sala; (6) fija quién puede escuchar, antes de que exista la pista (IFB-24); (7) «ABRIENDO ENTRADA DE PROGRAMA…» y abre la entrada; (8) arma la cadena; (9) publica; (10) marca la ruta activa, mezcla el Cue si ya había uno (CUE-16), «RUTA IFB ACTIVA PARA TALENT AUTORIZADO» y arranca el medidor; (11) vuelve a leer la lista de dispositivos para tener los nombres (no cambia la elegida). (ifb-return.js L695-L810) **Nativo (17 dic 2026):** permiso de micrófono → token → render manual de LiveKit → sala → permisos → entrada → publicar.
- [x] **IFB-23 · Sala LiveKit del retorno.** `Room({adaptiveStream:false, dynacast:false})` y `connect(livekitUrl, token, {autoSubscribe:false})`. La sala la fija el token (`<sala>-ifb-return`). Lo demás queda con los valores de LiveKit 2.15: despublicar detiene la pista, se desconecta al cerrar la página, política de reconexión por defecto (IFB-36), un reintento al conectar y 15 s de espera para la señalización y el enlace. (ifb-return.js L719, L734; livekit-client src/room/defaults.ts L38-L52) **Nativo (17 dic 2026):** SDK de LiveKit para Swift 2.21.0, `autoSubscribe:false`, sin adaptiveStream ni dynacast.
- [x] **IFB-24 · Solo Talent autorizado puede suscribirse.** Apenas conecta: `setTrackSubscriptionPermissions(false, [{participantIdentity: <cada identity Talent del token>, allowAll: true}])`. Cualquier otro participante (cámaras, crew, otro Bridge) queda negado. Se aplica antes de publicar, para que no haya ni un instante abierto. (ifb-return.js L736-L742) **Nativo (17 dic 2026):** permisos por SID con la lista `talentIdentities`; probado: `intruso-crew` con token válido recibió «permiso de suscripción: false».
- [ ] **IFB-25 · Abrir la entrada.** `getUserMedia` con `deviceId: {exact: <id>}`, `echoCancellation: false`, `noiseSuppression: false`, `autoGainControl: false`, `channelCount: {ideal: 2}` y `video: false`. Toma la primera pista de audio (si no hay: «No audio track from selected input») y la habilita. Los errores del sistema están en IFBST-21. (ifb-return.js L746-L762)
- [x] **IFB-26 · Cadena de audio.** Entrada → ganancia de programa → limitador → salida procesada; lo que se publica es la salida procesada (detalle en AUD y en el Anexo A). Errores: «Audio context unavailable» si no hay motor de audio y «No processed audio track» si la salida no da pista. (ifb-return.js L763-L784) **Nativo (17 dic 2026):** captura AUHAL a la frecuencia del aparato, buffer entre relojes a 48 kHz, mezcla y limitador en Swift (IFBDSP). Medido: −20 dBFS de entrada llegan al Talent a −19,3 (el +0,68 dB del limitador, igual que Chromium).
- [x] **IFB-27 · Pista publicada.** `new LocalAudioTrack(pistaProcesada, {deviceId:{exact:<id>}})`: para LiveKit es una pista entregada por la app, así que no la reinicia por su cuenta. Se fuerza `enabled = true` y `unmute()`, porque algunas rutas de macOS llegan en silencio hasta que alguien las habilita (una ruta IFB publicada pero muda). (ifb-return.js L785-L791; livekit-client src/room/track/LocalAudioTrack.ts L36-L46) **Nativo (17 dic 2026):** `ifb-program-minus` con identidad `tallybridge-ifb-return` (lista de participantes del LiveKit local).
- [x] **IFB-28 · Publicación.** `publishTrack(pista, {name: 'ifb-program-minus' (viene del token), source: Microphone})`. Lo demás queda con los valores de LiveKit 2.15: Opus, `audioPreset music` = 48 kbps como máximo, prioridad alta, y DTX y RED prendidos, salvo que LiveKit vea la pista como estéreo (`getSettings().channelCount === 2`): entonces la marca estéreo y apaga DTX y RED. Sin cifrado de extremo a extremo. (ifb-return.js L795-L798; livekit-client src/room/defaults.ts L12-L23, src/room/participant/LocalParticipant.ts L843-L870, L1018-L1052, L1155-L1157) **Duda** (D-13). **Nativo (17 dic 2026):** Opus 48 kbps mono, DTX y RED como en la 1.5 (D-13 sigue abierta).
- [ ] **IFB-29 · Intento de detectar que se cortó la entrada.** Pone `onended` en la pista publicada para detener con el motivo `input-ended` («RETORNO DETENIDO»). (ifb-return.js L792-L794) **Posible bug** (D-01): la pista publicada es la procesada y no termina cuando se desenchufa la entrada.

### 1.4 Con la ruta activa

- [ ] **IFB-30 · Botón «ACTUALIZAR TALENT» / «REFRESH TALENT».** Solo con la ruta activa. Estado «ACTUALIZANDO…» / «UPDATING…» en amarillo (el botón dice lo mismo). Pide un token nuevo, que esta vez puede traer la lista vacía. Si el token apunta a otro servidor, sala, identity o pista, o la ruta cambió mientras esperaba, no toca nada y avisa «NO SE ACTUALIZARON LOS DESTINATARIOS; RETORNO ACTIVO». Si coincide, vuelve a fijar quién puede escuchar con la lista nueva, guarda el token nuevo y avisa «DESTINATARIOS TALENT ACTUALIZADOS». Si el pedido falla: el mismo aviso de no actualizado y la ruta sigue. Nunca cambia de sala en medio de un show: para eso hay que detener e iniciar. (ifb-return.js L137, L183-L185, L567-L607, L859)
- [ ] **IFB-31 · Lista de Talent fija.** Quién puede escuchar se decide al iniciar (o en el último «ACTUALIZAR TALENT»). Un Talent agregado o renombrado después no oye nada hasta que el operador aprieta el botón; uno quitado sigue pudiendo escuchar hasta entonces. (ifb-return.js L589-L593, L738-L742; index.js L1277-L1279) **Duda** (D-19).
- [ ] **IFB-32 · Pausa del evento.** El retorno sigue publicando; el servidor solo suelta el Cue (CUE-14). La tarjeta no muestra nada. (index.js L2836-L2845) **Duda** (D-18).
- [x] **IFB-33 · Fin del evento.** El servidor borra la sala `<sala>-ifb-return`; el Bridge lo vive como una desconexión cualquiera: «SE PERDIÓ LA CONEXIÓN DEL RETORNO» (IFB-36). (index.js L1164-L1178, L2805-L2822) **Posible bug** (D-18). **Nativo (17 dic 2026):** al borrar TallyComm la sala (`roomDeleted`) aparece «El evento terminó y TallyComm cerró el retorno.» y no reintenta (D-18).

### 1.5 Detener, fallar y reconectar

- [x] **IFB-34 · Botón «DETENER RUTA» / «STOP ROUTE».** Solo con la ruta activa. Libera todo (IFB-35), pone «RETORNO DETENIDO» / «RETURN STOPPED» en gris y vuelve a buscar entradas, así el selector queda listo enseguida. (ifb-return.js L138, L181, L630-L648, L860) **Posible bug** (D-07). **Nativo (17 dic 2026):** «Detener IFB»: sale de la sala al instante y el arranque solo no lo vuelve a encender.
- [x] **IFB-35 · Liberación ordenada.** Primero marca todo como apagado (sala, pista, token, «corriendo», «actualizando»); después despublica la pista, la detiene, desarma la cadena (incluye sacar el Cue, CUE-17, y volver la ganancia sin duck), detiene la entrada, desarma el medidor, cierra el motor de audio y se desconecta de la sala. Cada paso ignora sus propios errores para que el siguiente se haga igual. (ifb-return.js L279-L332, L609-L628) **Nativo (17 dic 2026):** apagado primero en pantalla, después Cue, sala y entrada; el medidor de la entrada sigue vivo.
- [x] **IFB-36 · Se perdió la conexión.** Si la sala se desconecta sin que el operador detenga: libera todo, error «SE PERDIÓ LA CONEXIÓN DEL RETORNO» / «RETURN CONNECTION LOST» y vuelve a buscar entradas. No reintenta solo: hay que volver a iniciar. Antes de eso LiveKit intenta reconectar por su cuenta (esperas de 0; 0,3; 1,2; 2,7; 4,8 s y cinco de 7 s, más hasta 1 s al azar desde el tercer intento: unos 44 a 52 s en total) y mientras tanto la tarjeta sigue diciendo «RUTA IFB ACTIVA…». (ifb-return.js L721-L733; livekit-client src/room/DefaultReconnectPolicy.ts) **Duda** (D-17). **Nativo (17 dic 2026):** cambia (D-17, decidido): «RECONECTANDO» mientras LiveKit reconecta; si la sala se cae, franja con la hora y reintento cada 5 s hasta conectar o «Detener IFB». Probado con 20 s de LiveKit caído: volvió solo en 1 s.
- [x] **IFB-37 · Falla al iniciar.** Cualquier error del arranque libera todo, deja la ruta apagada con el error en rojo (IFBST-21 a IFBST-23) y vuelve a buscar entradas, para reintentar sin cerrar la app ni volver a elegir. (ifb-return.js L650-L664, L811-L813) **Nativo (17 dic 2026):** error que necesita a una persona (key, cuenta, permiso, entrada): franja naranja con el motivo y no insiste; red o servidor: reintenta.
- [x] **IFB-38 · Al cerrar la página o salir de la app.** `beforeunload` y `pagehide` detienen la ruta (motivo `page-unload`); LiveKit además se desconecta solo en esos casos y cuando Chromium congela la página (`freeze`). En Mac, cerrar la ventana solo la oculta (la app sigue en la barra de menú) y la ruta sigue publicando. (ifb-return.js L870-L871; electron-main.js L253-L258; livekit-client src/room/Room.ts L969-L976) **Posible bug** (D-02, D-22). **Nativo (17 dic 2026):** ⌘Q con el IFB al aire despublica y sale de las dos salas antes de cerrar (máximo 2 s; medido 0,2 s).
- [ ] **IFB-39 · Protección contra doble acción.** Las marcas «arrancando», «corriendo», «deteniendo», «actualizando» y «buscando entradas» hacen que un segundo clic (o un listener repetido) no haga nada. Detener no hace nada si no hay nada que detener. (ifb-return.js L205, L568, L631-L633, L667)
- [ ] **IFB-40 · Interfaz del módulo para el resto de la app.** `TallyBridgeIfbReturn = {mount(), stop(motivo), setCueTrack(pista) → bool (CUE-16), isRunning()}`. Motivos de `stop`: `manual`, `input-ended`, `page-unload` y `bridge-disconnected`; este último nadie lo usa y daría «RETORNO DETENIDO AL DESCONECTAR TALLYBRIDGE». (ifb-return.js L630-L639, L878-L883)

## 2. Audio (AUD)

- [x] **AUD-01 · Motor de audio.** Un `AudioContext` por arranque de la ruta, a la frecuencia por defecto (la de la salida de audio del sistema: 44,1 o 48 kHz). Se crea dentro del clic de «INICIAR» (si se crea después de esperar al servidor, Chromium lo deja suspendido y el medidor queda plano) y se reanuda dos veces. La entrada, el Cue y los dos medidores usan ese mismo motor. Se cierra al detener. (ifb-return.js L294-L297, L502-L506, L528-L537, L699, L763-L765) **Parcialmente parche web.** **Nativo (17 dic 2026):** AVAudioEngine de LiveKit en render manual con un `AVAudioSourceNode` propio a 48 kHz.
- [x] **AUD-02 · Ganancia de programa a 1,0 (0 dB).** La consola manda el nivel del Program-Minus; Talent ajusta con el volumen de su teléfono. Antes había +12 dB fijos, quitados en la 1.5.14 porque sonaba demasiado fuerte para todos los Talent. Vuelve a 1,0 en cada arranque. (ifb-return.js L40-L43, L767-L769) **Nativo (17 dic 2026):** ganancia 1,0 (medido arriba, IFB-26).
- [x] **AUD-03 · Limitador.** `DynamicsCompressorNode` con umbral −3 dB, rodilla 6 dB, relación 12:1, ataque 0,003 s y liberación 0,25 s. Va después de la ganancia de programa y de la suma del Cue, y antes de publicar, así el medidor muestra lo que recibe Talent. En Chromium además trae 6 ms de anticipación, una compensación automática de unos +0,68 dB sobre todo el audio y una liberación que cambia según el material (Anexo C, C-06). (ifb-return.js L770-L781) **Nativo (17 dic 2026):** port del DynamicsCompressorKernel de Chromium con sus pruebas (curva estática, makeup 0,68 dB, retardo de 6 ms).
- [x] **AUD-04 · Suma del Cue.** El Cue pasa por su propia ganancia de 1,0 (0 dB) y entra a la misma entrada del limitador que el programa. No hay otra mezcla ni otra pista: Talent recibe una sola. (ifb-return.js L447-L456) **Nativo (17 dic 2026):** Cue sumado antes del limitador. Medido: Cue a −23 dBFS RMS con el programa bajado da −21,8 en el Talent, lo esperado.
- [x] **AUD-05 · Duck de −12 dB.** Cuando el detector oye al Director, la ganancia de programa va a 1,0 × 0,2511886432 (−12 dB) con `setTargetAtTime` y constante de tiempo de 0,018 s (llega al 95 % en unos 54 ms); cuando deja de oírlo, vuelve a 1,0 con constante de 0,075 s (95 % en unos 225 ms). Si la rampa falla, cambia el valor de golpe. Al sacar el Cue o al detener vuelve sin duck. (ifb-return.js L334-L340, L369, L460) **Nativo (17 dic 2026):** −12 dB con τ 18 ms al bajar y 75 ms al subir; medido en el Talent: −31,3 mientras baja y vuelta a −19,4 en ~400 ms.
- [x] **AUD-06 · Detector de voz del Cue.** En cada cuadro de pantalla (`requestAnimationFrame`) toma los últimos 512 samples del Cue (después de su ganancia, antes de la suma) y calcula el RMS. Hay voz si el RMS es ≥ 0,0063 (unos −44 dBFS). Con 2 cuadros seguidos con voz se activa (unos 33 ms a 60 Hz); con 15 cuadros seguidos sin voz se apaga (unos 250 ms a 60 Hz), para no cortar finales de palabra. Un cuadro con voz pone en cero la cuenta de silencio y uno sin voz la de voz. Activo = duck + «DIRECTOR HABLANDO · AUDIO DE PROGRAMA ATENUADO»; apagado = sin duck + «CUE CONECTADO · ESPERANDO AUDIO». Motivo: que el Director publique no prueba que haya audio (las apps nativas publican pistas en silencio), y así se nota un micrófono del Director mudo. (ifb-return.js L372-L417) **Posible bug** (D-02). **Nativo (17 dic 2026):** RMS ≥ 0,0063, 30 ms para entrar y 250 ms para salir; medido igual en el Talent.
- [x] **AUD-07 · Medidor «AUDIO DE PROGRAMA» / «PROGRAM AUDIO».** Mide la pista publicada (programa + Cue, con duck y después del limitador), o sea lo que recibe Talent. Analizador de 1024 samples (`smoothingTimeConstant` 0,2, que no cambia esta lectura). En cada cuadro de pantalla: RMS de los 1024 samples y porcentaje = mín(100, redondeo(RMS × 320)) (100 % desde RMS 0,3125, unos −10 dBFS; 1 % desde unos −56 dBFS). Es lineal, no en dB. Barra verde a amarillo (transición de 80 ms) y número «N%». Para que Chromium no apague el analizador, cuelga de una salida con ganancia 0 (no suena). Si el medidor falla, la ruta publica igual. Vuelve a 0 % al detener. (ifb-return.js L131-L134, L298-L301, L476-L526; bridge-ui.html L281-L285) **Duda** (D-21). **Nativo (17 dic 2026):** medidor «Programa» en dBFS con pico sostenido; con el duck muestra el nivel sin bajar en claro y «bajado 12 dB».
- [x] **AUD-08 · Medidor «CUE RX».** La misma fórmula sobre 512 samples del Cue después de su ganancia (antes del duck y del limitador). Barra azul a celeste y número «N%». Vuelve a 0 % al sacar el Cue. (ifb-return.js L123, L365-L368, L384-L401; bridge-ui.html L271) **Nativo (17 dic 2026):** medidor «Cue del director» con «Javier hablando −23 dBFS», «Javier conectado» o «en espera».
- [x] **AUD-09 · Nada suena en la Mac.** El Cue se reproduce en un elemento de audio silenciado (volumen 0) y su analizador cuelga de una salida con ganancia 0; el programa tampoco se escucha en la Mac. No hay escucha local de la mezcla (`MONITOR IFB` sigue pendiente). (ifb-return.js L433-L436, L451-L459, L512-L518) **Nativo (17 dic 2026):** render manual: LiveKit no abre micrófono ni parlantes de la Mac. «Escuchar» es un monitor aparte, a pedido.
- [x] **AUD-10 · Canales.** Pide 2 canales («ideal»). Si la entrada es mono, el motor la pone igual en los dos lados; el Cue (mono) también se suma en los dos lados. La salida procesada tiene 2 canales. Que Talent reciba estéreo o mono depende de IFB-28. (ifb-return.js L755, L778) **Duda** (D-13, D-14). **Nativo (17 dic 2026):** un par estéreo se suma a mono como (L+R)/2; probado con ZoomAudioDevice (2 canales).
- [ ] **AUD-11 · Lectura de samples de respaldo.** Si el motor no da lecturas en coma flotante, usa bytes convertidos con (b − 128) / 128. **Parche web.** (ifb-return.js L387-L393, L479-L485)

## 3. Cue del Director (CUE)

- [x] **CUE-01 · Receptor privado del Cue.** Nunca hace sonar el Cue en la Mac ni entra a la sala de cámaras y crew. Solo acepta la identity que elige el lease del servidor y pasa esa única pista a la mezcla del IFB. Arranca al cargar la página, esté o no iniciada la ruta IFB. (ifb-cue.js L1-L7, L169-L172; bridge-ui.html L1668) **Posible bug** (D-03). **Nativo (17 dic 2026):** `CueLink`: sala `<sala>-ifb-cue`, solo suscribe, nunca publica.
- [ ] **CUE-02 · Necesita el evento configurado.** Mira sala y key en los campos de la pantalla o en lo guardado. Si falta algo: «CONFIGURÁ EL EVENTO PARA CUE» / «CONFIGURE THE EVENT FOR CUE» y vuelve a probar en 5 s, sin fin. Si falta el SDK de LiveKit: «MÓDULO CUE NO DISPONIBLE» / «CUE MODULE UNAVAILABLE» y no reintenta. (ifb-cue.js L38-L43, L128-L129)
- [x] **CUE-03 · Conectarse a la sala del Cue.** «CONECTANDO CUE DEL DIRECTOR…»; pide el token al Bridge (`POST /api/ifb/cue-token`, cuerpo `{}`, TOK-07) y exige `token` y `livekitUrl` de texto, identity `tallybridge-ifb-cue` y pista `ifb-director-cue` (si no: «Invalid cue authorization», que termina en CUE-04). `Room({adaptiveStream:false, dynacast:false})` y `connect(..., {autoSubscribe:false})`. Si lo detuvieron mientras conectaba, se desconecta y no sigue. Al conectar: empieza sin Director elegido, aplica el lease que vino con el token (CUE-07), ajusta suscripciones y arranca el sondeo. (ifb-cue.js L126-L159) **Nativo (17 dic 2026):** se conecta solo con la ruta activa (D-03).
- [ ] **CUE-04 · Falla al conectar.** Se desconecta, saca el Cue de la mezcla, muestra «CUE NO DISPONIBLE» / «CUE UNAVAILABLE» y reintenta en 5 s. No dice el motivo (key mala, evento sin iniciar, red). (ifb-cue.js L44-L53, L119-L125, L160-L167) **Posible bug** (D-24).
- [x] **CUE-05 · Sondeo del lease.** Cada 1000 ms, y una vez apenas conecta: `POST /api/ifb/cue-state` (TOK-07, TOK-09). Solo con la sala conectada y sin estar deteniendo. No espera a que termine el pedido anterior. (ifb-cue.js L102-L118) **Posible bug** (D-04). **Nativo (17 dic 2026):** sondeo del lease cada 1 s, de a un pedido.
- [ ] **CUE-06 · Sondeo fallido.** Saca cualquier Cue de la mezcla (el programa vuelve sin duck; el Program-Minus sigue igual) y muestra «CUE NO DISPONIBLE»; sigue sondeando y vuelve solo a «LISTO PARA CUE DEL DIRECTOR» con el primer sondeo bueno sin Director. (ifb-cue.js L89-L94, L106-L112)
- [x] **CUE-07 · Aplicar el lease.** Director elegido = `identity` si `active` es verdadero y la identity es texto; si no, ninguno. Si no cambió: solo corrige el texto a «LISTO PARA CUE DEL DIRECTOR» cuando no hay Director. Si cambió: saca la pista anterior, ajusta suscripciones y muestra «DIRECTOR CONECTANDO…» / «DIRECTOR CONNECTING…» si hay Director, o «LISTO PARA CUE DEL DIRECTOR» / «READY FOR DIRECTOR CUE» si no. (ifb-cue.js L89-L101) **Nativo (17 dic 2026):** suscribe solo la pista del Director que tiene el lease; al quitar el lease vuelve a «en espera».
- [ ] **CUE-08 · Filtro de quién puede mandar Cue.** Una publicación vale solo si es de la identity del lease, se llama como la pista del token (`ifb-director-cue`) y es de audio. El Bridge se suscribe solo a esa y se desuscribe de todas las demás publicaciones de la sala. Lo recalcula al conectar, al cambiar el lease y cada vez que alguien publica. (ifb-cue.js L54-L59, L80-L88, L139)
- [x] **CUE-09 · Llegó la pista del Director.** Vuelve a revisar el filtro y que sea audio, y se la pasa a la ruta IFB (CUE-16). Si la ruta la mezcló: «CUE CONECTADO · ESPERANDO AUDIO»; si la ruta no está iniciada: «CUE RECIBIDO · INICIÁ LA RUTA IFB» / «CUE RECEIVED · START IFB ROUTE». «DIRECTOR HABLANDO» solo lo pone el detector (AUD-06). (ifb-cue.js L66-L79, L140) **Nativo (17 dic 2026):** la pista entra al buffer entre relojes y a la mezcla; probado con un Director de prueba (300 Hz).
- [ ] **CUE-10 · Se fue la pista.** Si se desuscribe la pista en uso: la saca de la mezcla y vuelve a «DIRECTOR CONECTANDO…», esperando que el mismo Director vuelva a publicar mientras su lease siga. (ifb-cue.js L141-L143)
- [ ] **CUE-11 · El Director salió de la sala.** Si sale el Director elegido, lo deja de elegir («LISTO PARA CUE DEL DIRECTOR»); el sondeo siguiente lo vuelve a elegir si su lease sigue. (ifb-cue.js L144-L146)
- [ ] **CUE-12 · Se cortó la sala del Cue.** Limpia, saca el Cue de la mezcla y, si no lo detuvieron, muestra «CUE DESCONECTADO» / «CUE DISCONNECTED» y reintenta en 5 s con un token nuevo. Pasa también al terminar el evento (el servidor borra la sala). (ifb-cue.js L147-L152; index.js L1179-L1187)
- [ ] **CUE-13 · Arbitraje (lo hace el servidor).** Un lease por evento: el primer Director que da Cue lo toma y otro Director recibe 409 `CUE_BUSY`. El lease dura 4500 ms y el Director lo renueva cada 1800 ms mientras mantiene apretado; se suelta al soltar, al pausar y al terminar el evento. El Bridge solo sigue lo que diga el lease (lo ve en 1 s como máximo, más lo que tarde el pedido). (index.js L1105-L1163, L1324-L1336, L1352-L1380; director.html L1042-L1050)
- [x] **CUE-14 · Pausa y fin del evento.** Con el evento en pausa o sin iniciar, `cue-state` contesta `{active:false}`: el Bridge saca el Cue y vuelve el programa sin duck. (index.js L1414-L1424, L2836-L2845) **Nativo (17 dic 2026):** al terminar el evento se cierra con el retorno.
- [x] **CUE-15 · Mezclar la pista del Cue.** Solo si hay pista, motor de audio, limitador y la ruta corre; si no, devuelve falso. Deja que LiveKit cree un elemento de audio (autoplay, silenciado, volumen 0, `play()`), porque en Chromium la pista recibida da silencio a Web Audio hasta que algo la reproduce; toma el audio de ese elemento (o de la pista directa si no hay elemento) y arma: fuente → ganancia 1,0 → analizador (512 samples, 0,18) → limitador; y analizador → ganancia 0 → salida (mudo). Empieza sin duck, con «CUE CONECTADO · ESPERANDO AUDIO», y arranca el detector. Si algo falla, limpia y devuelve falso. **Parcialmente parche web** (el elemento de audio). (ifb-return.js L419-L468) **Nativo (17 dic 2026):** ver AUD-04 y AUD-05.
- [ ] **CUE-16 · Entregar la pista a la ruta (`setCueTrack`).** Si es la misma pista, solo dice si está mezclada; si es otra, la guarda y la mezcla (con `null`, la saca). La guarda aunque la ruta no corra: al iniciar la ruta se mezcla sola. (ifb-return.js L470-L474, L802)
- [x] **CUE-17 · Sacar el Cue de la mezcla.** Detiene el detector, suelta el elemento de audio, desconecta los nodos, pone las cuentas en cero, el medidor «CUE RX» en 0 % y el programa sin duck. No cambia el texto de la línea del Cue. (ifb-return.js L342-L370) **Posible bug** (D-08). **Nativo (17 dic 2026):** al irse el Director o el lease, el Cue sale de la mezcla y el programa vuelve.
- [ ] **CUE-18 · Detener la ruta con un Cue conectado.** El Cue sale de la mezcla, pero el Bridge sigue suscrito en la sala del Cue; al volver a iniciar la ruta se mezcla de nuevo. (ifb-return.js L304-L306, L802)
- [ ] **CUE-19 · Detener el módulo del Cue.** Para el sondeo y el reintento, saca el Cue, se desconecta y olvida token y Director. Se llama al cerrar la página. Interfaz: `TallyBridgeIfbCue = {start, stop, refresh}` (`refresh` hace un sondeo; nadie lo usa). (ifb-cue.js L169-L185)

## 4. Tokens, credenciales y servidor (TOK)

- [ ] **TOK-01 · De dónde salen la sala y la key.** (a) Campos propios del IFB `#ifb-return-room` y `#ifb-return-api-key`: no existen en la 1.5.15; (b) en la pantalla de conexión, los campos «SALA» y «API KEY» del evento (`#tallyRoom`, `#tallyApiKey`) tal como están escritos; (c) en la pantalla de conectado, lo guardado del IFB y, si no hay, lo guardado del tally. Sin espacios al principio ni al final. El Cue mira lo mismo para decidir si hay configuración, pero el Bridge usa lo guardado en disco (TOK-07). (ifb-return.js L69-L79; ifb-cue.js L38-L43; bridge-ui.html L758-L767) **Posible bug** (D-11).
- [ ] **TOK-02 · Guardar sala y key del IFB.** Al iniciar la ruta, sin esperar la respuesta (si falla, arranca igual): `POST /api/ifb/config {room, apiKey}` al Bridge. El Bridge corta la sala a 64 caracteres, exige que la key tenga solo caracteres de un byte (si no, 400 «API Key inválida»), las guarda como `ifbRoom` e `ifbApiKey` en `tallybridge-config.json` (Mac: `~/.tallybridge/`; Windows: `%APPDATA%\.tallybridge\`; permisos 0600) y avisa el estado nuevo a la ventana (lo que redibuja la pantalla de conexión). (ifb-return.js L85-L97, L695-L698; bridge-ui.html L769-L785; bridge.js L85-L120, L2165-L2179)
- [ ] **TOK-03 · Cargar sala y key al abrir.** El primer estado que manda el Bridge trae la configuración: se copian `ifbRoom` e `ifbApiKey` (y sala, key y URL del tally). Un `ifbUrl` de versiones de prueba se borra al cargar, para que no quede un segundo destino para la key. (bridge-ui.html L812-L839; bridge.js L90-L104)
- [x] **TOK-04 · Pedido del token del retorno.** La ventana manda `POST /api/ifb/token {room, apiKey}` al Bridge. Sala = la del pedido, si no la guardada del IFB, si no la del tally; la key igual. Servidor = la URL de TallyComm configurada para el tally (por defecto `https://tallycomm.com`, sin barra final), nunca la del pedido. Validaciones (400): «Configurá la sala antes de iniciar el retorno IFB», «Configurá la API Key del evento antes de iniciar el retorno IFB», «Configurá una URL válida de TallyComm antes de iniciar el retorno IFB», «API Key inválida». Pide `POST <servidor>/api/ifb/bridge-token` con `Content-Type: application/json`, `x-tallycomm-key: <key>` y cuerpo `{room}`, con 8 s de límite. Devuelve tal cual el código y el JSON; si no es JSON, «Respuesta IFB inválida de TallyComm». Sin respuesta: 502 «Tiempo agotado al pedir el retorno IFB» o «No se pudo conectar al servicio IFB». Anota en el registro (TOK-12). El paso por el Bridge es **parche web** (CORS y la key lejos de la ventana); el pedido y sus mensajes son la función. (bridge.js L2181-L2223) **Nativo (17 dic 2026):** motor en Go (`ifbReturnGrant`), con sala y key del evento (D-11).
- [ ] **TOK-05 · Servidor: `/api/ifb/bridge-token`.** Hasta 30 pedidos por minuto por IP (429 «Too many requests») y 12 fallas de key por minuto (429 «Too many failed attempts»). La key debe ser la `tallyKey` del evento (en `x-tallycomm-key` o `authorization`); si no: 401 «Unauthorized — revisa la API Key del evento». El evento debe estar iniciado (403 `{error:'EVENT_NOT_STARTED', message:'El evento no está activo'}`); en pausa sí entrega. Cuenta vencida o sin minutos: 402 «La cuenta dueña de este evento está expirada.» o «Cuota mensual alcanzada (N min).»; si la prueba gratis no había empezado, arranca su reloj. Talent = miembros con rol talent, con identity `<nombre normalizado>-talent-ifb`. Token: identity `tallybridge-ifb-return`, sala `<sala>-ifb-return`, puede publicar y no puede suscribirse, vida por defecto de 6 h. Respuesta `{token, livekitUrl, room, identity, trackName:'ifb-program-minus', talentIdentities}`. Error interno: 500 «IFB bridge token error». (index.js L135-L141, L1114-L1118, L1188-L1209, L1255-L1299; livekit-server-sdk dist/AccessToken.js L3)
- [x] **TOK-06 · Revisar la respuesta del token.** El token debe ser texto de más de 20 caracteres; `livekitUrl` debe empezar con `ws://` o `wss://`; identity exactamente `tallybridge-ifb-return`; pista exactamente `ifb-program-minus`; `talentIdentities` una lista, no vacía al iniciar (vacía vale al actualizar), cada una de 1 a 128 letras, números o guiones. Si no: «RESPUESTA IFB INVÁLIDA» / «INVALID IFB RESPONSE». Si el código no es 2xx: el `error` que mandó el servidor o, si no mandó, «NO SE PUDO AUTORIZAR EL RETORNO» / «COULD NOT AUTHORIZE RETURN»; si no es JSON: «RESPUESTA IFB INVÁLIDA». (ifb-return.js L539-L565) **Posible bug** (D-05, D-06). **Nativo (17 dic 2026):** errores con clave del catálogo (`ifbErr*`), sin texto crudo del servidor en pantalla.
- [x] **TOK-07 · Pedidos del Cue.** `POST /api/ifb/cue-token` → `<servidor>/api/ifb/cue-bridge-token`; `POST /api/ifb/cue-state` → `<servidor>/api/ifb/cue-state`. La ventana manda `{}`, así que sala y key salen de lo guardado (IFB y, si no hay, tally). Validaciones (400): «Configurá la sala antes de usar cue IFB», «Configurá una API Key válida antes de usar cue IFB», «Configurá una URL válida de TallyComm antes de usar cue IFB». Mismos encabezados y 8 s de límite; devuelve código y JSON tal cual; si no es JSON, «Respuesta cue IFB inválida de TallyComm»; sin respuesta, 502 «Tiempo agotado al consultar cue IFB» o «No se pudo conectar al servicio cue IFB». No anota en el registro. (bridge.js L2225-L2254; ifb-cue.js L44-L53) **Nativo (17 dic 2026):** `ifbCueGrant` e `ifbCueLease` en el motor.
- [ ] **TOK-08 · Servidor: `/api/ifb/cue-bridge-token`.** Hasta 60 pedidos por minuto por IP (429 «Too many cue bridge requests»); key (401 «Unauthorized — revisa la API Key del evento»), evento iniciado (403 `EVENT_NOT_STARTED`) y cuenta (402). Token: identity `tallybridge-ifb-cue`, 10 min de vida, sala `<sala>-ifb-cue`, solo suscribirse. Respuesta `{token, livekitUrl, room, identity, trackName:'ifb-director-cue', cue:{active, identity?, expiresAt?}}`. Error interno: 500 «IFB cue bridge token error». (index.js L1382-L1412)
- [ ] **TOK-09 · Servidor: `/api/ifb/cue-state`.** Sin límite de pedidos. Key (401 «Unauthorized»). Evento sin iniciar o en pausa: `{active:false}`. Si no: `{active:true, identity, expiresAt}` o `{active:false}`. (index.js L1148-L1151, L1414-L1424)
- [x] **TOK-10 · Nombres fijos (contrato con Talent y con el Director).** Sala del retorno `<sala>-ifb-return`, identity `tallybridge-ifb-return`, pista `ifb-program-minus` (fuente micrófono). Sala del Cue `<sala>-ifb-cue`, identity del Bridge `tallybridge-ifb-cue`, pista `ifb-director-cue`, identity del Director `<nombre normalizado>-director-ifb-cue`, Talent `<nombre normalizado>-talent-ifb`. Talent solo se suscribe a esa identity y esa pista: cambiar cualquiera rompe el panel Talent. Normalizar = minúsculas, espacios a guiones y fuera todo lo que no sea a-z, 0-9 o guion. (index.js L135-L141, L1103-L1121; talent.html L280-L285, L421-L424) **Nativo (17 dic 2026):** nombres fijos verificados en el LiveKit local: `tallybridge-ifb-return`/`ifb-program-minus`, `tallybridge-ifb-cue`, `<nombre>-director-ifb-cue`, `<nombre>-talent-ifb`.
- [ ] **TOK-11 · Lo que hace el servidor al pausar y al terminar.** Terminar: suelta el lease y borra las salas `-ifb-return` y `-ifb-cue` (las borra en lugar de expulsar, porque expulsar revoca la identity en LiveKit Cloud y complica el siguiente arranque). Pausar: solo suelta el lease. (index.js L1164-L1187, L2805-L2822, L2836-L2845)
- [ ] **TOK-12 · Registro del Bridge.** Solo el pedido del token del retorno anota en el registro, en amarillo y siempre en castellano: «IFB return no disponible: <error o código>», «Tiempo agotado al pedir el retorno IFB», «No se pudo conectar al servicio IFB». (bridge.js L1662-L1667, L2212, L2217-L2218; bridge-ui.html L1606-L1614)
- [ ] **TOK-13 · Renovación de tokens.** El Bridge no renueva nada: el token del retorno solo sirve para entrar (después LiveKit mantiene la sesión) y, tras una desconexión, hay que iniciar de nuevo, lo que pide un token nuevo. El Cue pide uno nuevo en cada reintento. «ACTUALIZAR TALENT» pide un token solo para leer la lista nueva. (ifb-return.js L576, L715, L734; ifb-cue.js L133)
- [ ] **TOK-14 · Cuidado con la key.** Solo caracteres de un byte (pegar una línea del registro con «…» o «✗» rompía el pedido con un error críptico); solo viaja al servidor configurado; el servidor local del Bridge solo atiende a su propia página (revisa Host, Origin y Sec-Fetch-Site) y no manda encabezados CORS. La key queda en texto en el archivo de configuración (0600) y viaja a la ventana con cada estado. (bridge.js L30-L48, L109-L120, L1722, L1970-L1978) **Posible bug** (D-25).

## 5. Estados y mensajes hacia la interfaz (IFBST)

La tarjeta tiene dos líneas de estado: la del retorno (abajo, con color por estado) y la del Cue (arriba, siempre azul).
Cada ítem: texto en castellano / inglés · color · cuándo aparece.

### 5.1 Línea de estado del retorno

- [ ] **IFBST-01 · Colores de la línea del retorno.** `idle` gris oscuro (#444), `connecting` amarillo (#ffc400), `active` verde (#2dd464), `error` rojo (#ff3b3b); letra monoespaciada de 10 px en mayúsculas. (ifb-return.js L141, L146-L151; bridge-ui.html L13-L18, L295-L296)
- [ ] **IFBST-02 · «LISTO PARA INICIAR RUTA IFB» / «READY TO START IFB ROUTE».** Gris. Estado inicial, después de encontrar entradas y al elegir otra entrada tras un error. (ifb-return.js L99-L102, L264-L267, L847-L850)
- [ ] **IFBST-03 · «SOLICITANDO ACCESO A ENTRADAS…» / «REQUESTING AUDIO INPUT ACCESS…».** Amarillo. Mientras pide el permiso del micrófono (IFB-15). (ifb-return.js L225-L227)
- [ ] **IFBST-04 · «SIN ENTRADA DE AUDIO» / «NO AUDIO INPUT».** Rojo. No hay entradas y no hubo error de permiso. (ifb-return.js L250-L252)
- [ ] **IFBST-05 · «NO SE PUDIERON LEER LAS ENTRADAS DE AUDIO» / «COULD NOT READ AUDIO INPUTS».** Rojo. Falló la lectura de dispositivos. (ifb-return.js L269-L271)
- [ ] **IFBST-06 · «ESTA VERSIÓN NO ADMITE ENTRADAS DE AUDIO» / «THIS VERSION DOES NOT SUPPORT AUDIO INPUTS».** Rojo. No existe la función de dispositivos o de captura. (ifb-return.js L191-L195, L206-L211)
- [ ] **IFBST-07 · «ELEGÍ UNA ENTRADA DE CONSOLA» / «CHOOSE A CONSOLE INPUT».** Rojo. «INICIAR» sin entrada. (ifb-return.js L673-L679)
- [ ] **IFBST-08 · «Ingresá la sala de TallyComm para el retorno IFB» / «Enter the TallyComm room for the IFB return».** Rojo. Únicos textos de la línea en minúscula. (ifb-return.js L681-L687)
- [ ] **IFBST-09 · «Ingresá la API key del evento para el retorno IFB» / «Enter the event API key for the IFB return».** Rojo. (ifb-return.js L688-L694)
- [ ] **IFBST-10 · «EL MÓDULO DE RETORNO NO ESTÁ DISPONIBLE» / «RETURN MODULE IS NOT AVAILABLE».** Rojo. No cargó el SDK de LiveKit. (ifb-return.js L700-L706)
- [ ] **IFBST-11 · «VALIDANDO RETORNO IFB…» / «VALIDATING IFB RETURN…».** Amarillo. Pidiendo el token. (ifb-return.js L708-L712)
- [ ] **IFBST-12 · «CONECTANDO RETORNO IFB…» / «CONNECTING IFB RETURN…».** Amarillo. Conectando a la sala. (ifb-return.js L717-L718)
- [ ] **IFBST-13 · «ABRIENDO ENTRADA DE PROGRAMA…» / «OPENING PROGRAM AUDIO INPUT…».** Amarillo. Abriendo la entrada. (ifb-return.js L744-L745)
- [ ] **IFBST-14 · «RUTA IFB ACTIVA PARA TALENT AUTORIZADO» / «IFB ROUTE ACTIVE FOR AUTHORIZED TALENT».** Verde. Publicando. (ifb-return.js L803-L804)
- [ ] **IFBST-15 · «ACTUALIZANDO…» / «UPDATING…».** Amarillo. Mientras actualiza la lista de Talent. (ifb-return.js L571-L572)
- [ ] **IFBST-16 · «DESTINATARIOS TALENT ACTUALIZADOS» / «AUTHORIZED TALENT UPDATED».** Verde. (ifb-return.js L595-L596)
- [ ] **IFBST-17 · «NO SE ACTUALIZARON LOS DESTINATARIOS; RETORNO ACTIVO» / «TALENT NOT UPDATED; RETURN REMAINS ACTIVE».** Verde, aunque es una falla (la ruta sigue al aire). (ifb-return.js L584-L586, L598-L601)
- [ ] **IFBST-18 · «RETORNO DETENIDO» / «RETURN STOPPED».** Gris. Después de «DETENER RUTA» (o de `input-ended`/`page-unload`); dura lo que tarda la búsqueda de entradas (D-07). (ifb-return.js L636-L640)
- [ ] **IFBST-19 · «RETORNO DETENIDO AL DESCONECTAR TALLYBRIDGE» / «RETURN STOPPED WHEN TALLYBRIDGE DISCONNECTED».** Gris. Existe pero nunca aparece: nadie llama a `stop('bridge-disconnected')`. (ifb-return.js L637-L638)
- [ ] **IFBST-20 · «SE PERDIÓ LA CONEXIÓN DEL RETORNO» / «RETURN CONNECTION LOST».** Rojo. La sala se desconectó sin que el operador detuviera (red caída, LiveKit agotó la reconexión o el evento terminó). (ifb-return.js L726-L729)
- [ ] **IFBST-21 · Errores al abrir la entrada o al arrancar.** Permiso negado (`NotAllowedError`) → «PERMISO DE ENTRADA DENEGADO» / «AUDIO INPUT PERMISSION DENIED»; la entrada no existe (`NotFoundError`) → «LA ENTRADA SELECCIONADA NO ESTÁ DISPONIBLE» / «THE SELECTED INPUT IS NOT AVAILABLE»; cualquier otro error → su propio mensaje tal cual, o «NO SE PUDO INICIAR EL RETORNO» / «COULD NOT START RETURN» si viene vacío. Rojo. (ifb-return.js L548-L552, L656)
- [ ] **IFBST-22 · «RESPUESTA IFB INVÁLIDA» / «INVALID IFB RESPONSE» y «NO SE PUDO AUTORIZAR EL RETORNO» / «COULD NOT AUTHORIZE RETURN».** Rojo. Respuesta del token mal formada o rechazada sin mensaje (TOK-06). (ifb-return.js L561-L563)
- [ ] **IFBST-23 · Mensajes que llegan crudos a la línea.** Sin traducir: los del Bridge (TOK-04, en castellano), los del servidor (TOK-05, incluido el código «EVENT_NOT_STARTED» tal cual, y «Too many requests» en inglés), los internos en inglés («No audio track from selected input», «Audio context unavailable», «No processed audio track») y los de Chromium y LiveKit en inglés (p. ej. entrada ocupada por otra app, señalización que no conecta, publicación rechazada). Rojo. (ifb-return.js L551, L562, L761, L764, L783) **Posible bug** (D-06).

### 5.2 Línea del Cue

- [ ] **IFBST-24 · Línea del Cue.** Rótulo «CUE DEL DIRECTOR» / «DIRECTOR CUE» en gris y el estado en azul, siempre del mismo color (no cambia según el estado), en una sola línea cortada con «…» si no entra; a la derecha el medidor «CUE RX». Estados internos del módulo, que no se ven: `idle`, `connecting`, `ready`, `waiting-track`, `waiting-audio`, `error`. Escriben en ella los dos módulos (D-08). (ifb-return.js L123, L376-L381; ifb-cue.js L21, L33-L37; bridge-ui.html L270-L271, L527-L529)
- [ ] **IFBST-25 · «LISTO PARA CUE DEL DIRECTOR» / «READY FOR DIRECTOR CUE».** Al dibujar la tarjeta y cuando no hay Director elegido. (ifb-return.js L123; ifb-cue.js L92, L100)
- [ ] **IFBST-26 · «CONFIGURÁ EL EVENTO PARA CUE» / «CONFIGURE THE EVENT FOR CUE».** Falta sala o key (reintenta cada 5 s). (ifb-cue.js L128)
- [ ] **IFBST-27 · «MÓDULO CUE NO DISPONIBLE» / «CUE MODULE UNAVAILABLE».** No cargó el SDK de LiveKit. (ifb-cue.js L129)
- [ ] **IFBST-28 · «CONECTANDO CUE DEL DIRECTOR…» / «CONNECTING DIRECTOR CUE…».** Pidiendo token y conectando a la sala del Cue. (ifb-cue.js L131)
- [ ] **IFBST-29 · «CUE NO DISPONIBLE» / «CUE UNAVAILABLE».** Falló la conexión o un sondeo. (ifb-cue.js L111, L165)
- [ ] **IFBST-30 · «DIRECTOR CONECTANDO…» / «DIRECTOR CONNECTING…».** Hay un Director con lease pero su pista todavía no llegó (o se fue). (ifb-cue.js L99, L142)
- [ ] **IFBST-31 · «CUE CONECTADO · ESPERANDO AUDIO» / «CUE CONNECTED · WAITING FOR AUDIO».** La pista del Director está mezclada pero en silencio (por debajo de −44 dBFS). (ifb-return.js L380, L461; ifb-cue.js L77)
- [ ] **IFBST-32 · «DIRECTOR HABLANDO · AUDIO DE PROGRAMA ATENUADO» / «DIRECTOR SPEAKING · PROGRAM AUDIO ATTENUATED».** El detector oye voz y el programa está a −12 dB. (ifb-return.js L378-L379)
- [ ] **IFBST-33 · «CUE RECIBIDO · INICIÁ LA RUTA IFB» / «CUE RECEIVED · START IFB ROUTE».** Llegó un Cue pero la ruta no está iniciada (no se escucha). (ifb-cue.js L76-L78)
- [ ] **IFBST-34 · «CUE DESCONECTADO» / «CUE DISCONNECTED».** Se cortó la sala del Cue (reintenta en 5 s). (ifb-cue.js L151)

### 5.3 Idioma y accesibilidad

- [ ] **IFBST-35 · Idioma.** Todos los textos salen del diccionario de la app en castellano o inglés (idioma del sistema, o el botón ES | EN, que se guarda en `tb-lang`). Los textos de respaldo escritos en el código solo se ven si falta el diccionario y varios no coinciden con él: «AL AIRE» y «APAGADO» en el chip, «INICIAR RETORNO», «PREPARANDO…», «ACTUALIZAR TALENTS», «ACTUALIZANDO DESTINATARIOS…», «LISTO PARA INICIAR EL RETORNO», «ABRIENDO ENTRADA DE CONSOLA…», «PROGRAM-MINUS ACTIVO PARA TALENT AUTORIZADO», «INGRESÁ LA SALA DE TALLYCOMM», «INGRESÁ LA API KEY DEL EVENTO», «Entrada seleccionada», y los del Cue en inglés. Al cambiar de idioma la tarjeta se redibuja, pero la línea del retorno guarda el texto ya traducido y queda en el idioma anterior hasta el próximo cambio de estado. (bridge-ui.html L402-L406, L680-L690; ifb-return.js L61-L65, L99-L102; ifb-cue.js L28-L32) **Posible bug** (D-09).
- [ ] **IFBST-36 · Etiquetas para lectores de pantalla.** El medidor de programa se anuncia como «AUDIO DE PROGRAMA» / «PROGRAM AUDIO» y el del Cue como «CUE RX» (los respaldos decían «Nivel de audio de programa» y «Nivel de Cue»). Botones deshabilitados con 42 % de opacidad. (ifb-return.js L123, L132; bridge-ui.html L280, L294)

## 6. Prueba de captura (SPK)

- [ ] **SPK-01 · Qué es y si la app la usa.** Una prueba aislada de la época anterior al IFB: lista las entradas, abre la elegida con los mismos ajustes que la ruta (sin cancelación de eco, sin supresión de ruido, sin control de ganancia, 2 canales «ideal») y mide su nivel (RMS de 1024 bytes × 320, en %). No carga LiveKit, no habla con TallyComm, no guarda nada y no transmite. Se sirve en `/spike`, va dentro de la app y se carga en cada arranque, pero solo se activa con `?ifb-spike=1` en la dirección, cosa que la app nunca hace: **la app no la usa**. Activa, reemplaza el área principal y la pantalla ignora los estados del tally (el módulo del Cue arranca igual). Su analizador no cuelga de una salida muda, lo que el comentario de `ifb-return.js` dice que Chromium puede apagar. (spike/ifb-capture-spike.js L1-L196; bridge.js L59-L67; bridge-ui.html L796-L800, L878, L885, L1670; package.json L40) **Propuesta: no va en la app**; el medidor de la ruta cubre esa prueba.
- [ ] **SPK-02 · Textos de la prueba** (solo como registro, castellano fijo): «IFB RETURN · CAPTURE PROBE», «Probá la entrada de consola», «Esta prueba solo abre y mide la entrada seleccionada. No guarda configuración ni transmite audio.», «ENTRADA DE AUDIO», «NIVEL DE ENTRADA», «PROBAR ENTRADA», «DETENER», «BUSCANDO ENTRADAS…», «LISTO PARA PROBAR UNA ENTRADA», «SOLICITANDO ENTRADA DE AUDIO…», «ENTRADA CAPTURADA — SIN TRANSMITIR», «SIN ENTRADA DE AUDIO», «No hay entradas de audio disponibles», «Entrada de audio N», «ELEGÍ UNA ENTRADA DE CONSOLA», «ESTA VERSIÓN DE ELECTRON NO ADMITE CAPTURA DE AUDIO», «PERMISO DE MICRÓFONO / ENTRADA DENEGADO», «NO SE PUDO ABRIR LA ENTRADA: <error>», «NO SE PUDIERON ENUMERAR ENTRADAS: <error>». (spike/ifb-capture-spike.js L50-L65, L102-L161, L163-L192)

---

## Anexo A · Cadena de audio

```
RAMA DEL PROGRAMA (ifb-return.js L746-L798)

  Entrada elegida (deviceId exacto)
    getUserMedia: echoCancellation off · noiseSuppression off · autoGainControl off
                  channelCount ideal 2 · sin video
        │
        ▼
  MediaStreamAudioSourceNode  (captureSource)
        │
        ▼
  GainNode captureGain = 1,0 (0 dB)
        │   duck: objetivo 0,2511886432 (−12 dB) con setTargetAtTime τ = 0,018 s
        │         vuelta a 1,0 con τ = 0,075 s       ← lo maneja el detector de la rama del Cue
        ▼
  ┌──────────────── suma (entrada del limitador) ◄──────────── Cue (ver abajo)
  ▼
  DynamicsCompressorNode captureLimiter
    umbral −3 dB · rodilla 6 dB · relación 12:1 · ataque 0,003 s · liberación 0,25 s
    (Chromium: anticipación 6 ms · compensación automática ≈ +0,68 dB · liberación adaptativa)
        │
        ▼
  MediaStreamAudioDestinationNode (2 canales) → pista procesada
        │
        ├──► LocalAudioTrack (dada por la app) → publishTrack
        │      nombre 'ifb-program-minus' · fuente Microphone
        │      Opus · máx. 48 kbps · prioridad alta · DTX y RED sí, salvo pista estéreo (IFB-28)
        │      sala '<sala>-ifb-return' · identity 'tallybridge-ifb-return'
        │      suscriben solo las identities Talent del token
        │
        └──► MEDIDOR «AUDIO DE PROGRAMA» (L498-L520)
               MediaStreamAudioSourceNode → AnalyserNode (1024, smoothing 0,2)
               → GainNode meterSink = 0 → destination (mudo)
               % = mín(100, redondeo(RMS × 320)) en cada cuadro de pantalla


RAMA DEL CUE (ifb-cue.js + ifb-return.js L419-L462)

  Sala '<sala>-ifb-cue' · identity 'tallybridge-ifb-cue' · solo suscribe · autoSubscribe off
    suscrito solo a: identity del lease + pista 'ifb-director-cue' + audio
        │
        ▼
  track.attach() → <audio> autoplay · muted · volume 0 · play()   (parche Chromium)
        │ srcObject (o MediaStream de la pista)
        ▼
  MediaStreamAudioSourceNode (cueSource)
        ▼
  GainNode cueGain = 1,0 (0 dB)
        ▼
  AnalyserNode cueAnalyser (512, smoothing 0,18)
        ├──► captureLimiter (suma con el programa, arriba)
        ├──► GainNode cueMeterSink = 0 → destination (mudo)
        └──► DETECTOR en cada cuadro de pantalla:
               RMS de 512 samples ≥ 0,0063 (≈ −44 dBFS)
               2 cuadros seguidos  → duck + «DIRECTOR HABLANDO…»
               15 cuadros seguidos sin voz → sin duck + «CUE CONECTADO · ESPERANDO AUDIO»
               % CUE RX = mín(100, redondeo(RMS × 320))
```

Curva estática aproximada del limitador, calculada con el algoritmo de Chromium (incluye la compensación de +0,68 dB;
medir en la 1.5.15 antes de darla por buena):

| Entrada | Salida |
|---|---|
| −40 dBFS | −39,3 dBFS |
| −20 dBFS | −19,3 dBFS |
| −10 dBFS | −9,3 dBFS |
| −6 dBFS | −5,3 dBFS |
| −3 dBFS | −2,3 dBFS |
| 0 dBFS | −0,45 dBFS |
| +3 dBFS | +0,1 dBFS |
| +6 dBFS | +0,4 dBFS |
| +12 dBFS | +0,9 dBFS |

## Anexo B · Tiempos y números

| Valor | Qué es | Dónde |
|---|---|---|
| 1,0 (0 dB) | Ganancia de programa | ifb-return.js L43, L768-L769 |
| 0,2511886432 (−12 dB) | Duck del programa con el Director hablando | ifb-return.js L336 |
| τ 0,018 s (≈ 54 ms al 95 %) | Bajada del duck | ifb-return.js L337 |
| τ 0,075 s (≈ 225 ms al 95 %) | Vuelta del duck | ifb-return.js L337 |
| −3 dB | Umbral del limitador | ifb-return.js L773 |
| 6 dB | Rodilla del limitador | ifb-return.js L774 |
| 12:1 | Relación del limitador | ifb-return.js L775 |
| 0,003 s | Ataque del limitador | ifb-return.js L776 |
| 0,25 s | Liberación del limitador (base; Chromium la adapta) | ifb-return.js L777 |
| ≈ +0,68 dB | Compensación automática del compresor de Chromium (calculada) | Anexo A |
| 6 ms | Anticipación del compresor de Chromium | Anexo C, C-06 |
| 1,0 (0 dB) | Ganancia del Cue | ifb-return.js L453 |
| 0 | Ganancia de las salidas mudas (medidores) | ifb-return.js L452, L516 |
| 512 samples | Analizador del Cue (medidor y detector) | ifb-return.js L449 |
| 0,18 | Suavizado del analizador del Cue (no afecta la lectura usada) | ifb-return.js L450 |
| 1024 samples | Analizador del medidor de programa | ifb-return.js L509 |
| 0,2 | Suavizado del analizador de programa (no afecta la lectura usada) | ifb-return.js L510 |
| RMS 0,0063 (≈ −44 dBFS) | Umbral de voz del Cue | ifb-return.js L407 |
| 2 cuadros (≈ 33 ms a 60 Hz) | Voz seguida para activar el duck | ifb-return.js L410 |
| 15 cuadros (≈ 250 ms a 60 Hz) | Silencio seguido para soltar el duck | ifb-return.js L414 |
| 1 cuadro de pantalla (≈ 16,7 ms a 60 Hz) | Cadencia de medidores y detector | ifb-return.js L416, L495 |
| × 320, tope 100 | Escala de los dos medidores (100 % ≈ −10 dBFS RMS) | ifb-return.js L397, L490 |
| 2 (ideal) | Canales pedidos a la entrada | ifb-return.js L755 |
| > 20 caracteres | Largo mínimo aceptado del token | ifb-return.js L540 |
| 1–128 caracteres `[a-z0-9-]` | Identity Talent aceptada | ifb-return.js L545 |
| 1000 ms | Sondeo del lease del Cue | ifb-cue.js L116 |
| 5000 ms | Reintento de conexión del Cue | ifb-cue.js L124 |
| 8000 ms | Límite de los pedidos del Bridge a TallyComm | bridge.js L2199, L2237 |
| 64 caracteres | Largo máximo de la sala guardada del IFB | bridge.js L2171 |
| 4500 ms | Duración del lease del Cue | index.js L1111 |
| +25 ms | Margen del vencimiento del lease | index.js L1140 |
| 1800 ms | Keepalive del lease desde el Director | director.html L1050 |
| 10 min | Vida del token del Bridge en la sala del Cue | index.js L1403 |
| 2 min | Vida del token del Director para el Cue | index.js L1341 |
| 6 h | Vida del token del retorno (valor por defecto del SDK) | index.js L1280-L1286; livekit-server-sdk AccessToken.js L3 |
| 30 por min por IP | Límite de `/api/ifb/bridge-token` | index.js L1260 |
| 12 por min por IP | Fallas de key en `/api/ifb/bridge-token` | index.js L1267 |
| 60 por min por IP | Límite de `/api/ifb/cue-bridge-token` | index.js L1387 |
| 60 por min por IP | Límite de `/api/ifb/cue-token` (Director) | index.js L1307 |
| sin límite | `/api/ifb/cue-state` | index.js L1414 |
| 48 000 bps | Opus máximo (`AudioPresets.music`) | livekit-client src/room/track/options.ts L447-L449 |
| 0; 300; 1200; 2700; 4800; 7000 × 5 ms (+0–1000 ms al azar desde el 3.º) | Reintentos de reconexión de LiveKit (≈ 44–52 s) | livekit-client src/room/DefaultReconnectPolicy.ts |
| 15 000 ms | Espera de señalización y de enlace al conectar | livekit-client src/room/defaults.ts L47-L52 |
| 1 | Reintentos de LiveKit al conectar | livekit-client src/room/defaults.ts L49 |
| 80 ms | Transición visual de las barras de los medidores | bridge-ui.html L283 |
| 900 px / 700 px de ancho; 700 px de alto | Cortes del diseño adaptable | bridge-ui.html L320, L324, L334 |

## Anexo C · Qué depende del navegador y cómo pasarlo a AVAudioEngine + LiveKit Swift

Los nombres de API del SDK de LiveKit para Swift cambian entre versiones: donde dice «verificar», confirmar en la versión
que se use. Siguiendo la regla de TallyComm «la prueba más chica primero» (CLAUDE.md §16), conviene un prototipo que haga
solo esto antes de la app: abrir una entrada elegida sin procesamiento de voz, publicarla procesada en una sala y recibir
una pista de otra sala sin que suene en la Mac.

- **C-01 · Lista y elección de entradas** (`enumerateDevices`, `deviceId`). En Mac: Core Audio (`kAudioHardwarePropertyDevices`, dispositivos con canales de entrada) y su UID (`kAudioDevicePropertyDeviceUID`) como id estable; o `AVCaptureDevice.DiscoverySession` para nombres. `AVAudioEngine.inputNode` usa la entrada por defecto del sistema: para otra hay que fijar `kAudioOutputUnitProperty_CurrentDevice` en su unidad de audio, o usar otro motor por dispositivo. Cambios: escuchar `kAudioHardwarePropertyDevices` y `AVAudioEngineConfigurationChange`. La entrada «Predeterminado» de Chromium sigue a la del sistema: decidir si se ofrece (D-16).
- **C-02 · Permiso** (`getUserMedia` de prueba, IFB-15 e IFB-18). `AVCaptureDevice.authorizationStatus(for: .audio)` y `requestAccess`; `NSMicrophoneUsageDescription` y la entitlement de entrada de audio siguen haciendo falta. Con el permiso negado, macOS entrega silencio en lugar de un error: revisar el estado y mostrar «PERMISO DE ENTRADA DENEGADO».
- **C-03 · Sin procesamiento de voz** (`echoCancellation`, `noiseSuppression` y `autoGainControl` en falso). `AVAudioEngine` no procesa la entrada salvo que se active `setVoiceProcessingEnabled(true)`: dejarlo apagado. **El mayor riesgo:** el SDK de LiveKit para Swift captura por su propio módulo de audio (WebRTC), que por defecto puede aplicar cancelación de eco, control de ganancia, supresión de ruido y filtro de graves. Hay que apagarlos (`AudioCaptureOptions(echoCancellation: false, autoGainControl: false, noiseSuppression: false, highpassFilter: false, …)` y la opción para saltar el procesamiento de voz del `AudioManager`; verificar). Si se escapa, el Program-Minus sonará «de teléfono» y con el nivel bombeando.
- **C-04 · Canales** (`channelCount: {ideal: 2}`). Chromium entrega como mucho 2 canales; `AVAudioEngine` entrega todos los del dispositivo (una interfaz de consola por USB puede traer 16 o 32). Comportamiento a igualar: tomar los canales 1-2 (D-14 para confirmar qué hace hoy). En nativo se puede ofrecer elegir el par (`kAudioOutputUnitProperty_ChannelMap`); sería una función nueva.
- **C-05 · Ganancia y duck** (`GainNode` + `setTargetAtTime`). No usar `outputVolume` de un mezclador para el duck (no se suaviza igual y puede hacer clic). Escribir una ganancia propia en el hilo de audio con suavizado de un polo, por sample: `g += (objetivo − g) × (1 − e^(−1 / (τ × fs)))`, con τ = 0,018 s al bajar y 0,075 s al subir. Así suena igual que `setTargetAtTime`.
- **C-06 · Limitador** (`DynamicsCompressorNode`). Apple no tiene un equivalente con umbral, rodilla y relación: `AUDynamicsProcessor` (umbral, headroom, expansión, ataque, liberación, ganancia general) y `AUPeakLimiter` (ataque, decay, pre-gain) se comportan distinto. El compresor de Chromium además: (a) tiene 6 ms de anticipación (suma 6 ms de retardo); (b) aplica una compensación automática de unos +0,68 dB a todo (el «1,0» no es exactamente 0 dB); (c) adapta la liberación según el material; (d) no es un limitador duro: por encima de unos +2 dBFS de entrada la salida pasa de 0 dBFS (Anexo A). Para que suene igual: portar el compresor de Chromium (`third_party/blink/renderer/platform/audio/dynamics_compressor*.cc`, licencia tipo BSD; verificar la licencia) a Swift o C dentro de un nodo propio. Si se prefiere un limitador real (p. ej. a −1 dBFS de pico), es un cambio de sonido: decidirlo con Javier (D-15).
- **C-07 · Salida procesada y publicación** (`MediaStreamAudioDestinationNode` + `LocalAudioTrack`). En el SDK de Swift la pista local sale del módulo de audio del SDK. Dos caminos: (a) que el SDK capture la entrada elegida (`AudioManager` con su dispositivo de entrada en Mac) y procesar ganancia, duck, suma del Cue y limitador en el delegado de post-procesado de captura (`capturePostProcessingDelegate`; verificar); (b) un `AVAudioEngine` propio y entregar los buffers al SDK (modo de renderizado manual o captura propia; verificar que la versión lo permita). En los dos: una sola publicación, nombre `ifb-program-minus`, fuente micrófono, y medir después del limitador.
- **C-08 · Opciones de publicación.** Fijarlas a mano en lugar de heredar valores por defecto: `AudioPublishOptions(name: "ifb-program-minus", encoding: 48 kbps, dtx:, red:)` (verificar nombres). Hoy, si la pista es mono: 48 kbps, DTX y RED prendidos; si es estéreo: marca estéreo y DTX y RED apagados (D-13). El DTX en audio de programa puede cortar pasajes muy suaves: decidir con Javier.
- **C-09 · Quién puede escuchar** (`setTrackSubscriptionPermissions`). En Swift: `localParticipant.setTrackSubscriptionPermissions(allParticipantsAllowed: false, trackPermissions: [ParticipantTrackPermission(participantIdentity: …, allTracksAllowed: true)])` (verificar nombres). Igual que hoy: antes de publicar.
- **C-10 · Salas.** `RoomOptions(adaptiveStream: false, dynacast: false)` y `ConnectOptions(autoSubscribe: false)`. Son dos salas en el mismo proceso (retorno y Cue) y en Swift el `AudioManager` es único para todas: lo que se elija para una (dispositivo de entrada, reproducción) afecta a la otra. Probarlo primero.
- **C-11 · Recibir el Cue.** El elemento `<audio>` silenciado es un **parche de Chromium** (sin él la pista recibida daba silencio a Web Audio). En Swift: `RemoteAudioTrack.add(audioRenderer:)` entrega el audio decodificado en buffers PCM. Pero el SDK reproduce por defecto las pistas recibidas por la salida de la Mac: hay que impedir que el Cue suene en los parlantes (volumen 0 de la pista o reproducción apagada; verificar), como hoy (AUD-09). Además el Cue llega con el reloj de WebRTC y el programa con el de la entrada: hace falta un buffer circular con remuestreo o corrección de deriva para sumarlos sin cortes; en Web Audio eso lo hacía Chromium.
- **C-12 · Medidores y detector** (`AnalyserNode` + `requestAnimationFrame`). Calcular el RMS en el hilo de audio, por bloques seguidos (p. ej. de 10 ms), y llevar el detector por tiempo y no por cuadros: activar con unos 33 ms seguidos sobre 0,0063 RMS y soltar con unos 250 ms seguidos por debajo (es lo que pretende el código a 60 Hz). La pantalla lee los valores con un temporizador de 30 a 60 Hz. Así el duck no depende de que la ventana esté visible (D-02) y se miden todos los samples, no solo 512 de cada 16,7 ms. Porcentaje igual: mín(100, redondeo(RMS × 320)).
- **C-13 · Frecuencia de muestreo.** Hoy todo corre a la frecuencia de la salida del sistema (44,1 o 48 kHz) y WebRTC remuestrea a 48 kHz. En nativo, procesar a 48 kHz. Diferencia audible mínima.
- **C-14 · Pedidos al servidor.** El Bridge hacía de intermediario por CORS y para alejar la key de la ventana: en nativo, `URLSession` directo a `<URL de TallyComm>/api/ifb/bridge-token`, `/api/ifb/cue-bridge-token` y `/api/ifb/cue-state` con `x-tallycomm-key`, 8 s de límite y los mismos mensajes de error (TOK-04, TOK-07). La key, en el Llavero en vez de texto plano (D-25); al migrar, leer `~/.tallybridge/tallybridge-config.json` (`ifbRoom`, `ifbApiKey`, `tallyRoom`, `tallyApiKey`, `tallyUrl`).
- **C-15 · Segundo plano.** En Mac la app sigue con la ventana cerrada (vive en la barra de menú). En nativo: con la ruta activa pedir `ProcessInfo.beginActivity(options: [.userInitiated, .latencyCritical])` para que App Nap no frene el sondeo de 1 s ni el audio; `AVAudioEngine` sigue corriendo con la ventana oculta.
- **C-16 · Cerrar.** Hoy `beforeunload`/`pagehide` detienen todo. En nativo: al salir de la app (`applicationWillTerminate` o el «Salir» del menú) despublicar, detener la entrada y desconectar las dos salas antes de terminar.
- **C-17 · Windows.** Mismo diseño con WASAPI (modo compartido, sin efectos de comunicaciones) y el SDK de LiveKit en C++; el id estable de la entrada es el id del endpoint. Chromium agrega «Comunicaciones» además de «Predeterminado»: decidir si se ofrecen.
- **C-18 · Qué puede sonar distinto.** (1) Procesamiento de voz del SDK de Swift si no se apaga del todo (el más grave, C-03). (2) El limitador: compensación de +0,68 dB, rodilla, anticipación de 6 ms y liberación adaptativa (C-06). (3) La curva del duck si no se usa el suavizado de un polo (C-05). (4) Los tiempos del detector: hoy dependen de los cuadros de pantalla (60 o 120 Hz) y solo miran parte del audio (C-12). (5) Opus mono o estéreo, DTX y RED (C-08, D-13). (6) Qué canales de una interfaz grande se toman (C-04). (7) Deriva de reloj entre el Cue y el programa (C-11). (8) El Cue sonando por error en la Mac (C-11). (9) Frecuencia de muestreo (C-13).

## Anexo D · Posibles bugs y dudas

Separados en: **corregir** (bugs; no copiarlos), **decidir con Javier** (comportamientos raros que hoy son así y alguien
puede estar usando; replicar salvo que él diga otra cosa), **medir** (dudas que se resuelven probando la 1.5.15) y
**documentación** (diferencias entre los documentos y el código; manda el código).

### D.1 Corregir en la app nueva

- **D-01 · Desenchufar la entrada no detiene ni avisa (grave).** El `onended` va en la pista publicada, que es la procesada (sale del `MediaStreamAudioDestinationNode`) y no termina cuando se pierde la entrada; la pista de la entrada no tiene ningún aviso, y `devicechange` se ignora con la ruta activa. Resultado: la ruta sigue «ACTIVA» publicando silencio, con el medidor en 0 %. El motivo `input-ended` nunca se da. Nativo: detectar la pérdida (Core Audio `kAudioDevicePropertyDeviceIsAlive`, `AVAudioEngineConfigurationChange`), mostrar «entrada perdida» (el estado que pide F1.2) y decidir si se reabre sola al volver. (ifb-return.js L792-L794, L872-L876)
- **D-02 · El detector y el duck dependen de que la ventana se dibuje (grave).** El detector de voz y los medidores corren en `requestAnimationFrame`. Electron frena ese ciclo con la ventana oculta o minimizada (y en Mac, probablemente, también tapada por otras), y en Mac cerrar la ventana la oculta con la ruta al aire. Si se congela con la voz activa, el programa queda a −12 dB hasta que el Director suelta (el lease vence y el sondeo, que es un temporizador, saca el Cue); si se congela sin voz, el Director habla sin duck. Además los tiempos cambian con la pantalla: a 120 Hz se activa en 17 ms y suelta en 125 ms. Nativo: C-12. Confirmar el congelamiento en la 1.5.15 (D.3). (ifb-return.js L384-L417, L495; electron-main.js L186-L199, L253-L258)
- **D-03 · El Cue gasta minutos de LiveKit aunque no se use el IFB.** El módulo del Cue arranca al cargar y se conecta a `<sala>-ifb-cue` siempre que haya sala y key y el evento esté iniciado, aunque nadie inicie la ruta: cualquier TallyBridge que solo hace tally queda conectado a LiveKit todo el evento y consulta `cue-state` cada segundo. Nativo: conectar el Cue solo con la ruta IFB activa (decidir con Javier; afecta el costo de LiveKit). (ifb-cue.js L169-L172; bridge-ui.html L1668; bridge.js L2228-L2232)
- **D-04 · Sondeos encimados.** El sondeo es cada 1 s y cada pedido puede tardar hasta 8 s sin que nada impida lanzar el siguiente: con la red lenta pueden quedar hasta 8 pedidos en vuelo y una respuesta vieja puede llegar después de una nueva (p. ej. volver a elegir un Director que ya soltó, por un instante). Nativo: un pedido a la vez y descartar respuestas viejas. (ifb-cue.js L102-L118; bridge.js L2236-L2237)
- **D-05 · Evento sin Talent = «RESPUESTA IFB INVÁLIDA».** Al iniciar se exige al menos un Talent; si el evento no tiene, el operador ve «RESPUESTA IFB INVÁLIDA», que no dice qué pasa. Nativo: «El evento no tiene miembros Talent» (o dejar iniciar y actualizar después). (ifb-return.js L544, L563)
- **D-06 · Códigos y mensajes crudos.** Con el evento sin iniciar la línea dice «EVENT_NOT_STARTED» (el servidor manda el código en `error` y la frase en `message`, que se ignora). Los mensajes del Bridge y del servidor llegan solo en castellano aunque la app esté en inglés; los internos y los de LiveKit, en inglés. Nativo: traducir por código (401, 402 `ACCOUNT_EXPIRED` / `MONTHLY_QUOTA_EXCEEDED`, 403 `EVENT_NOT_STARTED`, 429, 502). (ifb-return.js L551, L562; index.js L1272-L1276)
- **D-07 · «RETORNO DETENIDO» se pisa enseguida.** Al detener se vuelve a buscar entradas y, como el estado no es error, pasa a «LISTO PARA INICIAR RUTA IFB» apenas termina la búsqueda: el aviso de detenido casi no se ve. (ifb-return.js L636-L646, L264-L267)
- **D-08 · El texto del Cue queda viejo.** (a) Cuando se redibuja la tarjeta (con el tally desconectado pasa en cada estado que manda el Bridge, y al cambiar de idioma) la línea vuelve a «LISTO PARA CUE DEL DIRECTOR» aunque el Director esté conectado o hablando, y no se corrige hasta que cambie el lease. (b) Al detener la ruta en medio de un Cue la línea sigue diciendo «DIRECTOR HABLANDO…» o «CUE CONECTADO…», porque sacar el Cue no cambia el texto. (c) Dos módulos escriben la misma línea. Nativo: un solo estado del Cue. (ifb-return.js L123, L342-L370, L376-L381; ifb-cue.js L33-L37, L89-L94)
- **D-09 · El idioma de la línea del retorno no cambia.** Se guarda el texto ya traducido; al cambiar de idioma queda en el anterior hasta el próximo cambio de estado. (ifb-return.js L99-L102)
- **D-10 · Listeners que se acumulan.** `mount()` decide si ya conectó los botones buscando `#ifb-return-room`, que no existe en la 1.5.15; en la pantalla de conectado la tarjeta no se redibuja y cada estado que manda el Bridge (cada cambio de tally) agrega otra copia de los listeners a los mismos botones. Las marcas de IFB-39 evitan acciones dobles, pero la lista crece durante todo el show. En nativo no aplica; queda como aviso. (ifb-return.js L824-L864)
- **D-11 · Dos fuentes para sala y key.** En la pantalla de conexión el IFB usa lo escrito en los campos del tally; en la de conectado usa primero lo guardado del IFB, que puede ser de otro evento; el Cue usa lo guardado en disco, que solo se actualiza al apretar «INICIAR». Los campos propios del IFB (textos `ifbReturnRoom`, `ifbReturnApiKey` y sus ayudas, estilos `.ifb-return-config`) existen pero no se dibujan. F1.2 pide una sola franja de evento para las dos rutas: en nativo, una sola sala y key para tally e IFB. (ifb-return.js L69-L79; bridge-ui.html L511-L514, L758-L767, L272-L275)
- **D-12 · «INICIAR» no se habilita al escribir sala y key.** Escribir en los campos del evento no vuelve a pintar los botones del IFB: «INICIAR» sigue gris hasta que pasa otra cosa (elegir una entrada, un estado del Bridge). Por lo mismo, los avisos «Ingresá la sala…» e «Ingresá la API key…» casi nunca se ven. (ifb-return.js L177-L178, L681-L694; bridge-ui.html L972-L978)
- **D-18 · Fin del evento y red caída dicen lo mismo; la pausa no se ve.** Las dos dan «SE PERDIÓ LA CONEXIÓN DEL RETORNO»; LiveKit informa el motivo de la desconexión (sala borrada) y se podría decir «EVENTO FINALIZADO». En pausa la ruta sigue al aire sin ninguna señal, y F1.2 pide reflejar pausa y fin en las dos rutas. `cue-state` no sirve para distinguirlas (da `{active:false}` en los dos casos). (ifb-return.js L721-L733; index.js L1421-L1423)
- **D-24 · El Cue no dice por qué falla.** Todo error del Cue (key mala, evento sin iniciar, red, cuenta vencida) es «CUE NO DISPONIBLE». (ifb-cue.js L44-L53, L111, L165)
- **D-25 · La key en texto plano.** Queda en el archivo de configuración (0600) y viaja a la ventana en cada estado (`config` completo, con `tallyApiKey` e `ifbApiKey`). Nativo: Llavero. (bridge.js L109-L120, L1722)
- **D-26 · Desconexión durante el arranque.** Si la sala se corta mientras «INICIAR» todavía espera la entrada, el listener libera todo y el arranque sigue y termina en un error del SDK (en inglés) en lugar de «SE PERDIÓ LA CONEXIÓN DEL RETORNO». (ifb-return.js L721-L733, L759-L813)
- **D-28 · Título doble y sin traducir.** El panel dice «IFB PARA TALENT» / «AUDIO DE PROGRAMA + CUE» fijo en castellano, y la tarjeta repite «IFB PARA TALENT» traducido. (bridge-ui.html L958, L1398; ifb-return.js L117)

### D.2 Decidir con Javier (hoy es así; replicar salvo que diga otra cosa)

- **D-16 · La entrada no se recuerda entre aperturas.** Al abrir queda la primera de la lista, que en Chromium suele ser «Predeterminado» (el micrófono de la Mac): si el operador no mira, Talent puede recibir la sala en lugar del programa. Propuesta: recordar por UID y, si no está, no elegir ninguna. (ifb-return.js L5-L6, L259)
- **D-17 · No reconecta sola.** Tras la desconexión hay que iniciar a mano, y durante los ~45 s en que LiveKit reintenta la tarjeta sigue en verde. F1.2 pide un estado «reconectando». Propuesta: mostrar «RECONECTANDO» (eventos `Reconnecting` / `Reconnected`) y decidir si se reinicia sola. **Decidido en la 2.0 (17 dic 2026):** «RECONECTANDO» y reintento cada 5 s mientras el operador no detenga el IFB (IFB-36).
- **D-19 · Lista de Talent a mano.** Un Talent nuevo no oye hasta «ACTUALIZAR TALENT», y la falla de esa actualización se muestra en verde. Propuesta: actualizar sola cada cierto tiempo o al recibir el cambio de miembros.
- **D-21 · «AUDIO DE PROGRAMA» incluye el Cue.** El medidor mide la salida a Talent (programa + Cue, después del limitador); el nombre hace pensar que es solo la entrada. Decidir si se llama «SALIDA A TALENT» o si se agrega un medidor de la entrada sola.
- **D-15 · El limitador no es un limitador duro y sube +0,68 dB.** Replicar el compresor de Chromium (suena igual) o poner un limitador real (cambia el sonido). Ver C-06.
- **D-03** (arriba) también es decisión de Javier: conectar el Cue solo con la ruta activa.
- **D-29 · El audio de programa es obligatorio.** La 1.5 no inicia sin una entrada de consola (IFB-21), así que sin programa no hay Cue. **Decidido por Javier (17 dic 2026, en prueba real):** el programa es opcional, depende del uso. En la 2.0, «Iniciar IFB» solo pide el evento; el menú de entradas empieza con «Sin audio de programa — Solo el cue del director»; sin entrada no pide permiso de micrófono; si la entrada elegida no abre, arranca igual con la franja de entrada perdida. D-03 sigue: el Cue se conecta solo con el retorno publicado. Del mismo día, en TallyComm: el servidor concede el Cue al Director solo mientras un Bridge lleva el IFB (la 2.0 lo dice con `publishing: true` en `cue-state`; con la 1.5 mira LiveKit).

### D.3 Medir en la 1.5.15

- **D-02 (medir)** · Ocultar la ventana (cerrarla en Mac), minimizarla y taparla con un Cue activo: ver si el duck se congela.
- **D-13 · ¿Talent recibe estéreo o mono? ¿DTX y RED?** Depende de que Chromium informe `channelCount: 2` en la pista del `MediaStreamAudioDestinationNode`; si no lo informa, LiveKit publica mono con DTX y RED. Ver en `chrome://webrtc-internals` del Bridge o en la información de la pista en LiveKit (`TF_STEREO`, `TF_NO_DTX`).
- **D-14 · Con interfaces de más de 2 canales, ¿qué canales toma Chromium?** ¿Los dos primeros o una mezcla? Probar con una interfaz de 4 o más canales.
- **D-22 · ¿Chromium congela la página oculta?** LiveKit se desconecta solo si recibe el evento `freeze`; si Electron lo diera con la ventana oculta mucho tiempo, la ruta se cortaría. (livekit-client src/room/Room.ts L974-L976)
- **D-23 · Lista sin permiso.** Sin permiso, Chromium devuelve una entrada con id vacío (no una lista vacía), así que el pedido de acceso de IFB-15 no se dispararía; en Electron funciona porque la app concede el permiso de antemano (IFB-19). En nativo no aplica.
- **D-27 · Cue con un Director real.** CLAUDE.md §19 dice que en la 1.5.15 no se probó el Cue con un Director real (en la 1.5.14 el módulo moría con «tr is not defined», ya corregido: ifb-cue.js L25-L32). Probarlo antes de tomar su comportamiento como referencia.

### D.4 Documentación contra código

- **D-20 · Lo que la documentación dice y el código no hace.** (a) CLAUDE.md §6 dibuja «GainNode de recuperación (+12 dB)»: el código está en 1,0 desde la 1.5.14 (ifb-return.js L40-L43). (b) TALLYBRIDGE.md F1.2 pide mostrar cuántos Talent reciben el retorno, estados «sin evento validado», «entrada perdida» y «reconectando», y `RESTAURAR IFB`: no existen. (c) `MONITOR IFB` y `MUTE` configurable figuran como pendientes en CLAUDE.md §14. (d) CLAUDE.md §19 «ifb-return.js captura Program-Minus a unity» coincide con el código.
