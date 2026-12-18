# Inventario de la 1.5.15: lo que la 2.0 no puede perder

Javier aprobó el diseño de TallyBridge 2.0 el 17 dic 2026 y pidió que la versión nativa no pierda ninguna función de
la 1.5.15. Este inventario lista todo lo que hace la 1.5.15, leído del código (commit `860c554`). **La 2.0 está
terminada cuando cada casilla de las tres partes está hecha y probada.** Lo que no figura acá se pierde.

| Parte | Archivo | Qué cubre | Funciones |
|---|---|---|---|
| A | [INVENTARIO-1.5.15-A-motor.md](INVENTARIO-1.5.15-A-motor.md) | `bridge.js`: configuración, conexión, las 8 marcas, envío a TallyComm, mapeo, rutas locales | 220 |
| B | [INVENTARIO-1.5.15-B-ventana.md](INVENTARIO-1.5.15-B-ventana.md) | `bridge-ui.html`, `electron-main.js`, `discover.js`, empaquetado; diccionario EN/ES completo (254 claves) | 131 |
| C | [INVENTARIO-1.5.15-C-ifb.md](INVENTARIO-1.5.15-C-ifb.md) | `ifb-return.js`, `ifb-cue.js`: retorno Program-Minus, Cue del Director, tokens, estados | 122 |
| | | **Total** | **473** |

## Estado al 17 dic 2026

Revisión de cada función contra el código de la 2.0 (rama `v2-nativa`, commit `c56b82d`), con las pruebas de Go y de
Swift y las pruebas de punta a punta de las sesiones 50 y 51 (`TallyComm/docs/HISTORIAL.md`). Cada línea lleva su
nota «Revisión 2.0 (17 dic 2026)»; los anexos, al final de cada parte.

| Parte | Funciones | Hechas y probadas | Hechas, sin prueba | Cambian | No aplican | Parciales | Faltan |
|---|---|---|---|---|---|---|---|
| A · motor | 220 | 130 | 31 | 34 | 17 | 7 | 1 |
| B · ventana | 131 | 34 | 17 | 53 | 10 | 15 | 2 |
| C · IFB | 122 | 55 | 20 | 20 | 16 | 7 | 4 |
| **Total** | **473** | **219** | **68** | **107** | **43** | **29** | **7** |

- **Cambian**: la 2.0 lo hace distinto a propósito (diseño aprobado o una decisión D-xx). **No aplican**: dependían del
  servidor local, de Electron o de Windows. Quedan sin marcar hasta que Javier las apruebe; entonces se marcan con
  «Aprobado por Javier (fecha)». Las de Windows vuelven con la app de Windows.
- Solo la Osee se probó con el equipo real; las otras siete marcas, con simuladores.

### Windows (18 dic 2026)

La app de Windows, repasada contra la parte B (la ventana): [INVENTARIO-WINDOWS.md](INVENTARIO-WINDOWS.md), con una
fila por función, lo que falta en orden de importancia y las dudas para decidir.
- 25 funciones probadas en la laptop con la Osee real.
- 69 hechas sin probar en Windows (21 son del motor, el mismo de la Mac).
- 7 parciales, 2 faltan, 8 esperan al IFB de Windows y 15 no aplican.
- Lo que más pesa: el paquete MSIX para la Store (sin él, Windows bloquea la app) y el IFB. Fuera del inventario: si el
  motor, que en Windows es un proceso aparte, se cae, la ventana no se entera.

### Arreglos de la tarde del 17 dic

La tabla de arriba es la revisión de la mañana. Esa tarde se corrigieron sus fallas y se aplicó lo que Javier decidió:
conectar directo sin PROBAR obligatorio, las ayudas de cada marca de vuelta, la clave en el archivo y la lista de Talent
automática cada 30 s. Cada línea tocada lleva la nota «Ronda del 17 dic 2026 (tarde)»: 42 en total, 8 casillas nuevas.

- Probado de punta a punta en local (LiveKit `--dev`, TallyComm simulado y un tono de 1 kHz por un dispositivo de audio
  virtual): el programa sigue con la ventana cerrada y vuelve después de cortar LiveKit (−19,4 dBFS en el Talent); el Cue
  con sus estados nuevos («conectando», «no disponible» con el motivo en el registro, y la vuelta); la lista de Talent
  sola; la versión, los subtítulos de las marcas y el registro en inglés.
- Encontrado en esa prueba y corregido: salir se trababa con una hoja abierta, y por SIGTERM con el IFB al aire la app no
  salía nunca (IFB-38, ELE-13); el menú de entradas no se podía usar con accesibilidad (IFBST-36); la pérdida del
  retorno salía como «El IFB no pudo iniciar» (ahora es una sola línea con el motivo).
- Sin probar todavía: las ayudas de cada marca en pantalla, el micrófono denegado (habría que tocar los permisos de
  macOS), VoiceOver y los switchers reales que no son la Osee.

### Decisiones y arreglos del 18 dic 2026

Javier decidió lo que quedaba pendiente. Cada línea tocada lleva la nota «Ronda del 18 dic 2026», «Aprobado por Javier
(18 dic 2026)» o «Decidida por Javier (18 dic 2026)».

- **Aprobado tal cual:** sin la prueba aislada de captura (SPK-01, IFBU-07), el limitador igual al de la 1.5 (D-15) y el
  nombre de la Osee sin la posición («IN5», OSE-12).
- **D-13:** el programa se publica sin DTX (con RED).
- **D-18:** la pausa del evento se ve en la columna del IFB («evento en pausa») y queda en el registro. Necesita el cambio
  de index.js (`paused` en `cue-state` y `cue-bridge-token`), que todavía no está en el servidor.
- **Ventana chica (UI-13, MAPU-03, B-07):** Javier no aprobó el mínimo de 980 × 640. Ahora el mínimo es 600 × 460: bajo
  960 px las rutas se apilan, con las franjas de falla fijas arriba.
- **Actualizaciones (ELE-14):** Sparkle, con llave nueva guardada en el disco cifrado de llaves. Nunca instala sola y no
  busca en segundo plano con un switcher o el IFB en uso.
- **B-18:** cerrada sin cambios; el servidor ya corta la sala a 64.

## Cómo se usa

- Cada función tiene un ID (`OSE-12`, `SWU-03`, `CUE-07`) para citarla: «falta OSE-12».
- `- [ ]` pendiente; `- [x]` hecha **y probada** en la 2.0. Se marca en el mismo commit que la prueba, con el nombre
  de la prueba al lado (`osee_test.go: TestOseeMultiSource`) o, si solo se puede con el equipo, la fecha y el equipo.
- Cada parte tiene un Anexo C (o D) con los posibles bugs de la 1.5.15. Los que se corrigen en la 2.0 llevan en el
  código un comentario «Nuevo en la 2.0: …»; los que se copian a propósito, la razón.
- Los números de línea `(L123)` son de la 1.5.15. Si el md5 de un archivo cambió, pueden haberse corrido.

## Dónde vive cada cosa en la 2.0

| Qué | Dónde |
|---|---|
| Motor (marcas, búsqueda, envío a TallyComm, mapeo, configuración) | `core/` (Go), con simuladores en `core/sim/` y pruebas `core/*_test.go` |
| Interfaz en C del motor | `core/capi/` (`tallybridge.h`); la arma `core/build-lib.sh` |
| App de Mac (ventana, barra de menú, IFB con LiveKit) | `mac/` (SwiftUI) |
| App de Windows | `windows/TallyBridge` (WinUI 3, Native AOT) con el motor como `tallybridge-motor.exe` (`core/cmd/motor`); se arma en GitHub. Hasta que salga por la Store, Windows sigue con la 1.5.x |
| Textos en inglés y español | Un solo catálogo, compartido por el motor y las dos apps |
