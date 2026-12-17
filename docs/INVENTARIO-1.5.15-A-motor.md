# Inventario de funciones: motor de tally de TallyBridge (bridge.js)

Inventario completo de lo que hace `bridge.js`, para rehacerlo como motor en Go con app nativa (SwiftUI en Mac,
WinUI en Windows). **La 2.0 está terminada cuando cada casilla está hecha y probada.** Lo que no figura acá se pierde.

- **Fuente:** `~/Documents/TallyComm-Bridge/bridge.js`, TallyBridge **1.5.15** (`package.json`), commit `860c554`,
  leído entero el 17 dic 2026: **2442 líneas**, md5 `8a851728adeb70d941313aedd03fef82`. Los `(L123)` son números de
  línea de esa versión; si el md5 cambió, pueden haberse corrido.
- **Fuera de este inventario** (los hacen otras personas): `bridge-ui.html`, `electron-main.js`, `discover.js`,
  `ifb-return.js`, `ifb-cue.js`. Acá solo se nombran cuando bridge.js los llama o los sirve.
- **Secretos:** bridge.js no trae claves escritas en el código. Maneja la API key del evento, la API key del IFB y la
  contraseña de OBS que escribe el operador: acá se dice para qué sirven y por dónde viajan, nunca un valor.
- Donde el código y `docs/TALLYBRIDGE.md` no coinciden, manda el código; las diferencias van en el Anexo C.

## Cómo leer las marcas

| Marca | Qué significa |
|---|---|
| `- [ ] **XX-00**` | Una función. El ID sirve para citarla («falta OSE-12»). |
| `- [x] **XX-00**` | Hecha en la 2.0 y probada (nadie la marcó todavía). |
| **Posible bug** / **Duda** | El código hace algo raro o que no se pudo confirmar leyendo. Detalle en el Anexo C. |
| **Pendiente conocido** | Ya figura en la lista de pendientes de la revisión del 4 dic 2026 (`CLAUDE.md` §19). |

## Resumen

| Sección | Prefijo | Ítems |
|---|---|---|
| 1. Configuración guardada | CFG | 14 |
| 2. Arranque, puertos y cierre | VAR | 9 |
| 3. Seguridad del servidor local | SEG | 10 |
| 4. Rutas HTTP locales y eventos SSE | API | 21 |
| 5. Ciclo de conexión común (prefijo nuevo) | CON | 11 |
| 6. Registro de actividad | LOG | 6 |
| 7. Envío a TallyComm | TC | 17 |
| 8. Mapeo y máquina de estados del tally | MAP | 14 |
| 9. OBS Studio | OBS | 15 |
| 10. vMix | VMX | 10 |
| 11. Blackmagic ATEM | ATM | 14 |
| 12. NewTek/Vizrt TriCaster | TRI | 13 |
| 13. Roland Smart Tally | ROL | 10 |
| 14. Osee GoStream | OSE | 22 |
| 15. RGBlink mini | RGB | 12 |
| 16. AVMatrix | AVM | 13 |
| 17. IFB (solo lo de bridge.js) | IFB | 9 |
| **Funciones** | | **220** |
| Anexo A · Rutas y eventos SSE | | 18 rutas + 4 eventos |
| Anexo B · Tiempos y números | | 52 filas |
| Anexo C · Posibles bugs y dudas | | 30 a corregir, 14 a replicar, 6 dudas |

**Prefijo nuevo:** **CON** (ciclo de conexión común: conectar, desconectar, reconectar, probar y buscar), porque esa
lógica es la misma para las ocho marcas y no encaja en API (el contrato de la ruta) ni en VAR.

---

## 1. Configuración guardada (CFG)

- [ ] **CFG-01** Ruta del archivo: `<base>/<carpeta>/tallybridge-config.json`, donde `<base>` es `APPDATA` si existe, si no `HOME`, si no la carpeta del código, y `<carpeta>` es `.tallybridge` solo si corre dentro de Electron. Resultado: en Mac con Electron `~/.tallybridge/tallybridge-config.json`; en Windows con Electron `%APPDATA%\.tallybridge\tallybridge-config.json` (gana `APPDATA`); con Node sin Electron, `~/tallybridge-config.json` (sin subcarpeta). La 2.0 debe leer desde ahí para migrar (CLAUDE.md §19). (L85-89)
- [ ] **CFG-02** Forma del archivo: un JSON con tres claves, `config`, `mapping` y `history`, escrito con sangría de 2 espacios. (L113-117)
- [ ] **CFG-03** Carga al arrancar, una sola vez y antes de abrir el puerto: crea la carpeta si falta (con subcarpetas); si el archivo existe lo lee y **mezcla** `config` sobre los valores por defecto (las claves que faltan quedan con su default; las desconocidas se conservan), y mezcla `mapping` y `history`. En consola: «[INFO] Config cargada desde disco». Si el JSON está roto o no se puede leer: «[WARN] No se pudo cargar config: <error>» y sigue con los defaults (sin avisar en la UI). (L90-108, L2397)
- [ ] **CFG-04** Migración: al cargar borra `config.ifbUrl`, una URL de IFB que guardaron versiones de prueba viejas, para que no quede un segundo destino para la API key. (L98-101)
- [ ] **CFG-05** Guardado: crea la carpeta si falta, escribe el archivo con permisos 0600 y además hace `chmod 0600` (versiones viejas lo dejaron 0644). La escritura es directa, no atómica. Si falla: «[WARN] No se pudo guardar config: <error>» solo en consola. (L109-120)
- [ ] **CFG-06** La contraseña de OBS nunca va al disco: se guarda `obsPassword: ''`. Vive solo en memoria mientras el proceso corre; tras reiniciar la app hay que volver a escribirla. (L114)
- [ ] **CFG-07** Cuándo se guarda: solo al conectar con éxito (CON-03), al cambiar un mapeo (API-13) y al guardar la config del IFB (API-17). No al desconectar, ni tras una reconexión automática, ni en una prueba. (L2125, L2160, L2176)
- [ ] **CFG-08** Claves de la switcher y su default: `switcher` `obs`; `obsHost` `127.0.0.1`, `obsPort` 4455, `obsPassword` vacía; `rgblinkHost` `192.168.0.99`, `rgblinkPort` 1000; `atemHost` `192.168.10.240`; `vmixHost` `127.0.0.1`, `vmixPort` 8099; `oseeHost` `192.168.1.100` (puerto fijo 19010, no se guarda); `rolandHost` `192.168.0.1`, `rolandPort` 80, `rolandInputs` 8; `tricasterHost` `192.168.1.10`, `tricasterPort` 80, `tricasterInputs` 8; `avmatrixHost` `192.168.1.110`, `avmatrixInputs` 4 (puertos fijos). (L138-156)
- [ ] **CFG-09** Claves de TallyComm: `tallyUrl` `https://tallycomm.com`, `tallyRoom` vacía (código del evento), `tallyApiKey` vacía (la «SWITCHER API KEY» del dashboard del evento; va en la cabecera `x-tallycomm-key`). (L157-159)
- [ ] **CFG-10** Claves del IFB, separadas de las de la switcher para poder publicar el retorno sin switcher conectada: `ifbRoom` vacía, `ifbApiKey` vacía. (L160-164)
- [ ] **CFG-11** Clave oculta `logCommands`: no está en los defaults ni la pone ninguna ruta; solo existe si alguien la escribe a mano en el JSON. Si es verdadera, cada comando RGBlink enviado se registra como «RGBlink → <comando>». Se pierde en el siguiente CONECTAR, que reemplaza la config entera. (L213, L2072)
- [ ] **CFG-12** `mapping`: objeto `clave de escena o entrada → número de cámara`. Claves: el nombre de la escena en OBS; `input_N` en ATEM, vMix, RGBlink, Roland, TriCaster y AVMatrix; `src_<ID>` en Osee. Es **uno solo para todas las marcas** (cambiar de vMix a ATEM reusa los `input_N`). Pendiente conocido: guardarlo por switcher. (L166)
- [ ] **CFG-13** `history`: por switcher, las direcciones que conectaron, la más nueva primero, sin repetidas, máximo 6 (`HISTORY_MAX`). Solo se agrega una dirección después de un CONECTAR exitoso (nunca en la prueba ni en la reconexión automática, para no sugerir errores de tipeo). Cuál campo es la dirección de cada marca: tabla `HOST_FIELD`. Viaja en cada `status`. (L133-137, L1669-1686, L2124)
- [ ] **CFG-14** CONECTAR reemplaza la config entera con lo que manda la UI (cada campo vacío vuelve a su default; puertos y cantidades con `parseInt`), conservando solo `ifbRoom` e `ifbApiKey` de la config anterior (antes se borraban en cada CONECTAR). Ver API-11. (L2072-2098)

## 2. Arranque, puertos y cierre (VAR)

- [ ] **VAR-01** Versión: se lee de `package.json` (hoy 1.5.15); si falla, «?». Es la única fuente: va en el banner y en `status.version`. (L19-23)
- [ ] **VAR-02** Puerto: 4000, o el de la variable `TALLYBRIDGE_PORT` (Electron la pone en 4000 antes de cargar bridge.js). Escucha **solo en 127.0.0.1**. El mismo valor se usa en el filtro de seguridad (SEG-01). (L18, L38, L2394, L2399)
- [ ] **VAR-03** Arranque sin Electron: imprime un banner con la versión y `http://localhost:<puerto>` y abre el navegador con `open` (Mac), `start` (Windows) o `xdg-open` (Linux), ignorando errores. Dentro de Electron no hace nada de eso. (L2395, L2400-2408)
- [ ] **VAR-04** No se conecta solo al abrir (antes marcaba la última switcher y podía mandar tally a una sala que el operador no eligió). Si hay switcher y sala guardadas, solo registra «Sesión anterior disponible: <switcher>»; la UI ofrece la sesión anterior como tarjeta de un clic. (L2410-2416)
- [ ] **VAR-05** Apagado del tally al salir (`shutdownTally(motivo)`): corre una sola vez (bandera); si nada está al aire no hace nada; si no, registra «Apagando tally antes de salir (<motivo>)» y espera el clear (que puede estar en la cola detrás de otros pedidos) **como máximo 2 s**. (L2418-2432)
- [ ] **VAR-06** Señales SIGINT y SIGTERM: llaman a `shutdownTally` con el nombre de la señal y cierran el proceso con código 0. (L2433-2438)
- [ ] **VAR-07** Lo que exporta al shell de Electron: `shutdownTally` (Electron lo llama con `'quit'` al salir) e `isConnected()` (Electron no muestra el aviso de actualización mientras hay una switcher conectada, para no tapar un show). (L2440-2442)
- [ ] **VAR-08** Estado en memoria que la 2.0 tiene que tener: `connected`, `connecting`, `error`, `obsVersion`, `scenes`, `pgmScene`/`pvwScene` (una clave), `pgmScenes`/`pvwScenes` (todas), `deviceLabel` (qué dice ser el equipo, para la prueba), `history`, `config`, `mapping`; más las banderas `manualDisconnect`, `probing`, `discovering`, el temporizador de reconexión y la lista de clientes SSE. (L122-179)
- [ ] **VAR-09** Dependencias: Express 4 (instalado 4.22.1), `ws` 8, `atem-connection` 3.9 (la misma de Companion), `livekit-client` 2.15.0 (solo se sirve a la UI), `discover.js` propio, y de Node `net`, `dgram`, `http`, `crypto`, `fetch`. (L5-15)

## 3. Seguridad del servidor local (SEG)

- [ ] **SEG-01** Cabecera `Host`: solo se aceptan `127.0.0.1:<puerto>` y `localhost:<puerto>` (comparadas en minúsculas); cualquier otra → 403 sin cuerpo. Evita el DNS rebinding (una página de otro dominio que apunta su nombre a 127.0.0.1). `[::1]` no está aceptado. (L39-42)
- [ ] **SEG-02** Cabecera `Origin`: si viene, debe ser `http://127.0.0.1:<puerto>` o `http://localhost:<puerto>`; si no, 403. (L43-44)
- [ ] **SEG-03** Cabecera `Sec-Fetch-Site`: si viene, solo `same-origin` o `none`; si no, 403. (L45-46)
- [ ] **SEG-04** Sin cabeceras CORS: otras páginas no pueden leer respuestas. Antes `/events` respondía con `*` y llevaba la API key, y una página podía mandar DESCONECTAR a mitad de un show. (L28-37)
- [ ] **SEG-05** El filtro corre antes que todo lo demás (parser JSON, archivos estáticos, rutas). (L39-49)
- [ ] **SEG-06** Un pedido sin `Origin` ni `Sec-Fetch-Site` (curl, otro programa de la misma computadora) pasa: cualquier proceso local puede usar la API, incluida la lectura de la API key. Riesgo aceptado hoy. (L39-48)
- [ ] **SEG-07** Archivo de config con permisos 0600 (CFG-05).
- [ ] **SEG-08** Antes de poner una API key en una cabecera se comprueba que todos sus caracteres sean ≤ 255 (`_isByteStringSafe`). Nació de un caso real: se pegó una línea del log («…», «✗») en lugar de la clave y `fetch` tiraba un error críptico. Se usa en tally (TC-06), en la config del IFB y en los proxies del IFB. (L1970-1978)
- [ ] **SEG-09** El IFB nunca toma la URL de destino del pedido: siempre usa `tallyUrl`, la misma del tally, para no crear una segunda salida para la API key. (L2165-2168, L2181-2192, L2225-2232)
- [ ] **SEG-10** Secretos que viajan a la vista: `status` (por SSE y por `/api/status`) lleva la `config` entera, con `tallyApiKey`, `ifbApiKey` y la `obsPassword` en memoria; `/api/status` además repite `tallyApiKey` en `savedConfig`. Ver Anexo C. (L1722, L2388)

## 4. Rutas HTTP locales y eventos SSE (API)

Todas pasan por los filtros de la sección 3. El cuerpo de los POST es JSON (`express.json`, límite por defecto de
100 kB); con otro tipo de contenido Express 4 deja el cuerpo vacío (`{}`).

- [ ] **API-01** `GET /` sirve `bridge-ui.html`. (L51)
- [ ] **API-02** `GET /assets/*`: logos de las marcas (`assets/brand/*.png`) para el selector de switcher, con caché de 1 día; un archivo que no existe da 404 directo. (L53-58)
- [ ] **API-03** `GET /spike/*`: sonda aislada de captura de audio para el IFB (`ifb-capture-spike.js`), sin caché. La UI la carga siempre, pero el script solo se activa con `?ifb-spike=1` y no habla con TallyComm. (L60-67)
- [ ] **API-04** `GET /vendor/livekit-client/*`: el SDK de LiveKit desde `node_modules` (versión fija), sin caché, para no depender de un CDN en pleno show. (L68-74)
- [ ] **API-05** `GET /ifb-return.js` y `GET /ifb-cue.js`: los módulos del IFB con `Cache-Control: no-store`. (L75-82)
- [ ] **API-06** `GET /events` (SSE): cabeceras `text/event-stream`, `no-cache`, `keep-alive`; manda las cabeceras de inmediato, suma al cliente y le envía en el acto un `status` y un `scenes`. Al cerrarse la conexión lo quita. No hay latido ni se reenvía el historial del log. La función `sse()` escribe a todos los clientes y quita al que falla al escribir. (L1650-1655, L2051-2063)
- [ ] **API-07** Evento SSE `status`: `{ connected, connecting, error, obsVersion, pgmScene, pvwScene, pgmCam, pvwCam, pgmScenes, pvwScenes, pgmCams, pvwCams, version, config, history }`. Durante una prueba `connected` y `connecting` salen falsos y `error` nulo (la prueba informa su propio resultado). `pgmCam`/`pvwCam` salen del mapeo crudo de la clave singular (0 si no hay); `pgmCams`/`pvwCams` salen de todas las claves del bus, filtradas a 1–8, sin repetidos y ordenadas. `pgmScenes`/`pvwScenes`: la lista plural si existe, si no la singular como lista. Se manda en cada cambio de estado o de bus. (L1688-1725)
- [ ] **API-08** Evento SSE `scenes`: `{ scenes, mapping }`. En OBS `scenes` son los objetos que da OBS (con `sceneName`); en las demás marcas `{ sceneName, displayName }` y en ATEM además `inputId`. Se manda al conectar, cuando cambia la lista y al cambiar un mapeo. (L300, L476, L589, L658, L972, L1093, L1236, L1542, L1804, L1855, L2161)
- [ ] **API-09** Evento SSE `log`: `{ msg, type, ts }` y, en los mensajes que el operador lee, `key` y `params` para que la UI lo traduzca (ver LOG). (L1662-1667)
- [ ] **API-10** Evento SSE `tally`: un pedido a TallyComm y su resultado. Forma `{ camera, bus, room, ok, status }` o `{ cameras, bus, room, ok, status }`; si falló antes de la respuesta, `error` en lugar de `status` (texto de la excepción, o `invalid_api_key_chars`). (L2013, L2028, L2031)
- [ ] **API-11** `POST /api/connect`. Cuerpo: `switcher` y todos los campos de CFG-08/09 (`obsHost`, `obsPort`, `obsPassword`, `rgblinkHost`, `rgblinkPort`, `atemHost`, `vmixHost`, `vmixPort`, `oseeHost`, `rolandHost`, `rolandPort`, `rolandInputs`, `tricasterHost`, `tricasterPort`, `tricasterInputs`, `avmatrixHost`, `avmatrixInputs`, `tallyUrl`, `tallyRoom`, `tallyApiKey`). Respuesta `{ ok: true }` o `{ ok: false, error: <texto> }` (siempre 200). Durante una prueba: `{ ok: false, error: 'Prueba en curso' }`. Comportamiento en CON-02/03. No valida `switcher`: uno desconocido conecta a OBS. La usa la UI (botón CONECTAR y la tarjeta de sesión anterior). (L2065-2130)
- [ ] **API-12** `POST /api/disconnect`, sin cuerpo. Responde `{ ok: true }`. Comportamiento en CON-04. La usa la UI. (L2132-2153)
- [ ] **API-13** `POST /api/mapping`. Cuerpo `{ sceneName, cameraNumber }`. `cameraNumber` 0 borra la clave; cualquier otro valor se guarda tal cual tras `parseInt` (sin validar rango ni `NaN`). Guarda a disco, manda `scenes` y responde `{ ok: true, mapping }`. No reenvía el tally actual. La usa la UI. (L2155-2163)
- [ ] **API-14** `POST /api/probe` (botón PROBAR). Cuerpo `{ switcher, host, port?, password? }`. Respuestas: `{ ok: true, device, sources }` (`device` = lo que el equipo dice ser o `null`; `sources` = cantidad de escenas o entradas); `{ ok: false, error, localNetwork }` si falla. Rechazos: «Ya hay una conexión activa», «Prueba en curso», «Hay una conexión en curso» (conectando o con reconexión programada), «Switcher inválido», «Falta la dirección IP». Comportamiento en CON-08. Reemplaza al viejo `/api/test`, que mandaba un tally falso con la conexión ya hecha. (L2269-2340)
- [ ] **API-15** `POST /api/discover` (botón BUSCAR). Cuerpo opcional `{ brands: [...] }` (marcas válidas; vacío = las ocho). Responde `{ ok: true, found, networks, hosts, blocked, notes, ms }` (lo que devuelve `discover()` de discover.js) o `{ ok: false, error: 'busy' }` si ya hay una búsqueda, o `{ ok: false, error }` si falla. Comportamiento en CON-09. (L2342-2365)
- [ ] **API-16** `GET /api/status`: el mismo `status` de API-07 más `savedConfig` con todas las direcciones, puertos y cantidades, `tallyUrl`, `tallyRoom`, `tallyApiKey` y `switcher` (no lleva la contraseña de OBS ni las claves del IFB, que igual van en `config`). La usa Electron para saber que el servidor arrancó (sondea hasta que responde 200). (L2367-2391)
- [ ] **API-17** `POST /api/ifb/config`. Cuerpo `{ room | ifbRoom, apiKey | ifbApiKey }`. La sala se recorta y se corta a 64 caracteres; la clave se recorta. Clave con caracteres > 255 → 400 `{ error: 'API Key inválida' }`. Valores vacíos se aceptan (borran). Guarda a disco, manda `status` y responde `{ ok: true }`. La usa la UI (tarjeta del IFB). (L2165-2179)
- [ ] **API-18** `POST /api/ifb/token`. Cuerpo opcional `{ room, apiKey }`. Pide a TallyComm el token de publicación del retorno IFB; detalle en IFB-03. La usa `ifb-return.js`. (L2181-2223)
- [ ] **API-19** `POST /api/ifb/cue-token`. Cuerpo opcional `{ room, apiKey }`. Proxy a `POST <tallyUrl>/api/ifb/cue-bridge-token`; detalle en IFB-04. La usa `ifb-cue.js`. (L2253)
- [ ] **API-20** `POST /api/ifb/cue-state`. Cuerpo opcional `{ room, apiKey }`. Proxy a `POST <tallyUrl>/api/ifb/cue-state` (el «lease» del cue que `ifb-cue.js` consulta en bucle); detalle en IFB-04. (L2254)
- [ ] **API-21** Lista de marcas válidas para la prueba y la búsqueda: `obs`, `vmix`, `atem`, `tricaster`, `roland`, `osee`, `rgblink`, `avmatrix`; cualquier otro texto → no válido. (L2256-2257)

## 5. Ciclo de conexión común (CON)

- [ ] **CON-01** Cada conector de marca, al empezar, pone `connecting = true`, borra `error` y manda `status`; al terminar bien pone `connected = true`, `connecting = false`; al fallar pone los dos en falso, guarda el texto del error en `state.error`, manda `status` y rechaza con ese error. (patrón en L219-221, L398-400, L538-540, L801-803, L1063-1065, L1205-1207, L1477-1479, L1730-1732)
- [ ] **CON-02** CONECTAR (`/api/connect`): (1) si hay una prueba en curso, rechaza; (2) **apaga primero lo que encendió la conexión anterior, en la sala anterior** (`clearAllTally` toma la sala al generar el pedido, antes de cambiar la config); (3) reemplaza la config (CFG-14); (4) `manualDisconnect = false` y cancela una reconexión programada; (5) cierra los ocho transportes; (6) limpia `connected`, `connecting`, `error`, `scenes` y los buses; (7) llama al conector de la marca (desconocida → OBS). (L2065-2123)
- [ ] **CON-03** Si el conector termina bien: agrega la dirección al historial (CFG-13), guarda a disco y responde `ok`. Si falla: responde el error; la config nueva queda en memoria sin guardar y **no** se programa reconexión. (L2124-2129)
- [ ] **CON-04** DESCONECTAR (`/api/disconnect`): `manualDisconnect = true`; **apaga el tally antes de cerrar nada** (antes se limpiaba el estado sin avisar a TallyComm y los teléfonos quedaban en rojo); cancela la reconexión; cierra los ocho transportes; limpia `connected`, `connecting`, `scenes` y buses (no toca `error`); manda `status`; registra «Desconectado manualmente» (aviso, clave `logManualDisconnect`). (L2132-2153)
- [ ] **CON-05** Reconexión automática (`scheduleReconnect(espera = 4000)`): (1) **siempre apaga el tally primero** («fail dark»: si no se sabe qué está al aire, nadie aparece al aire); (2) si ya hay una reconexión programada no programa otra; (3) si no hay sala configurada **no reintenta** (sin aviso); (4) registra «Reconectando a <switcher> en <N>s…»; (5) al vencer, si ya está conectado o fue desconexión manual no hace nada; (6) reintenta con la config en memoria; (7) si falla registra «Reconexión fallida: <error>» (`logReconnectFail`) y se reprograma con el doble de espera, máximo 30 s: 4, 8, 16, 30, 30… sin límite de intentos. (L1617-1648)
- [ ] **CON-06** Qué dispara la reconexión (siempre que no sea desconexión manual): cierre del socket con OBS, vMix u Osee; `disconnected` de ATEM; silencio de 15 s en Osee y de 12 s en AVMatrix; 5 ciclos seguidos sin respuesta en Roland y en TriCaster. RGBlink nunca (RGB-10). (L486, L618, L859, L906, L1167, L1377, L1556, L1763)
- [ ] **CON-07** `manualDisconnect`: verdadera después de DESCONECTAR y durante una prueba; falsa después de CONECTAR y al terminar la prueba. Todos los manejadores de caída la miran antes de reprogramar. (L175, L2100, L2133, L2299, L2337)
- [ ] **CON-08** PROBAR (`/api/probe`): pone temporalmente en la config la marca, la dirección, el puerto (solo OBS, vMix, RGBlink, Roland y TriCaster) y, en OBS, la contraseña escrita (OBS 28+ trae autenticación prendida y sin esto la prueba siempre fallaba); `probing = true`, `manualDisconnect = true`; registra «Probando <marca> en <dirección>…» (`logProbing`); conecta de verdad; si conecta, **espera 900 ms** para que lleguen las respuestas a las consultas del arranque (nombre del equipo, fuentes) y responde `device` y `sources`; registra «Prueba OK: <marca> responde» (`logProbeOk`). Si falla: responde el error y `localNetwork = true` cuando es Mac, el error contiene `EHOSTUNREACH` y pasaron menos de 500 ms (permiso de Red local de macOS denegado); registra «Prueba fallida: <error>» (`logProbeFail`). Siempre al final: cierra todo, limpia estado y `deviceLabel`, **restaura** dirección, marca y contraseña (el puerto no, ver Anexo C), olvida `_onAir` y la dedup, baja las banderas y manda `status`. (L2273-2340)
- [ ] **CON-09** BUSCAR (`/api/discover`): una búsqueda a la vez (`discovering`); toma las marcas pedidas válidas o las ocho; **saca AVMatrix si hay una conexión AVMatrix abierta** (esa conexión es dueña del puerto UDP 19522); registra «Buscando switchers en la red…» (`logDiscovering`); llama a `discover({ brands })` de discover.js. Si `blocked`: «macOS no deja que TallyBridge use la red local» (error, `logLocalNetworkBlocked`); si no: «Búsqueda: <n> en <redes> (<s> s)» (`logDiscovered`). Solo lee, no cambia nada en los equipos; se puede buscar con una switcher conectada. (L2342-2365)
- [ ] **CON-10** Durante la prueba nada sale hacia TallyComm (`_postTally` no hace nada con `probing`) y el `status` no la muestra como conexión (antes aparecía la pantalla de conectado y se rearmaba el formulario bajo los dedos del operador). (L176-178, L1703-1709, L1992-1996)
- [ ] **CON-11** `disconnectAll()`: cancela la reconexión y cierra los ocho transportes (OBS, RGBlink, ATEM, vMix, Osee, Roland, TriCaster, AVMatrix). Lo usa la prueba; CONECTAR y DESCONECTAR repiten las mismas ocho llamadas a mano. (L2259-2267, L2103-2111, L2140-2148)

## 6. Registro de actividad (LOG)

- [ ] **LOG-01** `log(mensaje, tipo, clave, parámetros)`: arma `{ msg, type, ts }` (ts en milisegundos), agrega `key` y `params` si se dieron, lo imprime en consola como `[TIPO] mensaje` y lo manda por SSE `log`. Tipos: `info` (por defecto), `success`, `warn`, `error`. (L1657-1667)
- [ ] **LOG-02** No se guarda nada en el motor: ni archivo ni lista en memoria. Quien abre la UI después no ve lo anterior (la UI lleva su propia lista). (L1662-1667, L2051-2063)
- [ ] **LOG-03** Mensajes con clave para traducir (21 claves) y sus parámetros: `logConnecting {name, target}`, `logConnected {name}`, `logDisconnected {name}`, `logAutoMapped {n}`, `logNoAnswer {name, secs}`, `logInputMode {n}`, `logSources {n, list}`, `logScenes {n}`, `logScenesUpdated {n}`, `logReconnectFail {error}`, `logNoRoom`, `logBadApiKey`, `logManualDisconnect`, `logIfbTokenFail`, `logIfbTokenNetworkFail`, `logProbing {name, target}`, `logProbeOk {name}`, `logProbeFail {error}`, `logDiscovering`, `logLocalNetworkBlocked`, `logDiscovered {n, nets}`. (todo el archivo)
- [ ] **LOG-04** Mensajes **sin clave** (salen siempre en español): cada pedido de tally («TALLY …»), «Reconectando a …», los éxitos de conexión de Roland, TriCaster y AVMatrix, el auto-mapeo de ATEM, vMix, Roland, TriCaster y AVMatrix, las caídas de Roland y TriCaster, los avisos de protocolo de cada marca y «Sesión anterior disponible». Ver Anexo C. (varias)
- [ ] **LOG-05** Mensajes que solo van a la consola (no a la UI): carga y guardado de la config (CFG-03, CFG-05) y el banner. (L105-107, L119, L2401-2404)
- [ ] **LOG-06** Una línea por cada pedido a TallyComm con su resultado (TC-10). (L2027, L2030)

## 7. Envío a TallyComm (TC)

- [ ] **TC-01** Destino: `POST <tallyUrl sin la barra final>/api/tally`, JSON. No se valida que la URL sea http(s) (el IFB sí lo valida). (L2007, L2019-2024)
- [ ] **TC-02** Pedido de una cámara: `{ camera: N, bus, room }`, con `bus` = `program`, `preview` o `clear`. TallyComm reemplaza el bus con esa cámara. Es lo que usa la ruta de una clave y lo que mapean las acciones de Companion. (L2035-2040)
- [ ] **TC-03** Pedido de varias: `{ cameras: [..], bus, room }`, TallyComm reemplaza el bus entero. Una lista vacía con `program` **sí se manda** (significa «nada en PGM» y apaga la última); un `clear` vacío no se manda. (L2042-2048)
- [ ] **TC-04** Sala: `tallyRoom` recortada. Si está vacía no se manda nada y se registra «Sin sala configurada — tally ignorado» (aviso, `logNoRoom`), una vez por cada pedido. (L2004-2006)
- [ ] **TC-05** Cabeceras: `Content-Type: application/json` y, si hay API key, `x-tallycomm-key: <clave>`; sin clave no se manda la cabecera (servidor sin `TALLY_SECRET`). (L2008-2017)
- [ ] **TC-06** API key con algún carácter > 255: no se manda; se registra «API Key inválida (contiene caracteres no válidos) — copiá la clave desde SWITCHER API KEY en el dashboard del evento, no otro texto» (error, `logBadApiKey`) y se emite `tally` con `ok: false, error: 'invalid_api_key_chars'`. (L2010-2015)
- [ ] **TC-07** Cola: **un pedido a la vez, en el orden en que la switcher los produjo**. Antes iban en paralelo y en un corte `program cam2` y `preview cam1` competían: si llegaba primero el preview, TallyComm lo ignoraba (cam1 seguía en PGM) y cam1 perdía el verde. Un pedido fallido no frena la cola. (L1980-2001)
- [ ] **TC-08** Sala, URL y clave se toman **al generar el pedido**, no cuando le toca salir: un clear encolado antes de conectar a otro evento va al evento cuyas cámaras encendió. (L1987-1989, L1997)
- [ ] **TC-09** Tiempo máximo por pedido: 4 s. Con la red caída la cola se demora pero no se traba. (L1985-1986, L2023)
- [ ] **TC-10** Resultado: con 2xx registra «TALLY <etiqueta> → ✓ OK» (éxito); con otro código «TALLY <etiqueta> → Error 401 UNAUTHORIZED — revisa API Key» o «→ Error HTTP <código>» (error); si falla la red o vence el tiempo, «TALLY <etiqueta> → <error>». Siempre emite el SSE `tally`. Etiquetas: `cam2 PROGRAM`, `cam1+3 PREVIEW`, `ninguna PROGRAM`. (L2025-2032, L2039, L2046)
- [ ] **TC-11** Sin reintentos: un 429, un 5xx o la red caída solo quedan en el log y en el SSE; el pedido se pierde y no se vuelve a mandar. Pendiente conocido. (L2018-2032)
- [ ] **TC-12** Durante una prueba no sale nada (CON-10). (L1996)
- [ ] **TC-13** Cámaras fuera de 1–8 nunca salen: `_camOf` devuelve 0 para cualquier número fuera de ese rango (TallyComm rechaza el pedido entero si una cámara pasa de 8; `TALLYCOMM_MAX_CAM` = 8 es espejo de `CAM_MAX` del servidor). Excepción: el tally inicial de OBS (Anexo C). (L24-26, L1864-1867)
- [ ] **TC-14** `_onAir = { pgm: [cámaras], pvw: [cámaras] }`: lo último que este bridge le dijo a TallyComm en cada bus, por cualquiera de las dos rutas. Es lo que se apaga en un clear. (L1860-1863, L1915, L1960)
- [ ] **TC-15** `clearAllTally()`: junta las cámaras de `_onAir` (sin repetidas, ordenadas), vacía `_onAir` y la dedup de la ruta múltiple (para que lo que reporte la switcher después de reconectar se mande de nuevo), limpia los buses del estado (y manda `status` si había algo) y manda **un solo** `{ cameras, bus: 'clear' }`. Si no hay cámaras no manda nada. Devuelve la promesa del pedido (el apagado la espera). Antes solo se apagaba la primera cámara de cada bus y un compuesto o una transición dejaba otras encendidas. (L1869-1882)
- [ ] **TC-16** Dónde se llama a `clearAllTally`: al CONECTAR (antes de cambiar la config), al DESCONECTAR, al entrar a cada reconexión automática (es idempotente), en el FTB de AVMatrix y al salir de la app. (L2069, L2139, L1626, L1602, L2431)
- [ ] **TC-17** No hay comprobación de TallyComm al conectar (que la sala exista, que la clave sirva): el primer error aparece con el primer tally. Tampoco hay agrupación de pedidos en ráfagas (debounce), solo la deduplicación de MAP. Pendientes conocidos. (—)

## 8. Mapeo y máquina de estados del tally (MAP)

- [ ] **MAP-01** Clave → cámara: `state.mapping[clave]`; ausente o 0 = sin cámara. `_camOf(clave)` da la cámara solo si está entre 1 y 8. (L1864-1867)
- [ ] **MAP-02** Auto-mapeo al conectar (todas las marcas menos OBS): entrada N → cámara N, **solo si esa clave no tiene mapeo** (nunca pisa lo que puso el operador). Límites: Osee, solo las primeras 8 fuentes por posición; ATEM usa el número de la entrada (puede pasar de 8); vMix, Roland, TriCaster, AVMatrix y RGBlink, hasta su cantidad de entradas. Registra «Auto-mapeados <n> inputs → cámaras» («fuentes» en Osee). (L291-299, L459-467, L581-588, L965-971, L1085-1092, L1228-1235, L1534-1541)
- [ ] **MAP-03** OBS no se auto-mapea en el motor: las escenas llegan sin mapeo y la UI ofrece AUTO-DETECTAR. (L1794-1810)
- [ ] **MAP-04** Cambiar un mapeo en vivo (API-13) no reenvía el tally: el cambio se nota en el siguiente cambio de bus. Pendiente conocido. (L2155-2163)
- [ ] **MAP-05** Ruta de **una clave**, `updateTallyState(pgm, pvw)` (OBS, RGBlink y AVMatrix): (1) si las dos claves son iguales a las actuales no hace nada; (2) si la clave de PGM cambió y su cámara no es la nueva de PGM ni la de PVW, manda `clear` de esa cámara; (3) igual con la de PVW anterior (si no es la nueva PVW ni la nueva PGM); (4) guarda las claves (singular y plural); (5) manda `program` de la cámara de PGM y después `preview` de la de PVW si es otra; (6) actualiza `_onAir` y manda `status`. Orden de salida: los clear, después program, después preview. (L1884-1918)
- [ ] **MAP-06** Dos escenas mapeadas a la misma cámara: la cámara queda encendida y no se manda clear. (L1892-1893)
- [ ] **MAP-07** Ruta de **varias claves**, `updateTallyStateMulti(pgmClaves, pvwClaves)` (ATEM, vMix, Osee, Roland, TriCaster): convierte claves a cámaras (1–8, sin repetidas, ordenadas); saca de PVW las que están en PGM; deduplica comparando las listas de cámaras (`"1,3"`) con lo último mandado; guarda en el estado **todas** las claves (también las que no tienen cámara) y la primera como singular; manda `{ cameras: pgm, program }` siempre (aunque esté vacía); si PVW tiene cámaras manda `{ cameras: pvw, preview }`, y si está vacía manda `clear` de las que estaban en PVW y no pasaron a PGM (TallyComm ignora un preview vacío, y un PVW a negro, barras o un reproductor dejaba la última cámara en verde); actualiza `_onAir` y manda `status`. (L1920-1962)
- [ ] **MAP-08** PGM le gana a PVW: una cámara al aire nunca se muestra en preview (en las dos rutas y además en `_atemBuses`). (L389-393, L1914, L1937-1939)
- [ ] **MAP-09** La dedup de la ruta múltiple se reinicia en `clearAllTally`, al cerrar Osee y al terminar una prueba, para que tras reconectar se mande todo de nuevo. (L1046, L1877, L2335)
- [ ] **MAP-10** Transiciones: ATEM y Osee ponen los dos lados al aire mientras dura la transición (MAP-13). OBS, RGBlink y AVMatrix no las ven (una sola escena o entrada en PGM). (L379-380, L748-751)
- [ ] **MAP-11** Keys, DSK y compuestos que **sí** dan tally: ATEM (keyers upstream y downstream al aire ponen su fuente de relleno en PGM); vMix (todas las entradas marcadas al aire, también las de overlays); Osee (MultiSource expandido en sus ventanas habilitadas); Roland (cada entrada que dice `onair`); TriCaster (todas las `INPUTn` de la lista o con `on_pgm`). (L382-387, L639-649, L732-768, L1146-1157, L1322-1369)
- [ ] **MAP-12** Fundido a negro (FTB): solo AVMatrix apaga todo el tally con el FTB (AVM-10). ATEM, Osee y las demás no lo miran. (L1600-1603)
- [ ] **MAP-13** Lo que no da tally (limitaciones a decidir en la 2.0): otras M/E y SuperSource de ATEM; escenas anidadas y fuentes dentro de escenas en OBS; fuentes dentro de capas M/E en TriCaster (limitación documentada por Vizrt). (L373, L1325-1326)
- [ ] **MAP-14** Sobre la UI: tras cada cambio de bus se manda `status` con las claves y las cámaras de los dos buses (API-07). (L1917, L1961)

## 9. OBS Studio (OBS)

- [ ] **OBS-01** Conexión por WebSocket a `ws://<obsHost>:<obsPort>` (protocolo obs-websocket v5). Registra «Conectando a OBS en <url>…» (`logConnecting`). (L1728-1736)
- [ ] **OBS-02** Tiempo máximo: 5 s hasta el saludo (`Hello`); si vence, cierra y falla con «Timeout al conectar a OBS (5s)». El temporizador se apaga al llegar el saludo, no al quedar identificado. (L1751-1754, L1773)
- [ ] **OBS-03** Saludo (op 0): registra «OBS WebSocket v<versión> detectado» y responde `Identify` (op 1) con `rpcVersion: 1` y `eventSubscriptions: 4` (solo la categoría de escenas). (L1772-1782)
- [ ] **OBS-04** Autenticación si el saludo la pide: sin contraseña cierra y falla con «OBS requiere contraseña»; con contraseña calcula `secret = base64(sha256(contraseña + salt))` y `auth = base64(sha256(secret + challenge))`. (L1776-1780)
- [ ] **OBS-05** Identificado (op 2): conectado; `obsVersion` = versión RPC negociada; `deviceLabel` = «OBS WebSocket v<rpc>»; registra «Conectado a OBS ✓» (`logConnected`) y manda `status`. (L1785-1793)
- [ ] **OBS-06** Estado inicial: pide a la vez `GetSceneList`, `GetCurrentProgramScene` y `GetCurrentPreviewScene` (si este falla, por ejemplo sin Studio Mode, PVW queda vacío). La lista de escenas se **invierte** (OBS la da de abajo hacia arriba). Guarda PGM y PVW, registra «<n> escenas detectadas» (`logScenes`), manda `scenes` y `status`, y manda tally de PGM y, si es otra escena, de PVW. Si algo falla: «Error leyendo estado inicial: <error>» (aviso) y la conexión sigue. (L1794-1810)
- [ ] **OBS-07** Pedidos (op 6, `obsCall`): id `r<n>` creciente; si el socket no está abierto falla en el acto con «No conectado a OBS»; la respuesta (op 7) resuelve con `responseData` o falla con el comentario de OBS o «OBS error»; tiempo máximo 5 s, «Timeout en <pedido>». (L1813-1819, L1824-1836)
- [ ] **OBS-08** Evento `CurrentProgramSceneChanged`: aplica la nueva PGM con la PVW actual y, **120 ms después**, vuelve a pedir la PVW; si cambió, la aplica (en Studio Mode OBS mueve el preview después del corte). (L1839-1848)
- [ ] **OBS-09** Evento `CurrentPreviewSceneChanged`: aplica la nueva PVW con la PGM actual. (L1849-1850)
- [ ] **OBS-10** Evento `SceneListChanged`: vuelve a pedir la lista, la invierte, registra «Lista de escenas actualizada (<n>)» (`logScenesUpdated`) y manda `scenes`. Errores ignorados. (L1851-1857)
- [ ] **OBS-11** Usa la ruta de una clave (MAP-05) con el nombre de la escena como clave. (L1841, L1846, L1850)
- [ ] **OBS-12** Errores y cierre: error antes de conectar → falla con el texto del error; cierre antes de conectar → «Conexión cerrada inesperadamente» (también con contraseña incorrecta); cierre ya conectado → desconectado, «OBS desconectado» (`logDisconnected`), `status` y reconexión si no fue manual. (L1739-1765)
- [ ] **OBS-13** Desconectar: `terminate()` del socket. Las respuestas pendientes de `obsCall` no se limpian (pendiente conocido). (L2104, L2141, L2264)
- [ ] **OBS-14** Sin latido propio: un TCP medio abierto no se detecta. Pendiente conocido. (—)
- [ ] **OBS-15** En la prueba se puede mandar la contraseña escrita; se usa solo para esa prueba y después se restaura la anterior. (L2289-2291, L2331)

## 10. vMix (VMX)

- [ ] **VMX-01** Conexión TCP a `vmixHost:vmixPort` (por defecto `127.0.0.1:8099`), sin autenticación. Registra «Conectando a vMix en <host>:<puerto>…». (L536-548)
- [ ] **VMX-02** Tiempo máximo 5 s: «Timeout al conectar a vMix (5s)». (L564-567)
- [ ] **VMX-03** Al conectar: «Conectado a vMix ✓» (`logConnected`); lista genérica de 8 entradas `input_1`…`input_8` («Input N»); auto-mapeo; manda `scenes` y `status`; envía `SUBSCRIBE TALLY\r\n` (vMix manda el tally solo desde ahí). (L569-595)
- [ ] **VMX-04** Recepción: acumula texto UTF-8; si pasa de 10 240 caracteres se queda con los últimos 2048 (contra datos malformados); separa líneas por `\r\n`. (L597-602, L624-629)
- [ ] **VMX-05** Línea `TALLY OK <dígitos>` → tally; línea que empieza con `SUBSCRIBE OK` → «vMix: suscripción a tally activa ✓». Las demás se ignoran. (L630-635)
- [ ] **VMX-06** Tally: un carácter por entrada, `0` libre, `1` al aire, `2` preview. Toma **todas** las entradas en `1` (vMix marca también las que están en overlays de la entrada al aire; antes solo se tomaba la primera y los demás de un PiP salían sin tally) y todas las `2`. Ruta múltiple. (L638-649, L661)
- [ ] **VMX-07** Si el texto de tally trae más entradas que la lista, la lista crece (nunca se achica, nombres genéricos) y se manda `scenes`; las entradas nuevas no se auto-mapean. Nombres reales vía `XML`: pendiente conocido. (L651-659)
- [ ] **VMX-08** Error ya conectado: «vMix error: <error>» (aviso) y deja que el cierre lo maneje (antes se marcaba caído en el error y el cierre ya no reconectaba ni apagaba el tally: un reinicio de la switcher lo dejaba desconectado para siempre). Cierre antes de conectar: «Conexión cerrada»; ya conectado: «vMix desconectado» (`logDisconnected`), `status`, reconexión. (L604-620)
- [ ] **VMX-09** Desconectar: manda `UNSUBSCRIBE TALLY\r\n` y destruye el socket. (L664-670)
- [ ] **VMX-10** Sin latido: un TCP medio abierto no se detecta. Pendiente conocido. (—)

## 11. Blackmagic ATEM (ATM)

- [ ] **ATM-01** Conexión con `atem-connection` (`new Atem()`, `connect(host)`), UDP 9910, sin autenticación. Registra «Conectando a ATEM en <host>:9910…». (L396-406, L511)
- [ ] **ATM-02** Tiempo máximo 10 s: destruye la instancia y falla con «Timeout al conectar a ATEM (10s)». (L409-419)
- [ ] **ATM-03** Evento `error`: siempre registra «ATEM error: <error>» (error); si aún no conectó, falla con ese texto. (L421-433)
- [ ] **ATM-04** Evento `connected` (solo el primero cuenta): modelo = `productIdentifier` o «ATEM»; registra «Conectado a <modelo> ✓» (`logConnected`). No guarda `deviceLabel`, así que la prueba de ATEM devuelve `device: null`. (L435-443)
- [ ] **ATM-05** Lista de entradas: solo las externas (`internalPortType === 0`), clave `input_<id>`, nombre = `longName` del equipo o «Input <id>», con `inputId`, ordenadas por id. (L445-457)
- [ ] **ATM-06** Auto-mapeo: entrada id → cámara id (sin tope en 8). (L459-467)
- [ ] **ATM-07** Tally inicial: al conectar ya calcula los buses y los manda. (L469-474)
- [ ] **ATM-08** Cálculo de buses (`_atemBuses`), solo M/E 1: PGM = `programInput`; PVW = `previewInput`; si hay transición en curso (`transitionPosition.inTransition`) el preview también va a PGM (la entrada saliente sigue al aire); cada keyer upstream al aire suma su `fillSource` a PGM; cada keyer downstream al aire suma `sources.fillSource` a PGM; solo números enteros positivos, sin repetidos; PVW sin las de PGM; ordenadas; claves `input_N`. Rellenos internos (color, reproductor) quedan sin cámara. (L359-394)
- [ ] **ATM-09** Cambios: en `stateChanged` recalcula solo si alguna ruta tocada contiene `video.mixEffects.0.programInput`, `previewInput`, `upstreamKeyers`, `video.downstreamKeyers` o `video.mixEffects.0.transitionPosition` (esta cambia en cada cuadro mientras se mueve la palanca; la dedup deja salir solo los cambios reales). Sin la de transición, la cámara entrante pasaba toda la transición sin rojo. Ruta múltiple. (L490-509)
- [ ] **ATM-10** Evento `disconnected` estando conectado: desconectado, «ATEM desconectado» (`logDisconnected`), `status`, reconexión si no fue manual. (L481-488)
- [ ] **ATM-11** Si `connect()` falla antes de conectar: falla con su mensaje. (L511-520)
- [ ] **ATM-12** Desconectar: `disconnect()` y `destroy()`, ignorando errores. (L524-530)
- [ ] **ATM-13** La librería reconecta sola cada 1 s además de la reconexión del bridge: ver Anexo C (dos instancias). Pendiente conocido (id por conexión). (L405-406, L435-437, L481-488)
- [ ] **ATM-14** Riesgo para la 2.0: en Go no hay una librería ATEM madura; para el tally alcanza saludo, program, preview, transición, keyers y nombres (CLAUDE.md §19). (—)

## 12. NewTek/Vizrt TriCaster (TRI)

- [ ] **TRI-01** Conexión: `tricasterHost`, puerto (por defecto 80), entradas = `tricasterInputs` acotado a 1–16 (8 por defecto). Registra «Conectando a TriCaster en <host>:<puerto> (<n> entradas)…». Requiere la contraseña de LivePanel **deshabilitada**. (L1203-1213)
- [ ] **TRI-02** Saludo `GET /v1/version` (4 s): 401 o 403 → «LivePanel password está habilitado. Deshabilítalo en Admin Tools.»; 404 se acepta (firmware viejo, versión «v1 API»); otro código no 200 → «HTTP <código>»; 200 → el contenido de `<version>` o el cuerpo, recortado a 80 caracteres. Éxito: «TriCaster <versión> ✓». El error queda como «TriCaster: <error>». (L1215-1219, L1243-1278)
- [ ] **TRI-03** Al conectar: lista genérica de `n` entradas, auto-mapeo, `scenes` y `status`; lee el tally una vez y abre el WebSocket de avisos. (L1221-1241)
- [ ] **TRI-04** Lectura del tally: `GET /v1/dictionary?key=tally` (el diccionario de Companion, una columna por entrada) y, si no sirve, `key=shortcut_states`. Tiempo máximo declarado 2 s (ver Anexo C). (L1280-1288)
- [ ] **TRI-05** Si `tally` no da 200: «TriCaster: sin diccionario `tally` — usando shortcut_states» (aviso) y cambia de clave sin volver a leer en el momento. Si `tally` da 200 pero sin columnas: «TriCaster: el diccionario `tally` no trae columnas — usando shortcut_states», mismo cambio. (L1293-1309)
- [ ] **TRI-06** Fallas: código no 200 con `shortcut_states` o error de red suman una falla; con 5 seguidas, «TriCaster: <motivo> — desconectando», se cierra, se marca caído y se reconecta. Una lectura buena pone el contador en 0. (L1299, L1302, L1317-1319, L1371-1379)
- [ ] **TRI-07** Diccionario `tally`: cada `<column …>` con `name="INPUTn"`; `on_pgm` y `on_prev` valen si son `1` o `true` (atributos en cualquier orden, sin distinguir mayúsculas); sin ninguna → «no es este formato». Ruta múltiple. (L1348-1369, L1312-1315)
- [ ] **TRI-08** `shortcut_states`: busca `name="program_tally" value="…"` y `preview_tally`; los valores son listas separadas por `|`; toma **todas** las `INPUTn` (sin repetidas, ordenadas) y descarta BFR, DDR, VIRTUAL y M/E. Antes solo se tomaba la primera. Ruta múltiple. (L1322-1346)
- [ ] **TRI-09** Avisos: WebSocket `ws://<host>:<puerto>/v1/change_notifications`; al abrir, «TriCaster change_notifications WS conectado ✓»; cualquier mensaje que contenga `shortcut_states` (sin distinguir mayúsculas) dispara una lectura; error: «TriCaster WS error: <error>». (L1381-1395)
- [ ] **TRI-10** Si el WebSocket se cierra con la conexión viva: «TriCaster WS cerrado — fallback a polling» y lee el tally cada 1,5 s. No vuelve a abrir el WebSocket. (L1396-1406)
- [ ] **TRI-11** Desconectar: cierra el WebSocket, para el sondeo, contador en 0 y vuelve a probar `tally` en la próxima conexión (puede ser otro equipo). (L1409-1414)
- [ ] **TRI-12** Acepta cualquier número de `INPUTn`, aunque pase de la cantidad configurada (la lista solo muestra `n`). (L1332-1333, L1360-1362)
- [ ] **TRI-13** Equipos: TC1, TC2 Elite, TC Mini, VMC1, 410 Plus, 8000, Vectar con firmware Advanced Edition 8.x. Sin probar con hardware real. (L1191-1193)

## 13. Roland Smart Tally (ROL)

- [ ] **ROL-01** Conexión: `rolandHost` (por defecto `192.168.0.1`), puerto `rolandPort` (80), entradas = `rolandInputs` acotado a 1–20 (8). Sin autenticación. Registra «Conectando a Roland Smart Tally en <host>:<puerto> (<n> entradas)…». (L1061-1071)
- [ ] **ROL-02** Saludo: `GET /tally/1/status` con 4 s; éxito: «Roland respondió input 1 → <estado> ✓»; falla: «Roland: <error>». (L1073-1077, L1102-1108)
- [ ] **ROL-03** Pedido por entrada: `GET /tally/<n>/status`; código no 200 → «HTTP <código>»; cuerpo recortado y en minúsculas; vencido → «timeout». Por defecto 1,5 s. (L1112-1130)
- [ ] **ROL-04** Tras el saludo: lista genérica de `n` entradas, auto-mapeo, `scenes`, `status`; sondeo cada 250 ms y el primero en el acto. (L1078-1100)
- [ ] **ROL-05** Sondeo: pide todas las entradas en paralelo (1,5 s cada una) y, cuando terminan todas, calcula los buses de una vez (si cada respuesta actualizara por su cuenta, la dedup se desarmaba). `onair` → PGM, `selected` → PVW, `unselected` u otro → nada. Varias pueden estar al aire (PinP, split). Ruta múltiple. (L1132-1158, L1174)
- [ ] **ROL-06** Una entrada cuyo pedido falló se toma como apagada en ese ciclo. Ver Anexo C. (L1151-1153)
- [ ] **ROL-07** Ciclo sin ninguna respuesta: suma una falla; al llegar a **5**: «Roland: 5 ciclos sin respuesta — desconectado», se cierra, se marca caído y se reconecta. Cualquier respuesta pone el contador en 0. (L1159-1173)
- [ ] **ROL-08** Los sondeos se pueden superponer (cada 250 ms con pedidos de hasta 1,5 s); con 20 entradas son hasta 80 pedidos por segundo. Pendiente conocido. (L1058, L1097)
- [ ] **ROL-09** Desconectar: para el sondeo y pone el contador en 0; los pedidos en vuelo no se cancelan (Anexo C). (L1178-1181)
- [ ] **ROL-10** Modelos: V-60HD, V-1HD, V-1SDI, V-160HD, VR-1HD, VR-3EX, VR-4HD, VR-50HD MKII, VR-120HD, P-20HD, serie XS. Sin probar con hardware real. (L1050-1052)

## 14. Osee GoStream (OSE)

- [ ] **OSE-01** Conexión TCP a `oseeHost:19010` (puerto fijo, por defecto `192.168.1.100`), sin autenticación. Registra «Conectando a Osee GoStream en <host>:19010…». (L799-810)
- [ ] **OSE-02** Tiempo máximo 5 s: «Timeout al conectar a Osee GoStream (5s)». (L826-829)
- [ ] **OSE-03** Trama de envío: `EB A6 00` + largo (UInt16 LE = largo del JSON + 2) + JSON UTF-8 + CRC16-Modbus (UInt16 LE, inicial 0xFFFF, polinomio 0xA001) calculado sobre cabecera, largo y JSON. (L770-792)
- [ ] **OSE-04** Envío: si el socket no existe o está destruido no hace nada; si falla: «Osee send error: <error>». (L794-797)
- [ ] **OSE-05** Al conectar: «Conectado a Osee GoStream ✓» (`logConnected`); vacía la lista de fuentes (la arma `inputList`, no se adivina); manda `status`; prende el keepalive TCP del sistema (10 s). (L831-848)
- [ ] **OSE-06** Vigilancia: cada 5 s, si no llegó nada en 15 s, «Osee: sin respuesta por 15s — reconectando» (`logNoAnswer`), cierra, marca caído y reconecta; si no, pide `pgmTally` (barato y resincroniza el PGM). Hace falta porque la Osee solo habla cuando algo cambia, y cambiar la asignación de entradas la reinicia sin cerrar el TCP: sin esto quedaba «conectado» para siempre. (L697-704, L849-864)
- [ ] **OSE-07** Consultas al conectar, en este orden, todas `{ id, type: 'get' }`: `deviceName`, `inputMode`, `inputList`, `multiSourceWindowCount`, `pgmTally`, `pvwTally`, `pgmIndex`, `pvwIndex`. Solo lectura: nunca manda un `set`. (L866-880)
- [ ] **OSE-08** Recepción: junta los bytes; si pasa de 65 536 se queda con los últimos 8192; busca el inicio `EB A6` (si no está, salta al próximo `EB`); lee el largo; espera la trama completa; el JSON va de 5 a `5 + largo − 2`. **El CRC no se verifica.** Un JSON roto se descarta. Cada dato recibido cuenta como señal de vida. (L884-890, L912-932)
- [ ] **OSE-09** Acepta mensajes de tipo `res` (respuesta a un get), `pus` (aviso de cambio) y `get`; los demás se ignoran. Antes se descartaba `res` y el PGM/PVW de arranque no se leía hasta el primer corte. (L934-940)
- [ ] **OSE-10** `deviceName`: guarda `deviceLabel` (la prueba lo muestra) y registra «Osee: <nombre>». (L942-946)
- [ ] **OSE-11** `inputMode`: registra «Osee: asignación de entradas = <texto>» (`logInputMode`): 0 «4 puertos físicos», 1 a 3 «8 puertos físicos (1/2/3)», otro «modo N». Los IDs no cambian entre modos; cambia qué conector físico va detrás de cada ID (se registra para poder explicar «¿por qué la cam 3 sale como 5?»). (L719-730, L948-952)
- [ ] **OSE-12** `inputList`: texto `"1,2,3,4,4001,…"` → IDs enteros en el orden del equipo (no son un rango contiguo y cambian por modelo: la Duet 8 ISO da 1–4 y 4001–4004). Arma la lista con clave `src_<ID>` y nombre `<posición> · <nombre de la tabla o «ID n»>`; auto-mapea solo las 8 primeras por posición; registra «Osee expone <n> fuentes: <lista>» (`logSources`) y el auto-mapeo (`logAutoMapped`); manda `scenes`. No recalcula el tally. (L954-974)
- [ ] **OSE-13** Tabla de nombres conocidos: 0 Black, 1–4 IN1–IN4, 1000 ColorBar, 1301/1302 MIC1/MIC2, 2001/2002 Color/Color2, 2301 Headphone, 3010 MP, 3011 MPK, 3020 MP2, 3021 MP2K, 4001–4004 AUX1–AUX4, 5001 MultiSource, 9001 Multiview, 10010 PGM, 10011 PVW, 20001 SDIOutput, 21001/21002 HDMIOutput/HDMIOutput2, 22001 USBOutput, 25001 StreamingOutput. Solo para etiquetas. (L706-717)
- [ ] **OSE-14** `multiSourceWindowCount`: guarda la cantidad de ventanas y pide, por cada una, `multiSourceWindowEnable` y `multiSourceWindowSource` con `value: [índice]`. (L976-983)
- [ ] **OSE-15** `multiSourceWindowEnable` / `multiSourceWindowSource` (`[índice, valor]`, también como aviso en vivo): actualiza la ventana y recalcula el tally (el director puede reacomodar el compuesto al aire). (L985-996)
- [ ] **OSE-16** `pgmTally` / `pvwTally`: lista de todo lo que está en el bus (es la API de tally documentada por Osee). Medido: en plena transición `pgmTally` da los dos lados (`IN2 + IN3`) y con un compuesto al aire lo expande solo; puede repetir valores (`[3,3]`). Guarda y recalcula. (L745-755, L998-1004)
- [ ] **OSE-17** `pgmIndex` / `pvwIndex`: una sola fuente (lo que usa Companion); queda como respaldo para firmware que no responde `pgmTally`. Guarda y recalcula. (L1006-1011)
- [ ] **OSE-18** Cálculo del bus: si hay lista de tally la usa, si no la fuente única; cada ID se expande: 5001 (MultiSource) → las fuentes de sus ventanas **habilitadas** que estén en la lista del equipo; cualquier otro ID → `src_<ID>` solo si está en la lista del equipo; sin repetidas. Expandir lo ya expandido no cambia nada. Ruta múltiple. (L757-768, L1014-1033)
- [ ] **OSE-19** Error ya conectado: «Osee error: <error>» (aviso) y el cierre lo maneja. Cierre antes de conectar: «Conexión cerrada»; ya conectado: «Osee GoStream desconectado» (`logDisconnected`), `status`, reconexión. (L892-908)
- [ ] **OSE-20** Desconectar: para la vigilancia, destruye el socket, vacía el búfer, la lista de fuentes (detrás de esa IP puede haber otra switcher la próxima vez), las ventanas, el estado de los buses y la dedup de la ruta múltiple (para reenviar tras reconectar). (L1035-1047)
- [ ] **OSE-21** Equipos: GoStream Deck, Duet, Duet 8 ISO y Duet SDI (firmware ≥ 2.3.0, Duet 8 ISO ≥ 2.1.0). Probado con la Duet 8 ISO real. Varias conexiones de control a la vez (el Switcher Bridge y TallyBridge pueden estar conectados juntos). (L673-688; CLAUDE.md §19)
- [ ] **OSE-22** Para la 2.0 (no está en el código): la Osee da el nombre real de cada fuente con `shortName`/`longName` (medido 27 nov 2026) y en la Duet 8 ISO 4001–4004 son IN5–IN8, no AUX; `gsp.go` del Switcher Bridge ya implementa el protocolo. (docs/TALLYBRIDGE.md)

## 15. RGBlink mini (RGB)

- [ ] **RGB-01** Socket UDP propio en un puerto libre de `0.0.0.0`; destino `rgblinkHost:rgblinkPort` (por defecto `192.168.0.99:1000`); número de secuencia en 0. Registra «Conectando a RGBlink mini en <host>:<puerto>…». (L217-230)
- [ ] **RGB-02** Formato de comando: `<T` + dirección `00` + secuencia (hex de 2, 0–255 y vuelve a 0) + comando + 4 datos + suma de control (suma de los 7 bytes hex mod 256, 2 hex en mayúsculas) + `>`. (L194-206)
- [ ] **RGB-03** Al abrir el socket: «UDP socket abierto» y saludo `68/66/01/00/00`, registrado como «Handshake → <comando>». (L274-282)
- [ ] **RGB-04** El primer paquete que llega (cualquiera) da la conexión por hecha: «RGBlink mini respondió desde <ip>:<puerto> ✓». Si en **4 s** no llega nada, igual se da por conectado: «RGBlink mini: sin respuesta al handshake — esperando paquetes de tally…» (aviso), porque UDP no confirma. (L246-272)
- [ ] **RGB-05** Ya conectado: lista fija de 4 entradas `input_1`…`input_4`, auto-mapeo (`logAutoMapped`), `scenes`; pide el estado cada 1 s con `F1/40/01/00/00` (el estado especial de 22 bytes). (L286-309)
- [ ] **RGB-06** Respuesta de texto de 19 caracteres `<F…>`: comando en 6–7, dato 1 en 8–9, dato 2 en 10–11; si es `68 66 01` registra «RGBlink: dispositivo conectado ✓» (`logConnected`). Las demás se ignoran. (L319-333)
- [ ] **RGB-07** Paquete binario de 22 bytes: byte 0 = PVW y byte 2 = PGM, contados desde 0; solo 0–3 son válidos (→ `input_1`…`input_4`), otro valor = nada. Ruta de una clave. (L335-351)
- [ ] **RGB-08** Paquete de otro largo: «RGBlink: paquete de longitud inesperada (<n> bytes) — ignorado» (aviso). (L353)
- [ ] **RGB-09** Error al enviar: «RGBlink send error: <error>» (aviso); con `logCommands`, registra cada comando (CFG-11). (L208-215)
- [ ] **RGB-10** Sin vigilancia de silencio ni reconexión: un error del socket después de conectar se ignora en silencio y si el equipo se apaga el bridge sigue «conectado» con el tally congelado. La prueba siempre da OK a los 4 s. Pendiente conocido. (L233-244, L258)
- [ ] **RGB-11** Desconectar: para el sondeo y cierra el socket. (L311-317)
- [ ] **RGB-12** Acepta paquetes de cualquier IP en su puerto. Protocolo tomado del módulo de Companion `rgblink-mini`. (L181-185, L260)

## 16. AVMatrix (AVM)

- [ ] **AVM-01** UDP: escucha en `0.0.0.0:19522` (puerto fijo, donde la switcher responde) y envía a `avmatrixHost:19523` (por defecto `192.168.1.110`); entradas = `avmatrixInputs` acotado a 1–16 (4). Registra «Conectando a AVMatrix en <host>:19523 (<n> entradas)…». (L1440-1446, L1475-1489)
- [ ] **AVM-02** Trama (igual de ida y de vuelta): `5A`, largo total (UInt16 LE, incluye el pie), `00` tipo, `00` id, `00` reservado, largo de datos (1 + carga), comando, carga, suma de control (suma de todos los bytes anteriores & 0xFF), `DD`. (L1420-1431, L1448-1466)
- [ ] **AVM-03** Al abrir el puerto: «AVMatrix UDP socket bound to :19522» y pedido de sincronía `FE [01]` (la switcher vuelca todo su estado, PGM y PVW incluidos). (L1566-1571)
- [ ] **AVM-04** Tiempo máximo 5 s (UDP no avisa si el equipo no existe): «Timeout — el switcher no respondió en :19522. Verifica IP y conectividad LAN.» (L1505-1517)
- [ ] **AVM-05** Error del socket antes de conectar (por ejemplo, puerto ocupado): falla con ese texto. Después de conectar, se ignora. (L1492-1503, L1519)
- [ ] **AVM-06** El primer mensaje que llega (de cualquier IP, aunque la trama sea inválida) da la conexión por hecha: «AVMatrix respondió ✓», lista genérica de `n` entradas, auto-mapeo, `scenes`, `status`. (L1521-1543)
- [ ] **AVM-07** Vigilancia cada 1 s: manda sincronía (`FE [01]`) y ping (`FF [01]`); si no llegó nada en **12 s**: «AVMatrix: sin RX por 12s — desconectando» (`logNoAnswer`), cierra, marca caído, reconecta. (L1545-1559)
- [ ] **AVM-08** Validación de lo recibido: al menos 10 bytes, empieza en `5A`, termina en `DD`, largo declarado = largo real, suma de control correcta; si no, se descarta. Cada mensaje (válido o no) cuenta como señal de vida. (L1522, L1575-1583)
- [ ] **AVM-09** Comando `12`: PGM = carga[0] (1–16 → `input_n`, otro → nada), con el PVW actual. Comando `13`: PVW = carga[0], con el PGM actual. Ruta de una clave. (L1585-1599)
- [ ] **AVM-10** Comando `11` con carga[0] = `03`: fundido a negro; si carga[1] ≠ 0 apaga todo el tally (`clearAllTally`); si es 0 no hace nada (no resincroniza). Ver Anexo C. (L1600-1604)
- [ ] **AVM-11** Otros comandos (acuse de sincronía, respuesta al ping) se ignoran. (L1605)
- [ ] **AVM-12** Desconectar: para la vigilancia, cierra el socket, olvida la hora del último mensaje. (L1608-1615)
- [ ] **AVM-13** Equipos confirmados por Companion: HVS0402U, HVS0403U, PVS0403U; probables (misma familia): VS0601/U, MVS0401, PVS0613U/0615, VS0605U, PVS0605U, HVS0203U. Sin probar con hardware real. Protocolo de `lygilygi/companion-module-avmatrix`. (L1432-1438)

## 17. IFB (solo lo que hace bridge.js)

- [ ] **IFB-01** Credenciales propias (`ifbRoom`, `ifbApiKey`) separadas de las del tally, que sobreviven a cada CONECTAR y se guardan a disco. El IFB funciona sin switcher conectada y sin haber guardado la conexión. (L160-164, L2094-2097)
- [ ] **IFB-02** Guardar credenciales: API-17. (L2165-2179)
- [ ] **IFB-03** Token del retorno (`/api/ifb/token`): sala = la del cuerpo, si no `ifbRoom`, si no `tallyRoom`; clave = la del cuerpo, si no `ifbApiKey`, si no `tallyApiKey`; URL = `tallyUrl` o `https://tallycomm.com`, sin barra final. Validaciones (400): sin sala «Configurá la sala antes de iniciar el retorno IFB»; sin clave «Configurá la API Key del evento antes de iniciar el retorno IFB»; URL que no empieza con http(s) «Configurá una URL válida de TallyComm antes de iniciar el retorno IFB»; clave con caracteres > 255 «API Key inválida». Pide `POST <url>/api/ifb/bridge-token` con `x-tallycomm-key` y `{ room }`, tiempo máximo 8 s. Si la respuesta no es JSON: `{ error: 'Respuesta IFB inválida de TallyComm' }`. Si TallyComm responde error: registra «IFB return no disponible: <error o código>» (`logIfbTokenFail`) y devuelve el mismo código y cuerpo. Si responde bien: devuelve el cuerpo (URL de LiveKit, sala aislada, nombre del track, identidades de Talent). Tiempo vencido: 502 «Tiempo agotado al pedir el retorno IFB»; otra falla de red: 502 «No se pudo conectar al servicio IFB»; las dos se registran (`logIfbTokenNetworkFail`). (L2181-2223)
- [ ] **IFB-04** Proxies del cue del Director (`/api/ifb/cue-token` → `/api/ifb/cue-bridge-token`; `/api/ifb/cue-state` → `/api/ifb/cue-state`): mismas sala, clave y URL que IFB-03. Validaciones (400): «Configurá la sala antes de usar cue IFB», «Configurá una API Key válida antes de usar cue IFB» (vacía o con caracteres > 255), «Configurá una URL válida de TallyComm antes de usar cue IFB». Pide `POST` con `x-tallycomm-key` y `{ room }`, 8 s; devuelve **siempre** el código y el cuerpo de TallyComm (JSON roto → `{ error: 'Respuesta cue IFB inválida de TallyComm' }`); 502 «Tiempo agotado al consultar cue IFB» o «No se pudo conectar al servicio cue IFB». No registra nada en el log. (L2225-2254)
- [ ] **IFB-05** El destino del IFB es siempre `tallyUrl` (SEG-09); el renderer no llama a la nube directamente (evita una excepción de CORS en pleno show). (L2181-2192)
- [ ] **IFB-06** El audio no pasa por bridge.js: captura, mezcla, duck y publicación están en el renderer (`ifb-return.js` pide el token a API-18; `ifb-cue.js` consulta API-20 en bucle y pide API-19). bridge.js no arranca ni para el IFB, y DESCONECTAR, la prueba y la reconexión del tally no lo tocan. (L60-82, L2181-2254)
- [ ] **IFB-07** Sirve localmente el SDK de LiveKit y los dos módulos del IFB sin caché (API-04, API-05). (L68-82)
- [ ] **IFB-08** Sirve la sonda de captura `/spike` (API-03), que no publica nada. (L60-67)
- [ ] **IFB-09** Guardar la config del IFB manda `status`, así la UI ve sala y clave nuevas (van dentro de `config`). (L2177)

---

## Anexo A · Rutas y eventos SSE

| Método | Ruta | Para qué | Quién la usa | Ítem |
|---|---|---|---|---|
| GET | `/` | Página de la app (`bridge-ui.html`) | Electron / navegador | API-01 |
| GET | `/assets/*` | Logos de las marcas (caché 1 día) | UI | API-02 |
| GET | `/spike/*` | Sonda de captura de audio, opcional | UI con `?ifb-spike=1` | API-03 |
| GET | `/vendor/livekit-client/*` | SDK de LiveKit local | UI | API-04 |
| GET | `/ifb-return.js` | Módulo del retorno IFB (sin caché) | UI | API-05 |
| GET | `/ifb-cue.js` | Módulo del cue del Director (sin caché) | UI | API-05 |
| GET | `/events` | Canal SSE: `status`, `scenes`, `log`, `tally` | UI | API-06 |
| GET | `/api/status` | Estado + `savedConfig` | Electron (arranque) | API-16 |
| POST | `/api/connect` | Conectar a una switcher | UI | API-11 |
| POST | `/api/disconnect` | Desconectar y apagar el tally | UI | API-12 |
| POST | `/api/mapping` | Asignar o quitar cámara a una escena/entrada | UI | API-13 |
| POST | `/api/probe` | Probar una dirección sin conectar | UI (PROBAR) | API-14 |
| POST | `/api/discover` | Buscar switchers en la red | UI (BUSCAR) | API-15 |
| POST | `/api/ifb/config` | Guardar sala y clave del IFB | UI | API-17 |
| POST | `/api/ifb/token` | Proxy a `/api/ifb/bridge-token` | `ifb-return.js` | API-18 |
| POST | `/api/ifb/cue-token` | Proxy a `/api/ifb/cue-bridge-token` | `ifb-cue.js` | API-19 |
| POST | `/api/ifb/cue-state` | Proxy a `/api/ifb/cue-state` | `ifb-cue.js` | API-20 |
| — | `/api/test` | **Ya no existe** (lo reemplazó `/api/probe`); la doc todavía lo lista | — | Anexo C |

| Evento SSE | Forma del dato | Cuándo | Ítem |
|---|---|---|---|
| `status` | `{ connected, connecting, error, obsVersion, pgmScene, pvwScene, pgmCam, pvwCam, pgmScenes, pvwScenes, pgmCams, pvwCams, version, config, history }` | Al abrir el canal, en cada cambio de conexión o de bus | API-07 |
| `scenes` | `{ scenes: [...], mapping: {...} }` | Al abrir el canal, al conectar, al cambiar la lista o un mapeo | API-08 |
| `log` | `{ msg, type, ts, key?, params? }` | Cada `log()` | API-09 |
| `tally` | `{ camera \| cameras, bus, room, ok, status? , error? }` | Cada pedido a TallyComm | API-10 |

Llamadas salientes del motor: `POST <tallyUrl>/api/tally` (TC), `POST <tallyUrl>/api/ifb/bridge-token`,
`/api/ifb/cue-bridge-token` y `/api/ifb/cue-state` (IFB), y `discover()` de `discover.js` (CON-09).

## Anexo B · Tiempos y números

| Qué | Valor | Línea |
|---|---|---|
| Puerto local | 4000 o `TALLYBRIDGE_PORT`, solo 127.0.0.1 | L18, L2394, L2399 |
| Cámara máxima de TallyComm | 8 (rango válido 1–8) | L26, L1866 |
| Direcciones por switcher en el historial | 6 | L1674 |
| Sala del IFB, largo máximo | 64 caracteres | L2171 |
| Pedido a TallyComm (tally), tiempo máximo | 4 s | L2023 |
| Pedidos de tally a la vez | 1 (cola en serie) | L1990-2001 |
| Pedido de token o cue IFB, tiempo máximo | 8 s | L2199, L2237 |
| Prueba: espera tras conectar | 900 ms | L2310 |
| Prueba: umbral para «permiso de Red local» | `EHOSTUNREACH` en < 500 ms (solo Mac) | L2320 |
| Apagado al salir, espera máxima | 2 s | L2431 |
| Reconexión: primera espera | 4 s | L1618 |
| Reconexión: crecimiento y tope | ×2 hasta 30 s, sin límite de intentos | L1645 |
| OBS: tiempo hasta el saludo | 5 s | L1751-1754 |
| OBS: tiempo por pedido | 5 s | L1830-1834 |
| OBS: relectura del PVW tras cambio de PGM | 120 ms | L1843-1848 |
| OBS: suscripción de eventos | 4 (categoría escenas) | L1775 |
| OBS: versión RPC | 1 | L1775 |
| vMix: tiempo de conexión | 5 s | L564-567 |
| vMix: entradas iniciales | 8 | L577 |
| vMix: búfer | > 10 240 caracteres → últimos 2048 | L600 |
| ATEM: tiempo de conexión | 10 s | L409-419 |
| ATEM: reconexión propia de la librería | cada 1 s (`atem-connection`) | librería |
| ATEM: puerto | UDP 9910 (fijo, de la librería) | L403 |
| Osee: puerto | TCP 19010 (fijo) | L695 |
| Osee: tiempo de conexión | 5 s | L826-829 |
| Osee: keepalive TCP del sistema | 10 s | L848 |
| Osee: sondeo de vigilancia | 5 s (`pgmTally`) | L703, L851-864 |
| Osee: silencio para darlo por caído | 15 s | L704, L853 |
| Osee: búfer | > 65 536 bytes → últimos 8192 | L888 |
| Osee: auto-mapeo | primeras 8 fuentes | L967 |
| Osee: ID del compuesto MultiSource | 5001 | L737 |
| Roland: sondeo | cada 250 ms | L1058 |
| Roland: pedido por entrada | 1,5 s | L1116, L1139 |
| Roland: saludo | 4 s | L1075 |
| Roland: ciclos sin respuesta para darlo por caído | 5 | L1059 |
| Roland: entradas | 1–20, 8 por defecto | L1069 |
| TriCaster: saludo | 4 s | L1217 |
| TriCaster: lectura del diccionario | 2 s declarado (sin manejador) | L1287 |
| TriCaster: fallas seguidas para darlo por caído | 5 | L1200 |
| TriCaster: sondeo de respaldo sin WebSocket | 1,5 s | L1201 |
| TriCaster: entradas | 1–16, 8 por defecto | L1211 |
| TriCaster: versión mostrada | máximo 80 caracteres | L1271 |
| RGBlink: puerto | UDP 1000 | L191 |
| RGBlink: entradas | 4 fijas | L192 |
| RGBlink: espera del saludo (después se da por conectado) | 4 s | L247-256 |
| RGBlink: sondeo de estado | cada 1 s | L304-308 |
| RGBlink: secuencia | 0–255, vuelve a 0 | L203 |
| AVMatrix: puertos | envío UDP 19523, escucha 19522 | L1443-1444 |
| AVMatrix: tiempo de conexión | 5 s | L1507-1517 |
| AVMatrix: vigilancia | cada 1 s (sincronía + ping) | L1445 |
| AVMatrix: silencio para darlo por caído | 12 s | L1446 |
| AVMatrix: entradas aceptadas | lista 1–16 (4 por defecto); PGM/PVW 1–16 | L1483, L1590 |
| Electron: sondeo de arranque de `/api/status` | 300 ms, luego cada 150 ms, hasta 40 intentos (en `electron-main.js`) | fuera |

## Anexo C · Posibles bugs y dudas

### C1. Conviene corregir en la 2.0

1. **Sondeos en vuelo encienden cámaras después de apagar todo.** `rolandPollAll` (y una lectura en curso de TriCaster) no comprueban que la conexión siga siendo la misma. Tras DESCONECTAR, los pedidos que estaban en vuelo (hasta 1,5 s; con sondeo cada 250 ms casi siempre hay uno) terminan, llaman a `updateTallyStateMulti` con la dedup ya reiniciada por `clearAllTally` y **vuelven a encender** las cámaras al aire. Peor en la prueba: al terminar, `probing` ya es falso y esos resultados **mandan tally real** a la sala configurada. Hace falta un id por conexión (pendiente conocido). (L1132-1176, L1284-1320, L2139-2148, L2323-2337)
2. **OBS: el tally inicial no queda registrado.** Al conectar se manda con `sendTally` directo, que no actualiza `_onAir` ni filtra cámaras > 8. Si se desconecta o se pierde OBS antes del primer cambio de escena, `clearAllTally` no apaga esa cámara y queda en rojo. Además `pgmScenes`/`pvwScenes` quedan vacías y el `status` muestra `pgmCams: []` aunque haya cámara en PGM. (L1801-1807, L1965-1968, L1690-1693)
3. **ATEM: dos instancias al reconectar.** `atem-connection` reconecta sola cada 1 s. Al caer, el bridge además programa su reconexión y crea otro `Atem` sin destruir el anterior. La instancia vieja, al volver, ya no pone `connected = true` (su `connected` solo vale la primera vez) pero sigue mandando `stateChanged`: tally saliendo con la UI en «desconectado», y después dos conexiones manejando el tally. Pendiente conocido. (L405-406, L435-437, L481-488, L1635)
4. **Ruta de una clave: los clear se calculan con el mapeo actual, no con lo enviado.** En OBS, RGBlink y AVMatrix, si el operador cambia el mapeo de la escena al aire, el siguiente corte manda `clear` de la cámara nueva (que nunca se encendió) y la vieja queda en rojo hasta desconectar. Usar `_onAir` (lo enviado) para calcular qué apagar, y reenviar al remapear. (L1894-1902, L2155-2163)
5. **AVMatrix: el FTB se deshace solo (probable).** La vigilancia pide sincronía cada 1 s y la switcher vuelca su estado: el PGM vuelve a encender la cámara en menos de 1 s durante el fundido (o parpadea cada segundo si el volcado trae también el FTB). Al salir del FTB no se pide sincronía. Confirmar con hardware. (L1546-1549, L1600-1603)
6. **Roland: una entrada que no respondió se toma como apagada.** Si se cae un solo pedido, esa cámara pierde el rojo un ciclo aunque siga al aire (parpadeo). Conservar el último estado de cada entrada mientras el resto responde. (L1151-1157)
7. **RGBlink no detecta la pérdida:** se da por conectado a los 4 s sin respuesta, ignora los errores del socket después de conectar, no tiene vigilancia de silencio ni reconexión, y la prueba siempre da OK. Pendiente conocido. (L246-258, L304-308)
8. **TriCaster:** (a) la lectura del diccionario declara `timeout: 2000` pero no tiene manejador de `timeout`, así que un pedido colgado nunca termina ni cuenta como falla; (b) al pasar a `shortcut_states` no se vuelve a leer en el momento: el tally queda viejo hasta el próximo aviso; (c) el WebSocket solo reacciona a avisos de `shortcut_states`, aunque se esté leyendo `tally`; (d) si el WebSocket se cierra, nunca se vuelve a abrir. (L1285-1288, L1294-1297, L1391, L1396-1406)
9. **Sin latido en vMix, OBS y el WebSocket de TriCaster:** un TCP medio abierto deja «conectado» para siempre. Pendiente conocido. (L536-622, L1728-1822, L1381-1407)
10. **Sin reintentos hacia TallyComm.** Un `clear` perdido por 429, 5xx o red caída deja una cámara encendida; un `program` perdido la deja apagada al aire. Ojo con la cola en serie: con la red caída cada cambio suma hasta 4 s de demora. Pendiente conocido. (L2018-2032, L1990-2001)
11. **Desmapear no se recuerda.** Poner 0 borra la clave y el auto-mapeo la vuelve a asignar en la próxima conexión. El mapeo es único para todas las marcas. `/api/mapping` no valida (acepta `NaN`, negativos, > 8 o `sceneName` ausente, que se guarda como `"undefined"`). (L2155-2163, L291-299)
12. **La prueba no restaura el puerto.** Si se manda `port`, queda cambiado en memoria y se guarda a disco en el siguiente guardado (mapeo o IFB). (L2292-2295, L2329-2331)
13. **Secretos en la vista.** `status` lleva la config entera (API key del tally, API key del IFB y contraseña de OBS en memoria) por SSE y por `/api/status`, que además repite la API key. El comentario de `/api/ifb/token` dice que la clave no se expone al renderer, pero ya la tiene. Las claves se guardan en texto plano (0600). En la 2.0: Llavero / Administrador de credenciales, y la vista solo ve si hay clave, no la clave. (L1722, L2185, L2388)
14. **Config no atómica:** un corte a mitad de la escritura deja el JSON roto y el próximo arranque vuelve a los defaults (pierde mapeos e historial) sin avisar en la UI. Escribir a un temporal y renombrar. (L113-117, L107)
15. **Puerto ocupado tira el proceso** (`listen` sin manejador de error) y no hay manejador de excepciones no capturadas: una caída deja el tally encendido. Pendiente conocido. (L2399)
16. **CONECTAR no se protege:** no valida `switcher` (un texto desconocido conecta a OBS y queda guardado), permite dos CONECTAR a la vez, y si falla la config nueva queda en memoria sin reconexión. PROBAR y BUSCAR no se excluyen entre sí (una prueba de AVMatrix durante una búsqueda choca en el puerto 19522). (L2065-2130, L2273-2276, L2345-2353)
17. **Sin sala no hay reconexión automática** y no se avisa: `scheduleReconnect` sale sin registrar nada. (L1628)
18. **OBS:** no maneja `SceneNameChanged` (renombrar una escena rompe su mapeo por nombre) ni `StudioModeStateChanged` (al apagar Studio Mode el PVW queda viejo); contraseña incorrecta sale como «Conexión cerrada inesperadamente» (no se traduce el código de cierre 4009); `obsVersion` guarda la versión RPC (1), no la de OBS, y la prueba muestra «OBS WebSocket v1»; el tiempo máximo de 5 s se apaga con el saludo, así que si OBS nunca confirma la identificación la conexión queda colgada. (L1751-1754, L1773, L1785-1791, L1838-1858)
19. **`deviceLabel` solo lo ponen OBS y Osee:** la prueba de ATEM (que sabe el modelo), vMix, Roland, TriCaster, AVMatrix y RGBlink devuelve `device: null`. CONECTAR no lo limpia, así que puede quedar el de una conexión anterior. (L442, L943, L1791, L2113)
20. **Traducción incompleta:** varios mensajes que el operador lee no tienen clave (LOG-04) y los errores de `state.error` y de las rutas salen siempre en español. Además están en voseo («Configurá», «copiá»). En la 2.0: todo por catálogo de idiomas (EN/ES).
21. **Osee:** la vigilancia solo vuelve a pedir `pgmTally`, no `pvwTally`; al llegar `inputList` no se recalcula el tally; los nombres son de la tabla fija («5 · AUX1» para la IN5 de la Duet 8 ISO): usar `shortName`; el auto-mapeo por posición puede asignar cámaras a fuentes que no son cámaras si un modelo las lista en `inputList`; el CRC no se verifica. (L863, L954-974, L925)
22. **ATEM:** auto-mapeo sin tope de 8 (distinto de Osee); solo M/E 1, sin SuperSource, sin FTB, sin aux. `atem-connection` trae `listVisibleInputs` (`tally.js`), que cubre más casos y sirve de referencia para la 2.0. (L367-394, L459-466)
23. **AVMatrix y RGBlink aceptan paquetes de cualquier IP;** AVMatrix se da por conectado con cualquier paquete, aunque la trama sea inválida, y acepta PGM/PVW 1–16 aunque se hayan configurado menos entradas. Filtrar por la IP configurada. (L260-272, L1521-1528, L1590)
24. **`status` mezcla dos criterios:** `pgmCam`/`pvwCam` salen del mapeo crudo (pueden ser > 8) y `pgmCams`/`pvwCams` pasan por `_camOf`. (L1713-1720)
25. **vMix:** las entradas que aparecen después de conectar no se auto-mapean, la lista nunca se achica y los nombres son genéricos. (L651-659)
26. **Roland:** los sondeos se superponen (pendiente conocido). (L1097)
27. **«Sesión anterior disponible» nunca llega a la UI:** se registra al abrir el puerto, antes de que haya clientes SSE. (L2415)
28. **SSE sin latido ni historial:** quien se conecta tarde no ve el log anterior. (L2051-2063)
29. **Documentación desactualizada** (`docs/TALLYBRIDGE.md`): lista `/api/test` (no existe) y no lista `/api/probe`, `/api/discover`, `/api/ifb/cue-token`, `/api/ifb/cue-state`; dice que vMix y TriCaster toman el primer input (ahora todos); que el puerto de Roland es fijo (es configurable); y que «los 8 handlers delegan a `updateTallyState`» (cinco usan la ruta múltiple). El comentario de L1924-1925 («the other seven switchers keep using the single-key path») también quedó viejo.
30. **`_lastMultiPgm` se declara después de usarse** (L1926, usado en L1046 y L1877): funciona porque solo se llama después de cargar el módulo, pero es el mismo riesgo de zona muerta temporal que advierte el comentario de L740-743. No aplica en Go; se nombra para que no se copie el orden.

### C2. Conviene replicar (raro a primera vista, pero deliberado)

1. **Fallar a oscuras:** toda pérdida de la switcher apaga todo el tally antes de reintentar (CON-05).
2. **Apagar antes de cerrar** al DESCONECTAR y al CONECTAR a otro evento, en la sala vieja (CON-02, CON-04, TC-08).
3. **Cola en serie** hacia TallyComm, en el orden de la switcher (TC-07).
4. **PVW vacío → clear de los que salieron**, porque TallyComm ignora un preview vacío; **PGM vacío sí se manda** (TC-03, MAP-07).
5. **PGM le gana a PVW** (MAP-08).
6. **La prueba nunca manda tally ni aparece como conexión** (CON-10), y restaura lo que tocó (salvo el puerto: C1-12).
7. **Sin conexión automática al abrir** (VAR-04).
8. **La contraseña de OBS nunca va al disco** (CFG-06); en la 2.0, al Llavero.
9. **El auto-mapeo no pisa lo que puso el operador** (MAP-02).
10. **Osee:** pedir `inputList` en lugar de suponer un rango; preferir `pgmTally` sobre `pgmIndex`; expandir MultiSource; aceptar `res` y `pus` (OSE-09 a OSE-18).
11. **ATEM:** la transición pone los dos lados al aire y los keyers ponen su relleno al aire; mirar `transitionPosition` (ATM-08, ATM-09).
12. **El historial solo guarda direcciones que conectaron** (CFG-13).
13. **El IFB nunca toma la URL del pedido**, y sus credenciales sobreviven a CONECTAR (SEG-09, IFB-01).
14. **Controlar que la API key sea ByteString** antes de mandarla, con un mensaje que diga de dónde copiarla (TC-06).

### C3. Dudas que no se pudieron confirmar leyendo

1. Si el volcado de estado de AVMatrix tras la sincronía incluye el estado del FTB y en qué orden (define si C1-5 apaga, enciende o parpadea).
2. Con qué nombre avisa el WebSocket de TriCaster un cambio en el diccionario `tally` (si no menciona `shortcut_states`, hoy no se relee).
3. Si la Osee siempre responde en el orden de las consultas (si `pvwTally` llegara antes que `inputList`, el PVW quedaría vacío hasta el próximo cambio, porque `inputList` no recalcula).
4. Si `shortcut_states` de TriCaster siempre trae `name` antes que `value` (la búsqueda depende de ese orden).
5. Que TallyComm acepte `{ cameras: [], bus: 'program' }` como «nada en PGM» (el código lo da por hecho).
6. ATEM, TriCaster, Roland, RGBlink, AVMatrix y vMix nunca se probaron con hardware real en la 1.5.15 (CLAUDE.md §19); los comportamientos de esas secciones salen del código y de los módulos de Companion.
