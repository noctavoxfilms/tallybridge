# Inventario de funciones — TallyBridge 1.5.15: ventana, Electron, búsqueda en la red y empaquetado

Inventario de lo que el usuario ve y hace hoy en la ventana de TallyBridge, de la cáscara de Electron,
de la búsqueda de switchers en la red y del empaquetado, para rehacer la app como motor en Go + SwiftUI
(Mac) y WinUI (Windows) sin perder nada. **La 2.0 está completa en esta parte cuando cada casilla está
hecha y probada.** Lo que no figura acá se pierde.

## Fuente

Archivos leídos enteros, de principio a fin, el 17 dic 2026 (repo `~/Documents/TallyComm-Bridge/`):

| Archivo | Líneas | md5 (`md5 -q`) |
|---|---|---|
| `bridge-ui.html` | 1672 | `a47c8534e9f4d77cd1038f0adec77333` |
| `electron-main.js` | 383 | `32716436a1e06bb40bd4b2463ecf20de` |
| `discover.js` | 385 | `650cb21b7c4db61e4b512c77f32c3198` |
| `package.json` | 110 | `149b0f7fd1cc7c3fa0f100a77221b60c` |
| `build/entitlements.mac.plist` | 38 | `a302ea1b6b2458186381e14eeba77fe9` |

- Los `(L123)` son líneas de esas versiones. Si el md5 cambió, los números pueden haberse corrido.
- Para entender lo que la UI recibe se consultaron, sin inventariarlos (son de otra parte del
  inventario): de `bridge.js` las rutas del servidor local, `statusPayload()`, `log()`, la carpeta de la
  config y `/api/connect`, `/api/probe`, `/api/discover`; de `ifb-return.js` e `ifb-cue.js` solo cómo
  usan los textos y la config que les da la página. Lo que viene de ahí se cita como `bridge.js L…`.
- También se miró el `Info.plist` y los entitlements de la app instalada (`/Applications/TallyBridge.app`,
  1.5.15): coinciden con `package.json`.
- La tarjeta del IFB (campos, botones, estados) la dibuja `ifb-return.js`, no esta página: acá solo va lo
  que vive en `bridge-ui.html` (el hueco, los estilos, los textos y el puente de config). El detalle del
  IFB va en el inventario de esos módulos.
- **Secretos:** la página no trae claves. Maneja la API key del evento (franja del evento e IFB) y la
  contraseña de OBS; acá se dice dónde van, nunca un valor.

## Cómo leer las marcas

| Marca | Qué significa |
|---|---|
| `- [ ] **XX-00**` | Una función. El ID sirve para citarla (p. ej. «falta SWU-12»). |
| `- [x] **XX-00**` | Hecha en la 2.0 y probada (nota «Nativo:» con cómo y cuándo). |
| **Parche web** | Existe por una limitación del navegador o de Electron. La 2.0 no necesita el mecanismo, pero sí lo que ve el usuario. |
| **Posible bug** / **Duda** | Algo raro o que no pude confirmar leyendo. Detalle en el Anexo C. |

## Resumen

| Sección | Prefijo | Ítems |
|---|---|---|
| 1. Estructura de la ventana | UI | 16 |
| 2. Elegir y configurar el switcher | SWU | 25 |
| 3. Mapeo de entradas a cámaras | MAPU | 8 |
| 4. Conexión con el evento de TallyComm | TCU | 6 |
| 5. IFB en la ventana | IFBU | 7 |
| 6. Registro de actividad | LOGU | 7 |
| 7. Idiomas | I18N | 7 |
| 8. Preferencias y datos guardados | PREF | 7 |
| 9. Electron: ventana, bandeja, ciclo de vida, versión | ELE | 15 |
| 10. Búsqueda en la red | DSC | 21 |
| 11. Empaquetado y permisos | PKG | 12 |
| **Funciones** | | **131** |
| Anexo A · Rutas locales y eventos SSE | — | 17 rutas, 4 eventos |
| Anexo B · Tiempos y números | — | tabla |
| Anexo C · Bugs, dudas y diferencias | C | 42 |
| Anexo D · Diccionario completo (EN/ES) | — | 254 claves |

No hace falta ningún prefijo nuevo: el manejo del estado que manda el motor va en UI, la config en disco en
PREF y PKG.

---

## 1. Estructura de la ventana (UI)

- [ ] **UI-01** Una sola pantalla, sin pestañas ni rutas: barra superior fija de 52 px, área principal y una barra de registro de 42 px abajo. La pantalla pasa sola de «configurar» (sin switcher conectado) a «en operación» (conectado) según el estado que manda el motor; el usuario no navega. (bridge-ui.html L23-L51, L360-L395, L872-L873)
- [ ] **UI-02** Marca arriba a la izquierda: punto rojo de 8 px que parpadea (2 s), «TALLY» en blanco y «BRIDGE» en rojo (Barlow Condensed 900, espaciado .2em), y debajo la versión en mono 10 px: arranca como «— TallyComm» y pasa a «v1.5.15 — TallyComm» con la versión que manda el motor (sale de `package.json`, ya no está escrita en la página). Título de la ventana «TallyBridge». (bridge-ui.html L6, L28-L33, L361-L366, L854-L862)
- [ ] **UI-03** El punto de la marca también es indicador: rojo (desconectado o error), amarillo (conectando) o verde (conectado), con brillo del mismo color. Sigue parpadeando en todos los estados. (bridge-ui.html L29-L30, L866-L870)
- [ ] **UI-04** Chip de estado arriba a la derecha (píldora mono 11 px con punto): «DISCONNECTED / DESCONECTADO» gris, «CONNECTING... / CONECTANDO...» amarillo, «CONNECTED / CONECTADO» verde, «ERROR» rojo (hay error y no está conectando). (bridge-ui.html L40-L44, L373-L376, L864-L868)
- [ ] **UI-05** Selector de idioma «EN | ES» en una píldora; el activo va en azul. Un clic en cualquier parte alterna (ver I18N-02). (bridge-ui.html L35-L39, L369-L372)
- [ ] **UI-06** Paleta y letras: fondo #0d0d0d; superficies #181818, #222, #2a2a2a; bordes #333, #444, #555; rojo #ff3b3b (PGM), verde #2dd464, amarillo #ffc400 (PVW), azul #3d9eff (IFB y selección); textos #fff, #bbb, #777, #444; Barlow Condensed (300 a 900) para títulos y Share Tech Mono para datos, bajadas de Google Fonts (sin internet caen a sans-serif y monospace, Anexo C-27); radio 3 px; barras de desplazamiento de 4 px. La 2.0 tiene su paleta aprobada (CLAUDE.md §19): verde #30d060 y azul #3090ff. (bridge-ui.html L7, L10-L22, L314-L317)
- [ ] **UI-07** Pantalla «configurar» (Signal Console): arriba la franja del evento (TCU-01) y debajo dos paneles a la vez, **TALLY** a la izquierda (1.16 partes) e **IFB PARA TALENT** a la derecha (0.84 partes, mínimo 320 px), cada uno con su propio desplazamiento. Dentro del panel Tally: tarjeta de última sesión, recuadro de búsqueda, grilla de marcas + tarjeta de configuración en dos columnas, error, botón CONECTAR y el motivo si está deshabilitado. (bridge-ui.html L53-L61, L933-L962)
- [ ] **UI-08** Encabezado de cada panel: título en blanco y un chip a la derecha. Tally: «LISTO PARA CONECTAR» cuando todo está completo o «CONFIGURACIÓN»; conectado, «ACTIVO». IFB: «AUDIO DE PROGRAMA + CUE». Textos fijos en español, no cambian con el idioma (Anexo C-13). (bridge-ui.html L60, L945, L958, L1367, L1398)
- [ ] **UI-09** Pantalla «en operación»: franja del evento con el switcher, la sala y DESCONECTAR (TCU-05), tarjetas PROGRAM/PREVIEW, mapeo, y el panel IFB a la derecha. Se arma una sola vez y después solo se actualizan los valores (no se reconstruye en cada evento, para no perder lo que se está tocando). (bridge-ui.html L1351-L1412)
- [ ] **UI-10** Reacción al estado del motor (evento SSE `status`): guarda conectado, conectando, la fuente y las fuentes en PGM y PVW, la cámara y las cámaras en PGM y PVW, el historial de IPs y la versión; conectado → pantalla de operación; si no → pantalla de configurar con el error. La pantalla de configurar se rehace entera con cada `status` (Anexo C-04). (bridge-ui.html L795-L875)
- [ ] **UI-11** Caja de error del motor bajo el panel Tally: fondo rojo oscuro, texto rojo mono 10 px con el error tal como lo manda el motor (en español o código del sistema). Si es el bloqueo de Red local de macOS, agrega la ayuda y el botón ABRIR AJUSTES (SWU-21). (bridge-ui.html L186, L953)
- [ ] **UI-12** Destello del tally: cada evento SSE `tally` del bus program o preview baja la tarjeta PROGRAM o PREVIEW a opacidad 0,5 por 80 ms y vuelve con una transición de 0,2 s. Parpadea igual si el envío a TallyComm falló (Anexo C-09). Un `clear` no parpadea. (bridge-ui.html L884-L888, L1490-L1495)
- [ ] **UI-13** Ventanas angostas o bajas. Hasta 900 px de ancho: grilla de marcas a 2 columnas (fuera del panel), mapeo en una columna, se oculta la etiqueta «esta computadora» de la búsqueda y los botones del IFB pasan a 2 columnas. Hasta 700 px de ancho: registro de 220 px y el IFB en una columna. Hasta 700 px de alto (modo compacto): márgenes menores; sin marca elegida se oculta la tarjeta «Elegí un switcher arriba…»; **con una elegida se ocultan las otras siete** (Anexo C-11); se oculta la nota del IFB; botones del IFB de 34 px. (bridge-ui.html L112, L181, L213, L319-L355)
- [ ] **UI-14** La barra superior sirve para arrastrar la ventana y no deja seleccionar texto; los campos sí. **Parche web** (en la 2.0 lo da la ventana del sistema). (bridge-ui.html L26-L27, L104)
- [ ] **UI-15** No hay atajos de teclado propios: ningún manejo de teclas; Enter en un campo no prueba ni conecta. Los atajos que existen vienen del menú por defecto de Electron (ELE-15). (bridge-ui.html, todo el archivo)
- [ ] **UI-16** No hay ventanas emergentes dentro de la página: los únicos diálogos son nativos (aviso de versión ELE-14 y error de arranque ELE-04). (bridge-ui.html, todo el archivo)

## 2. Elegir y configurar el switcher (SWU)

- [ ] **SWU-01** Configuración guiada en cuatro etapas: 1 sin marca, 2 marca elegida sin probar, 3 probada pero falta sala o API key, 4 lista. CONECTAR queda deshabilitado (opacidad .35) hasta la 4 y debajo dice por qué: «Pick a switcher to begin / Elegí un switcher para empezar», «Test the connection with the switcher / Probá la conexión con el switcher», «Room and API key are still missing / Falta completar la sala y la API key». Se recalcula con cada tecla en sala y key sin reconstruir el formulario, para no perder el foco. (bridge-ui.html L901-L908, L954-L955, L970-L984)
- [ ] **SWU-02** Título sobre la grilla: «Pick your switcher / Elegí tu switcher». (bridge-ui.html L446, L949)
- [ ] **SWU-03** Grilla de 8 marcas, sin nada preseleccionado (ni la de la última sesión). Orden y subtítulo: OBS «WebSocket v5» y vMix «TCP API» (las dos con la etiqueta «SOFTWARE» arriba a la izquierda), ATEM «Mini / SDI / TV Studio», TriCaster «TC1 / TC2 Elite / Mini», Roland «V-60HD / V-160HD / VR», Osee «GoStream Deck / Duet», RGBlink «mini / mini-pro», AVMatrix «HVS / PVS / VS / MVS». Cada tarjeta: logo oficial (`/assets/brand/<marca>.png`, hasta 30 px de alto, levemente apagado si no está elegido o el mouse no está encima), nombre (Barlow 13-14 px, 700) y subtítulo; se acomodan solas (mínimo 88 px de ancho, 78 px de alto). Logos usados como uso nominativo, como el catálogo de Companion. (bridge-ui.html L110-L132, L61, L894-L899, L949-L950, L1173-L1179)
- [ ] **SWU-04** Elegir una marca la pinta de azul y cambia su subtítulo por «SELECTED / SELECCIONADO». Cambiar de marca borra la prueba anterior (hay que volver a probar); tocar la misma no la borra. Rehace el formulario. (bridge-ui.html L114-L132, L950, L1344-L1348)
- [ ] **SWU-05** Sin marca elegida, la tarjeta de configuración solo dice «Pick a switcher above to configure it. / Elegí un switcher arriba para configurarlo.» (bridge-ui.html L474-L475, L923)
- [ ] **SWU-06** Tarjeta de configuración de la marca: título de la marca, guía numerada «CÓMO…» (números en azul, negritas y códigos resaltados), campos con su ayuda gris debajo, botón PROBAR pegado al campo de IP y el resultado de la prueba. Borde rojo mientras es la etapa actual (2) y verde cuando ya se probó. (bridge-ui.html L80-L81, L136-L147, L951, L1167-L1171)
- [ ] **SWU-07** OBS: título «OBS STUDIO»; guía «HOW TO ENABLE WEBSOCKET IN OBS / COMO ACTIVAR WEBSOCKET EN OBS», 6 pasos (OBS 28 o más; Tools → WebSocket Server Settings; «Enable WebSocket Server»; puerto 4455; contraseña si la puso; OK en OBS y CONECTAR; texto exacto en el Anexo D, `obsStep1`-`obsStep6`). Campos: «HOST / IP» con 127.0.0.1 escrito + PROBAR; puerto numérico con 4455 (100 px); ayuda «127.0.0.1 if OBS runs on this same computer / 127.0.0.1 si OBS corre en esta misma computadora»; «PASSWORD (if set) / PASSWORD (si tiene)» oculta, con la sugerencia «Leave empty if no password / Dejar vacío si no tiene contraseña». La contraseña vive solo en memoria (nunca va al disco) y se manda en PROBAR y en CONECTAR. (bridge-ui.html L564-L577, L699, L1181-L1197)
- [ ] **SWU-08** ATEM: «BLACKMAGIC ATEM»; guía «HOW TO CONNECT THE ATEM / COMO CONECTAR EL ATEM», 5 pasos (cable Ethernet al router o directo; ATEM Software Control para ver la IP; IP de fábrica 192.168.10.240; misma red y subred; sin contraseña). Campo «ATEM IP ADDRESS / IP DEL ATEM» con 192.168.10.240 + PROBAR; ayuda «Default: 192.168.10.240 — check in ATEM Software Control or device screen / IP por defecto: 192.168.10.240 — verificar en ATEM Software Control o en la pantalla del dispositivo». Sin campo de puerto. (bridge-ui.html L578-L590, L1199-L1211)
- [ ] **SWU-09** vMix: «VMIX»; guía «HOW TO CONNECT VMIX / COMO CONECTAR VMIX», 5 pasos (Settings → Web Controller habilitado; puerto TCP 8099, distinto del 8088 del Web Controller; si está en otra PC, su IP y el firewall de Windows; sin contraseña). Campos «HOST / IP» con 127.0.0.1 + PROBAR y puerto con 8099; ayuda «127.0.0.1 if vMix runs on this same computer — port always 8099 / … — puerto siempre 8099» (aunque el campo deja cambiarlo). (bridge-ui.html L591-L601, L1213-L1229)
- [ ] **SWU-10** RGBlink: «RGBLINK MINI»; guía «HOW TO CONNECT THE RGBLINK MINI / COMO CONECTAR EL RGBLINK MINI», 5 pasos (Ethernet, sin WiFi ni USB para control; botón M → SETTING → LAN; DHCP ON o IP manual, de fábrica 192.168.0.99; misma subred; auto-mapeo Input 1 → CAM 1). Campos «DEVICE IP / IP DEL DISPOSITIVO» con 192.168.0.99 + PROBAR, ayuda «IP shown on the RGBlink mini screen / IP que aparece en la pantalla del RGBlink mini»; «UDP PORT / PUERTO UDP» con 1000, ayuda «Default port: 1000 — don't change unless modified on the device / Puerto por defecto: 1000 — no cambiar a menos que lo hayas modificado en el dispositivo». (bridge-ui.html L602-L615, L1231-L1249)
- [ ] **SWU-11** Osee: «OSEE GOSTREAM»; guía «HOW TO CONNECT THE OSEE GOSTREAM / COMO CONECTAR EL OSEE GOSTREAM», 5 pasos (GoStream Deck / Duet / Duet 8 ISO por Ethernet; Menu → Network Settings; firmware v2.3.0 o más (Deck/Duet) o v2.1.0+ (Duet 8 ISO); misma subred; puerto TCP 19010 fijo, sin contraseña, auto-mapeo). Campo «GOSTREAM IP / IP DEL GOSTREAM» con 192.168.1.100 + PROBAR; ayuda «IP shown on the GoStream display (Menu → Network)». Sin puerto. (bridge-ui.html L666-L677, L1251-L1262)
- [ ] **SWU-12** Roland: «ROLAND SMART TALLY»; guía «HOW TO CONNECT THE ROLAND SWITCHER / COMO CONECTAR EL SWITCHER ROLAND», 5 pasos (V-60HD, V-1HD, V-160HD, VR-1HD, VR-50HD MKII, VR-120HD, P-20HD por Ethernet; System Menu → LAN; Smart Tally habilitado; misma subred; puerto TCP 80, sin contraseña). Campos «ROLAND IP / IP DEL ROLAND» con 192.168.0.1 + PROBAR; «HTTP PORT / PUERTO HTTP» con 80; «NUMBER OF INPUTS / NÚMERO DE ENTRADAS» con 4, 6, 8, 12, 20 (8 elegido), ayuda «4 (V-1HD, VR-1HD) · 6 (V-60HD) · 8 (V-8HD-style) · 12 (V-160HD) · 20 (VR-120HD)». **Posible bug**: el número de entradas vuelve a 4 (Anexo C-01). (bridge-ui.html L616-L631, L1315-L1342)
- [ ] **SWU-13** TriCaster: «NEWTEK / VIZRT TRICASTER»; guía «HOW TO CONNECT THE TRICASTER / COMO CONECTAR EL TRICASTER», 6 pasos (TC1, TC2 Elite, TC Mini, VMC1, 410 Plus, 8000 Vectar; Home → Administration → Admin Tools → LivePanel y quitar la contraseña; IP en Admin Tools → Network; misma subred; HTTP/WS en el 80; nota: sin tally de fuentes dentro de capas M/E, limitación de Vizrt). Campos IP con 192.168.1.10 + PROBAR; «HTTP PORT» con 80; «NUMBER OF INPUTS» con 4, 6, 8, 12, 16 (8 elegido). **Posible bug**: Anexo C-01. (bridge-ui.html L632-L648, L1286-L1313)
- [ ] **SWU-14** AVMatrix: «AVMATRIX»; guía «HOW TO CONNECT THE AVMATRIX SWITCHER / COMO CONECTAR EL SWITCHER AVMATRIX», 5 pasos (HVS0402U, HVS0403U, PVS0403U, VS0601, MVS0401, PVS0613U por Ethernet; Menu → Network con IP fija y PC Control; misma subred; UDP 19523 para mandar y 19522 para recibir, sin contraseña; el switcher manda PGM/PVW al conectar). Campos IP con 192.168.1.110 + PROBAR; «NUMBER OF INPUTS» con 4, 6, 8, 13 (4 elegido), ayuda «4 (HVS0402U/0403U, PVS0403U, MVS0401) · 6 (VS0601, PVS0605U) · 13 (PVS0613U)». (bridge-ui.html L649-L662, L1264-L1284)
- [ ] **SWU-15** Los campos de IP vienen **escritos** con la IP de fábrica cuando no hay una guardada (no como sugerencia gris). Los campos de IP no corrigen ni ponen mayúsculas (salvo el de OBS). Los puertos son campos numéricos sin mínimo ni máximo; si quedan vacíos se usa el de fábrica. (bridge-ui.html L1188-L1339, L1507-L1529)
- [ ] **SWU-16** Sugerencias al escribir la IP: cada marca ofrece las direcciones con las que **conectó bien** antes (lista nativa del campo, hasta 6, la última primero; las lleva el motor por marca, solo las conexiones exitosas). (bridge-ui.html L853, L1159-L1165; bridge.js L1674-L1685)
- [ ] **SWU-17** PROBAR («TEST / PROBAR»): guarda lo tipeado, exige marca e IP (con la IP vacía no hace nada ni avisa), pone el botón en «TESTING… / PROBANDO…» deshabilitado y manda `POST /api/probe` con marca, IP, puerto (solo las marcas que tienen ese campo) y contraseña (solo OBS). El motor abre una conexión real, espera 0,9 s a que el equipo diga qué es y cuántas fuentes tiene, y la cierra **sin mandar tally**. Al volver: botón restaurado, resultado y etapa recalculada. (bridge-ui.html L449-L450, L1014-L1046; bridge.js L2273-L2338)
- [ ] **SWU-18** Prueba bien: caja verde «OK» + lo que el equipo dice ser (modelo o nombre) + « responds · {n} sources / responde · {n} fuentes» (solo si hay fuentes), y debajo «Now fill in the TallyComm details → / Ahora completá los datos de TallyComm →». (bridge-ui.html L451-L452, L1002-L1009)
- [ ] **SWU-19** Prueba mal: caja roja «ERROR» + «No answer: / No responde:» + el error del motor (p. ej. «Prueba en curso», «Ya hay una conexión activa», «Falta la dirección IP» o un código del sistema). Si es el bloqueo de Red local de macOS (lo marca el motor o el error trae EHOSTUNREACH en una Mac), muestra en su lugar la ayuda de Red local con su botón. (bridge-ui.html L453, L1010-L1011; bridge.js L2274-L2281)
- [ ] **SWU-20** Búsqueda automática tras un fallo: si PROBAR o CONECTAR fallan por timeout, EHOSTDOWN, EHOSTUNREACH, ENETUNREACH, ECONNREFUSED, ETIMEDOUT o «no respondi…», y no es el bloqueo de Red local, no hay conexión ni otra búsqueda, busca en la red **solo esa marca**: un equipo que cambió de IP por DHCP aparece listo para USAR. (bridge-ui.html L1045, L1107-L1114, L1569-L1570)
- [ ] **SWU-21** Ayuda de Red local de macOS: «macOS is not letting TallyBridge use the local network. Turn it on in System Settings → Privacy & Security → Local Network. / macOS no deja que TallyBridge use la red local. Activalo en Ajustes del Sistema → Privacidad y seguridad → Red local.» + botón «OPEN SETTINGS / ABRIR AJUSTES», que abre `x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork` (lo abre el sistema, ELE-09). Solo en Mac. Aparece en PROBAR, en la búsqueda y en la caja de error. (bridge-ui.html L465-L467, L1052-L1060)
- [ ] **SWU-22** Última sesión, en lugar de conectar sola al abrir: si la config guardada tiene marca y sala y no hay conexión, tarjeta verde suave «LAST SESSION / ÚLTIMA SESIÓN» con «<Marca> · <IP> · <sala>» y botón verde «RECONNECT / RECONECTAR»: elige esa marca y conecta en un clic con los valores guardados, **sin pasar por PROBAR**. (bridge-ui.html L161-L167, L418, L473, L842-L850, L1129-L1157)
- [ ] **SWU-23** CONECTAR («CONNECT / CONECTAR», botón rojo a todo el ancho): sin marca avisa en el registro «Pick a switcher first / Primero elegí un switcher». Pasa a «CONNECTING... / CONECTANDO...» deshabilitado; arma la config con **todas** las marcas (lo de la pantalla o el valor de fábrica; Anexo C-02), sala, URL y key; exige sala («You must enter a room name / Debes ingresar el nombre de sala») y key («API Key is required. Get it from your event dashboard. / La API Key es obligatoria. Obtenela desde el dashboard del evento.»), como avisos en el registro; copia lo enviado a la memoria del formulario y manda `POST /api/connect`. Si falla, vuelve a habilitar el botón y busca la marca (SWU-20). El cambio de pantalla lo da el `status`. (bridge-ui.html L416-L417, L476, L502-L503, L1497-L1571)
- [ ] **SWU-24** Memoria del formulario: lo tipeado (IP, puertos, entradas, sala, key, URL y la contraseña de OBS, esta solo en memoria) se copia antes de cada reconstrucción (prueba, búsqueda, USAR, cambio de idioma) para no perderlo. Al arrancar, los campos se llenan una sola vez con la config guardada que trae el primer `status`. (bridge-ui.html L692-L708, L811-L852)
- [ ] **SWU-25** Si la marca o la conexión fallan, el formulario conserva lo último enviado (no vuelve a lo guardado en disco): antes, un intento fallido devolvía la IP vieja y el reintento conectaba a la equivocada. (bridge-ui.html L1543-L1559)

## 3. Mapeo de entradas a cámaras (MAPU)

- [ ] **MAPU-01** Tarjetas PROGRAM y PREVIEW lado a lado: rótulo «PROGRAM» / «PREVIEW» (fijo en inglés), número grande (44 px, 900) «CAM 2», o «CAM 1 + 3» si hay varias al aire (compuesto o transición en curso), o «—»; debajo los nombres de las fuentes al aire unidos por «  +  », o «No signal / Sin señal». PGM con algo al aire: borde y fondo rojos y número rojo con brillo; PVW igual en amarillo; vacías, en gris. (bridge-ui.html L217-L227, L1368-L1379, L1414-L1439)
- [ ] **MAPU-02** Título y ayuda del mapeo según la marca. OBS: «SCENE → CAMERA MAPPING / MAPEO DE ESCENAS → CÁMARAS» y «Assign each OBS scene to a TallyComm camera / Asigna cada escena de OBS a una cámara de TallyComm». Las demás: «INPUT → CAMERA MAPPING / MAPEO DE ENTRADAS → CÁMARAS» con su ayuda: ATEM «Physical ATEM inputs. Auto-mapped on connect.», vMix «vMix inputs. Auto-mapped on connect.», RGBlink «Input 1 = button 1 on RGBlink, etc. …», Osee «Physical inputs (1–4 on Deck/Duet, 1–8 on Duet 8 ISO). …», Roland «Physical inputs polled via Smart Tally HTTP. …», TriCaster (nombra /v1/dictionary y /v1/change_notifications), AVMatrix «Physical inputs received via UDP push from the switcher. …» (ES en el Anexo D). (bridge-ui.html L1357-L1359, L1380-L1386)
- [ ] **MAPU-03** Tabla de mapeo partida en dos columnas (la primera con la mitad redondeada hacia arriba), para que una Osee de 8 entradas, que expone 11 fuentes, entre sin desplazar; una sola columna bajo 900 px. Encabezados: la fuente según la marca («OBS SCENE / ESCENA OBS», «ATEM INPUT / ENTRADA ATEM», «VMIX INPUT / INPUT VMIX», «RGBLINK INPUT / ENTRADA RGBLINK», «GOSTREAM INPUT / ENTRADA GOSTREAM», «ROLAND INPUT / ENTRADA ROLAND», «TRICASTER INPUT / ENTRADA TRICASTER», «AVMATRIX INPUT / ENTRADA AVMATRIX»; «INPUT» si no se sabe) y «TALLYCOMM CAMERA / CÁMARA TALLYCOMM». (bridge-ui.html L212-L213, L1357, L1387-L1396, L1476-L1480)
- [ ] **MAPU-04** Cada fila: nombre visible de la fuente (el que da el switcher, o el interno) cortado con «…» a 180 px, insignia «PGM» roja o «PVW» amarilla en **cada** fuente que esté en ese bus (no solo la primera) y la fila teñida de rojo o amarillo suave. (bridge-ui.html L236-L246, L1455-L1463)
- [ ] **MAPU-05** Selector de cámara por fuente: «— Ignore / — Ignorar» (0) y «CAM 1» a «CAM 8» (máximo 8, igual que TallyComm). Con cámara asignada, borde y texto azules. Al cambiar se manda `POST /api/mapping` con fuente y cámara; el motor guarda en disco y reenvía `scenes`. (bridge-ui.html L247-L250, L399, L1464-L1473, L1579-L1586)
- [ ] **MAPU-06** Fuentes y mapeo llegan en el evento SSE `scenes` (lista con nombre interno y nombre visible + mapa). Sin fuentes, una fila centrada «Waiting for switcher data... / Esperando datos del switcher...». Cada llegada repinta tabla y tarjetas. (bridge-ui.html L877-L882, L1446-L1454)
- [ ] **MAPU-07** AUTO-DETECTAR («AUTO-DETECT / AUTO-DETECTAR», solo con OBS): busca en cada nombre de escena «cam», «camera» o «cámara» seguido (con espacios, guiones, _ o #) de un número del 1 al 8, asigna y guarda cada una, y avisa en el registro «Auto-detected {n} scenes / Auto-detectadas {n} escenas» (éxito) o «No patterns detected (e.g.: "Camera 1", "CAM 2") / No se detectaron patrones (ej: "Camera 1", "CAM 2")» (aviso). No borra lo que ya estaba asignado. (bridge-ui.html L494, L576-L577, L1385, L1589-L1601)
- [ ] **MAPU-08** El auto-mapeo de las marcas de hardware lo hace el motor al conectar; la UI solo lo anuncia en el registro con «Auto-mapped {n} sources → cameras / Auto-mapeadas {n} fuentes → cámaras». (bridge-ui.html L429)

## 4. Conexión con el evento de TallyComm (TCU)

- [ ] **TCU-01** Franja «EVENTO TALLYCOMM» arriba de todo (título azul fijo en español, borde izquierdo azul de 3 px), compartida por Tally e IFB: «ROOM NAME / NOMBRE DE SALA» (texto, sugerencia «e.g.: show-jan-2026 / ej: show-enero-2026») y «API KEY (required) / API KEY (requerida)» (oculta como contraseña, sugerencia «From your event dashboard / Desde el dashboard del evento»). Sin corrección ni mayúsculas automáticas. (bridge-ui.html L55-L56, L478-L479, L483-L484, L935-L940)
- [ ] **TCU-02** «▸ Advanced settings / ▸ Ajustes avanzados» plegable, con «SERVER URL / URL DEL SERVIDOR» (https://tallycomm.com escrito). (bridge-ui.html L149-L154, L481, L486, L941)
- [ ] **TCU-03** Lo tipeado en sala y key se refleja en vivo para el IFB (que puede arrancar sin switcher) y desbloquea CONECTAR. (bridge-ui.html L970-L984)
- [ ] **TCU-04** Validación: sala y key obligatorias, con aviso en el registro (SWU-23); la UI no revisa el formato ni valida la key contra el servidor. Los problemas de la key los avisa el motor en el registro: «Invalid API Key (contains invalid characters) — copy it from SWITCHER API KEY in the event dashboard, not other text / API Key inválida (contiene caracteres no válidos) — copiá la clave desde SWITCHER API KEY en el dashboard del evento, no otro texto» y «No room configured — tally ignored / Sin sala configurada — tally ignorado». (bridge-ui.html L425-L428, L1531-L1541)
- [ ] **TCU-05** En operación, la franja muestra «● CONNECTED TO <SWITCHER> / ● CONECTADO A <SWITCHER>» (OBS, RGBLINK MINI, ATEM, VMIX, OSEE GOSTREAM, ROLAND SMART TALLY, TRICASTER v1, AVMATRIX; OBS si no se sabe), «Room: <sala> / Sala: <sala>» («—» si falta) y el botón «DISCONNECT / DESCONECTAR» (gris, rojo al pasar el mouse). (bridge-ui.html L252-L254, L491, L505, L1353-L1355, L1364, L1403-L1407)
- [ ] **TCU-06** DESCONECTAR manda `POST /api/disconnect`: el motor apaga el tally de lo que encendió (clear) antes de cortar y **no** detiene el IFB. La pantalla vuelve a configurar con el `status`. (bridge-ui.html L1573-L1577; bridge.js L2132-L2153)

## 5. IFB en la ventana (IFBU)

- [ ] **IFBU-01** Panel «IFB PARA TALENT» (chip «AUDIO DE PROGRAMA + CUE») siempre presente, al configurar y en operación, con un hueco donde `ifb-return.js` monta su tarjeta. Se vuelve a montar en cada reconstrucción y una vez más cuando terminan de cargar los scripts. No depende de PROBAR ni de conectar el switcher. Borde azul tenue y degradé azul arriba. (bridge-ui.html L59, L957-L960, L964-L967, L1398, L1411, L1664-L1667)
- [ ] **IFBU-02** Credenciales del IFB: el módulo pide sala y key a la página; usa las propias del IFB si las hay y, si no, las de la franja del evento. Puede cambiarlas en memoria y guardarlas con `POST /api/ifb/config` (sala y key; si falla la red devuelve «no ok»). Al arrancar se cargan de la config (`ifbRoom`, `ifbApiKey`). El servidor de destino siempre es el mismo del tally (no hay una URL propia del IFB). (bridge-ui.html L749-L751, L758-L786, L836-L839; bridge.js L2165-L2181)
- [ ] **IFBU-03** Scripts del IFB, servidos por la propia app (nada de CDN durante un show): SDK de LiveKit fijo 2.15.0 (`/vendor/livekit-client/livekit-client.umd.js`), `/ifb-return.js` y `/ifb-cue.js`; este último arranca la escucha del Cue del Director apenas carga. (bridge-ui.html L1661-L1669)
- [ ] **IFBU-04** Textos de la tarjeta IFB, en el diccionario de esta página (51 claves, todas usadas por `ifb-return.js` o `ifb-cue.js`; textos exactos en el Anexo D, filas `ifbReturn*` e `ifbCue*`): encabezado («RUTA DE AUDIO PARA TALENT», «IFB PARA TALENT», nota); entrada («ENTRADA DE PROGRAMA», «ACTUALIZAR ENTRADAS», «Entrada de audio {n}», «Entrada de audio seleccionada»); medidores («AUDIO DE PROGRAMA», «CUE RX»); botones («INICIAR RUTA IFB», «PREPARANDO RUTA…», «DETENER RUTA», «ACTUALIZAR TALENT», «ACTUALIZANDO…»); estados de la ruta (lista, validando, conectando, abriendo entrada, activa para Talent autorizado, destinatarios actualizados o no, detenida, detenida al desconectar TallyBridge); estados del Cue (listo, conectando, director conectando, esperando audio, «DIRECTOR HABLANDO · AUDIO DE PROGRAMA ATENUADO», cue recibido sin ruta, no disponible, configurar evento, módulo no disponible, desconectado); errores (sin entradas, permiso denegado, entrada no disponible, no se pudo iniciar, respuesta inválida, no se pudo autorizar, módulo no disponible, conexión perdida, versión sin entradas, no se pudieron leer las entradas, faltan sala o key). (bridge-ui.html L506-L562)
- [ ] **IFBU-05** Aspecto de la tarjeta (los estilos viven en esta página): rótulo azul, título, chip de estado (gris; verde activo; rojo error); línea del Cue con etiqueta, estado azul y medidor con degradé azul a celeste; configuración en 2 columnas; selector de entrada con «ACTUALIZAR ENTRADAS» como enlace; medidor de programa de 8 px con degradé verde a amarillo (se mueve cada 80 ms) y su valor; botones INICIAR (azul, ancho), DETENER (gris, rojo al pasar) y ACTUALIZAR TALENT (borde azul); línea de estado (amarillo conectando, verde activo, rojo error). Bajo 900 px botones en 2 columnas con INICIAR a todo el ancho; bajo 700 px todo en una columna. (bridge-ui.html L256-L296, L320-L333, L349-L354)
- [ ] **IFBU-06** Desconectar el switcher no corta el IFB y la tarjeta sigue al volver a la pantalla de configurar: tally e IFB son rutas independientes. (bridge-ui.html L964-L967, L1573-L1577)
- [ ] **IFBU-07** Prueba de captura aislada (diagnóstico, no producto): con `?ifb-spike=1` en la dirección, `spike/ifb-capture-spike.js` toma el área principal (elige entrada, mide el nivel, iniciar y detener) y la página deja de atender `status`, `scenes` y `tally`. Electron nunca la abre con ese parámetro; el archivo se empaqueta y se carga en cada arranque, pero queda quieto. No hace falta en la 2.0. (bridge-ui.html L188-L205, L796-L799, L878, L885, L1670)

## 6. Registro de actividad (LOGU)

- [ ] **LOGU-01** Barra de registro abajo (42 px): botón «LOG» (sin traducir), título «ACTIVITY LOG / LOG DE ACTIVIDAD» y botón «CLEAR / LIMPIAR». Cerrada no muestra entradas ni cuántas hay. (bridge-ui.html L49-L51, L298-L310, L382-L387, L499-L500)
- [ ] **LOGU-02** «LOG» abre y cierra un panel flotante abajo a la derecha (hasta 480 × 420 px, a 16 px de los bordes, con sombra), por encima de la pantalla. (bridge-ui.html L50-L51, L1650-L1654)
- [ ] **LOGU-03** Cada entrada: hora local HH:MM:SS, ícono (✓ éxito en verde, ✗ error en rojo con fondo, ! aviso en amarillo, · información en gris) y el texto (mono 10 px, se corta en cualquier carácter). Se agrega al final y el panel baja solo. Guarda hasta 200; las más viejas se descartan. (bridge-ui.html L303-L310, L1619-L1633)
- [ ] **LOGU-04** Mensajes del motor con clave (evento SSE `log` con `key` y `params`): el texto se arma en la UI en el idioma actual y se rearma al cambiar de idioma; los que llegan sin clave quedan con su texto (en español: líneas «TALLY cam1 PROGRAM → ✓ OK», «Sesión anterior disponible…», etc.). Claves que manda el motor (19): conectando a {name} en {target}, conectado, desconectado, desconexión manual, sin sala, sin respuesta por {secs} s y reconectando, API key inválida, auto-mapeo, probando, prueba OK, prueba fallida, buscando, búsqueda con {n} en {nets}, Red local bloqueada, modo de entradas de la Osee ({mode}: «4 physical ports / 4 puertos físicos», «8 physical ports (1) / 8 puertos físicos (1)», (2), (3)), fuentes expuestas {n}: {list}, {n} escenas detectadas, lista de escenas actualizada ({n}), reconexión fallida: {error}. (bridge-ui.html L419-L445, L1603-L1617)
- [ ] **LOGU-05** Avisos que escribe la propia UI: elegir switcher, falta sala, falta key (avisos), auto-detectar (éxito o aviso) y el error que trae cada `status` con error mientras no está conectando (Anexo C-08). (bridge-ui.html L874, L1501, L1532, L1538, L1600)
- [ ] **LOGU-06** LIMPIAR borra lo que se ve (Anexo C-07: vuelve al cambiar de idioma). (bridge-ui.html L1645-L1648)
- [ ] **LOGU-07** Mensaje inicial «TallyBridge {v} started. Configure connection to begin. / TallyBridge {v} iniciado. Configura la conexión para comenzar.» con hora «--:--:--». **Posible bug**: se borra al arrancar y nunca se ve (Anexo C-06). (bridge-ui.html L389-L392, L501, L716-L720)

## 7. Idiomas (I18N)

- [ ] **I18N-01** Dos idiomas, inglés y español. Al abrir: el guardado (PREF-01); si no hay, el del sistema (si empieza con «es», español; si no, inglés). (bridge-ui.html L401-L406)
- [ ] **I18N-02** Cambiar de idioma: alterna, lo guarda, cambia el idioma del documento y repinta todo en el idioma nuevo: formulario (guardando lo tipeado), pantalla de operación, tabla de mapeo, registro completo y chip de estado. Antes el cambio parecía roto porque solo cambiaba el registro. (bridge-ui.html L683-L690, L710-L734)
- [ ] **I18N-03** Diccionario: objeto `_i` en bridge-ui.html L408-L678, **254 claves**, cada una con `en` y `es`. Uso: 160 desde esta página (más las 4 `oseeMode0`-`oseeMode3`, que se arman con un número), 51 desde los módulos IFB, 19 que manda el motor como clave del registro; **20 sin uso** (Anexo C-15). Tabla completa con los textos exactos en el **Anexo D**. Los textos de las guías llevan negritas, código y saltos (en la 2.0, texto con formato). (bridge-ui.html L408-L678)
- [ ] **I18N-04** Claves con variables (21), reemplazadas por nombre (`{name}`) en la UI; una variable que no llega queda escrita tal cual: `logConnecting` «Connecting to {name} at {target}… / Conectando a {name} en {target}…»; `logConnected` «Connected to {name} / Conectado a {name}»; `logDisconnected` «{name} disconnected / {name} desconectado»; `logNoAnswer` «{name}: no answer for {secs}s — reconnecting / {name}: sin respuesta por {secs}s — reconectando»; `logAutoMapped` «Auto-mapped {n} sources → cameras / Auto-mapeadas {n} fuentes → cámaras»; `logProbing` «Testing {name} at {target}… / Probando {name} en {target}…»; `logProbeOk` «Test OK: {name} responds / Prueba OK: {name} responde»; `logProbeFail` «Test failed: {error} / Prueba fallida: {error}»; `logDiscovered` «Search: {n} found on {nets} / Búsqueda: {n} en {nets}»; `logInputMode` «Osee: input assignment = {mode} / Osee: asignación de entradas = {mode}» ({mode} sale de `oseeMode` + el número {n}); `logSources` «Switcher exposes {n} sources: {list} / El switcher expone {n} fuentes: {list}»; `logScenes` «{n} scenes detected / {n} escenas detectadas»; `logScenesUpdated` «Scene list updated ({n}) / Lista de escenas actualizada ({n})»; `logReconnectFail` «Reconnect failed: {error} / Reconexión fallida: {error}»; `probeOkSources` «responds · {n} sources / responde · {n} fuentes»; `discNone` «No switcher found on {nets}. / No se encontró ningún switcher en {nets}.»; `discNoneBrand` «No {name} found on {nets}. / No se encontró ningún {name} en {nets}.»; `discOtherNetTip` «Its IP is outside {nets}: change it so it is on this network. / Su IP está fuera de {nets}: cambiásela para que quede en esta red.»; `initMsg` «TallyBridge {v} started. … / TallyBridge {v} iniciado. …»; `ifbReturnInputNumber` «Audio input {n} / Entrada de audio {n}»; `obsAutoMsg` «Auto-detected %d scenes / Auto-detectadas %d escenas» (esta usa `%d`). (bridge-ui.html L421-L445, L451, L458-L463, L501, L543, L576, L1606-L1614)
- [ ] **I18N-05** La función de traducción se comparte con los módulos IFB (`window.TallyBridgeText`). Si falta una clave devuelve la clave misma (Anexo C-16). (bridge-ui.html L680-L681)
- [ ] **I18N-06** Textos que hoy no cambian con el idioma (en la 2.0 deben ir en los dos): «EVENTO TALLYCOMM», «LISTO PARA CONECTAR», «CONFIGURACIÓN», «ACTIVO», «IFB PARA TALENT», «AUDIO DE PROGRAMA + CUE» (en español); «PROGRAM», «PREVIEW», «LOG», «OK», «ERROR», «SOFTWARE», los subtítulos de las marcas, «CAM n», «PGM», «PVW» (en inglés); los errores y registros del motor sin clave (español); toda la cáscara de Electron: carga, bandeja, aviso de versión, error de arranque (español, ELE-03, ELE-04, ELE-12, ELE-14); las descripciones de permisos del `Info.plist` (inglés, PKG-03). (bridge-ui.html L936, L945, L958, L1364, L1367, L1370, L1376, L384; electron-main.js L124-L126, L271-L284, L338, L351)
- [ ] **I18N-07** Los términos de broadcast no se traducen: PGM, PVW, IFB, Cue, Talent, API KEY, switcher, Program-Minus (igual que en los paneles de TallyComm, CLAUDE.md §16). (bridge-ui.html L408-L678)

## 8. Preferencias y datos guardados (PREF)

- [ ] **PREF-01** `tb-lang` en el localStorage de la página (origen http://127.0.0.1:4000): «en» o «es». Es la única preferencia de la página. El navegador que abre «Abrir en Browser» guarda la suya aparte. (bridge-ui.html L403, L685)
- [ ] **PREF-02** Config del switcher y del evento, en el archivo del motor (PKG-09): marca de la última conexión, IP/puerto/entradas de cada marca, URL, sala y API key. La UI la lee en el primer `status` y la escribe al conectar con éxito (el motor la guarda). (bridge-ui.html L811-L852, L1562-L1566; bridge.js L84-L117, L2124-L2125)
- [ ] **PREF-03** Contraseña de OBS: solo en memoria (de la página y del motor); en el archivo va siempre vacía. Hay que volver a escribirla al abrir la app. (bridge-ui.html L699, L1195; bridge.js L114)
- [ ] **PREF-04** Mapeo fuente → cámara en el archivo (`mapping`), un solo mapa por nombre de fuente para todas las marcas (Anexo C-25). (bridge-ui.html L1579-L1586; bridge.js L103, L2155-L2163)
- [ ] **PREF-05** Historial de IPs que conectaron bien, por marca, hasta 6 (`history`), para las sugerencias del campo de IP (SWU-16). (bridge-ui.html L853, L1159-L1165; bridge.js L1674-L1685)
- [ ] **PREF-06** Credenciales propias del IFB (`ifbRoom`, `ifbApiKey`) separadas de las del tally; conectar el switcher ya no las borra. (bridge-ui.html L749-L751, L836-L839; bridge.js L2094-L2097)
- [ ] **PREF-07** Tamaño y posición de la ventana en `window-state.json` (ELE-07). Nada de lo guardado hace que la app se conecte sola al abrir: la última sesión se ofrece (SWU-22). (electron-main.js L17, L146-L181; bridge.js L2410-L2415)

## 9. Electron: ventana, bandeja, ciclo de vida y versión (ELE)

- [ ] **ELE-01** Una sola instancia: si ya hay una abierta, la segunda se cierra al momento y la primera vuelve al frente (se restaura si estaba minimizada). (electron-main.js L9-L11, L362-L365)
- [ ] **ELE-02** Arranque en orden: ventana de carga → servidor local (`bridge.js` dentro del proceso principal, puerto 4000 forzado) → espera a que `GET /api/status` conteste 200 (primer intento a los 300 ms, después cada 150 ms, hasta 40 intentos, unos 6,3 s; si no, error «Servidor no respondió») → permiso de micrófono → cierra la carga → bandeja → ventana principal. (electron-main.js L42-L66, L302-L348)
- [ ] **ELE-03** Ventana de carga: 340 × 200, sin marco, transparente, centrada, fija; fondo #0d0d0d, borde #333, esquinas de 8 px; punto rojo de 12 px que late cada 1 s, «TALLY» + «BRIDGE» en rojo (22 px, 900) e «INICIANDO…» (solo español). Aparece cuando está pintada. (electron-main.js L303-L341)
- [ ] **ELE-04** Si el servidor no arranca: cierra la carga, muestra el error nativo con título «TallyBridge — Error» y «No se pudo iniciar el servidor:» + salto + el mensaje, y sale. (electron-main.js L349-L353)
- [ ] **ELE-05** Permiso de micrófono en macOS antes de abrir la ventana: si nunca se preguntó, lo pide (así la lista de entradas del IFB aparece en el primer uso); si ya se dio o negó, no pregunta; los errores se ignoran (la tarjeta IFB los muestra al reintentar). En Windows no hace nada. (electron-main.js L25-L40, L345)
- [ ] **ELE-06** Ventana principal: por defecto 1280 × 860, sin pasar del área útil de la pantalla principal menos 40 px; mínimo 800 × 600; fondo #0d0d0d; barra de título normal del sistema; título «TallyBridge»; ícono `icon.png` (Windows y Linux); se muestra recién pintada; carga http://127.0.0.1:4000. Contenido aislado (sin Node, aislamiento de contexto, sandbox). (electron-main.js L183-L200, L225-L230)
- [ ] **ELE-07** Recuerda tamaño y posición entre aperturas: guarda en `window-state.json` (carpeta de datos de la app) al mover o redimensionar (espera 400 ms) y al cerrar; no guarda si está minimizada y guarda el tamaño normal (no recuerda si estaba maximizada). Al abrir, limita el tamaño entre 800 y el ancho de la pantalla, y entre 600 y su alto; repone la posición solo si cae en alguna pantalla conectada (para no abrir fuera de la vista al desconectar un monitor). (electron-main.js L146-L181, L232-L237)
- [ ] **ELE-08** Permisos del contenido: solo se concede captura de **audio** a la propia página local (http://127.0.0.1:4000); video, cualquier otro permiso y cualquier otro origen se niegan, tanto al consultar como al pedir. **Parche web** en el mecanismo; la regla (el micrófono solo para el IFB) vale para la 2.0. (electron-main.js L202-L223)
- [ ] **ELE-09** Enlaces externos: todo `window.open` o navegación fuera de http://127.0.0.1:4000 se abre en el sistema (navegador o Ajustes) y la ventana no navega. Así funciona «ABRIR AJUSTES» de Red local (SWU-21). (electron-main.js L239-L250)
- [ ] **ELE-10** Cerrar la ventana en Mac la oculta: la app sigue con tally, IFB y bandeja. En Windows y Linux, cerrar la última ventana sale de la app (y apaga el tally, ELE-13). (electron-main.js L252-L260, L367-L370)
- [ ] **ELE-11** Dock en Mac: clic en el ícono muestra y enfoca la ventana, o la crea. (electron-main.js L356-L360)
- [ ] **ELE-12** Bandeja o barra de menú: ícono rojo de 16 px (PNG en base64, roto: Anexo C-17), ayuda «TallyBridge». Menú: «Abrir TallyBridge» (muestra y enfoca, o crea), separador, «Abrir en Browser» (abre http://127.0.0.1:4000 en el navegador por defecto), separador, «Salir». Clic en el ícono: enfoca si se ve, muestra si está oculta, crea si no existe. Solo español. (electron-main.js L68-L79, L263-L299)
- [ ] **ELE-13** Salir apaga el tally: al salir por cualquier vía (Salir de la bandeja, Cmd+Q, Dock, cerrar en Windows) se frena la salida una vez, el motor manda «clear» a TallyComm de las cámaras que encendió (espera hasta 2 s) y recién después sale; así ningún teléfono queda en rojo sin nadie switcheando. Además, el motor hace lo mismo ante SIGINT/SIGTERM. (electron-main.js L372-L383; bridge.js L2424-L2438)
- [ ] **ELE-14** Aviso de versión nueva (no se actualiza sola, a propósito: no puede reiniciarse en medio de un show). Una vez por apertura, solo en la app empaquetada, al mostrarse la ventana: pide a GitHub la última versión publicada de `noctavoxfilms/tallybridge` (timeout 6 s); compara con la propia (tres números, ignora la «v»); si hay una más nueva y **hay un switcher conectado**, espera y vuelve a mirar cada 60 s hasta que no lo haya; entonces muestra un diálogo nativo informativo: «Hay una versión nueva: {versión}», detalle «Tenés la v{actual}. Podés seguir usando esta y actualizar cuando te quede cómodo.», botones «Ir a la descarga» (abre https://tallycomm.com/bridge, que da el archivo correcto para la Mac) y «Después». Sin red, GitHub caído o cualquier error: silencio. Solo español. (electron-main.js L81-L144, L227-L230)
- [ ] **ELE-15** Menú de la app: no se define uno propio; queda el de Electron (en Mac, TallyBridge / Archivo / Edición / Visualización / Ventana / Ayuda; en Windows, barra de menú dentro de la ventana). De ahí salen: Acerca de, Salir (Cmd+Q), cerrar (Cmd+W, que oculta), copiar, pegar, cortar, deshacer y seleccionar todo en los campos (la API key se pega así), recargar, zoom, pantalla completa y herramientas de desarrollador. La 2.0 debe tener al menos Acerca de, Salir, cerrar ventana y edición de texto. (electron-main.js, todo el archivo: no hay `Menu.setApplicationMenu`)

## 10. Búsqueda de switchers en la red (DSC)

- [ ] **DSC-01** Recuadro «SWITCHERS ON THE NETWORK / SWITCHERS EN LA RED» en el panel Tally (al configurar), con botón «SEARCH / BUSCAR» («SEARCHING… / BUSCANDO…» y deshabilitado mientras busca); al terminar, a la derecha, las redes recorridas y el tiempo (p. ej. «192.168.0.0/24 · 6.9 s»). Manual: nunca busca sola al abrir (sí tras un fallo, SWU-20). Una búsqueda a la vez: el motor contesta `busy` a una segunda. (bridge-ui.html L168-L182, L454-L456, L1064-L1105; bridge.js L2345-L2365)
- [ ] **DSC-02** Resultados, una fila por equipo: logo, nombre (lo que el equipo dice: nombre de la Osee, «vMix 27…», «OBS · WebSocket 5.x», nombre Bonjour del ATEM, producto del TriCaster; si no, la marca), IP y etiquetas: «this computer / esta computadora» (127.0.0.1), «password / contraseña» (OBS o TriCaster que piden clave), «other network / otra red» en amarillo con la explicación `discOtherNetTip` al pasar el mouse. Botón «USE / USAR», deshabilitado si es de otra red. Orden: Osee, ATEM, vMix, OBS, Roland, TriCaster, RGBlink, AVMatrix, y por IP. (bridge-ui.html L457-L463, L1075-L1083; discover.js L367-L372)
- [ ] **DSC-03** Sin resultados: «No switcher found on {nets}. / No se encontró ningún switcher en {nets}.»; si fue la búsqueda de una sola marca, «No {name} found on {nets}. / No se encontró ningún {name} en {nets}.» («—» si no hubo redes). Bloqueo de Red local: la ayuda con ABRIR AJUSTES (SWU-21). Error: su texto. Si el puerto UDP 19522 estaba ocupado: «AVMatrix was not searched: another program is using UDP port 19522. / No se buscó AVMatrix: otro programa usa el puerto UDP 19522.» (bridge-ui.html L458-L459, L464, L1069-L1084)
- [ ] **DSC-04** USAR: copia la IP (y el puerto en OBS, vMix, Roland, TriCaster y RGBlink) a la marca, la elige, borra la prueba anterior y corre PROBAR solo. Conectar sigue siendo un clic del operador. No completa la contraseña de OBS. (bridge-ui.html L1116-L1127)
- [ ] **DSC-05** Qué recorre: cada interfaz IPv4 no interna con IP privada (10/8, 172.16/12, 192.168/16); una máscara mayor que /24 se achica a /24 (máximo 254 direcciones por interfaz); cada red una vez; sin las IP propias. Además 127.0.0.1, solo para OBS y vMix. No recorre 169.254 ni redes públicas (Anexo C-33). (discover.js L30-L60, L330-L336)
- [ ] **DSC-06** Marcas por TCP (Osee, vMix, OBS, Roland, TriCaster): 30 equipos a la vez, hasta 5 conexiones por equipo; 800 ms para conectar y 1200 ms para la respuesta después de conectar; corta al reconocer la respuesta o al pasar 64 KB. (discover.js L25-L28, L67-L89, L316-L328)
- [ ] **DSC-07** Osee GoStream: TCP 19010; manda una trama GSP (EB A6 00, largo en 2 bytes little-endian = JSON + 2, JSON `{"id":"deviceName","type":"get"}`, CRC16-Modbus little-endian); lee tramas EB A6 (sin verificar el CRC): si llega `deviceName` con valor, ese es el nombre; si hubo alguna trama válida pero no el nombre, «GoStream». (discover.js L108-L141, L319-L320)
- [ ] **DSC-08** vMix: TCP 8099; manda «VERSION» + CR LF y reconoce «VERSION OK <versión>» → «vMix <versión>», con el puerto. (discover.js L143-L147, L321-L322)
- [ ] **DSC-09** OBS: TCP 4455; pedido HTTP de cambio a WebSocket (clave fija, subprotocolo `obswebsocket.json`); exige «HTTP/1.1 101» y el saludo con `obsWebSocketVersion` → «OBS · WebSocket <versión>»; si el saludo trae `authentication`, marca «contraseña». No completa la sesión. (discover.js L149-L160, L323-L324)
- [ ] **DSC-10** Roland Smart Tally: HTTP GET `/tally/1/status` al 80 (800 ms, `Connection: close`, lee hasta 8 KB); 200 con cuerpo onair, selected o unselected → «Roland Smart Tally», con el puerto. (discover.js L91-L106, L162-L169)
- [ ] **DSC-11** TriCaster: HTTP GET `/v1/version` al 80; 200 con `<version` o tricaster/newtek/vizrt en el cuerpo → nombre de `<product_name>` o «TriCaster»; 401 o 403 con `WWW-Authenticate` que nombre tricaster/newtek/vizrt/livepanel → «TriCaster» con contraseña. (discover.js L170-L178)
- [ ] **DSC-12** Marcas por UDP (ATEM, RGBlink, AVMatrix): un socket por marca; manda el saludo a todas las direcciones de a 32 cada 5 ms y espera 1,5 s después del último; junta las respuestas por IP de origen. (discover.js L183-L213)
- [ ] **DSC-13** ATEM: UDP 9910 con el mismo saludo de 20 bytes que usa `atem-connection` (10 14 53 AB 00 00 00 00 00 3A 00 00 01 …); acepta respuesta desde el 9910 de 12 bytes o más → «ATEM». (discover.js L215-L217, L339-L341)
- [ ] **DSC-14** ATEM por Bonjour: pregunta mDNS PTR `_blackmagic._tcp.local` a 224.0.0.251:5353 desde un puerto propio (dos veces, a los 0 y 400 ms; cierra a los 2 s); lee los TXT y, si `class` contiene «atem» (`AtemSwitcher`), lo da por ATEM con el nombre del TXT `name`. Lo encuentra aunque tenga una IP de otra subred (el ATEM recién sacado de la caja con 192.168.10.240): sale como «otra red». (discover.js L237-L297, L342)
- [ ] **DSC-15** RGBlink: UDP 1000 con el texto `<T00006866010000CF>` (dirección 00, SN 00, comando 68, datos 66 01 00 00, suma módulo 256), el mismo que usa la conexión; acepta respuesta desde el 1000 de 4 bytes o más → «RGBlink mini», con el puerto. (discover.js L219-L224, L344-L347)
- [ ] **DSC-16** AVMatrix: manda `5A 0B 00 00 00 00 02 FE 01 <suma> DD` al UDP 19523 y escucha en el 19522 (puerto fijo, ahí contesta el equipo); acepta tramas que empiezan en 5A, terminan en DD y cuyo largo coincide → «AVMatrix». Si el 19522 está ocupado, nota `avmatrix-port-busy`. El motor saca AVMatrix de la búsqueda si hay una conexión AVMatrix activa (es la dueña del 19522). (discover.js L226-L235, L348-L355; bridge.js L2352-L2353)
- [ ] **DSC-17** Une y limpia: un equipo por marca + IP (el nombre de Bonjour gana sobre «ATEM»); marca «otra red» si la IP no está en las redes recorridas (salvo 127.0.0.1). (discover.js L359-L372)
- [ ] **DSC-18** Detecta el bloqueo de Red local de macOS: cuenta los intentos TCP/HTTP y los rechazados con EHOSTUNREACH en menos de 200 ms; da `blocked` con 20 intentos o más y 80 % o más rechazados así (un equipo apagado no contesta o da EHOSTDOWN; el permiso negado falla al instante). (discover.js L13-L15, L62-L65, L377-L379)
- [ ] **DSC-19** Resultado: lista de equipos (marca, IP, puerto si aplica, nombre, contraseña, otra red), redes recorridas en CIDR, cantidad de direcciones, `blocked`, notas y milisegundos. Se puede pedir una sola marca. Para pruebas acepta direcciones, puertos y puerto de escucha de AVMatrix propios (sin Bonjour ni 127.0.0.1): en la 2.0, simuladores de las 8 marcas dentro del repo. (discover.js L305-L385)
- [ ] **DSC-20** Solo lectura: manda los mismos saludos y consultas que la conexión y no cambia nada en ningún equipo (Anexo C-34). (discover.js L1-L15)
- [ ] **DSC-21** Registro de la búsqueda (lo escribe el motor con clave): «Searching the network for switchers… / Buscando switchers en la red…», «Search: {n} found on {nets} / Búsqueda: {n} en {nets}» y, si está bloqueada, «macOS is not letting TallyBridge use the local network / macOS no deja que TallyBridge use la red local» como error. (bridge-ui.html L433-L435; bridge.js L2354-L2358)

## 11. Empaquetado y permisos (PKG)

- [ ] **PKG-01** Identidad a conservar: identificador `com.tallycomm.tallybridge` (el de la 2.0 en Mac debe ser el mismo para heredar los permisos de Red local y micrófono y no aparecer como otra app), nombre «TallyBridge», versión 1.5.15, «Copyright © 2025 Noctavox», autor Noctavox, descripción «TallyBridge — conecta tu switcher a TallyComm». (package.json L2-L6, L26-L28)
- [ ] **PKG-02** Mac: categoría Video, ícono `icon.icns`, Hardened Runtime, notarizada con el equipo 8922S5NL5T, admite modo oscuro, un DMG por arquitectura (Intel y Apple Silicon), sistema mínimo 10.15 (lo pone Electron; visto en la app instalada). (package.json L45-L72)
- [ ] **PKG-03** Textos de permisos en el `Info.plist` (solo inglés, Anexo C-35): micrófono «TallyBridge uses the selected console audio input to send Program-Minus only to authorized on-camera talent.»; Red local «TallyBridge connects to your video switcher on the local network to read which cameras are on air, and can search the network to find it.»; servicios Bonjour `_blackmagic._tcp`. (package.json L55-L61)
- [ ] **PKG-04** Entitlements: `allow-jit`, `allow-unsigned-executable-memory`, `disable-library-validation` (por Electron/V8 y módulos de npm sin firmar; una app Swift no los necesita), `network.client`, `network.server` y `device.audio-input` (micrófono con Hardened Runtime: este sí hace falta). (build/entitlements.mac.plist L1-L38)
- [ ] **PKG-05** DMG: título «Instala TallyBridge», ventana de 540 × 380, la app en (150, 185) y el acceso a Aplicaciones en (390, 185). (package.json L84-L103)
- [ ] **PKG-06** Windows: instalador NSIS para x64 y arm64, de un clic, por usuario (no para toda la máquina), que borra los datos de la app al desinstalar. Sin firma de código (pendiente en CLAUDE.md). (package.json L73-L83, L104-L108)
- [ ] **PKG-07** Contenido de la app: `electron-main.js`, `bridge.js`, `discover.js`, `bridge-ui.html`, `ifb-return.js`, `ifb-cue.js`, `spike/ifb-capture-spike.js`, los 8 logos `assets/brand/*.png` (atem, avmatrix, obs, osee, rgblink, roland, tricaster, vmix) y `node_modules` (sin electron-builder ni caché). Se arma en `dist.noindex`, para que Spotlight no liste las copias armadas. (package.json L29-L44)
- [ ] **PKG-08** Dependencias: `atem-connection` ^3.9.0, `express` ^4.18.0, `livekit-client` 2.15.0 (fija), `ws` ^8.17.0; Electron ^29 (sin soporte) y electron-builder ^24. (package.json L15-L24)
- [ ] **PKG-09** Archivo de config que la 2.0 debe tomar en el primer arranque: Mac `~/.tallybridge/tallybridge-config.json`; Windows `%APPDATA%\.tallybridge\tallybridge-config.json` (usa APPDATA antes que HOME); en modo Node sin Electron, `~/tallybridge-config.json`. Permisos 0600. Contenido: `config` (`switcher`, `obsHost`, `obsPort`, `obsPassword` siempre vacía, `rgblinkHost`, `rgblinkPort`, `atemHost`, `vmixHost`, `vmixPort`, `oseeHost`, `rolandHost`, `rolandPort`, `rolandInputs`, `tricasterHost`, `tricasterPort`, `tricasterInputs`, `avmatrixHost`, `avmatrixInputs`, `tallyUrl`, `tallyRoom`, `tallyApiKey`, `ifbRoom`, `ifbApiKey`; un `ifbUrl` viejo se descarta), `mapping` (nombre de fuente → cámara) e `history` (marca → hasta 6 IP). Trae la API key del evento: no se sube ni se registra. (bridge.js L84-L117)
- [ ] **PKG-10** Otros datos de la app, en la carpeta de datos de Electron (Mac `~/Library/Application Support/TallyBridge/`, Windows `%APPDATA%\TallyBridge\`): `window-state.json` y el localStorage con `tb-lang`. (electron-main.js L17; bridge-ui.html L403)
- [ ] **PKG-11** Servidor local fijo en 127.0.0.1:4000, no configurable; la ventana, la bandeja («Abrir en Browser») y el modo Node lo usan. Solo acepta pedidos de su propia dirección y página (sin CORS). (electron-main.js L14, L48, L225, L280; bridge.js L30-L48)
- [ ] **PKG-12** Comandos: `start` (solo el motor con Node; abre la UI en el navegador), `electron`, `dev`, `build:mac`, `build:win`, `build:all`. No hay configuración de publicación: no se arma canal de actualización, la app solo avisa (ELE-14). (package.json L7-L14; bridge.js L2399-L2407)

---

## Anexo A · Rutas de la API local y eventos SSE que usa la ventana

Servidor: `http://127.0.0.1:4000` (bridge.js). Todas las rutas rechazan pedidos de otra dirección u origen
(bridge.js L30-L48).

| Ruta | Quién la usa y dónde | Qué manda | Qué recibe |
|---|---|---|---|
| `GET /` | Electron carga la página (electron-main.js L225); bandeja «Abrir en Browser» (L280) | — | `bridge-ui.html` |
| `GET /api/status` | Solo Electron, para saber que el servidor arrancó (electron-main.js L54) | — | estado + `savedConfig` |
| `GET /events` (SSE) | Página, al cargar (bridge-ui.html L789) | — | eventos de abajo |
| `POST /api/probe` | PROBAR (bridge-ui.html L1033) | `switcher`, `host`, `port`?, `password`? (OBS) | `{ok, device, sources}` o `{ok:false, error, localNetwork}` |
| `POST /api/discover` | BUSCAR y búsqueda automática (bridge-ui.html L1096) | `{}` o `{brands:[marca]}` | `{ok, found, networks, hosts, blocked, notes, ms}` o `{ok:false, error}` (`busy` si ya hay una) |
| `POST /api/connect` | CONECTAR y RECONECTAR (bridge-ui.html L1562) | marca + campos de las 8 marcas + `tallyRoom`, `tallyUrl`, `tallyApiKey` | `{ok}` o `{ok:false, error}` |
| `POST /api/disconnect` | DESCONECTAR (bridge-ui.html L1576) | — | `{ok}` |
| `POST /api/mapping` | Selector de cámara y AUTO-DETECTAR (bridge-ui.html L1581) | `{sceneName, cameraNumber}` (0 = ignorar) | `{ok, mapping}` |
| `POST /api/ifb/config` | Puente de config del IFB (bridge-ui.html L779) | `{room, apiKey}` | `{ok}` o 400 `{error}` |
| `GET /assets/brand/<marca>.png` | Logos de la grilla y de la búsqueda (bridge-ui.html L1178) | — | PNG (caché 1 día) |
| `GET /vendor/livekit-client/livekit-client.umd.js` | SDK del IFB (bridge-ui.html L1661) | — | JS |
| `GET /ifb-return.js`, `GET /ifb-cue.js` | Módulos IFB (bridge-ui.html L1662-L1663) | — | JS sin caché |
| `GET /spike/ifb-capture-spike.js` | Diagnóstico IFB (bridge-ui.html L1670) | — | JS |
| `POST /api/ifb/token`, `/api/ifb/cue-token`, `/api/ifb/cue-state` | No las llama esta página: las usan `ifb-return.js` e `ifb-cue.js` (otro inventario) | | |

Fuera del servidor local: Google Fonts (bridge-ui.html L7), `x-apple.systempreferences:…Privacy_LocalNetwork`
(L1059), API de GitHub `api.github.com/repos/noctavoxfilms/tallybridge/releases/latest` y la página
`https://tallycomm.com/bridge` (electron-main.js L93, L100-L104).

| Evento SSE | Dónde se escucha | Qué trae | Qué hace la ventana |
|---|---|---|---|
| `status` | bridge-ui.html L790, L795-L875 | `connected`, `connecting`, `error`, `obsVersion` (sin uso), `pgmScene`, `pvwScene`, `pgmCam`, `pvwCam`, `pgmScenes`, `pvwScenes`, `pgmCams`, `pvwCams`, `version`, `config` (entera, con API keys), `history` | estado, chip, versión, config del formulario (solo el primero), pantalla |
| `scenes` | L791, L877-L882 | `scenes` (`sceneName`, `displayName`), `mapping` | tabla de mapeo y tarjetas |
| `log` | L792, L1619 | `msg`, `type` (info, success, warn, error), `ts`, `key`?, `params`? | entrada del registro |
| `tally` | L793, L884-L888 | `cameras`, `bus`, `ok`, `status` o `error` | destello de PGM o PVW (ignora `ok`) |

Al abrir `/events`, el motor manda enseguida un `status` y un `scenes` (bridge.js L2051-L2058).

## Anexo B · Tiempos y números

| Qué | Valor | Dónde |
|---|---|---|
| Cámaras de TallyComm | 1 a 8 | bridge-ui.html L399 |
| Entradas guardadas del registro | 200 | bridge-ui.html L1623, L1631 |
| Destello de la tarjeta PGM/PVW | opacidad 0,5 por 80 ms, vuelve en 0,2 s | bridge-ui.html L1493-L1494 |
| Parpadeo del punto de la marca | 2 s | bridge-ui.html L29-L30 |
| Barra superior / barra de registro | 52 px / 42 px | bridge-ui.html L26, L49 |
| Panel del registro abierto | hasta 480 × 420 px, a 16 px de los bordes | bridge-ui.html L50 |
| Cortes de diseño | 900 px y 700 px de ancho; 700 px de alto | bridge-ui.html L112, L320, L324, L334 |
| Paneles Tally / IFB | 1.16 / 0.84 partes, IFB mínimo 320 px | bridge-ui.html L57 |
| Tarjeta de marca | mínimo 88 px de ancho, 78 px de alto (68 en compacto) | bridge-ui.html L61, L347 |
| Nombre de fuente en el mapeo | 180 px | bridge-ui.html L243 |
| Medidor IFB | se mueve en 80 ms (diagnóstico 70 ms) | bridge-ui.html L283, L197 |
| Entradas: Roland | 4, 6, 8, 12, 20 (8) | bridge-ui.html L1317 |
| Entradas: TriCaster | 4, 6, 8, 12, 16 (8) | bridge-ui.html L1288 |
| Entradas: AVMatrix | 4, 6, 8, 13 (4) | bridge-ui.html L1266 |
| IP y puerto de fábrica | OBS 127.0.0.1:4455; vMix 127.0.0.1:8099; ATEM 192.168.10.240; RGBlink 192.168.0.99:1000; Osee 192.168.1.100; Roland 192.168.0.1:80; TriCaster 192.168.1.10:80; AVMatrix 192.168.1.110 | bridge-ui.html L1188-L1326, L1509-L1525 |
| Historial de IP por marca | 6 | bridge.js L1674 |
| Espera del motor en PROBAR tras conectar | 0,9 s | bridge.js L2310 |
| Sala del IFB | se corta a 64 caracteres | bridge.js L2171 |
| Puertos de la búsqueda | Osee 19010, vMix 8099, OBS 4455, Roland 80, TriCaster 80 (TCP/HTTP); ATEM 9910, RGBlink 1000, AVMatrix 19523 (UDP), escucha AVMatrix 19522; mDNS 224.0.0.251:5353 | discover.js L23-L24, L292 |
| Conectar / respuesta (TCP) | 800 ms / 1200 ms | discover.js L25-L26 |
| Espera UDP tras el último envío | 1,5 s | discover.js L27 |
| Envío UDP | de a 32 cada 5 ms | discover.js L204-L207 |
| mDNS | dos preguntas (0 y 400 ms), cierra a los 2 s | discover.js L292-L294 |
| Equipos a la vez (TCP) | 30 (hasta 5 conexiones cada uno) | discover.js L28 |
| Tope de lectura | 64 KB (TCP), 8 KB (HTTP) | discover.js L82, L98 |
| Direcciones por interfaz | hasta 254 (/24) | discover.js L43-L44 |
| Bloqueo de Red local | ≥ 20 intentos y ≥ 80 % rechazados en < 200 ms | discover.js L64, L379 |
| Duración típica | unos 7 s en una /24 (CLAUDE.md §19) | — |
| Puerto del servidor local | 4000 | electron-main.js L14 |
| Espera del servidor al arrancar | primer intento a 300 ms, cada 150 ms, 40 intentos (~6,3 s) | electron-main.js L52-L63 |
| Ventana de carga | 340 × 200 | electron-main.js L305 |
| Ventana principal | 1280 × 860 por defecto (área útil − 40), mínimo 800 × 600 | electron-main.js L152, L188-L189 |
| Prueba de «visible en una pantalla» | 200 × 100 px | electron-main.js L166-L167 |
| Guardado de la ventana | 400 ms después del último cambio | electron-main.js L234 |
| Aviso de versión | timeout 6 s; con switcher conectado reintenta cada 60 s | electron-main.js L104, L119 |
| Apagar el tally al salir | hasta 2 s | bridge.js L2431 |
| Ícono de la bandeja | 16 × 16 | electron-main.js L68-L71 |

## Anexo C · Posibles bugs, dudas y diferencias

### Corregir en la 2.0

- **C-01 · El número de entradas vuelve a 4 (Roland, TriCaster, AVMatrix).** Al guardar lo tipeado, el valor
  del selector queda como texto («12») y al dibujarlo se compara con números (`n === "12"`): ninguna opción
  queda elegida y el selector muestra la primera (4). PROBAR rehace el formulario (sus `status`), así que
  después de probar el selector dice 4 y **CONECTAR manda 4 entradas** aunque se haya elegido 12, 16 o 20:
  las entradas 5 en adelante no tienen tally. Lo mismo tras BUSCAR, USAR, cambiar de idioma o desconectar y
  RECONECTAR en la misma sesión. Al abrir la app no pasa (la config llega como número).
  (bridge-ui.html L704-L706, L1265-L1267, L1287-L1289, L1316-L1318, L1556-L1558)
- **C-02 · Conectar una marca borra lo guardado de las otras siete.** CONECTAR arma la config con lo que hay
  en pantalla o con el valor de fábrica para las marcas que no se ven, y el motor la guarda entera. Al volver
  a otra marca, su campo muestra la IP de fábrica (la vieja solo queda como sugerencia, si conectó alguna vez).
  En la 2.0: config por marca. (bridge-ui.html L1507-L1529, L1551-L1559; bridge.js L2072-L2097)
- **C-03 · «Búsqueda en curso» se muestra como «no se encontró nada».** Si el motor contesta `busy`, la UI lo
  pinta como «No se encontró ningún switcher en —.». (bridge-ui.html L1101-L1102, L1072-L1074)
- **C-04 · Cada `status` rehace el formulario sin guardar lo tipeado.** Sala y key se salvan (se copian en
  cada tecla), pero una IP o un puerto a medio escribir vuelven al último valor guardado y se pierde el foco
  si llega un `status` (por ejemplo al guardar la config del IFB o durante una prueba). Mientras corre PROBAR,
  el formulario rehecho muestra PROBAR habilitado otra vez. (bridge-ui.html L872-L873, L915-L962)
- **C-05 · Probar una IP y conectar otra.** Cambiar la IP después de un PROBAR bien no invalida la prueba.
  (bridge-ui.html L902-L908, L1017-L1046)
- **C-06 · El mensaje inicial del registro nunca se ve.** Al arrancar, `applyLang()` llama a `rerenderLog()`,
  que vacía el registro, incluida la entrada fija «TallyBridge … started». Después `onStatus` intenta
  ponerle la versión a un elemento que ya no existe. (bridge-ui.html L389-L392, L716-L720, L1636-L1643, L1658)
- **C-07 · LIMPIAR no limpia de verdad.** Borra lo que se ve pero no la memoria: al cambiar de idioma vuelve
  todo. (bridge-ui.html L1645-L1648, L1636-L1643)
- **C-08 · Error repetido en el registro.** Cada `status` con error (sin estar conectando) agrega una línea,
  además de la que ya escribe el motor. (bridge-ui.html L874)
- **C-09 · Un tally que falla no se ve.** El evento `tally` trae si TallyComm lo aceptó (p. ej. 401 por la key),
  pero la tarjeta parpadea igual; el único rastro es una línea en el registro, que está cerrado. Ya está
  pendiente en CLAUDE.md («Indicador visual prominente cuando tally POST falla»). (bridge-ui.html L884-L888;
  bridge.js L2011-L2031)
- **C-10 · Sin aviso si se cae el servidor local.** La conexión SSE no tiene manejo de error: la pantalla queda
  con el último estado. En la 2.0 el motor va dentro de la app, pero conviene el mismo cuidado con el motor
  en Go. (bridge-ui.html L789-L793)
- **C-11 · Ventanas bajas: no se puede cambiar de marca.** Con 700 px de alto o menos (una laptop de 768 px),
  al elegir un switcher se ocultan las otras siete y no hay «CAMBIAR»: hay que agrandar la ventana o usar
  BUSCAR → USAR. El diseño de la Signal Console pedía chip con el modelo y CAMBIAR. (bridge-ui.html L345-L346;
  TALLYBRIDGE.md)
- **C-12 · Restos del asistente viejo.** El chip «LISTO PARA CONECTAR / CONFIGURACIÓN» no cambia al completar
  sala y key (solo al rehacer el formulario). `refreshConnectState()` busca pasos, bloques y tarjetas de un
  formulario que ya no existe (`.connect-wrap .step`, `.blk`, `.cols2 .form-card`), y `stepHtml()`, las
  variables `s1`-`s3` y los estilos `.connect-wrap`, `.step`, `.blk`, `.cols2`, `.connect-header`,
  `.cols-3` no se usan. (bridge-ui.html L64-L95, L113, L910-L921, L945, L985-L999)
- **C-13 · Textos sin traducir.** Ver I18N-06. Además, dos claves de registro que manda el motor no están en
  el diccionario (`logIfbTokenFail`, `logIfbTokenNetworkFail`): se ven en español en los dos idiomas.
  (bridge-ui.html L936-L958, L1364-L1398; bridge.js)
- **C-14 · Español mezclado.** Voseo («Elegí», «Conectá», «Probá», «Obtenela», «Activalo», «copiá»,
  «cambiásela», «completá», «Tenés», «Podés», «Ingresá», «Configuralo», «INICIÁ», «CONFIGURÁ») junto a tuteo
  («Conecta tu switcher», «Configura», «Asigna», «Abre», «Ve a», «Activa», «Ingresa», «Asegúrate», «Debes»,
  «Anota», «Verifica»). La clave sin uso `config` dice «CONFIGURACION» sin tilde. Elegir un registro para la 2.0.
  (bridge-ui.html L408-L678; electron-main.js L125)
- **C-15 · 20 claves sin uso.** `config`, `connectTitle`, `connectSub`, `step2`, `step3`, `pickFirst`,
  `sourcesDetected`, `roomHint`, `serverUrlHint`, `apiKeyHint`, `assignCams`, `_manualTest`,
  `ifbReturnOptional`, `ifbReturnIndependent`, `ifbReturnRoom`, `ifbReturnRoomHint`, `ifbReturnApiKey`,
  `ifbReturnApiKeyHint`, `catStreaming`, `catSwitcher`. Tres eran útiles y hoy no se ven: «El mismo nombre que
  usan los camarógrafos al entrar» (sala), «El default tallycomm.com funciona para todos…» (URL) y
  «Obtenela desde el dashboard del evento → sección SWITCHER API KEY» (key; la franja oculta las ayudas). Las
  categorías «SOFTWARE DE STREAMING» / «SWITCHER» ya no dividen la grilla (CLAUDE.md §19 todavía dice que sí).
  (bridge-ui.html L56, L413-L415, L447-L448, L468, L472, L480-L485, L496-L498, L508-L514, L663-L665)
- **C-16 · Traducción que devuelve la clave.** `t()` devuelve la clave si falta: el texto de respaldo de los
  módulos IFB nunca se usa, y un modo de Osee desconocido se vería como «oseeMode4». (bridge-ui.html L680,
  L1612; ifb-return.js L61-L65)
- **C-17 · Bandeja rota.** El ícono es un PNG en base64 sin final (ya anotado en CLAUDE.md); si no carga, el
  ícono queda vacío y su menú (Abrir, Abrir en Browser, Salir) no se alcanza. En Mac queda el Dock.
  (electron-main.js L68-L79)
- **C-18 · El aviso de versión solo respeta el tally.** Espera mientras haya un switcher conectado, pero no si
  el IFB está al aire sin switcher; y es un diálogo modal, no el «aviso discreto que no tapa IFB» del diseño.
  (electron-main.js L117-L127; TALLYBRIDGE.md)
- **C-19 · Puerto 4000 fijo.** Si otro programa lo ocupa, el servidor no arranca (CLAUDE.md: tira el proceso);
  si lo ocupa un TallyBridge en modo Node que contesta `/api/status`, la ventana carga ese otro.
  (electron-main.js L14, L43-L66)
- **C-20 · Micrófono pedido en el primer arranque.** macOS pregunta por el micrófono aunque nunca se use el
  IFB. En la 2.0, pedirlo al usar el IFB. (electron-main.js L30-L40, L345)
- **C-21 · «Abrir en Browser» abre una segunda interfaz completa.** Si ahí se inicia el IFB, hay dos emisores
  con la misma identidad (`tallybridge-ifb-return`) y LiveKit saca a uno; el idioma queda guardado aparte.
  (electron-main.js L279-L281)
- **C-22 · Durante la reconexión se pierde la pantalla de operación.** Si el switcher se cae y el motor
  reintenta, la UI vuelve al formulario: desaparecen las tarjetas PGM/PVW y el mapeo, y CONECTAR queda
  habilitado (se puede volver a pulsar mientras conecta). El diseño pedía conservar configuración y mapeo,
  mostrar la causa y «RECONECTAR» solo para el tally. (bridge-ui.html L872-L873, L954; TALLYBRIDGE.md)
- **C-23 · IP de fábrica escritas como valor.** Invitan a PROBAR contra una dirección que no es la del equipo;
  la de Roland (192.168.0.1) suele ser la del router. Mejor como ejemplo gris. (bridge-ui.html L1188-L1326)
- **C-24 · Ayudas que no coinciden.** vMix dice «puerto siempre 8099» y el campo deja cambiarlo; el subtítulo
  de Osee no nombra la Duet 8 ISO; AVMatrix ofrece 8 entradas que su ayuda no menciona; TriCaster (16),
  Roland (20) y AVMatrix (13) ofrecen más entradas que cámaras (las de más solo se pueden ignorar). La
  ayuda de TriCaster en el mapeo nombra rutas internas de la API. (bridge-ui.html L599, L646-L648, L660,
  L897, L1266-L1317)
- **C-25 · Un solo mapeo para todas las marcas.** El mapa es por nombre de fuente: marcas con nombres iguales
  comparten asignaciones. Pendiente en CLAUDE.md («Guardar mapping separado por switcher»). (bridge.js L2155-L2163)
- **C-26 · AUTO-DETECTAR no reconoce «Camara 1» sin tilde.** (bridge-ui.html L1593)
- **C-27 · Letras bajadas de internet.** Sin red, la ventana cambia de tipografía. La 2.0 debe llevarlas
  dentro. (bridge-ui.html L7)
- **C-28 · Búsqueda de una sola marca sin detección de bloqueo.** El bloqueo de Red local solo cuenta intentos
  TCP/HTTP; una búsqueda automática de ATEM, RGBlink o AVMatrix (solo UDP) nunca lo detecta y dice «No se
  encontró ningún …». El comentario dice «hasta 4 conexiones por equipo» y son 5 (Roland y TriCaster hacen
  cada uno su GET). (discover.js L28, L62-L65, L316-L328, L379)
- **C-29 · Redes que la búsqueda no recorre.** 169.254 (cable directo sin DHCP), redes no privadas y, con
  máscaras mayores que /24, todo lo que no sea la /24 propia. Una Osee o un Roland en otra subred no aparecen
  (solo el ATEM, por Bonjour). (discover.js L33, L39-L44)
- **C-30 · Windows deja la config al desinstalar.** El desinstalador borra `%APPDATA%\TallyBridge` pero la
  config (con la API key) está en `%APPDATA%\.tallybridge`. (package.json L107; bridge.js L84-L88)
- **C-31 · Instancia única con la ventana oculta.** Un segundo proceso solo enfoca la ventana (y la restaura
  si estaba minimizada), no la muestra si estaba oculta. En Mac lo normal es que el sistema mande `activate`
  y sí la muestre. (electron-main.js L362-L365)
- **C-32 · La config completa sale por el canal SSE.** El `status` lleva la config entera a la página, con
  las dos API keys y la contraseña de OBS si se tipeó. El canal es local y cerrado; en la 2.0 no debería
  salir del proceso. (bridge.js L1722)
- **C-33 · Detalles menores.** Los hosts guardados entran a los campos sin escapar (una comilla rompería el
  campo; bridge-ui.html L1188-L1326); `.advanced-section` usa una variable `--bor` que no existe (no se
  dibuja la línea; L150); el violeta `--pur` no se usa (L17); hay dos funciones de escape iguales
  (`escHtml`, `esc`; L1144, L1484); `autoFind()` recibe una IP que no usa (L1109); `obsVersion` llega y no
  se muestra; el menú por defecto deja abrir las herramientas de desarrollador en la app publicada (ELE-15).

### Dudas

- **C-34 · Saludos de la búsqueda.** El saludo al ATEM abre una sesión que queda a medio abrir hasta que el
  ATEM la descarta (¿ocupa un lugar de cliente unos segundos?). Cualquier equipo que conteste en UDP 1000
  cuenta como RGBlink, y cualquier `/v1/version` con `<version>` como TriCaster (falsos positivos posibles).
  El CRC de las tramas de la Osee no se verifica. (discover.js L170-L178, L215-L217, L340, L345)
- **C-35 · Permisos solo en inglés.** El `Info.plist` no tiene `InfoPlist.strings` en español: el cuadro de
  macOS de micrófono y Red local sale en inglés. (package.json L55-L57)
- **C-36 · Entitlements de red.** `network.client` y `network.server` son del App Sandbox, que la app no usa:
  hoy no hacen nada. Solo importan si la 2.0 va con sandbox. (build/entitlements.mac.plist L26-L32)
- **C-37 · Ícono en Windows.** `icon.png` no está en la lista de archivos de la app y no hay
  `build/icon.ico`: no pude confirmar sin un armado de Windows si la ventana y el instalador llevan el ícono
  de TallyBridge o el de Electron. (electron-main.js L199; package.json L32-L44, L73-L83)
- **C-38 · Ventana oculta e IFB.** Electron frena los temporizadores de las ventanas ocultas (no se desactivó).
  Con la ventana cerrada en Mac, el IFB sigue en esa página: no pude confirmar leyendo si el sondeo del Cue
  o los medidores se frenan. En la 2.0 el audio no debería depender de la ventana. (electron-main.js L193-L197)

### Replicar (buenas decisiones que la 2.0 debe conservar)

- **C-39 · Nada se conecta solo al abrir.** La última sesión se ofrece con un clic explícito; RECONECTAR
  conecta sin PROBAR, y CONECTAR normal exige PROBAR bien. (SWU-01, SWU-22)
- **C-40 · PROBAR y BUSCAR no tocan el aire.** PROBAR abre y cierra sin mandar tally; BUSCAR es de solo
  lectura, manual y una a la vez; tras un fallo busca solo esa marca. (SWU-17, SWU-20, DSC-20)
- **C-41 · Nunca dejar una cámara encendida.** Salir y DESCONECTAR mandan «clear» antes de irse; el aviso
  de versión no aparece con un switcher conectado y lleva a `tallycomm.com/bridge`. (ELE-13, ELE-14, TCU-06)
- **C-42 · Rutas independientes y datos cuidados.** Desconectar el tally no corta el IFB; la contraseña de OBS
  nunca va al disco; la config es 0600; el historial guarda solo IPs que conectaron; varias cámaras al aire
  se muestran todas; la ventana nunca abre fuera de la pantalla; el micrófono solo para el IFB.
  (IFBU-06, PREF-03, PKG-09, SWU-16, MAPU-01, ELE-07, ELE-08)

## Anexo D · Diccionario completo (EN / ES)

Las 254 claves de `_i` (bridge-ui.html L408-L678) en su orden, con el texto exacto. En las guías, `**…**`
es `<strong>` y `` `…` `` es `<code>`; `⏎` es un `<br>`. «Dónde se usa»: **UI** = esta página,
**ifb-return.js / ifb-cue.js** = módulos IFB, **motor (registro)** = clave que manda `bridge.js` en el
evento `log`, **sin uso** = Anexo C-15.

| Clave | EN | ES | Dónde se usa | Línea |
|---|---|---|---|---|
| `disconnected` | DISCONNECTED | DESCONECTADO | UI | L409 |
| `connecting` | CONNECTING... | CONECTANDO... | UI | L410 |
| `connected` | CONNECTED | CONECTADO | UI | L411 |
| `error` | ERROR | ERROR | UI | L412 |
| `config` | CONFIGURATION | CONFIGURACION | **sin uso** | L413 |
| `connectTitle` | Connect your ⏎ switcher | Conecta tu ⏎ switcher | **sin uso** | L414 |
| `connectSub` | TallyBridge runs locally on your computer and sends ⏎ tally in real time to TallyComm. | TallyBridge corre localmente en tu computadora y envía ⏎ el tally en tiempo real a TallyComm. | **sin uso** | L415 |
| `connectBtn` | CONNECT | CONECTAR | UI | L416 |
| `connectingBtn` | CONNECTING... | CONECTANDO... | UI | L417 |
| `lastSession` | LAST SESSION | ÚLTIMA SESIÓN | UI | L418 |
| `logConnecting` | Connecting to {name} at {target}… | Conectando a {name} en {target}… | motor (registro) | L421 |
| `logConnected` | Connected to {name} | Conectado a {name} | motor (registro) | L422 |
| `logDisconnected` | {name} disconnected | {name} desconectado | motor (registro) | L423 |
| `logManualDisconnect` | Disconnected manually | Desconectado manualmente | motor (registro) | L424 |
| `logNoRoom` | No room configured — tally ignored | Sin sala configurada — tally ignorado | motor (registro) | L425 |
| `logNoAnswer` | {name}: no answer for {secs}s — reconnecting | {name}: sin respuesta por {secs}s — reconectando | motor (registro) | L426 |
| `logBadApiKey` | Invalid API Key (contains invalid characters) — copy it from SWITCHER API KEY in the event dashboard, not other text | API Key inválida (contiene caracteres no válidos) — copiá la clave desde SWITCHER API KEY en el dashboard del evento, no otro texto | motor (registro) | L427 |
| `logAutoMapped` | Auto-mapped {n} sources → cameras | Auto-mapeadas {n} fuentes → cámaras | motor (registro) | L429 |
| `logProbing` | Testing {name} at {target}… | Probando {name} en {target}… | motor (registro) | L430 |
| `logProbeOk` | Test OK: {name} responds | Prueba OK: {name} responde | motor (registro) | L431 |
| `logProbeFail` | Test failed: {error} | Prueba fallida: {error} | motor (registro) | L432 |
| `logDiscovering` | Searching the network for switchers… | Buscando switchers en la red… | motor (registro) | L433 |
| `logDiscovered` | Search: {n} found on {nets} | Búsqueda: {n} en {nets} | motor (registro) | L434 |
| `logLocalNetworkBlocked` | macOS is not letting TallyBridge use the local network | macOS no deja que TallyBridge use la red local | motor (registro) | L435 |
| `logInputMode` | Osee: input assignment = {mode} | Osee: asignación de entradas = {mode} | motor (registro) | L436 |
| `oseeMode0` | 4 physical ports | 4 puertos físicos | UI (registro, dinámica) | L438 |
| `oseeMode1` | 8 physical ports (1) | 8 puertos físicos (1) | UI (registro, dinámica) | L439 |
| `oseeMode2` | 8 physical ports (2) | 8 puertos físicos (2) | UI (registro, dinámica) | L440 |
| `oseeMode3` | 8 physical ports (3) | 8 puertos físicos (3) | UI (registro, dinámica) | L441 |
| `logSources` | Switcher exposes {n} sources: {list} | El switcher expone {n} fuentes: {list} | motor (registro) | L442 |
| `logScenes` | {n} scenes detected | {n} escenas detectadas | motor (registro) | L443 |
| `logScenesUpdated` | Scene list updated ({n}) | Lista de escenas actualizada ({n}) | motor (registro) | L444 |
| `logReconnectFail` | Reconnect failed: {error} | Reconexión fallida: {error} | motor (registro) | L445 |
| `step1` | Pick your switcher | Elegí tu switcher | UI | L446 |
| `step2` | Connect the switcher | Conectá el switcher | **sin uso** | L447 |
| `step3` | Connect TallyComm | Conectá TallyComm | **sin uso** | L448 |
| `probeBtn` | TEST | PROBAR | UI | L449 |
| `probing` | TESTING… | PROBANDO… | UI | L450 |
| `probeOkSources` | responds · {n} sources | responde · {n} fuentes | UI | L451 |
| `probeOkNext` | Now fill in the TallyComm details → | Ahora completá los datos de TallyComm → | UI | L452 |
| `probeFail` | No answer: | No responde: | UI | L453 |
| `discTitle` | SWITCHERS ON THE NETWORK | SWITCHERS EN LA RED | UI | L454 |
| `discBtn` | SEARCH | BUSCAR | UI | L455 |
| `discBusy` | SEARCHING… | BUSCANDO… | UI | L456 |
| `discUse` | USE | USAR | UI | L457 |
| `discNone` | No switcher found on {nets}. | No se encontró ningún switcher en {nets}. | UI | L458 |
| `discNoneBrand` | No {name} found on {nets}. | No se encontró ningún {name} en {nets}. | UI | L459 |
| `discThisMac` | this computer | esta computadora | UI | L460 |
| `discPassword` | password | contraseña | UI | L461 |
| `discOtherNet` | other network | otra red | UI | L462 |
| `discOtherNetTip` | Its IP is outside {nets}: change it so it is on this network. | Su IP está fuera de {nets}: cambiásela para que quede en esta red. | UI | L463 |
| `discAvmBusy` | AVMatrix was not searched: another program is using UDP port 19522. | No se buscó AVMatrix: otro programa usa el puerto UDP 19522. | UI | L464 |
| `lnBlocked` | macOS is not letting TallyBridge use the local network. | macOS no deja que TallyBridge use la red local. | UI | L465 |
| `lnHow` | Turn it on in System Settings → Privacy & Security → Local Network. | Activalo en Ajustes del Sistema → Privacidad y seguridad → Red local. | UI | L466 |
| `lnOpen` | OPEN SETTINGS | ABRIR AJUSTES | UI | L467 |
| `pickFirst` | Pick a switcher above to configure it. | Elegí un switcher arriba para configurarlo. | **sin uso** | L468 |
| `needSwitcher` | Pick a switcher to begin | Elegí un switcher para empezar | UI | L469 |
| `needProbe` | Test the connection with the switcher | Probá la conexión con el switcher | UI | L470 |
| `needTallycomm` | Room and API key are still missing | Falta completar la sala y la API key | UI | L471 |
| `sourcesDetected` | detected | detectadas | **sin uso** | L472 |
| `reconnectBtn` | RECONNECT | RECONECTAR | UI | L473 |
| `pickSwitcher` | Pick a switcher above to configure it. | Elegí un switcher arriba para configurarlo. | UI | L474 |
| `pickSwitcherWarn` | Pick a switcher first | Primero elegí un switcher | UI | L476 |
| `disconnect` | DISCONNECT | DESCONECTAR | UI | L477 |
| `roomName` | ROOM NAME | NOMBRE DE SALA | UI | L478 |
| `roomPlaceholder` | e.g.: show-jan-2026 | ej: show-enero-2026 | UI | L479 |
| `roomHint` | Same room name used by camera operators | El mismo nombre que usan los camarógrafos al entrar | **sin uso** | L480 |
| `serverUrl` | SERVER URL | URL DEL SERVIDOR | UI | L481 |
| `serverUrlHint` | Default tallycomm.com works for everyone. Only change for self-hosted or staging environments. | El default tallycomm.com funciona para todos. Solo cambiar para self-hosted o staging. | **sin uso** | L482 |
| `apiKey` | API KEY (required) | API KEY (requerida) | UI | L483 |
| `apiKeyPlaceholder` | From your event dashboard | Desde el dashboard del evento | UI | L484 |
| `apiKeyHint` | Get it from your event dashboard → SWITCHER API KEY section | Obtenela desde el dashboard del evento → sección SWITCHER API KEY | **sin uso** | L485 |
| `advancedSettings` | Advanced settings | Ajustes avanzados | UI | L486 |
| `hostIp` | HOST / IP | HOST / IP | UI | L487 |
| `password` | PASSWORD (if set) | PASSWORD (si tiene) | UI | L488 |
| `passwordHint` | Leave empty if no password | Dejar vacío si no tiene contraseña | UI | L489 |
| `noSignal` | No signal | Sin señal | UI | L490 |
| `room` | Room | Sala | UI | L491 |
| `ignore` | Ignore | Ignorar | UI | L492 |
| `camTallycomm` | TALLYCOMM CAMERA | CÁMARA TALLYCOMM | UI | L493 |
| `autoDetect` | AUTO-DETECT | AUTO-DETECTAR | UI | L494 |
| `waitingSwitcher` | Waiting for switcher data... | Esperando datos del switcher... | UI | L495 |
| `assignCams` | Assign cameras to test | Asigna cámaras para probar | **sin uso** | L496 |
| `_manualTest` | MANUAL TEST | TEST MANUAL | **sin uso** | L498 |
| `activityLog` | ACTIVITY LOG | LOG DE ACTIVIDAD | UI | L499 |
| `clear` | CLEAR | LIMPIAR | UI | L500 |
| `initMsg` | TallyBridge {v} started. Configure connection to begin. | TallyBridge {v} iniciado. Configura la conexión para comenzar. | UI | L501 |
| `enterRoom` | You must enter a room name | Debes ingresar el nombre de sala | UI | L502 |
| `enterApiKey` | API Key is required. Get it from your event dashboard. | La API Key es obligatoria. Obtenela desde el dashboard del evento. | UI | L503 |
| `selected` | SELECTED | SELECCIONADO | UI | L504 |
| `connectedTo` | CONNECTED TO | CONECTADO A | UI | L505 |
| `ifbReturnKicker` | AUDIO ROUTE FOR TALENT | RUTA DE AUDIO PARA TALENT | ifb-return.js | L506 |
| `ifbReturnTitle` | IFB FOR TALENT | IFB PARA TALENT | ifb-return.js | L507 |
| `ifbReturnOptional` | OPTIONAL EXTRA | OPCIONAL | **sin uso** | L508 |
| `ifbReturnNote` | Sends the selected program audio to Talent. The Director Cue enters privately over the same route. | Envía el audio de programa seleccionado a Talent. El Cue del Director entra de forma privada sobre la misma ruta. | ifb-return.js | L509 |
| `ifbReturnIndependent` | This is independent from switcher tally. Configure it here and start it even when no switcher is connected. | Es independiente del tally del switcher. Configuralo aquí y activalo aunque no haya un switcher conectado. | **sin uso** | L510 |
| `ifbReturnRoom` | TALLYCOMM ROOM | SALA TALLYCOMM | **sin uso** | L511 |
| `ifbReturnRoomHint` | Event code with Talent members | Código del evento con miembros Talent | **sin uso** | L512 |
| `ifbReturnApiKey` | EVENT API KEY | API KEY DEL EVENTO | **sin uso** | L513 |
| `ifbReturnApiKeyHint` | From the event dashboard · SWITCHER API KEY | Desde el dashboard del evento · SWITCHER API KEY | **sin uso** | L514 |
| `ifbReturnNeedRoom` | Enter the TallyComm room for the IFB return | Ingresá la sala de TallyComm para el retorno IFB | ifb-return.js | L515 |
| `ifbReturnNeedApiKey` | Enter the event API key for the IFB return | Ingresá la API key del evento para el retorno IFB | ifb-return.js | L516 |
| `ifbReturnInput` | PROGRAM AUDIO INPUT | ENTRADA DE PROGRAMA | ifb-return.js | L517 |
| `ifbReturnLevel` | PROGRAM AUDIO | AUDIO DE PROGRAMA | ifb-return.js | L518 |
| `ifbReturnStart` | START IFB ROUTE | INICIAR RUTA IFB | ifb-return.js | L519 |
| `ifbReturnStarting` | PREPARING ROUTE… | PREPARANDO RUTA… | ifb-return.js | L520 |
| `ifbReturnStop` | STOP ROUTE | DETENER RUTA | ifb-return.js | L521 |
| `ifbReturnRefresh` | REFRESH TALENT | ACTUALIZAR TALENT | ifb-return.js | L522 |
| `ifbReturnRefreshing` | UPDATING… | ACTUALIZANDO… | ifb-return.js | L523 |
| `ifbReturnOnAir` | ROUTE ACTIVE | RUTA ACTIVA | ifb-return.js | L524 |
| `ifbReturnOff` | ROUTE STOPPED | RUTA DETENIDA | ifb-return.js | L525 |
| `ifbReturnReady` | READY TO START IFB ROUTE | LISTO PARA INICIAR RUTA IFB | ifb-return.js | L526 |
| `ifbCueLabel` | DIRECTOR CUE | CUE DEL DIRECTOR | ifb-return.js | L527 |
| `ifbCueReady` | READY FOR DIRECTOR CUE | LISTO PARA CUE DEL DIRECTOR | ifb-return.js, ifb-cue.js | L528 |
| `ifbCueLevel` | CUE RX | CUE RX | ifb-return.js | L529 |
| `ifbCueWaitingAudio` | CUE CONNECTED · WAITING FOR AUDIO | CUE CONECTADO · ESPERANDO AUDIO | ifb-return.js, ifb-cue.js | L530 |
| `ifbCueSpeaking` | DIRECTOR SPEAKING · PROGRAM AUDIO ATTENUATED | DIRECTOR HABLANDO · AUDIO DE PROGRAMA ATENUADO | ifb-return.js | L531 |
| `ifbCueNeedsRoute` | CUE RECEIVED · START IFB ROUTE | CUE RECIBIDO · INICIÁ LA RUTA IFB | ifb-cue.js | L532 |
| `ifbCueDirectorConnecting` | DIRECTOR CONNECTING… | DIRECTOR CONECTANDO… | ifb-cue.js | L533 |
| `ifbCueUnavailable` | CUE UNAVAILABLE | CUE NO DISPONIBLE | ifb-cue.js | L534 |
| `ifbCueConfigureEvent` | CONFIGURE THE EVENT FOR CUE | CONFIGURÁ EL EVENTO PARA CUE | ifb-cue.js | L535 |
| `ifbCueModuleUnavailable` | CUE MODULE UNAVAILABLE | MÓDULO CUE NO DISPONIBLE | ifb-cue.js | L536 |
| `ifbCueConnecting` | CONNECTING DIRECTOR CUE… | CONECTANDO CUE DEL DIRECTOR… | ifb-cue.js | L537 |
| `ifbCueDisconnected` | CUE DISCONNECTED | CUE DESCONECTADO | ifb-cue.js | L538 |
| `ifbReturnNoInput` | No audio inputs available | No hay entradas de audio disponibles | ifb-return.js | L539 |
| `ifbReturnNoInputState` | NO AUDIO INPUT | SIN ENTRADA DE AUDIO | ifb-return.js | L540 |
| `ifbReturnRequestingInput` | REQUESTING AUDIO INPUT ACCESS… | SOLICITANDO ACCESO A ENTRADAS… | ifb-return.js | L541 |
| `ifbReturnRefreshInputs` | REFRESH INPUTS | ACTUALIZAR ENTRADAS | ifb-return.js | L542 |
| `ifbReturnInputNumber` | Audio input {n} | Entrada de audio {n} | ifb-return.js | L543 |
| `ifbReturnSelectedInput` | Selected audio input | Entrada de audio seleccionada | ifb-return.js | L544 |
| `ifbReturnUnsupported` | THIS VERSION DOES NOT SUPPORT AUDIO INPUTS | ESTA VERSIÓN NO ADMITE ENTRADAS DE AUDIO | ifb-return.js | L545 |
| `ifbReturnInputsFailed` | COULD NOT READ AUDIO INPUTS | NO SE PUDIERON LEER LAS ENTRADAS DE AUDIO | ifb-return.js | L546 |
| `ifbReturnChooseInput` | CHOOSE A CONSOLE INPUT | ELEGÍ UNA ENTRADA DE CONSOLA | ifb-return.js | L547 |
| `ifbReturnAuthorizing` | VALIDATING IFB RETURN… | VALIDANDO RETORNO IFB… | ifb-return.js | L548 |
| `ifbReturnConnecting` | CONNECTING IFB RETURN… | CONECTANDO RETORNO IFB… | ifb-return.js | L549 |
| `ifbReturnOpeningInput` | OPENING PROGRAM AUDIO INPUT… | ABRIENDO ENTRADA DE PROGRAMA… | ifb-return.js | L550 |
| `ifbReturnActive` | IFB ROUTE ACTIVE FOR AUTHORIZED TALENT | RUTA IFB ACTIVA PARA TALENT AUTORIZADO | ifb-return.js | L551 |
| `ifbReturnRecipientsUpdated` | AUTHORIZED TALENT UPDATED | DESTINATARIOS TALENT ACTUALIZADOS | ifb-return.js | L552 |
| `ifbReturnRecipientsFailed` | TALENT NOT UPDATED; RETURN REMAINS ACTIVE | NO SE ACTUALIZARON LOS DESTINATARIOS; RETORNO ACTIVO | ifb-return.js | L553 |
| `ifbReturnStopped` | RETURN STOPPED | RETORNO DETENIDO | ifb-return.js | L554 |
| `ifbReturnBridgeStopped` | RETURN STOPPED WHEN TALLYBRIDGE DISCONNECTED | RETORNO DETENIDO AL DESCONECTAR TALLYBRIDGE | ifb-return.js | L555 |
| `ifbReturnPermissionDenied` | AUDIO INPUT PERMISSION DENIED | PERMISO DE ENTRADA DENEGADO | ifb-return.js | L556 |
| `ifbReturnDeviceMissing` | THE SELECTED INPUT IS NOT AVAILABLE | LA ENTRADA SELECCIONADA NO ESTÁ DISPONIBLE | ifb-return.js | L557 |
| `ifbReturnFailed` | COULD NOT START RETURN | NO SE PUDO INICIAR EL RETORNO | ifb-return.js | L558 |
| `ifbReturnTokenInvalid` | INVALID IFB RESPONSE | RESPUESTA IFB INVÁLIDA | ifb-return.js | L559 |
| `ifbReturnTokenFailed` | COULD NOT AUTHORIZE RETURN | NO SE PUDO AUTORIZAR EL RETORNO | ifb-return.js | L560 |
| `ifbReturnSdkMissing` | RETURN MODULE IS NOT AVAILABLE | EL MÓDULO DE RETORNO NO ESTÁ DISPONIBLE | ifb-return.js | L561 |
| `ifbReturnConnectionLost` | RETURN CONNECTION LOST | SE PERDIÓ LA CONEXIÓN DEL RETORNO | ifb-return.js | L562 |
| `obsTitle` | OBS STUDIO | OBS STUDIO | UI | L564 |
| `obsGuide` | HOW TO ENABLE WEBSOCKET IN OBS | COMO ACTIVAR WEBSOCKET EN OBS | UI | L565 |
| `obsStep1` | Open OBS Studio (version 28 or higher) | Abre OBS Studio (versión 28 o superior) | UI | L566 |
| `obsStep2` | Go to **Tools → WebSocket Server Settings** | Ve a **Tools → WebSocket Server Settings** | UI | L567 |
| `obsStep3` | Enable **"Enable WebSocket Server"** | Activa **"Enable WebSocket Server"** | UI | L568 |
| `obsStep4` | Default port: `4455` — don't change unless there's a conflict | Puerto por defecto: `4455` — no cambiar a menos que haya conflicto | UI | L569 |
| `obsStep5` | If you set a password in OBS, enter it below. Otherwise leave empty | Si activaste contraseña en OBS, ingrésala abajo. Si no, déjalo vacío | UI | L570 |
| `obsStep6` | Click **OK** in OBS then **CONNECT** here | Click **OK** en OBS y luego **CONECTAR** aquí | UI | L571 |
| `obsHostHint` | 127.0.0.1 if OBS runs on this same computer | 127.0.0.1 si OBS corre en esta misma computadora | UI | L572 |
| `obsColLabel` | OBS SCENE | ESCENA OBS | UI | L573 |
| `obsMapTitle` | SCENE → CAMERA MAPPING | MAPEO DE ESCENAS → CÁMARAS | UI | L574 |
| `obsMapHint` | Assign each OBS scene to a TallyComm camera | Asigna cada escena de OBS a una cámara de TallyComm | UI | L575 |
| `obsAutoMsg` | Auto-detected %d scenes | Auto-detectadas %d escenas | UI | L576 |
| `obsAutoFail` | No patterns detected (e.g.: "Camera 1", "CAM 2") | No se detectaron patrones (ej: "Camera 1", "CAM 2") | UI | L577 |
| `atemTitle` | BLACKMAGIC ATEM | BLACKMAGIC ATEM | UI | L579 |
| `atemGuide` | HOW TO CONNECT THE ATEM | COMO CONECTAR EL ATEM | UI | L580 |
| `atemStep1` | Connect the ATEM to your router/switch via **Ethernet cable (RJ45)**, or directly to this computer | Conecta el ATEM al router/switch o directamente a esta computadora con **cable Ethernet (RJ45)** | UI | L581 |
| `atemStep2` | Open **ATEM Software Control** on your computer to check the switcher's IP | Abre **ATEM Software Control** en tu computadora para verificar la IP del switcher | UI | L582 |
| `atemStep3` | Factory default IP is `192.168.10.240` — use the current IP if you changed it | La IP por defecto de fábrica es `192.168.10.240` — si la cambiaste, usa la IP actual | UI | L583 |
| `atemStep4` | Make sure this computer is on the **same network and subnet** as the ATEM | Asegúrate de que esta computadora esté en la **misma red y subnet** que el ATEM | UI | L584 |
| `atemStep5` | Enter the IP below and click **CONNECT** — no password or extra config needed | Ingresa la IP abajo y click **CONECTAR** — no requiere contraseña ni configuración adicional | UI | L585 |
| `atemIpLabel` | ATEM IP ADDRESS | IP DEL ATEM | UI | L586 |
| `atemIpHint` | Default: 192.168.10.240 — check in ATEM Software Control or device screen | IP por defecto: 192.168.10.240 — verificar en ATEM Software Control o en la pantalla del dispositivo | UI | L587 |
| `atemColLabel` | ATEM INPUT | ENTRADA ATEM | UI | L588 |
| `atemMapTitle` | INPUT → CAMERA MAPPING | MAPEO DE ENTRADAS → CÁMARAS | UI | L589 |
| `atemMapHint` | Physical ATEM inputs. Auto-mapped on connect. | Entradas físicas del ATEM. Auto-mapeado al conectar. | UI | L590 |
| `vmixTitle` | VMIX | VMIX | UI | L592 |
| `vmixGuide` | HOW TO CONNECT VMIX | COMO CONECTAR VMIX | UI | L593 |
| `vmixStep1` | Open **vMix** on the production computer | Abre **vMix** en la computadora de producción | UI | L594 |
| `vmixStep2` | Go to **Settings → Web Controller** and verify it's **enabled** (it is by default) | Ve a **Settings → Web Controller** y verifica que esté **habilitado** (lo está por defecto) | UI | L595 |
| `vmixStep3` | The TCP API port is always `8099` — different from the Web Controller port (8088) | El puerto TCP API es siempre `8099` — es diferente al puerto del Web Controller (8088) | UI | L596 |
| `vmixStep4` | If TallyBridge runs on a **different computer**, use the vMix PC's IP and make sure Windows Firewall allows port 8099 | Si TallyBridge corre en **otra computadora**, usa la IP de la PC con vMix y verifica que el firewall de Windows permita el puerto 8099 | UI | L597 |
| `vmixStep5` | Click **CONNECT** — no password needed | Click **CONECTAR** — no requiere contraseña | UI | L598 |
| `vmixHostHint` | 127.0.0.1 if vMix runs on this same computer — port always 8099 | 127.0.0.1 si vMix corre en esta misma computadora — puerto siempre 8099 | UI | L599 |
| `vmixColLabel` | VMIX INPUT | INPUT VMIX | UI | L600 |
| `vmixMapHint` | vMix inputs. Auto-mapped on connect. | Inputs de vMix. Auto-mapeado al conectar. | UI | L601 |
| `rgbTitle` | RGBLINK MINI | RGBLINK MINI | UI | L603 |
| `rgbGuide` | HOW TO CONNECT THE RGBLINK MINI | COMO CONECTAR EL RGBLINK MINI | UI | L604 |
| `rgbStep1` | Connect the RGBlink mini to your router/switch or directly to this computer via **Ethernet cable (RJ45)** — no WiFi or USB for control | Conecta el RGBlink mini al router/switch o directamente a esta computadora con **cable Ethernet (RJ45)** — no soporta WiFi ni USB para control | UI | L605 |
| `rgbStep2` | On the mini, press **M button** → navigate to **SETTING → LAN** | En el mini, presiona el **botón M** → navega a **SETTING → LAN** | UI | L606 |
| `rgbStep3` | Enable **DHCP ON** for automatic IP, or note the manual IP (factory default: `192.168.0.99`) | Activa **DHCP ON** para obtener IP automáticamente, o anota la IP manual (default de fábrica: `192.168.0.99`) | UI | L607 |
| `rgbStep4` | Make sure this computer is on the **same network and subnet** as the RGBlink | Asegúrate de que esta computadora esté en la **misma red y subnet** que el RGBlink | UI | L608 |
| `rgbStep5` | Enter the IP below and click **CONNECT** — TallyBridge auto-maps Input 1 → CAM 1, etc. | Ingresa la IP abajo y click **CONECTAR** — TallyBridge auto-mapea Input 1 → CAM 1, etc. | UI | L609 |
| `rgbIpLabel` | DEVICE IP | IP DEL DISPOSITIVO | UI | L610 |
| `rgbIpHint` | IP shown on the RGBlink mini screen | IP que aparece en la pantalla del RGBlink mini | UI | L611 |
| `rgbPortLabel` | UDP PORT | PUERTO UDP | UI | L612 |
| `rgbPortHint` | Default port: 1000 — don't change unless modified on the device | Puerto por defecto: 1000 — no cambiar a menos que lo hayas modificado en el dispositivo | UI | L613 |
| `rgbColLabel` | RGBLINK INPUT | ENTRADA RGBLINK | UI | L614 |
| `rgbMapHint` | Input 1 = button 1 on RGBlink, etc. Auto-mapped on connect. | Input 1 = botón 1 del RGBlink, etc. Auto-mapeado al conectar. | UI | L615 |
| `rolandTitle` | ROLAND SMART TALLY | ROLAND SMART TALLY | UI | L617 |
| `rolandGuide` | HOW TO CONNECT THE ROLAND SWITCHER | COMO CONECTAR EL SWITCHER ROLAND | UI | L618 |
| `rolandStep1` | Connect the Roland (V-60HD, V-1HD, V-160HD, VR-1HD, VR-50HD MKII, VR-120HD, P-20HD…) to your router/switch or directly to this computer via **Ethernet (RJ45)** | Conecta el Roland (V-60HD, V-1HD, V-160HD, VR-1HD, VR-50HD MKII, VR-120HD, P-20HD…) al router/switch o directamente a esta computadora con **Ethernet (RJ45)** | UI | L619 |
| `rolandStep2` | On the device **System Menu → LAN**, set a fixed IP (or DHCP) and note it down | En **Menú del sistema → LAN**, asigna una IP fija (o DHCP) y anótala | UI | L620 |
| `rolandStep3` | Make sure **Smart Tally** is enabled (default ON on V-60HD, V-160HD, VR-50HD MKII, VR-120HD) | Asegúrate de que **Smart Tally** esté habilitado (default ON en V-60HD, V-160HD, VR-50HD MKII, VR-120HD) | UI | L621 |
| `rolandStep4` | Make sure this computer is on the **same network and subnet** as the Roland | Asegúrate de que esta computadora esté en la **misma red y subnet** que el Roland | UI | L622 |
| `rolandStep5` | Enter the IP and number of inputs below, then click **CONNECT** — TCP port `80` by default, no password needed | Ingresa la IP y el número de entradas abajo, luego click **CONECTAR** — puerto TCP `80` por defecto, sin contraseña | UI | L623 |
| `rolandIpLabel` | ROLAND IP | IP DEL ROLAND | UI | L624 |
| `rolandIpHint` | IP shown on the device front panel or System Menu → LAN | IP que aparece en el panel frontal o en Menú → LAN | UI | L625 |
| `rolandPortLabel` | HTTP PORT | PUERTO HTTP | UI | L626 |
| `rolandPortHint` | Default: 80 — don't change unless modified on the device | Por defecto: 80 — no cambiar a menos que lo hayas modificado en el equipo | UI | L627 |
| `rolandInputsLabel` | NUMBER OF INPUTS | NÚMERO DE ENTRADAS | UI | L628 |
| `rolandInputsHint` | 4 (V-1HD, VR-1HD) · 6 (V-60HD) · 8 (V-8HD-style) · 12 (V-160HD) · 20 (VR-120HD) | 4 (V-1HD, VR-1HD) · 6 (V-60HD) · 8 (V-8HD-style) · 12 (V-160HD) · 20 (VR-120HD) | UI | L629 |
| `rolandColLabel` | ROLAND INPUT | ENTRADA ROLAND | UI | L630 |
| `rolandMapHint` | Physical inputs polled via Smart Tally HTTP. Auto-mapped on connect. | Entradas físicas consultadas vía Smart Tally HTTP. Auto-mapeado al conectar. | UI | L631 |
| `tricasterTitle` | NEWTEK / VIZRT TRICASTER | NEWTEK / VIZRT TRICASTER | UI | L633 |
| `tricasterGuide` | HOW TO CONNECT THE TRICASTER | COMO CONECTAR EL TRICASTER | UI | L634 |
| `tricasterStep1` | Connect the TriCaster (TC1, TC2 Elite, TC Mini, VMC1, 410 Plus, 8000 Vectar) to your network via **Ethernet** | Conecta el TriCaster (TC1, TC2 Elite, TC Mini, VMC1, 410 Plus, 8000 Vectar) a la red via **Ethernet** | UI | L635 |
| `tricasterStep2` | On the TriCaster: **Home → Administration → Admin Tools → LivePanel** and **disable the password** (required for the v1 API to be accessible without auth) | En el TriCaster: **Home → Administration → Admin Tools → LivePanel** y **deshabilita el password** (requerido para que la API v1 sea accesible sin auth) | UI | L636 |
| `tricasterStep3` | Note the TriCaster IP from **Admin Tools → Network** or the System Status panel | Anota la IP del TriCaster en **Admin Tools → Network** o el panel System Status | UI | L637 |
| `tricasterStep4` | Make sure this computer is on the **same network and subnet** as the TriCaster | Asegúrate de que esta computadora esté en la **misma red y subnet** que el TriCaster | UI | L638 |
| `tricasterStep5` | Enter the IP and number of inputs below, then click **CONNECT** — uses HTTP/WS on port `80`, no password | Ingresa la IP y el número de entradas abajo, luego click **CONECTAR** — usa HTTP/WS en puerto `80`, sin contraseña | UI | L639 |
| `tricasterStep6` | Note: TriCaster does not expose tally for sources **inside M/E layers** via this API (Vizrt-acknowledged). Top-level INPUT tally works perfectly. | Nota: el TriCaster no expone tally de fuentes **dentro de capas M/E** via esta API (limitación reconocida por Vizrt). El tally de INPUTs top-level funciona sin problema. | UI | L640 |
| `tricasterIpLabel` | TRICASTER IP | IP DEL TRICASTER | UI | L641 |
| `tricasterIpHint` | IP shown in Admin Tools → Network | IP que aparece en Admin Tools → Network | UI | L642 |
| `tricasterPortLabel` | HTTP PORT | PUERTO HTTP | UI | L643 |
| `tricasterPortHint` | Default: 80 — don't change unless your TriCaster has a custom web port | Por defecto: 80 — no cambiar a menos que el TriCaster use un puerto web custom | UI | L644 |
| `tricasterInputsLabel` | NUMBER OF INPUTS | NÚMERO DE ENTRADAS | UI | L645 |
| `tricasterInputsHint` | 4 (TC Mini) · 8 (TC1 / TC2 Elite / 410 Plus) · 12 / 16 (VMC1 / 8000 Vectar) | 4 (TC Mini) · 8 (TC1 / TC2 Elite / 410 Plus) · 12 / 16 (VMC1 / 8000 Vectar) | UI | L646 |
| `tricasterColLabel` | TRICASTER INPUT | ENTRADA TRICASTER | UI | L647 |
| `tricasterMapHint` | Physical inputs (INPUT1..N) read via /v1/dictionary?key=shortcut_states. Push notifications via /v1/change_notifications WebSocket. Auto-mapped on connect. | Entradas físicas (INPUT1..N) leídas via /v1/dictionary?key=shortcut_states. Notificaciones push via WebSocket /v1/change_notifications. Auto-mapeado al conectar. | UI | L648 |
| `avmatrixTitle` | AVMATRIX | AVMATRIX | UI | L650 |
| `avmatrixGuide` | HOW TO CONNECT THE AVMATRIX SWITCHER | COMO CONECTAR EL SWITCHER AVMATRIX | UI | L651 |
| `avmatrixStep1` | Connect the AVMatrix (HVS0402U, HVS0403U, PVS0403U, VS0601, MVS0401, PVS0613U, etc.) to your network via **Ethernet** | Conecta el AVMatrix (HVS0402U, HVS0403U, PVS0403U, VS0601, MVS0401, PVS0613U, etc.) a la red via **Ethernet** | UI | L652 |
| `avmatrixStep2` | On the device **Menu → Network**, set a fixed IP and enable **PC Control** if available | En **Menú → Network**, asigna una IP fija y habilita **PC Control** si está disponible | UI | L653 |
| `avmatrixStep3` | Make sure this computer is on the **same network and subnet** as the switcher | Asegúrate de que esta computadora esté en la **misma red y subnet** que el switcher | UI | L654 |
| `avmatrixStep4` | Enter the IP and number of inputs below — TallyBridge talks UDP on port `19523` (TX) and listens on `19522` (RX). No password needed | Ingresa la IP y el número de entradas abajo — TallyBridge habla UDP en puerto `19523` (TX) y escucha en `19522` (RX). Sin contraseña | UI | L655 |
| `avmatrixStep5` | Click **CONNECT**. The switcher will dump current PGM/PVW state and push changes in real time. | Click **CONECTAR**. El switcher reportará el estado PGM/PVW actual y enviará cambios en tiempo real. | UI | L656 |
| `avmatrixIpLabel` | AVMATRIX IP | IP DEL AVMATRIX | UI | L657 |
| `avmatrixIpHint` | IP shown in the switcher's Network menu | IP que aparece en el menú Network del switcher | UI | L658 |
| `avmatrixInputsLabel` | NUMBER OF INPUTS | NÚMERO DE ENTRADAS | UI | L659 |
| `avmatrixInputsHint` | 4 (HVS0402U/0403U, PVS0403U, MVS0401) · 6 (VS0601, PVS0605U) · 13 (PVS0613U) | 4 (HVS0402U/0403U, PVS0403U, MVS0401) · 6 (VS0601, PVS0605U) · 13 (PVS0613U) | UI | L660 |
| `avmatrixColLabel` | AVMATRIX INPUT | ENTRADA AVMATRIX | UI | L661 |
| `avmatrixMapHint` | Physical inputs received via UDP push from the switcher. Auto-mapped on connect. | Entradas físicas recibidas vía UDP push desde el switcher. Auto-mapeado al conectar. | UI | L662 |
| `catStreaming` | STREAMING SOFTWARE | SOFTWARE DE STREAMING | **sin uso** | L664 |
| `catSwitcher` | SWITCHER | SWITCHER | **sin uso** | L665 |
| `oseeTitle` | OSEE GOSTREAM | OSEE GOSTREAM | UI | L667 |
| `oseeGuide` | HOW TO CONNECT THE OSEE GOSTREAM | COMO CONECTAR EL OSEE GOSTREAM | UI | L668 |
| `oseeStep1` | Connect the GoStream (Deck / Duet / Duet 8 ISO) to your router/switch or directly to this computer via **Ethernet cable (RJ45)** | Conecta el GoStream (Deck / Duet / Duet 8 ISO) al router/switch o directamente a esta computadora con **cable Ethernet (RJ45)** | UI | L669 |
| `oseeStep2` | On the device **Menu** go to **Network Settings** and read the current **IP address** | En el **Menú** del equipo entra a **Network Settings** y anota la **IP actual** | UI | L670 |
| `oseeStep3` | Make sure firmware is **v2.3.0 or higher** (Deck / Duet) or **v2.1.0+** (Duet 8 ISO) — earlier firmware lacks the tally protocol | Verifica que el firmware sea **v2.3.0 o superior** (Deck / Duet) o **v2.1.0+** (Duet 8 ISO) — versiones anteriores no exponen el protocolo de tally | UI | L671 |
| `oseeStep4` | Make sure this computer is on the **same network and subnet** as the GoStream | Asegúrate de que esta computadora esté en la **misma red y subnet** que el GoStream | UI | L672 |
| `oseeStep5` | Enter the IP below and click **CONNECT** — TCP port `19010` is fixed, no password needed. TallyBridge auto-maps Input 1 → CAM 1, etc. | Ingresa la IP abajo y click **CONECTAR** — el puerto TCP `19010` es fijo, no requiere contraseña. TallyBridge auto-mapea Input 1 → CAM 1, etc. | UI | L673 |
| `oseeIpLabel` | GOSTREAM IP | IP DEL GOSTREAM | UI | L674 |
| `oseeIpHint` | IP shown on the GoStream display (Menu → Network) | IP que aparece en la pantalla del GoStream (Menú → Network) | UI | L675 |
| `oseeColLabel` | GOSTREAM INPUT | ENTRADA GOSTREAM | UI | L676 |
| `oseeMapHint` | Physical inputs (1–4 on Deck/Duet, 1–8 on Duet 8 ISO). Auto-mapped on connect. | Entradas físicas (1–4 en Deck/Duet, 1–8 en Duet 8 ISO). Auto-mapeado al conectar. | UI | L677 |
