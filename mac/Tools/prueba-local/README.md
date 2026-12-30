# Prueba local del IFB, sin equipos

Herramientas con las que se probó la 2.0 de punta a punta el 17 dic 2026 (TallyComm `docs/HISTORIAL.md`, sesión 51):
LiveKit de desarrollo, el TallyComm simulado, un tono como audio de programa y un Talent y un Director de prueba.
Nada de esto toca la sala real, la Osee ni el servidor de producción.

## Qué hace cada una

| Archivo | Para qué |
|---|---|
| `tono.swift` | `tono <uid-salida> <hz> <dBFS> <seg-encendido> <seg-apagado> <segundos>`: un tono senoidal a un dispositivo de salida. Mandado a un dispositivo virtual (p. ej. «Microsoft Teams Audio», uid `MSLoopbackDriverDevice_UID`), sirve de audio de programa. |
| `listar.swift` | Lista los dispositivos de audio con su uid. |
| `ventanas.swift` | `ventanas <pid>`: las ventanas en pantalla de un proceso (id, x, y, ancho, alto, capa). |
| `ventana.swift`, `clic.swift` | Una ventana por id y un clic en coordenadas de pantalla. |
| `pulsar.sh` | Aprieta un botón por su texto con la API de accesibilidad. |
| `apretar.swift` | `apretar <pid> <texto>`: lo mismo, sin traer la app al frente (así se sacan las pantallas del tutorial). |
| `lkadmin.py` | `lkadmin.py rooms` / `participants <sala>`: quién está en cada sala del LiveKit local (claves `devkey`/`secret` de `--dev`). |
| `talent.sh` | `talent.sh <log> <segundos>`: un Talent de prueba que escucha el retorno e imprime nivel (dBFS) y frecuencia cada 100 ms. |
| `director.sh` | `director.sh <log> <segundos>`: un Director que publica el Cue (500 Hz, 2 s sí y 2 s no). |

Para medir esperas: `IFB_VENTANA_MS=10 ifbprueba talent …` anota el nivel cada 10 ms con la hora en milisegundos, y un
Director con tono continuo (`… 500 -20 1000 0 <segundos>`); el turno se da y se quita con `POST /sim/ifb` (`lease`).

Compilar los `.swift` con `swiftc -O <archivo>.swift -o <nombre>`. `talent.sh` y `director.sh` usan
`mac/.build/debug/ifbprueba` (`swift build --product ifbprueba` en `mac/`).

## Cómo se arma

1. `livekit-server --dev --bind 127.0.0.1`
2. En `core/`: `go run ./cmd/simular -ifb <clave de prueba>` (puerto 4788). El evento se maneja con
   `curl -X POST http://127.0.0.1:4788/sim/ifb -d '{"started":true,"talent":["prueba-talent-ifb"],"lease":""}'`
   (`lease` = identity del Director que tiene el Cue, p. ej. `prueba-director-ifb-cue`).
3. Una copia de la configuración con `tallyUrl` `http://127.0.0.1:4788`, la misma clave de prueba, sala `PRUEBA` y
   `oseeHost` 127.0.0.1. No guardarla en el repo.
4. La app armada aparte (`TB_APP=dist.noindex/prueba/TallyBridge.app ./build.sh`) y abierta con
   `open -n --env TALLYBRIDGE_CONFIG=<config> --stdout <log> --stderr <log> <app>`. Abrir el binario directo no muestra
   la ventana.
5. `tono` al dispositivo virtual y elegir esa entrada en la app.

## Lecciones

- **La copia de prueba comparte los ajustes con la de Javier** (mismo bundle id): elegir una entrada escribe `ifbInput`.
  Anotar `defaults read com.tallycomm.tallybridge` antes y dejarlo igual al terminar.
- **`livekit-server` no se cierra con el primer SIGTERM** si hay salas activas: mandar dos y comprobar que murió. Si no,
  el siguiente no arranca («address already in use») y el corte no pasó.
- **`pgrep … | head -1` puede devolver una copia vieja** que no se cerró: comprobar que quede una sola.
- **No apretar «Escuchar» por error**: suena por los parlantes de la Mac. Para cortar cualquier sonido, detener `tono`.
- Capturas solo de la ventana de la app (`screencapture -l <id> -o -x`), nunca la pantalla entera.
- El micrófono denegado no se prueba: habría que tocar los permisos de macOS de Javier.
