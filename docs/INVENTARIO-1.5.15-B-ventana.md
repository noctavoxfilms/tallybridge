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

- [ ] **UI-01** Una sola pantalla, sin pestañas ni rutas: barra superior fija de 52 px, área principal y una barra de registro de 42 px abajo. La pantalla pasa sola de «configurar» (sin switcher conectado) a «en operación» (conectado) según el estado que manda el motor; el usuario no navega. (bridge-ui.html L23-L51, L360-L395, L872-L873) **Revisión 2.0 (17 dic 2026): Cambia.** Sigue siendo una sola ventana que pasa sola de configurar a operar según el motor, sin navegar. Ahora son dos columnas (Tally | IFB), con la barra de herramientas del sistema y una barra de actividad abajo. Se puede hacer lo mismo. (mac/Sources/TallyBridge/MainView.swift:15; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [x] **UI-02** Marca arriba a la izquierda: punto rojo de 8 px que parpadea (2 s), «TALLY» en blanco y «BRIDGE» en rojo (Barlow Condensed 900, espaciado .2em), y debajo la versión en mono 10 px: arranca como «— TallyComm» y pasa a «v1.5.15 — TallyComm» con la versión que manda el motor (sale de `package.json`, ya no está escrita en la página). Título de la ventana «TallyBridge». (bridge-ui.html L6, L28-L33, L361-L366, L854-L862) **Revisión 2.0 (17 dic 2026): Parcial.** La marca TALLY BRIDGE está en la barra de herramientas y la ventana se llama «TallyBridge». Falta la versión en la ventana: solo sale en la línea «TallyBridge {v} abierto.» del registro y en Acerca de. No hay punto que parpadee (regla del diseño). (mac/Sources/TallyBridge/MainView.swift:70) **Ronda del 17 dic 2026 (tarde): Hecha y probada.** La versión va al lado de la marca, con etiqueta para VoiceOver. Visto en la captura («2.0.0»).
- [ ] **UI-03** El punto de la marca también es indicador: rojo (desconectado o error), amarillo (conectando) o verde (conectado), con brillo del mismo color. Sigue parpadeando en todos los estados. (bridge-ui.html L29-L30, L866-L870) **Revisión 2.0 (17 dic 2026): Cambia.** No hay punto en la marca. El estado se lee en el encabezado TALLY (Conectando…, Conectada, Reconectando…, Sin respuesta) y en el color del ícono de la barra de menú (naranja cortada, rojo con PGM, verde conectada, gris). (mac/Sources/TallyBridge/MenuBar.swift)
- [ ] **UI-04** Chip de estado arriba a la derecha (píldora mono 11 px con punto): «DISCONNECTED / DESCONECTADO» gris, «CONNECTING... / CONECTANDO...» amarillo, «CONNECTED / CONECTADO» verde, «ERROR» rojo (hay error y no está conectando). (bridge-ui.html L40-L44, L373-L376, L864-L868) **Revisión 2.0 (17 dic 2026): Cambia.** Sin chip (regla «sin píldoras»): el estado va como texto en el encabezado TALLY («Sin switcher», «Conectando…», «Conectada», «Reconectando…»). No hay un estado «ERROR» aparte: el error sale en naranja bajo el encabezado o como franja. (mac/Sources/TallyBridge/TallyColumn.swift:76)
- [ ] **UI-05** Selector de idioma «EN | ES» en una píldora; el activo va en azul. Un clic en cualquier parte alterna (ver I18N-02). (bridge-ui.html L35-L39, L369-L372) **Revisión 2.0 (17 dic 2026): Cambia.** No hay EN | ES en la ventana: el idioma se elige en el menú Visualización y en Ajustes. Cambia en vivo. (mac/Sources/TallyBridge/App.swift:34)
- [ ] **UI-06** Paleta y letras: fondo #0d0d0d; superficies #181818, #222, #2a2a2a; bordes #333, #444, #555; rojo #ff3b3b (PGM), verde #2dd464, amarillo #ffc400 (PVW), azul #3d9eff (IFB y selección); textos #fff, #bbb, #777, #444; Barlow Condensed (300 a 900) para títulos y Share Tech Mono para datos, bajadas de Google Fonts (sin internet caen a sans-serif y monospace, Anexo C-27); radio 3 px; barras de desplazamiento de 4 px. La 2.0 tiene su paleta aprobada (CLAUDE.md §19): verde #30d060 y azul #3090ff. (bridge-ui.html L7, L10-L22, L314-L317) **Revisión 2.0 (17 dic 2026): Cambia.** Paleta aprobada de la 2.0 (fondo #111111, rojo #FF3B3B, amarillo #FFCC00, verde #30D060, azul #3090FF, naranja #FF8C00) y Barlow Condensed y Share Tech Mono dentro de la app (C-27 corregido). Esquinas de 2-3 px. (mac/Sources/TallyBridge/Theme.swift)
- [ ] **UI-07** Pantalla «configurar» (Signal Console): arriba la franja del evento (TCU-01) y debajo dos paneles a la vez, **TALLY** a la izquierda (1.16 partes) e **IFB PARA TALENT** a la derecha (0.84 partes, mínimo 320 px), cada uno con su propio desplazamiento. Dentro del panel Tally: tarjeta de última sesión, recuadro de búsqueda, grilla de marcas + tarjeta de configuración en dos columnas, error, botón CONECTAR y el motivo si está deshabilitado. (bridge-ui.html L53-L61, L933-L962) **Revisión 2.0 (17 dic 2026): Cambia.** Configurar = columna TALLY con la última sesión, «Switchers en esta red» y «¿No aparece? Elige la marca», más el IFB a la derecha (400 pt fijos, Tally mínimo 540). Sala y clave van en la hoja Evento (⌘E), no en una franja. Ya no hay pasos ni CONECTAR con su motivo (ver SWU-01). (mac/Sources/TallyBridge/TallyColumn.swift:206; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [ ] **UI-08** Encabezado de cada panel: título en blanco y un chip a la derecha. Tally: «LISTO PARA CONECTAR» cuando todo está completo o «CONFIGURACIÓN»; conectado, «ACTIVO». IFB: «AUDIO DE PROGRAMA + CUE». Textos fijos en español, no cambian con el idioma (Anexo C-13). (bridge-ui.html L60, L945, L958, L1367, L1398) **Revisión 2.0 (17 dic 2026): Cambia.** Encabezados «TALLY» e «IFB TALENT» con su estado al lado. Los chips fijos en español («LISTO PARA CONECTAR», «CONFIGURACIÓN», «ACTIVO», «AUDIO DE PROGRAMA + CUE») desaparecen. «TALLY» e «IFB TALENT» quedan fijos, como términos de broadcast. (mac/Sources/TallyBridge/TallyColumn.swift:76)
- [ ] **UI-09** Pantalla «en operación»: franja del evento con el switcher, la sala y DESCONECTAR (TCU-05), tarjetas PROGRAM/PREVIEW, mapeo, y el panel IFB a la derecha. Se arma una sola vez y después solo se actualizan los valores (no se reconstruye en cada evento, para no perder lo que se está tocando). (bridge-ui.html L1351-L1412) **Revisión 2.0 (17 dic 2026): Cambia.** En operación: encabezado con logo, nombre del equipo, estado, dirección y Desconectar; tira de 8 cámaras; lista de entradas con su cámara; IFB a la derecha. SwiftUI solo redibuja lo que cambia, así que no se pierde un menú abierto. (mac/Sources/TallyBridge/TallyColumn.swift:89; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados); HISTORIAL.md sesión 51 (Osee real 17 dic))
- [x] **UI-10** Reacción al estado del motor (evento SSE `status`): guarda conectado, conectando, la fuente y las fuentes en PGM y PVW, la cámara y las cámaras en PGM y PVW, el historial de IPs y la versión; conectado → pantalla de operación; si no → pantalla de configurar con el error. La pantalla de configurar se rehace entera con cada `status` (Anexo C-04). (bridge-ui.html L795-L875) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Bridge aplica cada status del motor (conectado, conectando, reconectando, equipo, PGM y PVW, historial, versión, config). Si está conectada, reconectando o cortada muestra la operación; si no, configurar con el error. Ya no rehace el formulario (C-04). (mac/Sources/TallyBridge/Bridge.swift:238; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados); HISTORIAL.md sesión 51 (Osee real 17 dic))
- [ ] **UI-11** Caja de error del motor bajo el panel Tally: fondo rojo oscuro, texto rojo mono 10 px con el error tal como lo manda el motor (en español o código del sistema). Si es el bloqueo de Red local de macOS, agrega la ayuda y el botón ABRIR AJUSTES (SWU-21). (bridge-ui.html L186, L953) **Revisión 2.0 (17 dic 2026): Cambia.** El error de conectar sale en naranja, traducido con tEngine si está en el catálogo. El bloqueo de Red local tiene su franja con «Abrir Ajustes». Los errores del motor sin clave quedan en español también en inglés (ver I18N-06). (mac/Sources/TallyBridge/TallyColumn.swift:40)
- [ ] **UI-12** Destello del tally: cada evento SSE `tally` del bus program o preview baja la tarjeta PROGRAM o PREVIEW a opacidad 0,5 por 80 ms y vuelve con una transición de 0,2 s. Parpadea igual si el envío a TallyComm falló (Anexo C-09). Un `clear` no parpadea. (bridge-ui.html L884-L888, L1490-L1495) **Revisión 2.0 (17 dic 2026): Cambia.** El destello va sobre la tira de cámaras (opacidad 0,85, 80 ms, vuelve en 0,2 s), solo con program o preview. Un envío que falla ya no pasa inadvertido: franja «El tally no llega a TallyComm» (C-09 corregido). Sin prueba registrada del destello. (mac/Sources/TallyBridge/TallyColumn.swift:100)
- [x] **UI-13** Ventanas angostas o bajas. Hasta 900 px de ancho: grilla de marcas a 2 columnas (fuera del panel), mapeo en una columna, se oculta la etiqueta «esta computadora» de la búsqueda y los botones del IFB pasan a 2 columnas. Hasta 700 px de ancho: registro de 220 px y el IFB en una columna. Hasta 700 px de alto (modo compacto): márgenes menores; sin marca elegida se oculta la tarjeta «Elegí un switcher arriba…»; **con una elegida se ocultan las otras siete** (Anexo C-11); se oculta la nota del IFB; botones del IFB de 34 px. (bridge-ui.html L112, L181, L213, L319-L355) **Revisión 2.0 (17 dic 2026): Cambia.** No hay diseños para ventanas angostas o bajas: mínimo 980 × 640, que cabe en una laptop de 768 px. Las marcas se eligen en una hoja, así que C-11 ya no pasa. Sin prueba en pantalla chica. (mac/Sources/TallyBridge/App.swift:21) **Ronda del 18 dic 2026:** **Hecha y probada.** Javier no aprobó la ventana mínima de 980 × 640. Bajo 960 px de ancho las dos rutas van una debajo de la otra, con un solo desplazamiento; las franjas de falla del tally y del IFB quedan fijas arriba, para que una caída no se esconda; la tira de cámaras es más baja, el mapeo va en una columna y la barra de abajo muestra una línea del registro. En una ventana baja, la columna del IFB se desplaza y su botón sigue al alcance. Mínimo: 600 × 460. Probado en pantalla con la Osee simulada a 1200 × 760, 1100 × 520, 640 × 720 y en el mínimo. (mac/Sources/TallyBridge/MainView.swift, TallyColumn.swift, IFBColumn.swift)
- [ ] **UI-14** La barra superior sirve para arrastrar la ventana y no deja seleccionar texto; los campos sí. **Parche web** (en la 2.0 lo da la ventana del sistema). (bridge-ui.html L26-L27, L104) **Revisión 2.0 (17 dic 2026): No aplica.** Lo da la ventana del sistema con su barra de herramientas. (mac/Sources/TallyBridge/MainView.swift)
- [ ] **UI-15** No hay atajos de teclado propios: ningún manejo de teclas; Enter en un campo no prueba ni conecta. Los atajos que existen vienen del menú por defecto de Electron (ELE-15). (bridge-ui.html, todo el archivo) **Revisión 2.0 (17 dic 2026): Cambia.** Atajos propios: ⌘E (Evento) y ⇧⌘L (Registro). Return activa el botón principal de las hojas (Conectar, Guardar). Más los del sistema (⌘Q, ⌘W, ⌘,). (mac/Sources/TallyBridge/App.swift:30)
- [ ] **UI-16** No hay ventanas emergentes dentro de la página: los únicos diálogos son nativos (aviso de versión ELE-14 y error de arranque ELE-04). (bridge-ui.html, todo el archivo) **Revisión 2.0 (17 dic 2026): Cambia.** Hay hojas propias (Evento, marca, registro, guía del audio). No hay diálogo de versión nueva (falta, ELE-14) ni de error de arranque (no hay servidor). (mac/Sources/TallyBridge/MainView.swift:183) **Ronda del 18 dic 2026:** el aviso de versión nueva es el de Sparkle (ELE-14), con sus diálogos nativos.

## 2. Elegir y configurar el switcher (SWU)

- [ ] **SWU-01** Configuración guiada en cuatro etapas: 1 sin marca, 2 marca elegida sin probar, 3 probada pero falta sala o API key, 4 lista. CONECTAR queda deshabilitado (opacidad .35) hasta la 4 y debajo dice por qué: «Pick a switcher to begin / Elegí un switcher para empezar», «Test the connection with the switcher / Probá la conexión con el switcher», «Room and API key are still missing / Falta completar la sala y la API key». Se recalcula con cada tecla en sala y key sin reconstruir el formulario, para no perder el foco. (bridge-ui.html L901-L908, L954-L955, L970-L984) **Revisión 2.0 (17 dic 2026): Cambia.** Ya no hay etapas ni CONECTAR bloqueado: en la hoja de la marca, Conectar se habilita con solo la dirección, sin PROBAR, y sala y clave van aparte (hoja Evento y franja «Sin evento»). Se puede conectar igual, pero se pierde la exigencia de probar antes (C-39). Que Javier decida si se acepta. (mac/Sources/TallyBridge/TallyColumn.swift:341) **Ronda del 17 dic 2026 (tarde): Cambia, aprobado.** Javier (17 dic 2026): conectar directo, sin PROBAR obligatorio.
- [ ] **SWU-02** Título sobre la grilla: «Pick your switcher / Elegí tu switcher». (bridge-ui.html L446, L949) **Revisión 2.0 (17 dic 2026): Cambia.** «¿No aparece? Elige la marca» debajo de la búsqueda. (mac/Sources/TallyBridge/TallyColumn.swift:222)
- [x] **SWU-03** Grilla de 8 marcas, sin nada preseleccionado (ni la de la última sesión). Orden y subtítulo: OBS «WebSocket v5» y vMix «TCP API» (las dos con la etiqueta «SOFTWARE» arriba a la izquierda), ATEM «Mini / SDI / TV Studio», TriCaster «TC1 / TC2 Elite / Mini», Roland «V-60HD / V-160HD / VR», Osee «GoStream Deck / Duet», RGBlink «mini / mini-pro», AVMatrix «HVS / PVS / VS / MVS». Cada tarjeta: logo oficial (`/assets/brand/<marca>.png`, hasta 30 px de alto, levemente apagado si no está elegido o el mouse no está encima), nombre (Barlow 13-14 px, 700) y subtítulo; se acomodan solas (mínimo 88 px de ancho, 78 px de alto). Logos usados como uso nominativo, como el catálogo de Companion. (bridge-ui.html L110-L132, L61, L894-L899, L949-L950, L1173-L1179) **Revisión 2.0 (17 dic 2026): Parcial.** Grilla de 8 logos con su nombre, en el mismo orden y sin nada elegido. Faltan los modelos de cada marca («Mini / SDI / TV Studio», «GoStream Deck / Duet»…) y la etiqueta SOFTWARE en OBS y vMix. (mac/Sources/TallyBridge/Bridge.swift:42) **Ronda del 17 dic 2026 (tarde): Hecha y probada.** Subtítulo de modelos bajo cada logo; OBS y vMix dicen «Software de streaming». Visto en la captura.
- [ ] **SWU-04** Elegir una marca la pinta de azul y cambia su subtítulo por «SELECTED / SELECCIONADO». Cambiar de marca borra la prueba anterior (hay que volver a probar); tocar la misma no la borra. Rehace el formulario. (bridge-ui.html L114-L132, L950, L1344-L1348) **Revisión 2.0 (17 dic 2026): Cambia.** Elegir una marca abre su hoja; no hay estado «SELECCIONADO». Cada hoja empieza sin prueba (load() borra la anterior). (mac/Sources/TallyBridge/TallyColumn.swift:466)
- [ ] **SWU-05** Sin marca elegida, la tarjeta de configuración solo dice «Pick a switcher above to configure it. / Elegí un switcher arriba para configurarlo.» (bridge-ui.html L474-L475, L923) **Revisión 2.0 (17 dic 2026): No aplica.** No hay tarjeta vacía: sin marca no se abre ninguna hoja. (mac/Sources/TallyBridge/TallyColumn.swift:222)
- [ ] **SWU-06** Tarjeta de configuración de la marca: título de la marca, guía numerada «CÓMO…» (números en azul, negritas y códigos resaltados), campos con su ayuda gris debajo, botón PROBAR pegado al campo de IP y el resultado de la prueba. Borde rojo mientras es la etapa actual (2) y verde cuando ya se probó. (bridge-ui.html L80-L81, L136-L147, L951, L1167-L1171) **Revisión 2.0 (17 dic 2026): Cambia.** Hoja de la marca: logo y nombre, guía numerada con números azules y negritas (markdown), campos y resultado de PROBAR. Sin bordes rojo o verde por etapa. (mac/Sources/TallyBridge/TallyColumn.swift:383)
- [ ] **SWU-07** OBS: título «OBS STUDIO»; guía «HOW TO ENABLE WEBSOCKET IN OBS / COMO ACTIVAR WEBSOCKET EN OBS», 6 pasos (OBS 28 o más; Tools → WebSocket Server Settings; «Enable WebSocket Server»; puerto 4455; contraseña si la puso; OK en OBS y CONECTAR; texto exacto en el Anexo D, `obsStep1`-`obsStep6`). Campos: «HOST / IP» con 127.0.0.1 escrito + PROBAR; puerto numérico con 4455 (100 px); ayuda «127.0.0.1 if OBS runs on this same computer / 127.0.0.1 si OBS corre en esta misma computadora»; «PASSWORD (if set) / PASSWORD (si tiene)» oculta, con la sugerencia «Leave empty if no password / Dejar vacío si no tiene contraseña». La contraseña vive solo en memoria (nunca va al disco) y se manda en PROBAR y en CONECTAR. (bridge-ui.html L564-L577, L699, L1181-L1197) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y 6 pasos; host y puerto de la config (127.0.0.1:4455 de fábrica); contraseña solo en memoria con su ayuda. Falta la ayuda «127.0.0.1 si OBS corre en esta misma computadora» (obsHostHint). El título es «OBS Studio», no «OBS STUDIO». (mac/Sources/TallyBridge/TallyColumn.swift:395; TestObsPassword (motor)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Vuelven las ayudas de host, puerto y entradas de cada marca, en los dos idiomas (hint.<marca>.*). Sin captura de la hoja de cada marca.
- [ ] **SWU-08** ATEM: «BLACKMAGIC ATEM»; guía «HOW TO CONNECT THE ATEM / COMO CONECTAR EL ATEM», 5 pasos (cable Ethernet al router o directo; ATEM Software Control para ver la IP; IP de fábrica 192.168.10.240; misma red y subred; sin contraseña). Campo «ATEM IP ADDRESS / IP DEL ATEM» con 192.168.10.240 + PROBAR; ayuda «Default: 192.168.10.240 — check in ATEM Software Control or device screen / IP por defecto: 192.168.10.240 — verificar en ATEM Software Control o en la pantalla del dispositivo». Sin campo de puerto. (bridge-ui.html L578-L590, L1199-L1211) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y 5 pasos; IP de la config (192.168.10.240 de fábrica); sin puerto. Faltan la etiqueta «IP del ATEM» y la ayuda de la IP por defecto y dónde verla (atemIpHint). (mac/Sources/TallyBridge/TallyColumn.swift:395) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-09** vMix: «VMIX»; guía «HOW TO CONNECT VMIX / COMO CONECTAR VMIX», 5 pasos (Settings → Web Controller habilitado; puerto TCP 8099, distinto del 8088 del Web Controller; si está en otra PC, su IP y el firewall de Windows; sin contraseña). Campos «HOST / IP» con 127.0.0.1 + PROBAR y puerto con 8099; ayuda «127.0.0.1 if vMix runs on this same computer — port always 8099 / … — puerto siempre 8099» (aunque el campo deja cambiarlo). (bridge-ui.html L591-L601, L1213-L1229) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y pasos; host y puerto (127.0.0.1:8099). Falta la ayuda vmixHostHint. El puerto se puede cambiar y ya no hay ayuda que diga «siempre 8099» (C-24). (mac/Sources/TallyBridge/TallyColumn.swift:395) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-10** RGBlink: «RGBLINK MINI»; guía «HOW TO CONNECT THE RGBLINK MINI / COMO CONECTAR EL RGBLINK MINI», 5 pasos (Ethernet, sin WiFi ni USB para control; botón M → SETTING → LAN; DHCP ON o IP manual, de fábrica 192.168.0.99; misma subred; auto-mapeo Input 1 → CAM 1). Campos «DEVICE IP / IP DEL DISPOSITIVO» con 192.168.0.99 + PROBAR, ayuda «IP shown on the RGBlink mini screen / IP que aparece en la pantalla del RGBlink mini»; «UDP PORT / PUERTO UDP» con 1000, ayuda «Default port: 1000 — don't change unless modified on the device / Puerto por defecto: 1000 — no cambiar a menos que lo hayas modificado en el dispositivo». (bridge-ui.html L602-L615, L1231-L1249) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y pasos; IP y puerto (192.168.0.99:1000). Faltan rgbIpHint y rgbPortHint («no cambiar a menos que lo hayas modificado»). (mac/Sources/TallyBridge/TallyColumn.swift:395) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-11** Osee: «OSEE GOSTREAM»; guía «HOW TO CONNECT THE OSEE GOSTREAM / COMO CONECTAR EL OSEE GOSTREAM», 5 pasos (GoStream Deck / Duet / Duet 8 ISO por Ethernet; Menu → Network Settings; firmware v2.3.0 o más (Deck/Duet) o v2.1.0+ (Duet 8 ISO); misma subred; puerto TCP 19010 fijo, sin contraseña, auto-mapeo). Campo «GOSTREAM IP / IP DEL GOSTREAM» con 192.168.1.100 + PROBAR; ayuda «IP shown on the GoStream display (Menu → Network)». Sin puerto. (bridge-ui.html L666-L677, L1251-L1262) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y pasos; IP (192.168.1.100 de fábrica), sin puerto. Falta la ayuda oseeIpHint (dónde ver la IP en la GoStream). (mac/Sources/TallyBridge/TallyColumn.swift:395; HISTORIAL.md sesión 51 (Osee real 17 dic)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-12** Roland: «ROLAND SMART TALLY»; guía «HOW TO CONNECT THE ROLAND SWITCHER / COMO CONECTAR EL SWITCHER ROLAND», 5 pasos (V-60HD, V-1HD, V-160HD, VR-1HD, VR-50HD MKII, VR-120HD, P-20HD por Ethernet; System Menu → LAN; Smart Tally habilitado; misma subred; puerto TCP 80, sin contraseña). Campos «ROLAND IP / IP DEL ROLAND» con 192.168.0.1 + PROBAR; «HTTP PORT / PUERTO HTTP» con 80; «NUMBER OF INPUTS / NÚMERO DE ENTRADAS» con 4, 6, 8, 12, 20 (8 elegido), ayuda «4 (V-1HD, VR-1HD) · 6 (V-60HD) · 8 (V-8HD-style) · 12 (V-160HD) · 20 (VR-120HD)». **Posible bug**: el número de entradas vuelve a 4 (Anexo C-01). (bridge-ui.html L616-L631, L1315-L1342) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y pasos; IP, puerto y Entradas 4, 6, 8, 12 o 20 como números (C-01 corregido). Faltan rolandInputsHint (qué modelo tiene cuántas entradas), rolandIpHint y rolandPortHint. (mac/Sources/TallyBridge/Bridge.swift:70; TestRolandInputsRange (motor)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-13** TriCaster: «NEWTEK / VIZRT TRICASTER»; guía «HOW TO CONNECT THE TRICASTER / COMO CONECTAR EL TRICASTER», 6 pasos (TC1, TC2 Elite, TC Mini, VMC1, 410 Plus, 8000 Vectar; Home → Administration → Admin Tools → LivePanel y quitar la contraseña; IP en Admin Tools → Network; misma subred; HTTP/WS en el 80; nota: sin tally de fuentes dentro de capas M/E, limitación de Vizrt). Campos IP con 192.168.1.10 + PROBAR; «HTTP PORT» con 80; «NUMBER OF INPUTS» con 4, 6, 8, 12, 16 (8 elegido). **Posible bug**: Anexo C-01. (bridge-ui.html L632-L648, L1286-L1313) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y 6 pasos; IP, puerto y Entradas 4, 6, 8, 12 o 16. Faltan tricasterInputsHint, tricasterIpHint y tricasterPortHint. (mac/Sources/TallyBridge/Bridge.swift:69; TestTricasterInputsRange (motor)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-14** AVMatrix: «AVMATRIX»; guía «HOW TO CONNECT THE AVMATRIX SWITCHER / COMO CONECTAR EL SWITCHER AVMATRIX», 5 pasos (HVS0402U, HVS0403U, PVS0403U, VS0601, MVS0401, PVS0613U por Ethernet; Menu → Network con IP fija y PC Control; misma subred; UDP 19523 para mandar y 19522 para recibir, sin contraseña; el switcher manda PGM/PVW al conectar). Campos IP con 192.168.1.110 + PROBAR; «NUMBER OF INPUTS» con 4, 6, 8, 13 (4 elegido), ayuda «4 (HVS0402U/0403U, PVS0403U, MVS0401) · 6 (VS0601, PVS0605U) · 13 (PVS0613U)». (bridge-ui.html L649-L662, L1264-L1284) **Revisión 2.0 (17 dic 2026): Parcial.** Guía y pasos; IP y Entradas 4, 6, 8 o 13 (4 de fábrica). Faltan avmatrixInputsHint (modelos por número de entradas) y avmatrixIpHint. (mac/Sources/TallyBridge/Bridge.swift:68; TestAVMatrixInputs (motor)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Ayudas por marca de vuelta (ver SWU-07).
- [ ] **SWU-15** Los campos de IP vienen **escritos** con la IP de fábrica cuando no hay una guardada (no como sugerencia gris). Los campos de IP no corrigen ni ponen mayúsculas (salvo el de OBS). Los puertos son campos numéricos sin mínimo ni máximo; si quedan vacíos se usa el de fábrica. (bridge-ui.html L1188-L1339, L1507-L1529) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Igual que la 1.5: el motor manda la config con los valores de fábrica y la hoja los escribe como valor (TallyColumn.swift:466). El gris «192.168.0.10» solo se ve si la IP está vacía. Puerto vacío = el de fábrica (withDefaults). Sin corrección automática. C-23 sigue igual. (core/config.go:84)
- [ ] **SWU-16** Sugerencias al escribir la IP: cada marca ofrece las direcciones con las que **conectó bien** antes (lista nativa del campo, hasta 6, la última primero; las lleva el motor por marca, solo las conexiones exitosas). (bridge-ui.html L853, L1159-L1165; bridge.js L1674-L1685) **Revisión 2.0 (17 dic 2026): Cambia.** Menú con reloj junto a la dirección con las IP que conectaron bien (historial del motor por marca, hasta 6, la última primero). (mac/Sources/TallyBridge/TallyColumn.swift:401; TestOseeSavesConfig (historial))
- [x] **SWU-17** PROBAR («TEST / PROBAR»): guarda lo tipeado, exige marca e IP (con la IP vacía no hace nada ni avisa), pone el botón en «TESTING… / PROBANDO…» deshabilitado y manda `POST /api/probe` con marca, IP, puerto (solo las marcas que tienen ese campo) y contraseña (solo OBS). El motor abre una conexión real, espera 0,9 s a que el equipo diga qué es y cuántas fuentes tiene, y la cierra **sin mandar tally**. Al volver: botón restaurado, resultado y etapa recalculada. (bridge-ui.html L449-L450, L1014-L1046; bridge.js L2273-L2338) **Revisión 2.0 (17 dic 2026): Hecha y probada.** PROBAR exige dirección (vacía no hace nada), muestra «Probando…» y manda marca, dirección, puerto si la marca lo tiene y contraseña solo en OBS (Bridge.swift:338). El motor conecta, espera 0,9 s y cierra sin mandar tally. (core/engine.go:922; obs_test.go:430 (la prueba no manda tally); *Probe por marca)
- [ ] **SWU-18** Prueba bien: caja verde «OK» + lo que el equipo dice ser (modelo o nombre) + « responds · {n} sources / responde · {n} fuentes» (solo si hay fuentes), y debajo «Now fill in the TallyComm details → / Ahora completá los datos de TallyComm →». (bridge-ui.html L451-L452, L1002-L1009) **Revisión 2.0 (17 dic 2026): Cambia.** Bien: «✓ {name} responde: {n} fuentes» (o «responde» sin fuentes) en verde. Sin «Ahora completa los datos de TallyComm» (ya no hay etapas). (mac/Sources/TallyBridge/TallyColumn.swift:440)
- [ ] **SWU-19** Prueba mal: caja roja «ERROR» + «No answer: / No responde:» + el error del motor (p. ej. «Prueba en curso», «Ya hay una conexión activa», «Falta la dirección IP» o un código del sistema). Si es el bloqueo de Red local de macOS (lo marca el motor o el error trae EHOSTUNREACH en una Mac), muestra en su lugar la ayuda de Red local con su botón. (bridge-ui.html L453, L1010-L1011; bridge.js L2274-L2281) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Mal: «No responde: {error}» en naranja, traducido si está en el catálogo. Con Red local bloqueada (localNetwork del motor) se ve la franja con «Abrir Ajustes» en lugar del error. (mac/Sources/TallyBridge/TallyColumn.swift:446)
- [ ] **SWU-20** Búsqueda automática tras un fallo: si PROBAR o CONECTAR fallan por timeout, EHOSTDOWN, EHOSTUNREACH, ENETUNREACH, ECONNREFUSED, ETIMEDOUT o «no respondi…», y no es el bloqueo de Red local, no hay conexión ni otra búsqueda, busca en la red **solo esa marca**: un equipo que cambió de IP por DHCP aparece listo para USAR. (bridge-ui.html L1045, L1107-L1114, L1569-L1570) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Si PROBAR o Conectar fallan por un error de red (looksUnreachable) que no es Red local y no hay conexión, busca solo esa marca. (mac/Sources/TallyBridge/Bridge.swift:287)
- [ ] **SWU-21** Ayuda de Red local de macOS: «macOS is not letting TallyBridge use the local network. Turn it on in System Settings → Privacy & Security → Local Network. / macOS no deja que TallyBridge use la red local. Activalo en Ajustes del Sistema → Privacidad y seguridad → Red local.» + botón «OPEN SETTINGS / ABRIR AJUSTES», que abre `x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork` (lo abre el sistema, ELE-09). Solo en Mac. Aparece en PROBAR, en la búsqueda y en la caja de error. (bridge-ui.html L465-L467, L1052-L1060) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Franja «macOS no deja que TallyBridge use la red local. Actívalo en Ajustes del Sistema…» con «Abrir Ajustes» (misma URL de Ajustes). Sale con la búsqueda bloqueada o con PROBAR marcado como Red local. Solo Mac. (mac/Sources/TallyBridge/TallyColumn.swift:40)
- [ ] **SWU-22** Última sesión, en lugar de conectar sola al abrir: si la config guardada tiene marca y sala y no hay conexión, tarjeta verde suave «LAST SESSION / ÚLTIMA SESIÓN» con «<Marca> · <IP> · <sala>» y botón verde «RECONNECT / RECONECTAR»: elige esa marca y conecta en un clic con los valores guardados, **sin pasar por PROBAR**. (bridge-ui.html L161-L167, L418, L473, L842-L850, L1129-L1157) **Revisión 2.0 (17 dic 2026): Cambia.** Fila «Última sesión: {name}» con su dirección y «Reconectar» (conecta con lo guardado, sin PROBAR). Ahora pide marca e historial de esa marca, no sala. No conecta sola al abrir. (mac/Sources/TallyBridge/TallyColumn.swift:206)
- [ ] **SWU-23** CONECTAR («CONNECT / CONECTAR», botón rojo a todo el ancho): sin marca avisa en el registro «Pick a switcher first / Primero elegí un switcher». Pasa a «CONNECTING... / CONECTANDO...» deshabilitado; arma la config con **todas** las marcas (lo de la pantalla o el valor de fábrica; Anexo C-02), sala, URL y key; exige sala («You must enter a room name / Debes ingresar el nombre de sala») y key («API Key is required. Get it from your event dashboard. / La API Key es obligatoria. Obtenela desde el dashboard del evento.»), como avisos en el registro; copia lo enviado a la memoria del formulario y manda `POST /api/connect`. Si falla, vuelve a habilitar el botón y busca la marca (SWU-20). El cambio de pantalla lo da el `status`. (bridge-ui.html L416-L417, L476, L502-L503, L1497-L1571) **Revisión 2.0 (17 dic 2026): Cambia.** Conectar (hoja o búsqueda) ya no pide sala ni clave: sin evento sale la franja «Sin evento» con «Conectar el evento». Manda solo la marca elegida (C-02 corregido). Si falla: error en naranja y búsqueda de esa marca. (mac/Sources/TallyBridge/Bridge.swift:287; TestCallConnectKeepsOtherBrands)
- [ ] **SWU-24** Memoria del formulario: lo tipeado (IP, puertos, entradas, sala, key, URL y la contraseña de OBS, esta solo en memoria) se copia antes de cada reconstrucción (prueba, búsqueda, USAR, cambio de idioma) para no perderlo. Al arrancar, los campos se llenan una sola vez con la config guardada que trae el primer `status`. (bridge-ui.html L692-L708, L811-L852) **Revisión 2.0 (17 dic 2026): Cambia.** No hay formulario que se rehaga: la hoja guarda lo tipeado mientras está abierta y al abrir carga lo guardado. La contraseña de OBS vive en memoria (Bridge.obsPassword). (mac/Sources/TallyBridge/TallyColumn.swift:466)
- [ ] **SWU-25** Si la marca o la conexión fallan, el formulario conserva lo último enviado (no vuelve a lo guardado en disco): antes, un intento fallido devolvía la IP vieja y el reintento conectaba a la equivocada. (bridge-ui.html L1543-L1559) **Revisión 2.0 (17 dic 2026): Cambia.** Si Conectar falla, la hoja queda abierta con lo tipeado; se cierra sola al conectar. Sin prueba registrada. (mac/Sources/TallyBridge/TallyColumn.swift:378)

## 3. Mapeo de entradas a cámaras (MAPU)

- [ ] **MAPU-01** Tarjetas PROGRAM y PREVIEW lado a lado: rótulo «PROGRAM» / «PREVIEW» (fijo en inglés), número grande (44 px, 900) «CAM 2», o «CAM 1 + 3» si hay varias al aire (compuesto o transición en curso), o «—»; debajo los nombres de las fuentes al aire unidos por «  +  », o «No signal / Sin señal». PGM con algo al aire: borde y fondo rojos y número rojo con brillo; PVW igual en amarillo; vacías, en gris. (bridge-ui.html L217-L227, L1368-L1379, L1414-L1439) **Revisión 2.0 (17 dic 2026): Cambia.** Tira de 8 cámaras en lugar de las tarjetas PROGRAM/PREVIEW: cada cámara en PGM (bloque rojo «AL AIRE») o PVW (amarillo «PREVIEW») con el nombre de su fuente. Varias al aire se ven todas. «Sin señal» pasa a LIBRE o SIN ENTRADA. (mac/Sources/TallyBridge/TallyColumn.swift:89; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados); HISTORIAL.md sesión 51 (Osee real 17 dic))
- [ ] **MAPU-02** Título y ayuda del mapeo según la marca. OBS: «SCENE → CAMERA MAPPING / MAPEO DE ESCENAS → CÁMARAS» y «Assign each OBS scene to a TallyComm camera / Asigna cada escena de OBS a una cámara de TallyComm». Las demás: «INPUT → CAMERA MAPPING / MAPEO DE ENTRADAS → CÁMARAS» con su ayuda: ATEM «Physical ATEM inputs. Auto-mapped on connect.», vMix «vMix inputs. Auto-mapped on connect.», RGBlink «Input 1 = button 1 on RGBlink, etc. …», Osee «Physical inputs (1–4 on Deck/Duet, 1–8 on Duet 8 ISO). …», Roland «Physical inputs polled via Smart Tally HTTP. …», TriCaster (nombra /v1/dictionary y /v1/change_notifications), AVMatrix «Physical inputs received via UDP push from the switcher. …» (ES en el Anexo D). (bridge-ui.html L1357-L1359, L1380-L1386) **Revisión 2.0 (17 dic 2026): Parcial.** Título «Escenas de OBS» o «Entradas de la switcher». Faltan las ayudas por marca (*MapHint: «Auto-mapeado al conectar», «Input 1 = botón 1 del RGBlink», «1–4 en Deck/Duet, 1–8 en Duet 8 ISO»…). (mac/Sources/TallyBridge/TallyColumn.swift:137) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** La ayuda del mapeo de cada marca vuelve bajo el título de las entradas (hint.<marca>.map). Sin captura con un switcher conectado.
- [x] **MAPU-03** Tabla de mapeo partida en dos columnas (la primera con la mitad redondeada hacia arriba), para que una Osee de 8 entradas, que expone 11 fuentes, entre sin desplazar; una sola columna bajo 900 px. Encabezados: la fuente según la marca («OBS SCENE / ESCENA OBS», «ATEM INPUT / ENTRADA ATEM», «VMIX INPUT / INPUT VMIX», «RGBLINK INPUT / ENTRADA RGBLINK», «GOSTREAM INPUT / ENTRADA GOSTREAM», «ROLAND INPUT / ENTRADA ROLAND», «TRICASTER INPUT / ENTRADA TRICASTER», «AVMATRIX INPUT / ENTRADA AVMATRIX»; «INPUT» si no se sabe) y «TALLYCOMM CAMERA / CÁMARA TALLYCOMM». (bridge-ui.html L212-L213, L1357, L1387-L1396, L1476-L1480) **Revisión 2.0 (17 dic 2026): Cambia.** Lista en dos columnas (la primera con la mitad redondeada hacia arriba), sin encabezados por marca. Cada selector tiene la etiqueta de accesibilidad «Cámara de {name}». No hay versión de una columna (ventana mínima 980). (mac/Sources/TallyBridge/TallyColumn.swift:131) **Ronda del 18 dic 2026:** **Hecha y probada.** Una sola columna bajo 960 px (UI-13).
- [ ] **MAPU-04** Cada fila: nombre visible de la fuente (el que da el switcher, o el interno) cortado con «…» a 180 px, insignia «PGM» roja o «PVW» amarilla en **cada** fuente que esté en ese bus (no solo la primera) y la fila teñida de rojo o amarillo suave. (bridge-ui.html L236-L246, L1455-L1463) **Revisión 2.0 (17 dic 2026): Cambia.** Fila: número, nombre cortado con «…» según el ancho, luz PGM o PVW en cada fuente de ese bus (PVW solo si no está en PGM). La fila no se tiñe. (mac/Sources/TallyBridge/TallyColumn.swift:170; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [x] **MAPU-05** Selector de cámara por fuente: «— Ignore / — Ignorar» (0) y «CAM 1» a «CAM 8» (máximo 8, igual que TallyComm). Con cámara asignada, borde y texto azules. Al cambiar se manda `POST /api/mapping` con fuente y cámara; el motor guarda en disco y reenvía `scenes`. (bridge-ui.html L247-L250, L399, L1464-L1473, L1579-L1586) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Menú «Ninguna» y CAM 1 a 8. El motor valida 0 a 8, guarda y reenvía; si la fuente está al aire corrige el tally en el momento (nuevo). (core/engine.go:790; TestCallMappingValidates; HISTORIAL.md sesión 51 (Osee real 17 dic) (reasignar))
- [x] **MAPU-06** Fuentes y mapeo llegan en el evento SSE `scenes` (lista con nombre interno y nombre visible + mapa). Sin fuentes, una fila centrada «Waiting for switcher data... / Esperando datos del switcher...». Cada llegada repinta tabla y tarjetas. (bridge-ui.html L877-L882, L1446-L1454) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Fuentes y mapa llegan en el evento scenes; sin fuentes, «Esperando las entradas de la switcher…». (mac/Sources/TallyBridge/TallyColumn.swift:131; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados); HISTORIAL.md sesión 51 (Osee real 17 dic))
- [ ] **MAPU-07** AUTO-DETECTAR («AUTO-DETECT / AUTO-DETECTAR», solo con OBS): busca en cada nombre de escena «cam», «camera» o «cámara» seguido (con espacios, guiones, _ o #) de un número del 1 al 8, asigna y guarda cada una, y avisa en el registro «Auto-detected {n} scenes / Auto-detectadas {n} escenas» (éxito) o «No patterns detected (e.g.: "Camera 1", "CAM 2") / No se detectaron patrones (ej: "Camera 1", "CAM 2")» (aviso). No borra lo que ya estaba asignado. (bridge-ui.html L494, L576-L577, L1385, L1589-L1601) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** «Detectar por nombre» (solo OBS) con una expresión propia en Swift: acepta «camara» sin tilde (C-26) y no borra lo ya asignado, pero no usa ObsAutoDetect del motor (probado en TestObsAutoDetect) y no dan lo mismo (p. ej. «Cam 007»). Registro ui.obsAutoMsg o ui.obsAutoFail. (mac/Sources/TallyBridge/Bridge.swift:324)
- [x] **MAPU-08** El auto-mapeo de las marcas de hardware lo hace el motor al conectar; la UI solo lo anuncia en el registro con «Auto-mapped {n} sources → cameras / Auto-mapeadas {n} fuentes → cámaras». (bridge-ui.html L429) **Revisión 2.0 (17 dic 2026): Hecha y probada.** El motor auto-mapea al conectar y lo anuncia con logAutoMapped (osee.go:414, rgblink.go:299). (core/osee.go:414; osee_test.go (auto-mapeo de IN1-IN8))

## 4. Conexión con el evento de TallyComm (TCU)

- [ ] **TCU-01** Franja «EVENTO TALLYCOMM» arriba de todo (título azul fijo en español, borde izquierdo azul de 3 px), compartida por Tally e IFB: «ROOM NAME / NOMBRE DE SALA» (texto, sugerencia «e.g.: show-jan-2026 / ej: show-enero-2026») y «API KEY (required) / API KEY (requerida)» (oculta como contraseña, sugerencia «From your event dashboard / Desde el dashboard del evento»). Sin corrección ni mayúsculas automáticas. (bridge-ui.html L55-L56, L478-L479, L483-L484, L935-L940) **Revisión 2.0 (17 dic 2026): Cambia.** Hoja «Conecta tu evento» (botón de la barra, ⌘E, Ajustes o la franja «Sin evento»): Sala en mono («Por ejemplo DEMOGUIA») y «Clave de la switcher» oculta con Mostrar/Ocultar y ayuda. Sin corrección automática. (mac/Sources/TallyBridge/MainView.swift:183; TestSetEventMovesTally; HISTORIAL.md sesión 51 (IFB de punta a punta con LiveKit local y prueba real de Javier))
- [ ] **TCU-02** «▸ Advanced settings / ▸ Ajustes avanzados» plegable, con «SERVER URL / URL DEL SERVIDOR» (https://tallycomm.com escrito). (bridge-ui.html L149-L154, L481, L486, L941) **Revisión 2.0 (17 dic 2026): Cambia.** «Ajustes avanzados» plegable dentro de la hoja, con «Servidor» (https://tallycomm.com). (mac/Sources/TallyBridge/MainView.swift:219)
- [ ] **TCU-03** Lo tipeado en sala y key se refleja en vivo para el IFB (que puede arrancar sin switcher) y desbloquea CONECTAR. (bridge-ui.html L970-L984) **Revisión 2.0 (17 dic 2026): Cambia.** Sala y clave se aplican al Guardar, no en cada tecla: el motor apaga el tally en la sala vieja, lo vuelve a encender en la nueva y el IFB usa la misma (D-11). (core/engine.go:755; TestSetEventMovesTally; TestIFBUsesTheEvent)
- [ ] **TCU-04** Validación: sala y key obligatorias, con aviso en el registro (SWU-23); la UI no revisa el formato ni valida la key contra el servidor. Los problemas de la key los avisa el motor en el registro: «Invalid API Key (contains invalid characters) — copy it from SWITCHER API KEY in the event dashboard, not other text / API Key inválida (contiene caracteres no válidos) — copiá la clave desde SWITCHER API KEY en el dashboard del evento, no otro texto» y «No room configured — tally ignored / Sin sala configurada — tally ignorado». (bridge-ui.html L425-L428, L1531-L1541) **Revisión 2.0 (17 dic 2026): Cambia.** Guardar queda deshabilitado sin sala o sin clave. El motor rechaza una URL sin http(s) y una clave con caracteres raros («API Key inválida», en español también en inglés). Siguen logBadApiKey y logNoRoom; sin evento, franja «Sin evento: el tally no llega a los teléfonos». (mac/Sources/TallyBridge/MainView.swift:235)
- [ ] **TCU-05** En operación, la franja muestra «● CONNECTED TO <SWITCHER> / ● CONECTADO A <SWITCHER>» (OBS, RGBLINK MINI, ATEM, VMIX, OSEE GOSTREAM, ROLAND SMART TALLY, TRICASTER v1, AVMATRIX; OBS si no se sabe), «Room: <sala> / Sala: <sala>» («—» si falta) y el botón «DISCONNECT / DESCONECTAR» (gris, rojo al pasar el mouse). (bridge-ui.html L252-L254, L491, L505, L1353-L1355, L1364, L1403-L1407) **Revisión 2.0 (17 dic 2026): Cambia.** En operación, el encabezado TALLY muestra logo, nombre del equipo (o la marca), «Conectada», la dirección en mono y «Desconectar». La sala está en el botón Evento de la barra («Sala X»). (mac/Sources/TallyBridge/TallyColumn.swift:76)
- [x] **TCU-06** DESCONECTAR manda `POST /api/disconnect`: el motor apaga el tally de lo que encendió (clear) antes de cortar y **no** detiene el IFB. La pantalla vuelve a configurar con el `status`. (bridge-ui.html L1573-L1577; bridge.js L2132-L2153) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Desconectar apaga lo encendido con un solo clear antes de cortar y no toca el IFB. (core/engine.go; osee_test.go:70 (DESCONECTAR → «clear [5 8]»); HISTORIAL.md sesión 51 (Osee real 17 dic))

## 5. IFB en la ventana (IFBU)

- [ ] **IFBU-01** Panel «IFB PARA TALENT» (chip «AUDIO DE PROGRAMA + CUE») siempre presente, al configurar y en operación, con un hueco donde `ifb-return.js` monta su tarjeta. Se vuelve a montar en cada reconstrucción y una vez más cuando terminan de cargar los scripts. No depende de PROBAR ni de conectar el switcher. Borde azul tenue y degradé azul arriba. (bridge-ui.html L59, L957-L960, L964-L967, L1398, L1411, L1664-L1667) **Revisión 2.0 (17 dic 2026): Cambia.** Columna «IFB TALENT» fija a la derecha (400 pt), igual al configurar y al operar, sin depender del switcher. El detalle está en la parte C. (mac/Sources/TallyBridge/IFBColumn.swift; HISTORIAL.md sesión 51 (IFB de punta a punta con LiveKit local y prueba real de Javier))
- [ ] **IFBU-02** Credenciales del IFB: el módulo pide sala y key a la página; usa las propias del IFB si las hay y, si no, las de la franja del evento. Puede cambiarlas en memoria y guardarlas con `POST /api/ifb/config` (sala y key; si falla la red devuelve «no ok»). Al arrancar se cargan de la config (`ifbRoom`, `ifbApiKey`). El servidor de destino siempre es el mismo del tally (no hay una URL propia del IFB). (bridge-ui.html L749-L751, L758-L786, L836-L839; bridge.js L2165-L2181) **Revisión 2.0 (17 dic 2026): Cambia.** D-11: el IFB usa la sala y la clave del evento; Guardar copia también ifbRoom e ifbApiKey. No hay credenciales propias del IFB. (core/engine.go:776; TestIFBUsesTheEvent)
- [ ] **IFBU-03** Scripts del IFB, servidos por la propia app (nada de CDN durante un show): SDK de LiveKit fijo 2.15.0 (`/vendor/livekit-client/livekit-client.umd.js`), `/ifb-return.js` y `/ifb-cue.js`; este último arranca la escucha del Cue del Director apenas carga. (bridge-ui.html L1661-L1669) **Revisión 2.0 (17 dic 2026): No aplica.** Lo reemplaza el SDK de LiveKit para Swift (versión fija) dentro de la app: sin scripts ni CDN. (mac/Sources/TallyBridge/IFBController.swift)
- [ ] **IFBU-04** Textos de la tarjeta IFB, en el diccionario de esta página (51 claves, todas usadas por `ifb-return.js` o `ifb-cue.js`; textos exactos en el Anexo D, filas `ifbReturn*` e `ifbCue*`): encabezado («RUTA DE AUDIO PARA TALENT», «IFB PARA TALENT», nota); entrada («ENTRADA DE PROGRAMA», «ACTUALIZAR ENTRADAS», «Entrada de audio {n}», «Entrada de audio seleccionada»); medidores («AUDIO DE PROGRAMA», «CUE RX»); botones («INICIAR RUTA IFB», «PREPARANDO RUTA…», «DETENER RUTA», «ACTUALIZAR TALENT», «ACTUALIZANDO…»); estados de la ruta (lista, validando, conectando, abriendo entrada, activa para Talent autorizado, destinatarios actualizados o no, detenida, detenida al desconectar TallyBridge); estados del Cue (listo, conectando, director conectando, esperando audio, «DIRECTOR HABLANDO · AUDIO DE PROGRAMA ATENUADO», cue recibido sin ruta, no disponible, configurar evento, módulo no disponible, desconectado); errores (sin entradas, permiso denegado, entrada no disponible, no se pudo iniciar, respuesta inválida, no se pudo autorizar, módulo no disponible, conexión perdida, versión sin entradas, no se pudieron leer las entradas, faltan sala o key). (bridge-ui.html L506-L562) **Revisión 2.0 (17 dic 2026): Cambia.** Textos nuevos ui.ifb* e ifbErr* en español e inglés. Las 51 claves de la 1.5 siguen en el catálogo, pero la 2.0 no las usa. (core/i18n/catalogo.json)
- [ ] **IFBU-05** Aspecto de la tarjeta (los estilos viven en esta página): rótulo azul, título, chip de estado (gris; verde activo; rojo error); línea del Cue con etiqueta, estado azul y medidor con degradé azul a celeste; configuración en 2 columnas; selector de entrada con «ACTUALIZAR ENTRADAS» como enlace; medidor de programa de 8 px con degradé verde a amarillo (se mueve cada 80 ms) y su valor; botones INICIAR (azul, ancho), DETENER (gris, rojo al pasar) y ACTUALIZAR TALENT (borde azul); línea de estado (amarillo conectando, verde activo, rojo error). Bajo 900 px botones en 2 columnas con INICIAR a todo el ancho; bajo 700 px todo en una columna. (bridge-ui.html L256-L296, L320-L333, L349-L354) **Revisión 2.0 (17 dic 2026): Cambia.** Aspecto del diseño aprobado: bloque de estado sólido (PUBLICANDO, RECONECTANDO), medidores en dBFS y franjas naranjas. Sin diseños angostos. (mac/Sources/TallyBridge/IFBColumn.swift:78)
- [x] **IFBU-06** Desconectar el switcher no corta el IFB y la tarjeta sigue al volver a la pantalla de configurar: tally e IFB son rutas independientes. (bridge-ui.html L964-L967, L1573-L1577) **Revisión 2.0 (17 dic 2026): Hecha y probada.** El IFB vive en IFBController, aparte del motor del tally: desconectar el switcher no lo toca. (mac/Sources/TallyBridge/IFBController.swift; HISTORIAL.md sesión 51 (IFB de punta a punta con LiveKit local y prueba real de Javier) (IFB publicando sin switcher))
- [x] **IFBU-07** Prueba de captura aislada (diagnóstico, no producto): con `?ifb-spike=1` en la dirección, `spike/ifb-capture-spike.js` toma el área principal (elige entrada, mide el nivel, iniciar y detener) y la página deja de atender `status`, `scenes` y `tally`. Electron nunca la abre con ese parámetro; el archivo se empaqueta y se carga en cada arranque, pero queda quieto. No hace falta en la 2.0. (bridge-ui.html L188-L205, L796-L799, L878, L885, L1670) **Revisión 2.0 (17 dic 2026): No aplica.** La prueba aislada no se porta (SPK-01): el medidor de programa de la columna IFB la cubre. **Aprobado por Javier (18 dic 2026)** (SPK-01).

## 6. Registro de actividad (LOGU)

- [ ] **LOGU-01** Barra de registro abajo (42 px): botón «LOG» (sin traducir), título «ACTIVITY LOG / LOG DE ACTIVIDAD» y botón «CLEAR / LIMPIAR». Cerrada no muestra entradas ni cuántas hay. (bridge-ui.html L49-L51, L298-L310, L382-L387, L499-L500) **Revisión 2.0 (17 dic 2026): Cambia.** Barra de actividad abajo con las 2 últimas líneas y «Registro ({n})»; también en el menú «Registro de actividad» (⇧⌘L). (mac/Sources/TallyBridge/MainView.swift:101)
- [ ] **LOGU-02** «LOG» abre y cierra un panel flotante abajo a la derecha (hasta 480 × 420 px, a 16 px de los bordes, con sombra), por encima de la pantalla. (bridge-ui.html L50-L51, L1650-L1654) **Revisión 2.0 (17 dic 2026): Cambia.** El registro completo abre en una hoja de 680 × 520, no en un panel flotante. (mac/Sources/TallyBridge/MainView.swift:157)
- [ ] **LOGU-03** Cada entrada: hora local HH:MM:SS, ícono (✓ éxito en verde, ✗ error en rojo con fondo, ! aviso en amarillo, · información en gris) y el texto (mono 10 px, se corta en cualquier carácter). Se agrega al final y el panel baja solo. Guarda hasta 200; las más viejas se descartan. (bridge-ui.html L303-L310, L1619-L1633) **Revisión 2.0 (17 dic 2026): Cambia.** Hora HH:mm:ss, ícono (✓ verde, ✗ rojo, ⚠ amarillo, · gris), texto seleccionable y baja solo. Guarda hasta 500 líneas (la 1.5, 200). (mac/Sources/TallyBridge/MainView.swift:130)
- [x] **LOGU-04** Mensajes del motor con clave (evento SSE `log` con `key` y `params`): el texto se arma en la UI en el idioma actual y se rearma al cambiar de idioma; los que llegan sin clave quedan con su texto (en español: líneas «TALLY cam1 PROGRAM → ✓ OK», «Sesión anterior disponible…», etc.). Claves que manda el motor (19): conectando a {name} en {target}, conectado, desconectado, desconexión manual, sin sala, sin respuesta por {secs} s y reconectando, API key inválida, auto-mapeo, probando, prueba OK, prueba fallida, buscando, búsqueda con {n} en {nets}, Red local bloqueada, modo de entradas de la Osee ({mode}: «4 physical ports / 4 puertos físicos», «8 physical ports (1) / 8 puertos físicos (1)», (2), (3)), fuentes expuestas {n}: {list}, {n} escenas detectadas, lista de escenas actualizada ({n}), reconexión fallida: {error}. (bridge-ui.html L419-L445, L1603-L1617) **Revisión 2.0 (17 dic 2026): Hecha y probada.** logText() arma cada línea con su clave en el idioma elegido y la rearma al cambiar. Si falta un valor muestra el texto del motor. Las líneas sin clave («TALLY … → ✓ OK», errores de conexión) quedan en español. (mac/Sources/TallyBridge/Lang.swift:73; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados) (español e inglés))
- [ ] **LOGU-05** Avisos que escribe la propia UI: elegir switcher, falta sala, falta key (avisos), auto-detectar (éxito o aviso) y el error que trae cada `status` con error mientras no está conectando (Anexo C-08). (bridge-ui.html L874, L1501, L1532, L1538, L1600) **Revisión 2.0 (17 dic 2026): Cambia.** La UI ya no escribe «elige un switcher», «falta la sala» ni «falta la key» (Guardar queda deshabilitado). Escribe Detectar por nombre (éxito o aviso), «TallyBridge {v} abierto.» y los del IFB. El error de cada status ya no se repite (C-08). (mac/Sources/TallyBridge/Bridge.swift:324)
- [ ] **LOGU-06** LIMPIAR borra lo que se ve (Anexo C-07: vuelve al cambiar de idioma). (bridge-ui.html L1645-L1648) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** «Limpiar» vacía la memoria del registro, así que no vuelve al cambiar de idioma (C-07 corregido). (mac/Sources/TallyBridge/MainView.swift:151)
- [ ] **LOGU-07** Mensaje inicial «TallyBridge {v} started. Configure connection to begin. / TallyBridge {v} iniciado. Configura la conexión para comenzar.» con hora «--:--:--». **Posible bug**: se borra al arrancar y nunca se ve (Anexo C-06). (bridge-ui.html L389-L392, L501, L716-L720) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Línea «TallyBridge {v} abierto.» (ui.started) al abrir; ya no se borra (C-06 corregido). (mac/Sources/TallyBridge/Bridge.swift)

## 7. Idiomas (I18N)

- [x] **I18N-01** Dos idiomas, inglés y español. Al abrir: el guardado (PREF-01); si no hay, el del sistema (si empieza con «es», español; si no, inglés). (bridge-ui.html L401-L406) **Revisión 2.0 (17 dic 2026): Hecha y probada.** tb-lang en UserDefaults; si no hay, el idioma del sistema (es* → español, si no inglés). (mac/Sources/TallyBridge/Lang.swift; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [x] **I18N-02** Cambiar de idioma: alterna, lo guarda, cambia el idioma del documento y repinta todo en el idioma nuevo: formulario (guardando lo tipeado), pantalla de operación, tabla de mapeo, registro completo y chip de estado. Antes el cambio parecía roto porque solo cambiaba el registro. (bridge-ui.html L683-L690, L710-L734) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Cambio en vivo desde el menú o Ajustes: la ventana se redibuja entera y el registro se rearma. Los menús del sistema cambian al volver a abrir la app (AppleLanguages). (mac/Sources/TallyBridge/App.swift:34; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [ ] **I18N-03** Diccionario: objeto `_i` en bridge-ui.html L408-L678, **254 claves**, cada una con `en` y `es`. Uso: 160 desde esta página (más las 4 `oseeMode0`-`oseeMode3`, que se arman con un número), 51 desde los módulos IFB, 19 que manda el motor como clave del registro; **20 sin uso** (Anexo C-15). Tabla completa con los textos exactos en el **Anexo D**. Los textos de las guías llevan negritas, código y saltos (en la 2.0, texto con formato). (bridge-ui.html L408-L678) **Revisión 2.0 (17 dic 2026): Cambia.** Un solo catálogo (435 claves, es y en) compartido por el motor y las apps. Trae las 254 claves de la 1.5 (pasadas a tuteo), 38 del motor y 143 ui.*. Las guías usan markdown para negritas y código. (core/i18n/catalogo.json)
- [x] **I18N-04** Claves con variables (21), reemplazadas por nombre (`{name}`) en la UI; una variable que no llega queda escrita tal cual: `logConnecting` «Connecting to {name} at {target}… / Conectando a {name} en {target}…»; `logConnected` «Connected to {name} / Conectado a {name}»; `logDisconnected` «{name} disconnected / {name} desconectado»; `logNoAnswer` «{name}: no answer for {secs}s — reconnecting / {name}: sin respuesta por {secs}s — reconectando»; `logAutoMapped` «Auto-mapped {n} sources → cameras / Auto-mapeadas {n} fuentes → cámaras»; `logProbing` «Testing {name} at {target}… / Probando {name} en {target}…»; `logProbeOk` «Test OK: {name} responds / Prueba OK: {name} responde»; `logProbeFail` «Test failed: {error} / Prueba fallida: {error}»; `logDiscovered` «Search: {n} found on {nets} / Búsqueda: {n} en {nets}»; `logInputMode` «Osee: input assignment = {mode} / Osee: asignación de entradas = {mode}» ({mode} sale de `oseeMode` + el número {n}); `logSources` «Switcher exposes {n} sources: {list} / El switcher expone {n} fuentes: {list}»; `logScenes` «{n} scenes detected / {n} escenas detectadas»; `logScenesUpdated` «Scene list updated ({n}) / Lista de escenas actualizada ({n})»; `logReconnectFail` «Reconnect failed: {error} / Reconexión fallida: {error}»; `probeOkSources` «responds · {n} sources / responde · {n} fuentes»; `discNone` «No switcher found on {nets}. / No se encontró ningún switcher en {nets}.»; `discNoneBrand` «No {name} found on {nets}. / No se encontró ningún {name} en {nets}.»; `discOtherNetTip` «Its IP is outside {nets}: change it so it is on this network. / Su IP está fuera de {nets}: cambiásela para que quede en esta red.»; `initMsg` «TallyBridge {v} started. … / TallyBridge {v} iniciado. …»; `ifbReturnInputNumber` «Audio input {n} / Entrada de audio {n}»; `obsAutoMsg` «Auto-detected %d scenes / Auto-detectadas %d escenas» (esta usa `%d`). (bridge-ui.html L421-L445, L451, L458-L463, L501, L543, L576, L1606-L1614) **Revisión 2.0 (17 dic 2026): Hecha y probada.** t() reemplaza {nombre}; logText usa el texto del motor si queda una variable sin llenar (la 1.5 dejaba «{name}» escrito). (mac/Sources/TallyBridge/Lang.swift:55; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [ ] **I18N-05** La función de traducción se comparte con los módulos IFB (`window.TallyBridgeText`). Si falta una clave devuelve la clave misma (Anexo C-16). (bridge-ui.html L680-L681) **Revisión 2.0 (17 dic 2026): Cambia.** Si falta en inglés usa el español; si falta del todo devuelve la clave (un modo de Osee desconocido se vería «oseeMode4», C-16). (mac/Sources/TallyBridge/Lang.swift:47)
- [x] **I18N-06** Textos que hoy no cambian con el idioma (en la 2.0 deben ir en los dos): «EVENTO TALLYCOMM», «LISTO PARA CONECTAR», «CONFIGURACIÓN», «ACTIVO», «IFB PARA TALENT», «AUDIO DE PROGRAMA + CUE» (en español); «PROGRAM», «PREVIEW», «LOG», «OK», «ERROR», «SOFTWARE», los subtítulos de las marcas, «CAM n», «PGM», «PVW» (en inglés); los errores y registros del motor sin clave (español); toda la cáscara de Electron: carga, bandeja, aviso de versión, error de arranque (español, ELE-03, ELE-04, ELE-12, ELE-14); las descripciones de permisos del `Info.plist` (inglés, PKG-03). (bridge-ui.html L936, L945, L958, L1364, L1367, L1370, L1376, L384; electron-main.js L124-L126, L271-L284, L338, L351) **Revisión 2.0 (17 dic 2026): Parcial.** Ahora en los dos idiomas: encabezados, menú de la barra e Info.plist. Siguen fijos «TALLY», «IFB TALENT», «PREVIEW» y «CAM n». Siguen en español también en inglés los errores y líneas del motor sin clave: «Prueba en curso», «Timeout al conectar a ATEM (10s)», «OBS requiere contraseña», «LivePanel password está habilitado…», «API Key inválida», «URL del servidor inválida», «TALLY … → ✓ OK» y «busy». (core/engine.go) **Ronda del 17 dic 2026 (tarde): Hecha y probada.** Los errores y líneas del motor tienen clave (60 nuevas) y la app traduce también los textos con datos («Timeout al conectar a ATEM (10s)» → «Timed out connecting to ATEM (10s)»). «TALLY», «IFB TALENT», «PREVIEW» y «CAM n» quedan iguales a propósito: términos de broadcast (CLAUDE.md §16). textos_test.go falla si una línea nueva no tiene clave. Visto en inglés en la prueba local.
- [x] **I18N-07** Los términos de broadcast no se traducen: PGM, PVW, IFB, Cue, Talent, API KEY, switcher, Program-Minus (igual que en los paneles de TallyComm, CLAUDE.md §16). (bridge-ui.html L408-L678) **Revisión 2.0 (17 dic 2026): Hecha y probada.** PGM, PVW, IFB, Cue, Talent, switcher y PREVIEW quedan sin traducir. (core/i18n/catalogo.json; revisión del catálogo)

## 8. Preferencias y datos guardados (PREF)

- [ ] **PREF-01** `tb-lang` en el localStorage de la página (origen http://127.0.0.1:4000): «en» o «es». Es la única preferencia de la página. El navegador que abre «Abrir en Browser» guarda la suya aparte. (bridge-ui.html L403, L685) **Revisión 2.0 (17 dic 2026): Cambia.** tb-lang en UserDefaults de la app. No hay un navegador con su propia preferencia. (mac/Sources/TallyBridge/Lang.swift)
- [x] **PREF-02** Config del switcher y del evento, en el archivo del motor (PKG-09): marca de la última conexión, IP/puerto/entradas de cada marca, URL, sala y API key. La UI la lee en el primer `status` y la escribe al conectar con éxito (el motor la guarda). (bridge-ui.html L811-L852, L1562-L1566; bridge.js L84-L117, L2124-L2125) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Mismo archivo y mismas claves que la 1.5. El motor lo lee al abrir y lo guarda al conectar bien y al guardar el evento. (core/config.go:199; TestOseeSavesConfig; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados) (TALLYBRIDGE_CONFIG))
- [x] **PREF-03** Contraseña de OBS: solo en memoria (de la página y del motor); en el archivo va siempre vacía. Hay que volver a escribirla al abrir la app. (bridge-ui.html L699, L1195; bridge.js L114) **Revisión 2.0 (17 dic 2026): Hecha y probada.** La contraseña de OBS vive solo en memoria (app y motor); el archivo la lleva vacía. (core/config.go; TestOseeSavesConfig; TestObsPassword)
- [x] **PREF-04** Mapeo fuente → cámara en el archivo (`mapping`), un solo mapa por nombre de fuente para todas las marcas (Anexo C-25). (bridge-ui.html L1579-L1586; bridge.js L103, L2155-L2163) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Un solo mapa por nombre de fuente para todas las marcas, como la 1.5 (C-25 sin corregir). (core/engine.go:790; TestCallMappingValidates)
- [x] **PREF-05** Historial de IPs que conectaron bien, por marca, hasta 6 (`history`), para las sugerencias del campo de IP (SWU-16). (bridge-ui.html L853, L1159-L1165; bridge.js L1674-L1685) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Historial por marca de las IP que conectaron bien, hasta 6. (core/config.go; TestOseeSavesConfig)
- [ ] **PREF-06** Credenciales propias del IFB (`ifbRoom`, `ifbApiKey`) separadas de las del tally; conectar el switcher ya no las borra. (bridge-ui.html L749-L751, L836-L839; bridge.js L2094-L2097) **Revisión 2.0 (17 dic 2026): Cambia.** D-11: ifbRoom e ifbApiKey se escriben iguales a la sala y la clave del evento, para que la 1.5 use la misma sala si se vuelve a abrir. (core/engine.go:776; TestIFBUsesTheEvent)
- [ ] **PREF-07** Tamaño y posición de la ventana en `window-state.json` (ELE-07). Nada de lo guardado hace que la app se conecte sola al abrir: la última sesión se ofrece (SWU-22). (electron-main.js L17, L146-L181; bridge.js L2410-L2415) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Tamaño y posición los guarda SwiftUI solo, sin código propio; no consta prueba. Nada conecta solo al abrir (engine.go:79; la última sesión se ofrece con un clic). (mac/Sources/TallyBridge/App.swift:21)

## 9. Electron: ventana, bandeja, ciclo de vida y versión (ELE)

- [ ] **ELE-01** Una sola instancia: si ya hay una abierta, la segunda se cierra al momento y la primera vuelve al frente (se restaura si estaba minimizada). (electron-main.js L9-L11, L362-L365) **Revisión 2.0 (17 dic 2026): No aplica.** macOS abre una sola copia de la app; abrirla de nuevo la activa.
- [ ] **ELE-02** Arranque en orden: ventana de carga → servidor local (`bridge.js` dentro del proceso principal, puerto 4000 forzado) → espera a que `GET /api/status` conteste 200 (primer intento a los 300 ms, después cada 150 ms, hasta 40 intentos, unos 6,3 s; si no, error «Servidor no respondió») → permiso de micrófono → cierra la carga → bandeja → ventana principal. (electron-main.js L42-L66, L302-L348) **Revisión 2.0 (17 dic 2026): No aplica.** Sin servidor local ni ventana de carga: el motor se abre dentro del proceso (tb_open). (core/capi/main.go:37)
- [ ] **ELE-03** Ventana de carga: 340 × 200, sin marco, transparente, centrada, fija; fondo #0d0d0d, borde #333, esquinas de 8 px; punto rojo de 12 px que late cada 1 s, «TALLY» + «BRIDGE» en rojo (22 px, 900) e «INICIANDO…» (solo español). Aparece cuando está pintada. (electron-main.js L303-L341) **Revisión 2.0 (17 dic 2026): No aplica.** Sin ventana de carga.
- [ ] **ELE-04** Si el servidor no arranca: cierra la carga, muestra el error nativo con título «TallyBridge — Error» y «No se pudo iniciar el servidor:» + salto + el mensaje, y sale. (electron-main.js L349-L353) **Revisión 2.0 (17 dic 2026): No aplica.** Sin servidor que pueda fallar al arrancar. Bug menor: la app no mira el resultado de tb_open; si la config no se puede leer solo queda la línea logConfigLoadFail en el registro. (core/capi/main.go:37)
- [ ] **ELE-05** Permiso de micrófono en macOS antes de abrir la ventana: si nunca se preguntó, lo pide (así la lista de entradas del IFB aparece en el primer uso); si ya se dio o negó, no pregunta; los errores se ignoran (la tarjeta IFB los muestra al reintentar). En Windows no hace nada. (electron-main.js L25-L40, L345) **Revisión 2.0 (17 dic 2026): Cambia.** El micrófono se pide recién al elegir una entrada del IFB, no al abrir (C-20 corregido). (mac/Sources/TallyBridge/AudioCapture.swift:67)
- [ ] **ELE-06** Ventana principal: por defecto 1280 × 860, sin pasar del área útil de la pantalla principal menos 40 px; mínimo 800 × 600; fondo #0d0d0d; barra de título normal del sistema; título «TallyBridge»; ícono `icon.png` (Windows y Linux); se muestra recién pintada; carga http://127.0.0.1:4000. Contenido aislado (sin Node, aislamiento de contexto, sandbox). (electron-main.js L183-L200, L225-L230) **Revisión 2.0 (17 dic 2026): Cambia.** Ventana 1200 × 760 por defecto, mínimo 980 × 640, fondo oscuro, título «TallyBridge». Sin servidor web ni contenido aislado. Ícono de Windows: pendiente para la app de Windows. (mac/Sources/TallyBridge/App.swift:21)
- [ ] **ELE-07** Recuerda tamaño y posición entre aperturas: guarda en `window-state.json` (carpeta de datos de la app) al mover o redimensionar (espera 400 ms) y al cerrar; no guarda si está minimizada y guarda el tamaño normal (no recuerda si estaba maximizada). Al abrir, limita el tamaño entre 800 y el ancho de la pantalla, y entre 600 y su alto; repone la posición solo si cae en alguna pantalla conectada (para no abrir fuera de la vista al desconectar un monitor). (electron-main.js L146-L181, L232-L237) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Sin código propio: SwiftUI restaura tamaño y posición. Falta probar que los recuerde y que no abra fuera de la pantalla al desconectar un monitor. (mac/Sources/TallyBridge/App.swift:21)
- [ ] **ELE-08** Permisos del contenido: solo se concede captura de **audio** a la propia página local (http://127.0.0.1:4000); video, cualquier otro permiso y cualquier otro origen se niegan, tanto al consultar como al pedir. **Parche web** en el mecanismo; la regla (el micrófono solo para el IFB) vale para la 2.0. (electron-main.js L202-L223) **Revisión 2.0 (17 dic 2026): Cambia.** Única capacidad pedida: micrófono (audio-input), y solo lo usa el IFB. (mac/TallyBridge.entitlements)
- [ ] **ELE-09** Enlaces externos: todo `window.open` o navegación fuera de http://127.0.0.1:4000 se abre en el sistema (navegador o Ajustes) y la ventana no navega. Así funciona «ABRIR AJUSTES» de Red local (SWU-21). (electron-main.js L239-L250) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** «Abrir Ajustes» abre Red local con NSWorkspace (misma URL de Ajustes). (mac/Sources/TallyBridge/Bridge.swift)
- [ ] **ELE-10** Cerrar la ventana en Mac la oculta: la app sigue con tally, IFB y bandeja. En Windows y Linux, cerrar la última ventana sale de la app (y apaga el tally, ELE-13). (electron-main.js L252-L260, L367-L370) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Cerrar la ventana no sale de la app: tally e IFB siguen y queda la barra de menú. Sin prueba registrada. En Windows, cerrar = salir: pendiente para la app de Windows. (mac/Sources/TallyBridge/App.swift:69) **Windows (18 dic 2026): Probada.** Cerrar oculta la ventana en la bandeja, como en la Mac, y la primera vez avisa; se sale desde el menú del ícono ([INVENTARIO-WINDOWS.md](INVENTARIO-WINDOWS.md)).
- [ ] **ELE-11** Dock en Mac: clic en el ícono muestra y enfoca la ventana, o la crea. (electron-main.js L356-L360) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** No hay código para el clic en el Dock: depende de que SwiftUI vuelva a abrir la ventana «main». Probarlo. (mac/Sources/TallyBridge/App.swift)
- [ ] **ELE-12** Bandeja o barra de menú: ícono rojo de 16 px (PNG en base64, roto: Anexo C-17), ayuda «TallyBridge». Menú: «Abrir TallyBridge» (muestra y enfoca, o crea), separador, «Abrir en Browser» (abre http://127.0.0.1:4000 en el navegador por defecto), separador, «Salir». Clic en el ícono: enfoca si se ve, muestra si está oculta, crea si no existe. Solo español. (electron-main.js L68-L79, L263-L299) **Revisión 2.0 (17 dic 2026): Cambia.** Barra de menú (MenuBarExtra) con indicador de color, sala, tira de cámaras, IFB, Abrir TallyBridge, Detener IFB, Desconectar, Ajustes y Salir. Sin «Abrir en Browser» (C-21) y sin el PNG roto (C-17). (mac/Sources/TallyBridge/MenuBar.swift)
- [x] **ELE-13** Salir apaga el tally: al salir por cualquier vía (Salir de la bandeja, Cmd+Q, Dock, cerrar en Windows) se frena la salida una vez, el motor manda «clear» a TallyComm de las cámaras que encendió (espera hasta 2 s) y recién después sale; así ningún teléfono queda en rojo sin nadie switcheando. Además, el motor hace lo mismo ante SIGINT/SIGTERM. (electron-main.js L372-L383; bridge.js L2424-L2438) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Salir por cualquier vía detiene el IFB (2 s como máximo) y el motor manda clear con hasta 2 s antes de cerrar; SIGTERM sigue el mismo camino. (mac/Sources/TallyBridge/App.swift:75; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados) (salir apaga el tally); HISTORIAL.md sesión 51 (IFB de punta a punta con LiveKit local y prueba real de Javier) (⌘Q con el IFB, 0,2 s)) **Ronda del 17 dic 2026 (tarde): Hecha y probada.** Salir ya no se traba: ver IFB-38 en la parte C (hoja abierta y SIGTERM con el IFB al aire). «Salir» del menú de la barra usa la misma vía.
- [ ] **ELE-14** Aviso de versión nueva (no se actualiza sola, a propósito: no puede reiniciarse en medio de un show). Una vez por apertura, solo en la app empaquetada, al mostrarse la ventana: pide a GitHub la última versión publicada de `noctavoxfilms/tallybridge` (timeout 6 s); compara con la propia (tres números, ignora la «v»); si hay una más nueva y **hay un switcher conectado**, espera y vuelve a mirar cada 60 s hasta que no lo haya; entonces muestra un diálogo nativo informativo: «Hay una versión nueva: {versión}», detalle «Tenés la v{actual}. Podés seguir usando esta y actualizar cuando te quede cómodo.», botones «Ir a la descarga» (abre https://tallycomm.com/bridge, que da el archivo correcto para la Mac) y «Después». Sin red, GitHub caído o cualquier error: silencio. Solo español. (electron-main.js L81-L144, L227-L230) **Revisión 2.0 (17 dic 2026): Falta.** No hay aviso de versión nueva ni Sparkle (conocido). **Ronda del 18 dic 2026:** **Cambia; hecha, sin probar una actualización real.** Sparkle 2.10 con llave propia (cuenta `tallybridge` del llavero, guardada en el disco cifrado de llaves). Busca cada 4 h y con «Buscar actualizaciones…» (menú de la app y Ajustes), pero nunca instala sola (`SUAllowsAutomaticUpdates` en falso): siempre pregunta. No busca en segundo plano con un switcher conectado o el IFB encendido. Antes de reiniciar para instalar, cierra las hojas y apaga el motor (manda el clear). Falta publicar el appcast (`tallycomm.com/updates/tallybridge/appcast.xml`) y probar una actualización de verdad. (mac/Sources/TallyBridge/Updates.swift)
- [ ] **ELE-15** Menú de la app: no se define uno propio; queda el de Electron (en Mac, TallyBridge / Archivo / Edición / Visualización / Ventana / Ayuda; en Windows, barra de menú dentro de la ventana). De ahí salen: Acerca de, Salir (Cmd+Q), cerrar (Cmd+W, que oculta), copiar, pegar, cortar, deshacer y seleccionar todo en los campos (la API key se pega así), recargar, zoom, pantalla completa y herramientas de desarrollador. La 2.0 debe tener al menos Acerca de, Salir, cerrar ventana y edición de texto. (electron-main.js, todo el archivo: no hay `Menu.setApplicationMenu`) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Menús por defecto de SwiftUI: Acerca de, Salir, cerrar ventana y Edición (copiar y pegar en los campos); además Evento… e Idioma. Sin herramientas de desarrollador. (mac/Sources/TallyBridge/App.swift)

## 10. Búsqueda de switchers en la red (DSC)

- [x] **DSC-01** Recuadro «SWITCHERS ON THE NETWORK / SWITCHERS EN LA RED» en el panel Tally (al configurar), con botón «SEARCH / BUSCAR» («SEARCHING… / BUSCANDO…» y deshabilitado mientras busca); al terminar, a la derecha, las redes recorridas y el tiempo (p. ej. «192.168.0.0/24 · 6.9 s»). Manual: nunca busca sola al abrir (sí tras un fallo, SWU-20). Una búsqueda a la vez: el motor contesta `busy` a una segunda. (bridge-ui.html L168-L182, L454-L456, L1064-L1105; bridge.js L2345-L2365) **Revisión 2.0 (17 dic 2026): Hecha y probada.** «Switchers en esta red» con Buscar, «Buscando…» y Buscar de nuevo; manual. Al terminar muestra redes y tiempo (solo si encontró algo). Bug: si el motor contesta busy (búsqueda durante un PROBAR) se ve «busy» sin traducir (C-03). (mac/Sources/TallyBridge/TallyColumn.swift:240; HISTORIAL.md sesión 51 (Osee real 17 dic): BUSCAR encontró la Osee en 7,2 s)
- [ ] **DSC-02** Resultados, una fila por equipo: logo, nombre (lo que el equipo dice: nombre de la Osee, «vMix 27…», «OBS · WebSocket 5.x», nombre Bonjour del ATEM, producto del TriCaster; si no, la marca), IP y etiquetas: «this computer / esta computadora» (127.0.0.1), «password / contraseña» (OBS o TriCaster que piden clave), «other network / otra red» en amarillo con la explicación `discOtherNetTip` al pasar el mouse. Botón «USE / USAR», deshabilitado si es de otra red. Orden: Osee, ATEM, vMix, OBS, Roland, TriCaster, RGBlink, AVMatrix, y por IP. (bridge-ui.html L457-L463, L1075-L1083; discover.js L367-L372) **Revisión 2.0 (17 dic 2026): Parcial.** Fila con logo, nombre, dirección y etiquetas «esta computadora», «contraseña», «otra red»; Conectar deshabilitado si es de otra red; orden del motor. Bug: la explicación de «otra red» sale con «{nets}» sin reemplazar (falta pasar nets a discOtherNetTip). (mac/Sources/TallyBridge/TallyColumn.swift:286; TestDiscoverFinish; HISTORIAL.md sesión 51 (Osee real 17 dic)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** Corregido «{nets}»: discOtherNetTip recibe las redes. Sin prueba con un equipo de otra red.
- [ ] **DSC-03** Sin resultados: «No switcher found on {nets}. / No se encontró ningún switcher en {nets}.»; si fue la búsqueda de una sola marca, «No {name} found on {nets}. / No se encontró ningún {name} en {nets}.» («—» si no hubo redes). Bloqueo de Red local: la ayuda con ABRIR AJUSTES (SWU-21). Error: su texto. Si el puerto UDP 19522 estaba ocupado: «AVMatrix was not searched: another program is using UDP port 19522. / No se buscó AVMatrix: otro programa usa el puerto UDP 19522.» (bridge-ui.html L458-L459, L464, L1069-L1084) **Revisión 2.0 (17 dic 2026): Parcial.** «No se encontró ningún switcher en {nets}» y la versión de una marca, franja de Red local y el error. Bug: el aviso del puerto 19522 ocupado solo se ve si la búsqueda encontró algo; con cero resultados se pierde. (mac/Sources/TallyBridge/TallyColumn.swift:252; TestDiscoverAvmatrixPortBusy (motor)) **Ronda del 17 dic 2026 (tarde): Hecha, sin prueba.** El aviso del puerto 19522 ocupado se ve también con cero resultados.
- [ ] **DSC-04** USAR: copia la IP (y el puerto en OBS, vMix, Roland, TriCaster y RGBlink) a la marca, la elige, borra la prueba anterior y corre PROBAR solo. Conectar sigue siendo un clic del operador. No completa la contraseña de OBS. (bridge-ui.html L1116-L1127) **Revisión 2.0 (17 dic 2026): Cambia.** Conectar desde la búsqueda conecta directo, sin PROBAR antes. Si hace falta contraseña o número de entradas, abre la hoja de la marca con la dirección y el puerto. Sigue siendo un clic del operador. (mac/Sources/TallyBridge/TallyColumn.swift:305) **Ronda del 17 dic 2026 (tarde): Cambia, aprobado.** Javier (17 dic 2026): conectar directo desde la búsqueda, igual que SWU-01.
- [x] **DSC-05** Qué recorre: cada interfaz IPv4 no interna con IP privada (10/8, 172.16/12, 192.168/16); una máscara mayor que /24 se achica a /24 (máximo 254 direcciones por interfaz); cada red una vez; sin las IP propias. Además 127.0.0.1, solo para OBS y vMix. No recorre 169.254 ni redes públicas (Anexo C-33). (discover.js L30-L60, L330-L336) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Interfaces con IP privada, máscara a lo sumo /24 (una /25 o más chica se respeta), cada red una vez, sin las IP propias; 127.0.0.1 solo para OBS y vMix. Sin 169.254 ni redes públicas (C-29). (core/discover.go:474; TestDiscoverNetworksFrom; TestDiscoverEmptyHostsSkipsThisComputer)
- [x] **DSC-06** Marcas por TCP (Osee, vMix, OBS, Roland, TriCaster): 30 equipos a la vez, hasta 5 conexiones por equipo; 800 ms para conectar y 1200 ms para la respuesta después de conectar; corta al reconocer la respuesta o al pasar 64 KB. (discover.js L25-L28, L67-L89, L316-L328) **Revisión 2.0 (17 dic 2026): Hecha y probada.** TCP: 30 equipos a la vez, 800 ms para conectar y 1200 ms para la respuesta, corta al reconocer la respuesta o a los 64 KB. Los tiempos y el tope de 30 no tienen prueba propia. (core/discover.go:113; TestDiscoverFindsEachBrand; TestDiscoverHTTPWithoutEnd)
- [x] **DSC-07** Osee GoStream: TCP 19010; manda una trama GSP (EB A6 00, largo en 2 bytes little-endian = JSON + 2, JSON `{"id":"deviceName","type":"get"}`, CRC16-Modbus little-endian); lee tramas EB A6 (sin verificar el CRC): si llega `deviceName` con valor, ese es el nombre; si hubo alguna trama válida pero no el nombre, «GoStream». (discover.js L108-L141, L319-L320) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Osee por TCP 19010 con la trama GSP de deviceName; el CRC de la respuesta sigue sin verificarse (C-34). (core/discover.go; TestDiscoverReadOsee; TestDiscoverFindsEachBrand; HISTORIAL.md sesión 51 (Osee real 17 dic))
- [x] **DSC-08** vMix: TCP 8099; manda «VERSION» + CR LF y reconoce «VERSION OK <versión>» → «vMix <versión>», con el puerto. (discover.js L143-L147, L321-L322) **Revisión 2.0 (17 dic 2026): Hecha y probada.** vMix por TCP 8099 con VERSION. (core/discover.go; TestDiscoverReadObsAndVmix; TestDiscoverFindsEachBrand)
- [x] **DSC-09** OBS: TCP 4455; pedido HTTP de cambio a WebSocket (clave fija, subprotocolo `obswebsocket.json`); exige «HTTP/1.1 101» y el saludo con `obsWebSocketVersion` → «OBS · WebSocket <versión>»; si el saludo trae `authentication`, marca «contraseña». No completa la sesión. (discover.js L149-L160, L323-L324) **Revisión 2.0 (17 dic 2026): Hecha y probada.** OBS por WebSocket en 4455; marca contraseña si el saludo trae authentication. (core/discover.go; TestDiscoverReadObsAndVmix; TestDiscoverVariants)
- [x] **DSC-10** Roland Smart Tally: HTTP GET `/tally/1/status` al 80 (800 ms, `Connection: close`, lee hasta 8 KB); 200 con cuerpo onair, selected o unselected → «Roland Smart Tally», con el puerto. (discover.js L91-L106, L162-L169) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Roland por HTTP /tally/1/status. (core/discover.go; TestDiscoverFindsEachBrand)
- [x] **DSC-11** TriCaster: HTTP GET `/v1/version` al 80; 200 con `<version` o tricaster/newtek/vizrt en el cuerpo → nombre de `<product_name>` o «TriCaster»; 401 o 403 con `WWW-Authenticate` que nombre tricaster/newtek/vizrt/livepanel → «TriCaster» con contraseña. (discover.js L170-L178) **Revisión 2.0 (17 dic 2026): Hecha y probada.** TriCaster por HTTP /v1/version, con el caso de contraseña (401/403). (core/discover.go; TestDiscoverFindsEachBrand; TestDiscoverVariants)
- [x] **DSC-12** Marcas por UDP (ATEM, RGBlink, AVMatrix): un socket por marca; manda el saludo a todas las direcciones de a 32 cada 5 ms y espera 1,5 s después del último; junta las respuestas por IP de origen. (discover.js L183-L213) **Revisión 2.0 (17 dic 2026): Hecha y probada.** UDP: un socket por marca, de a 32 cada 5 ms y espera de 1,5 s tras el último. (core/discover.go:927; TestDiscoverFindsEachBrand)
- [x] **DSC-13** ATEM: UDP 9910 con el mismo saludo de 20 bytes que usa `atem-connection` (10 14 53 AB 00 00 00 00 00 3A 00 00 01 …); acepta respuesta desde el 9910 de 12 bytes o más → «ATEM». (discover.js L215-L217, L339-L341) **Revisión 2.0 (17 dic 2026): Hecha y probada.** ATEM por UDP 9910 con el saludo de 20 bytes. (core/discover.go; TestDiscoverFindsEachBrand)
- [x] **DSC-14** ATEM por Bonjour: pregunta mDNS PTR `_blackmagic._tcp.local` a 224.0.0.251:5353 desde un puerto propio (dos veces, a los 0 y 400 ms; cierra a los 2 s); lee los TXT y, si `class` contiene «atem» (`AtemSwitcher`), lo da por ATEM con el nombre del TXT `name`. Lo encuentra aunque tenga una IP de otra subred (el ATEM recién sacado de la caja con 192.168.10.240): sale como «otra red». (discover.js L237-L297, L342) **Revisión 2.0 (17 dic 2026): Hecha y probada.** ATEM por Bonjour (_blackmagic._tcp), con su nombre y marcado como otra red si corresponde. (core/discover.go:1022; TestDiscoverMDNS; TestDiscoverBonjourAndThisComputer)
- [x] **DSC-15** RGBlink: UDP 1000 con el texto `<T00006866010000CF>` (dirección 00, SN 00, comando 68, datos 66 01 00 00, suma módulo 256), el mismo que usa la conexión; acepta respuesta desde el 1000 de 4 bytes o más → «RGBlink mini», con el puerto. (discover.js L219-L224, L344-L347) **Revisión 2.0 (17 dic 2026): Hecha y probada.** RGBlink por UDP 1000 con el mismo comando que la conexión. (core/discover.go; TestDiscoverFindsEachBrand)
- [ ] **DSC-16** AVMatrix: manda `5A 0B 00 00 00 00 02 FE 01 <suma> DD` al UDP 19523 y escucha en el 19522 (puerto fijo, ahí contesta el equipo); acepta tramas que empiezan en 5A, terminan en DD y cuyo largo coincide → «AVMatrix». Si el 19522 está ocupado, nota `avmatrix-port-busy`. El motor saca AVMatrix de la búsqueda si hay una conexión AVMatrix activa (es la dueña del 19522). (discover.js L226-L235, L348-L355; bridge.js L2352-L2353) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** La trama y el puerto 19522 ocupado tienen prueba. Sacar AVMatrix de la búsqueda con una conexión AVMatrix activa está en el motor (engine.go, Discover) pero sin prueba. (core/discover.go:230; TestDiscoverFindsEachBrand; TestDiscoverAvmatrixPortBusy)
- [x] **DSC-17** Une y limpia: un equipo por marca + IP (el nombre de Bonjour gana sobre «ATEM»); marca «otra red» si la IP no está en las redes recorridas (salvo 127.0.0.1). (discover.js L359-L372) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Un equipo por marca e IP, el nombre de Bonjour gana, y otra red si la IP no está en las redes recorridas (salvo 127.0.0.1). (core/discover.go; TestDiscoverFinish)
- [x] **DSC-18** Detecta el bloqueo de Red local de macOS: cuenta los intentos TCP/HTTP y los rechazados con EHOSTUNREACH en menos de 200 ms; da `blocked` con 20 intentos o más y 80 % o más rechazados así (un equipo apagado no contesta o da EHOSTDOWN; el permiso negado falla al instante). (discover.js L13-L15, L62-L65, L377-L379) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Bloqueo de Red local: 20 intentos o más y 80 % o más rechazados con EHOSTUNREACH en menos de 200 ms. (core/discover.go; TestDiscoverBlockedRule; TestDiscoverBlockedByMacOS)
- [x] **DSC-19** Resultado: lista de equipos (marca, IP, puerto si aplica, nombre, contraseña, otra red), redes recorridas en CIDR, cantidad de direcciones, `blocked`, notas y milisegundos. Se puede pedir una sola marca. Para pruebas acepta direcciones, puertos y puerto de escucha de AVMatrix propios (sin Bonjour ni 127.0.0.1): en la 2.0, simuladores de las 8 marcas dentro del repo. (discover.js L305-L385) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Resultado con equipos, redes, cantidad, blocked, notas y ms; búsqueda de una marca; direcciones y puertos propios para las pruebas. (core/discover.go:143; TestDiscoverBrandsFilter; simuladores de las 8 marcas en los *_test.go)
- [x] **DSC-20** Solo lectura: manda los mismos saludos y consultas que la conexión y no cambia nada en ningún equipo (Anexo C-34). (discover.js L1-L15) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Solo lectura: los mismos saludos que la conexión. (core/discover.go; TestDiscoverIgnoresWhatIsNotASwitcher; HISTORIAL.md sesión 51 (Osee real 17 dic) (con el Switcher Bridge conectado a la vez))
- [ ] **DSC-21** Registro de la búsqueda (lo escribe el motor con clave): «Searching the network for switchers… / Buscando switchers en la red…», «Search: {n} found on {nets} / Búsqueda: {n} en {nets}» y, si está bloqueada, «macOS is not letting TallyBridge use the local network / macOS no deja que TallyBridge use la red local» como error. (bridge-ui.html L433-L435; bridge.js L2354-L2358) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** El motor escribe logDiscovering, logDiscovered y logLocalNetworkBlocked (como error) con su clave. (core/engine.go:1166)

## 11. Empaquetado y permisos (PKG)

- [ ] **PKG-01** Identidad a conservar: identificador `com.tallycomm.tallybridge` (el de la 2.0 en Mac debe ser el mismo para heredar los permisos de Red local y micrófono y no aparecer como otra app), nombre «TallyBridge», versión 1.5.15, «Copyright © 2025 Noctavox», autor Noctavox, descripción «TallyBridge — conecta tu switcher a TallyComm». (package.json L2-L6, L26-L28) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** com.tallycomm.tallybridge, «TallyBridge», «Copyright © 2025 Noctavox», versión 2.0.0 (version.env). No lleva la descripción «TallyBridge — conecta tu switcher a TallyComm». (mac/build.sh; HISTORIAL.md sesión 51 (IFB de punta a punta con LiveKit local y prueba real de Javier) (permiso de micrófono heredado))
- [ ] **PKG-02** Mac: categoría Video, ícono `icon.icns`, Hardened Runtime, notarizada con el equipo 8922S5NL5T, admite modo oscuro, un DMG por arquitectura (Intel y Apple Silicon), sistema mínimo 10.15 (lo pone Electron; visto en la app instalada). (package.json L45-L72) **Revisión 2.0 (17 dic 2026): Parcial.** Categoría video, icon.icns y modo oscuro. Faltan Hardened Runtime, firma Developer ID, notarización y DMG (conocido). Un solo .app universal; macOS 14 como mínimo (la 1.5 iba desde 10.15). (mac/build.sh)
- [ ] **PKG-03** Textos de permisos en el `Info.plist` (solo inglés, Anexo C-35): micrófono «TallyBridge uses the selected console audio input to send Program-Minus only to authorized on-camera talent.»; Red local «TallyBridge connects to your video switcher on the local network to read which cameras are on air, and can search the network to find it.»; servicios Bonjour `_blackmagic._tcp`. (package.json L55-L61) **Revisión 2.0 (17 dic 2026): Hecha, sin prueba.** Micrófono y Red local en inglés y español (InfoPlist.strings, C-35 corregido) y Bonjour _blackmagic._tcp. (mac/build.sh)
- [ ] **PKG-04** Entitlements: `allow-jit`, `allow-unsigned-executable-memory`, `disable-library-validation` (por Electron/V8 y módulos de npm sin firmar; una app Swift no los necesita), `network.client`, `network.server` y `device.audio-input` (micrófono con Hardened Runtime: este sí hace falta). (build/entitlements.mac.plist L1-L38) **Revisión 2.0 (17 dic 2026): Cambia.** Solo device.audio-input, que es el que hace falta con Hardened Runtime. Los de JIT y V8 no hacen falta en Swift y los de red son del sandbox (C-36). (mac/TallyBridge.entitlements)
- [ ] **PKG-05** DMG: título «Instala TallyBridge», ventana de 540 × 380, la app en (150, 185) y el acceso a Aplicaciones en (390, 185). (package.json L84-L103) **Revisión 2.0 (17 dic 2026): Falta.** No hay DMG (conocido: va con la firma y la notarización).
- [ ] **PKG-06** Windows: instalador NSIS para x64 y arm64, de un clic, por usuario (no para toda la máquina), que borra los datos de la app al desinstalar. Sin firma de código (pendiente en CLAUDE.md). (package.json L73-L83, L104-L108) **Revisión 2.0 (17 dic 2026): No aplica.** Windows: el instalador queda pendiente para la app de Windows.
- [ ] **PKG-07** Contenido de la app: `electron-main.js`, `bridge.js`, `discover.js`, `bridge-ui.html`, `ifb-return.js`, `ifb-cue.js`, `spike/ifb-capture-spike.js`, los 8 logos `assets/brand/*.png` (atem, avmatrix, obs, osee, rgblink, roland, tricaster, vmix) y `node_modules` (sin electron-builder ni caché). Se arma en `dist.noindex`, para que Spotlight no liste las copias armadas. (package.json L29-L44) **Revisión 2.0 (17 dic 2026): Cambia.** La app lleva el motor en Go, los 8 logos, las letras y el catálogo; se arma en dist.noindex. (mac/build.sh)
- [ ] **PKG-08** Dependencias: `atem-connection` ^3.9.0, `express` ^4.18.0, `livekit-client` 2.15.0 (fija), `ws` ^8.17.0; Electron ^29 (sin soporte) y electron-builder ^24. (package.json L15-L24) **Revisión 2.0 (17 dic 2026): Cambia.** Sin Electron ni npm: motor en Go (con protocolo ATEM propio en lugar de atem-connection) y SDK de LiveKit para Swift. (mac/Package.swift)
- [x] **PKG-09** Archivo de config que la 2.0 debe tomar en el primer arranque: Mac `~/.tallybridge/tallybridge-config.json`; Windows `%APPDATA%\.tallybridge\tallybridge-config.json` (usa APPDATA antes que HOME); en modo Node sin Electron, `~/tallybridge-config.json`. Permisos 0600. Contenido: `config` (`switcher`, `obsHost`, `obsPort`, `obsPassword` siempre vacía, `rgblinkHost`, `rgblinkPort`, `atemHost`, `vmixHost`, `vmixPort`, `oseeHost`, `rolandHost`, `rolandPort`, `rolandInputs`, `tricasterHost`, `tricasterPort`, `tricasterInputs`, `avmatrixHost`, `avmatrixInputs`, `tallyUrl`, `tallyRoom`, `tallyApiKey`, `ifbRoom`, `ifbApiKey`; un `ifbUrl` viejo se descarta), `mapping` (nombre de fuente → cámara) e `history` (marca → hasta 6 IP). Trae la API key del evento: no se sube ni se registra. (bridge.js L84-L117) **Revisión 2.0 (17 dic 2026): Hecha y probada.** Mac ~/.tallybridge/tallybridge-config.json con las mismas claves, 0600 y escritura atómica; TALLYBRIDGE_CONFIG para pruebas. La ruta de Windows (APPDATA) ya está en ConfigPath, sin probar: pendiente para la app de Windows. El modo Node no existe. (core/config.go; TestOseeSavesConfig; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- [ ] **PKG-10** Otros datos de la app, en la carpeta de datos de Electron (Mac `~/Library/Application Support/TallyBridge/`, Windows `%APPDATA%\TallyBridge\`): `window-state.json` y el localStorage con `tb-lang`. (electron-main.js L17; bridge-ui.html L403) **Revisión 2.0 (17 dic 2026): Cambia.** tb-lang en UserDefaults; la ventana la guarda macOS. Sin window-state.json. Windows: pendiente. (mac/Sources/TallyBridge/Lang.swift)
- [ ] **PKG-11** Servidor local fijo en 127.0.0.1:4000, no configurable; la ventana, la bandeja («Abrir en Browser») y el modo Node lo usan. Solo acepta pedidos de su propia dirección y página (sin CORS). (electron-main.js L14, L48, L225, L280; bridge.js L30-L48) **Revisión 2.0 (17 dic 2026): No aplica.** No hay servidor local: la app habla con el motor por la interfaz en C. (core/capi/main.go)
- [ ] **PKG-12** Comandos: `start` (solo el motor con Node; abre la UI en el navegador), `electron`, `dev`, `build:mac`, `build:win`, `build:all`. No hay configuración de publicación: no se arma canal de actualización, la app solo avisa (ELE-14). (package.json L7-L14; bridge.js L2399-L2407) **Revisión 2.0 (17 dic 2026): Cambia.** mac/build.sh arma la app. Sin canal de actualización ni aviso (Sparkle falta, conocido). (mac/build.sh)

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


## Revisión del 17 dic 2026: anexos

Resultado de comparar con el código de la 2.0 (rama `v2-nativa`, commit `c56b82d`) las filas de los anexos
(tiempos y números, posibles bugs y decisiones). Las filas del Anexo B no tienen ID: van numeradas por su orden en la tabla.

- **B-01** · Hecha y probada. Cámaras 1 a 8: MaxCam = 8; la tira y el menú muestran 1 a 8. (core/config.go; TestCallMappingValidates)
- **B-02** · Cambia. Registro 200: Guarda hasta 500 líneas. (mac/Sources/TallyBridge/Bridge.swift)
- **B-03** · Cambia. Destello 0,5 / 80 ms / 0,2 s: Opacidad 0,85 sobre la tira, 80 ms, vuelve en 0,2 s. (mac/Sources/TallyBridge/TallyColumn.swift:100)
- **B-04** · Cambia. Parpadeo del punto 2 s: No hay punto que parpadee (regla del diseño).
- **B-05** · Cambia. Barras 52 / 42 px: Barra de herramientas del sistema y barra de actividad propia. (mac/Sources/TallyBridge/MainView.swift:101)
- **B-06** · Cambia. Panel del registro 480 × 420: Hoja de 680 × 520. (mac/Sources/TallyBridge/MainView.swift:157)
- **B-07** · Cambia. Cortes 900 / 700 px: Sin cortes: ventana mínima de 980 × 640. (mac/Sources/TallyBridge/App.swift:21) **Ronda del 18 dic 2026:** un corte a 960 px (UI-13); mínimo 600 × 460.
- **B-08** · Cambia. Paneles 1.16 / 0.84, IFB mínimo 320: Tally mínimo 540 y flexible; IFB fijo en 400 pt. (mac/Sources/TallyBridge/MainView.swift:15)
- **B-09** · Cambia. Tarjeta de marca 88 × 78: Grilla de 4 columnas en la sección «Elige la marca». (mac/Sources/TallyBridge/TallyColumn.swift:222)
- **B-10** · Cambia. Nombre de fuente 180 px: Se corta con «…» según el ancho de la columna. (mac/Sources/TallyBridge/TallyColumn.swift:170)
- **B-11** · Cambia. Medidor IFB 80 ms: Se actualiza 30 veces por segundo. (mac/Sources/TallyBridge/IFBController.swift:226)
- **B-12** · Hecha y probada. Entradas Roland 4, 6, 8, 12, 20 (8): Mismas opciones; 8 de fábrica (config.go). (mac/Sources/TallyBridge/Bridge.swift:70; TestRolandInputsRange)
- **B-13** · Hecha y probada. Entradas TriCaster 4, 6, 8, 12, 16 (8): Mismas opciones; 8 de fábrica. (mac/Sources/TallyBridge/Bridge.swift:69; TestTricasterInputsRange)
- **B-14** · Hecha y probada. Entradas AVMatrix 4, 6, 8, 13 (4): Mismas opciones; 4 de fábrica. (mac/Sources/TallyBridge/Bridge.swift:68; TestAVMatrixInputs)
- **B-15** · Hecha, sin prueba. IP y puerto de fábrica: Los mismos ocho valores en DefaultConfig; se escriben como valor en la hoja (C-23). (core/config.go:84)
- **B-16** · Hecha, sin prueba. Historial de IP 6: historyMax = 6; el tope no tiene prueba propia. (core/config.go)
- **B-17** · Hecha y probada. Espera de PROBAR 0,9 s: probeWait 900 ms. (core/engine.go:79; *Probe por marca)
- **B-18** · Cambia. Sala del IFB cortada a 64: D-11: la sala del evento (SetEvent) no se corta; el tope de 64 solo queda en SetIFBConfig, de compatibilidad, que la app no usa. (core/engine.go:963) **Cerrada (18 dic 2026):** el servidor corta la sala a 64 en `sanitize()` (index.js:1083) en todas las rutas del IFB, así que da igual que la 2.0 no la corte.
- **B-19** · Hecha y probada. Puertos de la búsqueda: Los mismos puertos, mDNS 224.0.0.251:5353. (core/discover.go; TestDiscoverFindsEachBrand)
- **B-20** · Hecha, sin prueba. Conectar / respuesta 800 / 1200 ms: Mismos valores. (core/discover.go:113)
- **B-21** · Hecha, sin prueba. Espera UDP 1,5 s: Mismo valor. (core/discover.go:115)
- **B-22** · Hecha, sin prueba. Envío UDP de a 32 cada 5 ms: Mismos valores. (core/discover.go:102)
- **B-23** · Hecha, sin prueba. mDNS 0 y 400 ms, cierra a los 2 s: Reenvío a 400 ms; Bonjour espera 0,5 s más que los barridos UDP (2 s). (core/discover.go:104; TestDiscoverMDNS (respuesta, no tiempos))
- **B-24** · Hecha, sin prueba. 30 equipos, 5 conexiones: Mismo valor. (core/discover.go:116)
- **B-25** · Hecha, sin prueba. Topes 64 KB / 8 KB: Mismos valores; el de TCP sin prueba propia. (core/discover.go:100; TestDiscoverHTTPWithoutEnd (HTTP))
- **B-26** · Hecha y probada. 254 direcciones por interfaz: Máscara a lo sumo /24. (core/discover.go:474; TestDiscoverNetworksFrom)
- **B-27** · Hecha y probada. Bloqueo ≥ 20 y ≥ 80 % en < 200 ms: Misma regla. (core/discover.go; TestDiscoverBlockedRule)
- **B-28** · Hecha y probada. Unos 7 s en una /24: Medido con la Osee real. (core/discover.go; HISTORIAL.md sesión 51 (Osee real 17 dic): 7,2 s)
- **B-29** · No aplica. Puerto 4000: Sin servidor local.
- **B-30** · No aplica. Espera del servidor al arrancar: Sin servidor local.
- **B-31** · No aplica. Ventana de carga 340 × 200: Sin ventana de carga.
- **B-32** · Cambia. Ventana 1280 × 860, mínimo 800 × 600: 1200 × 760 por defecto, mínimo 980 × 640. (mac/Sources/TallyBridge/App.swift:21)
- **B-33** · No aplica. Prueba de visible 200 × 100: Lo resuelve macOS al restaurar la ventana (sin probar, ELE-07).
- **B-34** · No aplica. Guardado de la ventana 400 ms: Lo hace macOS.
- **B-35** · Falta. Aviso de versión 6 s / 60 s: No hay aviso de versión (ELE-14). **Ronda del 18 dic 2026:** Sparkle (ELE-14): busca cada 4 h, nunca con un switcher o el IFB en uso.
- **B-36** · Hecha y probada. Apagar el tally al salir, hasta 2 s: Shutdown con clear y 2 s como máximo. (mac/Sources/TallyBridge/App.swift:75; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- **B-37** · Cambia. Ícono de la bandeja 16 × 16: Ícono de barra de menú de MenuBarExtra con color de estado. (mac/Sources/TallyBridge/MenuBar.swift)
- **C-01** · Corregido. El selector usa números y la config los guarda como números; ya no vuelve a 4. Sin prueba de la hoja. (mac/Sources/TallyBridge/TallyColumn.swift:424; TestRolandInputsRange (motor))
- **C-02** · Corregido. Conectar manda solo la marca elegida y el motor la suma a la config; las otras siete quedan como estaban. (mac/Sources/TallyBridge/Bridge.swift:287; TestCallConnectKeepsOtherBrands)
- **C-03** · Sin corregir. Ya no dice «no se encontró nada», pero muestra «busy» sin traducir (tEngine no lo conoce). Pasa al buscar mientras corre un PROBAR. (mac/Sources/TallyBridge/TallyColumn.swift:244)
- **C-04** · Corregido. SwiftUI no rehace la hoja con cada status: lo tipeado y el foco se conservan. (mac/Sources/TallyBridge/TallyColumn.swift:466)
- **C-05** · Sin corregir. Cambiar la IP después de PROBAR no borra el resultado verde. Pesa menos porque Conectar ya no depende de PROBAR. (mac/Sources/TallyBridge/TallyColumn.swift:395) **Ronda del 17 dic 2026 (tarde): Corregido.** Cambiar el host o el puerto borra el resultado de PROBAR (BrandSheet, onChange).
- **C-06** · Corregido. «TallyBridge {v} abierto.» se ve en el registro. (mac/Sources/TallyBridge/Bridge.swift)
- **C-07** · Corregido. Limpiar borra la memoria del registro. (mac/Sources/TallyBridge/MainView.swift:151)
- **C-08** · Corregido. La app no agrega una línea por cada status con error; queda la del motor. (mac/Sources/TallyBridge/Bridge.swift)
- **C-09** · Corregido. Franja «El tally no llega a TallyComm: {error}» con «Revisar el evento». Sin prueba registrada. (mac/Sources/TallyBridge/TallyColumn.swift:31)
- **C-10** · No aplica. El motor va dentro del proceso. Queda un detalle: la app no mira el resultado de tb_open. (core/capi/main.go:37)
- **C-11** · Corregido. Las marcas se eligen en una hoja: siempre se puede cambiar de marca. (mac/Sources/TallyBridge/TallyColumn.swift:222)
- **C-12** · Corregido. No hay restos del asistente viejo en la 2.0.
- **C-13** · Sin corregir. Corregido en parte: logIfbTokenFail y logIfbTokenNetworkFail están en el catálogo y los chips en español fijo ya no existen. Siguen en español también en inglés los errores del motor sin clave (I18N-06). (core/engine.go)
- **C-14** · Corregido. El catálogo está en tuteo. Quedan 6 mensajes con voseo («Configurá…») en engine.go:1023-1073, en IFBToken e IFBCueToken, métodos de compatibilidad que la app no llama. La clave sin uso «config» sigue «CONFIGURACION» sin tilde. (core/i18n/catalogo.json; revisión del catálogo) **Ronda del 17 dic 2026 (tarde): Corregido.** Los métodos viejos con voseo (IFBToken, IFBCueToken) se quitaron del motor.
- **C-15** · Sin corregir. El catálogo trajo las 254 claves de la 1.5 y la 2.0 no usa unas 160 (ayudas por marca, IFB viejo, pasos). Limpiar o usar las útiles (DIC-1 a DIC-3). (core/i18n/catalogo.json)
- **C-16** · Sin corregir. Si falta en inglés usa el español, pero si falta del todo sigue devolviendo la clave («oseeMode4»). (mac/Sources/TallyBridge/Lang.swift:47) **Ronda del 17 dic 2026 (tarde): Corregido.** El modo de la Osee se traduce con su clave y, si falta, muestra el número en vez de «oseeMode4».
- **C-17** · Corregido. MenuBarExtra con su ícono; ya no hay PNG en base64. (mac/Sources/TallyBridge/MenuBar.swift)
- **C-18** · No aplica. No hay aviso de versión (ELE-14). Cuando se haga con Sparkle, que tampoco interrumpa con el IFB al aire. **Ronda del 18 dic 2026:** hecho: con un switcher conectado o el IFB encendido, Sparkle no busca en segundo plano (Updates.swift, `mayPerform`).
- **C-19** · No aplica. Sin servidor ni puerto 4000.
- **C-20** · Corregido. El micrófono se pide al elegir una entrada del IFB. (mac/Sources/TallyBridge/AudioCapture.swift:67)
- **C-21** · Corregido. No hay «Abrir en Browser» ni segunda interfaz. (mac/Sources/TallyBridge/MenuBar.swift)
- **C-22** · Corregido. Si se corta, la operación sigue con la franja naranja, «Reintentar ahora» y «Buscar en la red»; el mapeo no se pierde. (mac/Sources/TallyBridge/Bridge.swift:238; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados) (corte con franja naranja y reconexión sola))
- **C-23** · Sin corregir. La hoja sigue escribiendo la IP de fábrica como valor (viene en la config del motor); el gris solo se ve si la IP está vacía. La de Roland (192.168.0.1) sigue siendo la del router. (core/config.go:84)
- **C-24** · Sin corregir. Ya no está la ayuda de vMix «siempre 8099» ni la de TriCaster con rutas de la API. Siguen: AVMatrix ofrece 8 entradas, y Roland (20), TriCaster (16) y AVMatrix (13) ofrecen más entradas que cámaras. (mac/Sources/TallyBridge/Bridge.swift:68)
- **C-25** · Sin corregir. Sigue un solo mapa por nombre de fuente para todas las marcas. (core/engine.go:790)
- **C-26** · Corregido. La expresión de Swift acepta «camara» sin tilde. Ojo: no es la del motor (ObsAutoDetect). (mac/Sources/TallyBridge/Bridge.swift:326)
- **C-27** · Corregido. Las letras van dentro de la app. (mac/Sources/TallyBridge/Theme.swift)
- **C-28** · Sin corregir. Los barridos UDP siguen sin contar para el bloqueo. Lo alivia que PROBAR de ATEM, RGBlink y AVMatrix ahora da EHOSTUNREACH al instante y la app no busca sola con Red local bloqueada. El comentario ya dice 5 conexiones. (core/discover.go:143)
- **C-29** · Sin corregir. Sigue sin recorrer 169.254, redes públicas ni más que la /24 propia. Una /25 o más chica ahora se respeta. (core/discover.go:474)
- **C-30** · No aplica. Windows: pendiente para la app de Windows (la config con la clave queda al desinstalar).
- **C-31** · No aplica. macOS maneja la instancia única. Que el clic en el Dock vuelva a mostrar la ventana está sin probar (ELE-11).
- **C-32** · Corregido. La config solo pasa del motor a la app dentro del mismo proceso, sin la contraseña de OBS. Las claves siguen en texto plano en el archivo (D-25). (core/engine.go:270)
- **C-33** · Corregido. obsVersion se muestra («OBS · WebSocket x»); no hay herramientas de desarrollador; el resto (escape, CSS) no aplica en SwiftUI. (mac/Sources/TallyBridge/Bridge.swift:253)
- **C-34** · Sin corregir. Duda abierta: mismos saludos; el CRC de la Osee en la búsqueda sigue sin verificarse. (core/discover.go)
- **C-35** · Corregido. InfoPlist.strings en español e inglés. Sin prueba del cuadro de macOS en español. (mac/build.sh)
- **C-36** · No aplica. La 2.0 no usa sandbox ni esos entitlements. (mac/TallyBridge.entitlements)
- **C-37** · No aplica. Windows: pendiente para la app de Windows.
- **C-38** · Corregido. El audio del IFB vive en IFBController, no en la ventana. Falta una prueba con la ventana cerrada y el IFB al aire. (mac/Sources/TallyBridge/IFBController.swift)
- **C-39** · Replicado. Nada conecta solo al abrir; la última sesión se ofrece con Reconectar. Solo en parte: Conectar ya no exige PROBAR (SWU-01). (core/engine.go:79)
- **C-40** · Replicado. PROBAR no manda tally; BUSCAR es manual, de a una (busy) y de solo lectura; tras un fallo busca solo esa marca. (mac/Sources/TallyBridge/Bridge.swift:338; obs_test.go:430 (PROBAR no manda tally); TestDiscoverIgnoresWhatIsNotASwitcher)
- **C-41** · Replicado. Desconectar y salir mandan clear antes de irse. La parte del aviso de versión no existe (ELE-14). (core/engine.go; osee_test.go:70; HISTORIAL.md sesión 50 (app contra Osee y TallyComm simulados))
- **C-42** · Replicado. IFB independiente del tally, contraseña de OBS fuera del disco, config 0600, historial solo de conexiones buenas, varias cámaras al aire visibles y micrófono solo para el IFB. Que la ventana no abra fuera de la pantalla no está probado (ELE-07). (core/config.go; TestOseeSavesConfig; HISTORIAL.md sesión 51 (IFB de punta a punta con LiveKit local y prueba real de Javier))
- **DICCIONARIO** · Parcial. Las 254 claves de la 1.5 están en el catálogo de la 2.0 (pasadas a tuteo) y cada sentido tiene su par o quedó viejo con su pantalla: pasos, «elige un switcher», PROBAR obligatorio, tarjetas PROGRAM/PREVIEW, chips y todo el IFB viejo (reemplazado por ui.ifb* e ifbErr*). La 2.0 usa unas 90; el resto queda sin uso. Faltan en pantalla los grupos DIC-1 a DIC-5. Voseo en el catálogo: ninguno; solo 6 mensajes del motor (engine.go:1023-1073) que la app no muestra. (core/i18n/catalogo.json)
- **DIC-1** · Falta. Claves: rolandInputsHint, tricasterInputsHint, avmatrixInputsHint. Qué modelo tiene cuántas entradas. Importa: con un número equivocado, las entradas de más no tienen tally. (core/i18n/catalogo.json)
- **DIC-2** · Falta. Claves: obsHostHint, vmixHostHint, atemIpHint, oseeIpHint, rgbIpHint, rolandIpHint, tricasterIpHint, avmatrixIpHint, rgbPortHint, rolandPortHint, tricasterPortHint (y las etiquetas *IpLabel, *PortLabel, *Title). Dónde ver la IP y qué puerto dejar. Las guías cubren parte; faltan sobre todo «127.0.0.1 si corre en esta computadora» y «no cambies el puerto». (core/i18n/catalogo.json)
- **DIC-3** · Falta. Claves: obsMapHint, atemMapHint, vmixMapHint, rgbMapHint, oseeMapHint, rolandMapHint, tricasterMapHint, avmatrixMapHint (y *ColLabel, *MapTitle, camTallycomm). Ayudas del mapeo por marca («Auto-mapeado al conectar», «Input 1 = botón 1 del RGBlink», «1–4 en Deck/Duet, 1–8 en Duet 8 ISO»). (core/i18n/catalogo.json)
- **DIC-4** · Falta. Claves: serverUrlHint, roomHint. «El default tallycomm.com funciona para todos» y «el mismo nombre que usan los camarógrafos». ui.eventText cubre la sala en parte; la ayuda del servidor no tiene par. (core/i18n/catalogo.json)
- **DIC-5** · Falta. Claves: errores del motor sin clave (no estaban en el diccionario de la 1.5). «Prueba en curso», «Timeout al conectar a ATEM (10s)», «OBS requiere contraseña», «LivePanel password está habilitado…», «API Key inválida», «URL del servidor inválida», «Cámara inválida…», «busy» y las líneas «TALLY … → ✓ OK»: salen en español también en inglés. Sumarles clave. (core/i18n/catalogo.json)
