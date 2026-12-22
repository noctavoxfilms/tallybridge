# Un evento completo, sin tocar nada

`estudio.mjs` abre en la Mac el TallyComm de verdad (una copia temporal de `~/Documents/TallyComm`, con una cuenta de
prueba), un LiveKit local, y el Director y el Talent en navegadores. El Director inicia el evento, manda Cue, pausa, reanuda
y termina; en el Talent se mide el sonido que llega (nivel, tono, huecos). Unos 25 s. No toca el servidor real.

    node estudio.mjs --ifb <tallybridge-ifb>                                      # Talent en el Chrome de la Mac
    node estudio.mjs --ifb <tallybridge-ifb> --talent android --serie <equipo>    # Talent en el Chrome del teléfono
    node estudio.mjs --ifb ./ifb-laptop.sh   --talent android --serie <equipo>    # el audio sale de la laptop con Windows
    node estudio.mjs --app $PWD/app-laptop.sh                                     # el evento entero con la app de Windows

`--fotos <carpeta>` guarda las pantallas; `--mantener` deja todo abierto. El `tallybridge-ifb` de la Mac se arma con
`cmake -S windows/ifb -B <carpeta> && cmake --build <carpeta>`. Manda un tono de 440 Hz: el teléfono suena.

**Con `--app`** (alrededor de un minuto y medio), la app `app20` de la laptop entra a ese evento con una configuración
aparte y una entrada de audio de mentira, que se elige en el menú: espera el evento, publica sola, ventana angosta, Cue,
pausa, la entrada que se desenchufa, sin permiso de micrófono, el aviso con la ventana oculta, «Detener IFB» desde la
bandeja, el programa del audio que se cae, el fin, un segundo evento solo con el Cue y salir al aire. En cada momento se
lee lo que dice la ventana; el sonido que llega al Talent se mide al empezar y después de cada falla. Los ajustes de Javier
se apartan al abrir y vuelven al cerrar. `app-laptop.sh` traduce cada momento a una orden de
`windows/pruebas/sesion.sh`. La laptop se conecta a la Mac (puertos 3100, 7880 y 7881): eso no necesita el permiso de Red
local de macOS, que es para las conexiones que salen.

No prueba la app instalada en el teléfono (usa el Chrome del teléfono) ni un micrófono de verdad: para eso, `windows/pruebas/ifb/real.ps1`.

## El teléfono por Wi-Fi (Samsung Galaxy A13, vinculado el 22 dic 2026)

1. En el teléfono: Opciones de desarrollador → Depuración inalámbrica (se apaga sola con facilidad).
2. En la Mac, el servidor de `adb` tiene que abrirse en una pestaña de Terminal abierta a mano, y quedar ahí:
   `adb kill-server; adb server nodaemon`. Abierto desde una sesión de Claude Code, macOS lo cuenta como un programa aparte,
   sin permiso de Red local, y da «No route to host» aunque Terminal lo tenga. Con cable USB no hace falta.
3. `adb devices` da el nombre para `--serie`. El puerto cambia cada vez que se enciende la depuración.
