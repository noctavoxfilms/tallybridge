# Ficha de TallyBridge en la Microsoft Store

Borrador (22 dic 2026; textos y paquete al día el 1 ene 2027). **No se envía a revisión sin el visto bueno de Javier.** El paquete sale del trabajo «paquete» de
`.github/workflows/windows.yml` (`TallyBridge-Store-x64.msix`, sin firma: lo firma Microsoft).

| Dato | Valor |
|---|---|
| Producto | TallyBridge, Store ID `9PDH11J1PG0C` |
| Precio | Gratis, sin compras dentro de la app |
| Categoría | Diseño multimedia, «Producción de fotos y vídeos» |
| Mercados | Todos |
| Sitio web | https://tallycomm.com/bridge |
| Privacidad | https://tallycomm.com/privacy |
| Soporte | hello@tallycomm.com |
| Sistema | Windows 10 versión 2004 (19041) o posterior, x64 |
| Fecha límite del nombre | 22 mar 2027 |

## Estado del borrador en Partner Center (22 dic 2026)

**Puesto el 1 ene 2027 en Partner Center:** textos con «IFB y retorno de programa» y 12 cámaras, capturas de la 2.0.4 en los tres idiomas y notas para el
revisor. El paquete que va es el 2.0.4.0 (armado 53241986996, commit `20478c0`, md5 `114c1167949ed461ea6e742ca5634a78`, certificación de Microsoft en verde);
lo arrastró Javier y está validado, solo para «Windows 10/11 Desktop». Las seis secciones dicen «Completado» y las credenciales están puestas; faltan la prueba frente a la laptop y su sí para enviar. Una captura se cambia subiendo la imagen en su mismo recuadro: conserva su texto.

| Sección | Estado |
|---|---|
| Precios y disponibilidad | Completa: gratis, todos los mercados |
| Propiedades | Completa |
| Descripciones | Completas: inglés (Estados Unidos), español (España) y español (México), con 4 capturas cada una |
| Opciones de envío | Completas: no se publica hasta apretar «Publicar ahora», aunque Microsoft lo apruebe; con la justificación de `runFullTrust` |
| Notas para el revisor | Guardadas, sin credenciales («Información adicional sobre pruebas») |
| Paquetes | Completa: `TallyBridge-Store-x64.msix` 2.0.4.0, validado; el 2.0.0.0 se quitó |
| Clasificación por edades | Completa (IARC 10.4): apta para todo público, con «Interacción de usuarios». Tipo «Todos los demás»; «Sí» a que los usuarios interactúan por voz (el Cue) y a que se limita a invitados (sala y PIN); el resto, «No» |
| Credenciales del evento de prueba | Puestas por Javier (1 ene 2027): `Room` y `Key` del evento «Demo Show». Si se cambia la clave del switcher de ese evento, hay que cambiarla también ahí |

Al llenar una descripción: las palabras clave no se guardan si son lo último que se tocó (cambiar otro campo después, y
recién ahí guardar), y una que coincide con el principio de una sugerencia se borra al apretar Enter. Por eso la de México
lleva «tally light» en lugar de «tally».

## Español

**Descripción breve:** Lleva el tally de tu switcher y el IFB y retorno de programa a tu equipo con TallyComm.

**Descripción:**

TallyBridge conecta tu switcher de video con TallyComm, el sistema de tally e intercomunicación para teléfonos. Cuando
cambias de cámara, cada camarógrafo ve en su pantalla si está al aire (rojo) o en previo (verde).

Conéctalo en un minuto: escribe la sala y la clave de tu evento, elige tu switcher y asigna cada entrada a una cámara. Si no
sabes la dirección del switcher, TallyBridge lo busca en tu red.

También lleva el IFB y retorno de programa a presentadores, talento y corresponsales: les envía el audio de programa y la voz del director, que baja el programa solo
mientras habla. Funciona con cualquier entrada de audio del equipo y no necesita un switcher conectado.

Funciona con OBS Studio, vMix, Blackmagic ATEM, NewTek/Vizrt TriCaster, Roland Smart Tally, Osee GoStream, RGBlink mini y
AVMatrix.

TallyBridge es un complemento: necesitas un evento de TallyComm, que se crea en tallycomm.com.

TallyBridge no está afiliada a los fabricantes mencionados. Sus nombres y logos pertenecen a sus dueños.

**Características:**
- Tally en tiempo real para hasta 12 cámaras
- Ocho marcas de switchers y software de producción
- Búsqueda de switchers en la red
- IFB y retorno de programa para el talento, con la voz del director
- Se reconecta sola si se corta el switcher o la red
- Apaga el tally al salir: ninguna cámara queda en rojo por error
- Sigue en la bandeja aunque cierres la ventana
- En español y en inglés

**Términos de búsqueda:** tally; switcher; ATEM; OBS; vMix; IFB; intercom

## English

**Short description:** Sends your switcher's tally and the IFB and program feed to your crew with TallyComm.

**Description:**

TallyBridge connects your video switcher to TallyComm, the tally and intercom system for smartphones. When you switch cameras,
each operator sees on their phone whether they are on air (red) or in preview (green).

Set it up in a minute: enter your event's room and key, pick your switcher and assign each input to a camera. If you don't know
the switcher's address, TallyBridge finds it on your network.

It also carries the IFB and program feed to presenters, talent and reporters: program audio plus the director's voice, which lowers the program only while the
director is speaking. It works with any audio input on your PC and doesn't need a switcher connected.

Works with OBS Studio, vMix, Blackmagic ATEM, NewTek/Vizrt TriCaster, Roland Smart Tally, Osee GoStream, RGBlink mini and
AVMatrix.

TallyBridge is a companion app: you need a TallyComm event, which you create at tallycomm.com.

TallyBridge is not affiliated with the manufacturers listed. Their names and logos belong to their owners.

**Features:**
- Real-time tally for up to 12 cameras
- Eight brands of switchers and production software
- Finds switchers on your network
- IFB and program feed for talent, with the director's voice
- Reconnects by itself if the switcher or the network drops
- Turns tally off when you quit, so no camera is left red by mistake
- Keeps running in the tray when you close the window
- In English and Spanish

**Search terms:** tally; switcher; ATEM; OBS; vMix; IFB; intercom

## Para el revisor de Microsoft (en inglés)

**Notes for certification.** La sala y la clave del evento de prueba se crean el día del envío y las pone Javier en
Partner Center, en la tabla «Credenciales» y no en la nota; no van en este archivo (el repositorio es público). TallyComm borra los eventos que llevan 30 días sin cambios.

> TallyBridge is a companion app for TallyComm (tallycomm.com). No sign-in is needed. To test it:
> 1. Open the event window and enter the room and key listed under Credentials.
> 2. Pick OBS Studio (free, obsproject.com) with its WebSocket server enabled in Tools > WebSocket Server Settings, or any
>    supported switcher on the same network. Assign an input to camera 1 and connect.
> 3. Switch scenes in OBS: the camera tile turns red in TallyBridge.
> 4. For the IFB and program feed, choose any audio input and press Start IFB. Windows may ask for microphone access at that point.
>    Audio is sent only while the event is live.
> Closing the window keeps the app in the tray, because it is used during live shows. Quit from the tray icon or from Settings.

**Why runFullTrust** (capacidad restringida, hay que justificarla al enviar):

> TallyBridge is a WinUI 3 desktop app. It runs two helper programs included in the package (the switcher engine and the audio
> process) and talks to video switchers on the local network over TCP and UDP. It does not require administrator rights.

## Capturas

En `capturas/`, cuatro por idioma (1472 × 781; la Store pide 1366 × 768 o más), con datos de prueba: Osee simulada, evento
local y entradas de audio de mentira. Se vuelven a sacar en un minuto con
`node pruebas/estudio/estudio.mjs --tienda <carpeta>` (hace falta la app suelta en la laptop).

| Archivo | Texto en español | Texto en inglés |
|---|---|---|
| `1-al-aire` | El tally de tus 8 cámaras y el audio para tu talento, en una sola ventana | Tally for your 8 cameras and your talent's audio in one window |
| `2-cue` | El director habla y el programa baja solo | The director speaks and the program ducks automatically |
| `3-marcas` | Ocho marcas de switchers y software, y búsqueda en tu red | Eight brands of switchers and software, plus network search |
| `4-entradas` | Usa cualquier entrada de audio del equipo | Use any audio input on your PC |

## Antes de enviar

- El paquete: artefacto `TallyBridge-Store-x64` de la última corrida en verde. La certificación de Microsoft corre sola después
  (trabajo «certificacion»). La marca «Blocked executables» es opcional: solo cuenta para el modo S de Windows.
- Subir la versión (`TallyBridge.csproj` y `Package.appxmanifest`) si ya se envió esa misma.
- Crear el evento de prueba para el revisor y poner sala y clave en «Credenciales» (lo hace Javier).
- Lo que falta del borrador está arriba, en «Estado del borrador».
