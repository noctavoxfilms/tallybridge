# Ficha de TallyBridge en la Microsoft Store

Borrador (22 dic 2026). **No se envía a revisión sin el visto bueno de Javier.** El paquete sale del trabajo «paquete» de
`.github/workflows/windows.yml` (`TallyBridge-Store-x64.msix`, sin firma: lo firma Microsoft).

| Dato | Valor |
|---|---|
| Producto | TallyBridge, Store ID `9PDH11J1PG0C` |
| Precio | Gratis, sin compras dentro de la app |
| Categoría | Herramientas multimedia / producción (elegir la más cercana en Partner Center) |
| Mercados | Todos |
| Sitio web | https://tallycomm.com/bridge |
| Privacidad | https://tallycomm.com/privacy |
| Soporte | hello@tallycomm.com |
| Sistema | Windows 10 versión 2004 (19041) o posterior, x64 |
| Fecha límite del nombre | 22 mar 2027 |

## Español

**Descripción breve:** Lleva el tally de tu switcher y el retorno IFB a los teléfonos de tu equipo con TallyComm.

**Descripción:**

TallyBridge conecta tu switcher de video con TallyComm, el sistema de tally e intercomunicación para teléfonos. Cuando
cambias de cámara, cada camarógrafo ve en su pantalla si está al aire (rojo) o en previo (amarillo).

Conéctalo en un minuto: escribe la sala y la clave de tu evento, elige tu switcher y asigna cada entrada a una cámara. Si no
sabes la dirección del switcher, TallyBridge lo busca en tu red.

También lleva el retorno IFB a tu talento: le envía el audio de programa y la voz del director, que baja el programa solo
mientras habla. Funciona con cualquier entrada de audio del equipo y no necesita un switcher conectado.

Funciona con OBS Studio, vMix, Blackmagic ATEM, NewTek/Vizrt TriCaster, Roland Smart Tally, Osee GoStream, RGBlink mini y
AVMatrix.

TallyBridge es un complemento: necesitas un evento de TallyComm, que se crea en tallycomm.com.

TallyBridge no está afiliada a los fabricantes mencionados. Sus nombres y logos pertenecen a sus dueños.

**Características:**
- Tally en tiempo real para hasta 8 cámaras
- Ocho marcas de switchers y software de producción
- Búsqueda de switchers en la red
- Retorno IFB para el talento, con la voz del director
- Se reconecta sola si se corta el switcher o la red
- Apaga el tally al salir: ninguna cámara queda en rojo por error
- Sigue en la bandeja aunque cierres la ventana
- En español y en inglés

**Términos de búsqueda:** tally; switcher; ATEM; OBS; vMix; IFB; intercom

## English

**Short description:** Sends your switcher's tally and an IFB return to your crew's phones with TallyComm.

**Description:**

TallyBridge connects your video switcher to TallyComm, the tally and intercom system for smartphones. When you switch cameras,
each operator sees on their phone whether they are on air (red) or in preview (yellow).

Set it up in a minute: enter your event's room and key, pick your switcher and assign each input to a camera. If you don't know
the switcher's address, TallyBridge finds it on your network.

It also carries the IFB return to your talent: program audio plus the director's voice, which lowers the program only while the
director is speaking. It works with any audio input on your PC and doesn't need a switcher connected.

Works with OBS Studio, vMix, Blackmagic ATEM, NewTek/Vizrt TriCaster, Roland Smart Tally, Osee GoStream, RGBlink mini and
AVMatrix.

TallyBridge is a companion app: you need a TallyComm event, which you create at tallycomm.com.

TallyBridge is not affiliated with the manufacturers listed. Their names and logos belong to their owners.

**Features:**
- Real-time tally for up to 8 cameras
- Eight brands of switchers and production software
- Finds switchers on your network
- IFB return for talent, with the director's voice
- Reconnects by itself if the switcher or the network drops
- Turns tally off when you quit, so no camera is left red by mistake
- Keeps running in the tray when you close the window
- In English and Spanish

**Search terms:** tally; switcher; ATEM; OBS; vMix; IFB; intercom

## Para el revisor de Microsoft (en inglés)

**Notes for certification.** La sala y la clave del evento de prueba se crean el día del envío y las pega Javier en Partner
Center; no van en este archivo (el repositorio es público). TallyComm borra los eventos que llevan 30 días sin cambios.

> TallyBridge is a companion app for TallyComm (tallycomm.com). No sign-in is needed. To test it:
> 1. Open the event window, enter the room and key below.
> 2. Pick OBS Studio (free, obsproject.com) with its WebSocket server enabled in Tools > WebSocket Server Settings, or any
>    supported switcher on the same network. Assign an input to camera 1 and connect.
> 3. Switch scenes in OBS: the camera tile turns red in TallyBridge.
> 4. For the IFB return, choose any audio input and press Start IFB. Windows asks for microphone access at that point.
> Closing the window keeps the app in the tray, because it is used during live shows. Quit from the tray icon or from Settings.

**Why runFullTrust** (capacidad restringida, hay que justificarla al enviar):

> TallyBridge is a WinUI 3 desktop app. It runs two helper programs included in the package (the switcher engine and the audio
> process) and talks to video switchers on the local network over TCP and UDP. It does not require administrator rights.

## Capturas

De 1 a 10 por idioma, en PNG y de 1366 × 768 o más. Faltan. Solo con datos de prueba: ninguna sala, clave ni dirección real.
1. En operación con la Osee: tira de cámaras con una al aire y otra en previo, y el IFB enviando.
2. Sin switcher: las ocho marcas y la búsqueda en la red.
3. El menú de entradas de audio.
4. La ventana angosta.
