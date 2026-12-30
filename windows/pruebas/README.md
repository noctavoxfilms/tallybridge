# Probar la 2.0 en la laptop Windows

Laptop de pruebas de Javier: Windows 11 Pro 25H2, `javi.local` (la dirección cambia según el Wi-Fi: `donde.sh` la
encuentra y los guiones la usan), usuario `javie`, con el Control inteligente de
aplicaciones **apagado** para desarrollar (18 dic 2026; se vuelve a encender en Seguridad de Windows para probar la
versión de la Store). Se entra por SSH con la llave `~/.ssh/id_ed25519_windows_pruebas` (solo desde la red de la casa).
El servicio `sshd` arranca solo con la laptop (desde el 22 dic 2026). Si no contesta: `Start-Service sshd` en una
terminal de administrador. **No desinstalar OpenSSH.Server**: reinstalarlo tarda más de 15 minutos.

1. Bajar el artefacto del último armado: `gh run download <id> -n TallyBridge-Windows-x64-prueba -D <carpeta>/app`,
   comprimirlo como `app20.zip` y copiarlo: `scp … app20.zip javie@javi.local:Downloads/TallyBridge-pruebas/app20.zip`.
2. `./correr.sh abrir.ps1 MOTW=0`: lo descomprime en `Downloads\TallyBridge-pruebas\app20`, lo abre en la sesión de
   Javier (una tarea programada «Interactive») y muestra los procesos, el registro de la app
   (`%LOCALAPPDATA%\TallyBridge\prueba-windows.txt`), los bloqueos de Windows (CodeIntegrity 3077/3033) y los errores
   del visor de eventos. `MOTW=1` marca cada archivo como bajado de internet, como el Explorador al descomprimir.
3. `./correr.sh captura.ps1`: captura **solo la ventana** de TallyBridge (PrintWindow) en `%TEMP%\tb-ventana.png`;
   traerla con `scp 'javie@javi.local:AppData/Local/Temp/tb-ventana.png' .`. Con `CUAL=menu` captura la ventana más
   chica de la app (un diálogo abierto) copiando la pantalla.
4. `./correr.sh motor.ps1`: corre el motor solo (`status`) y dice si Windows lo bloqueó y en qué estado está el
   Control inteligente.
5. `./correr.sh ui.ps1 ACCION=…`: lee y aprieta los controles por UI Automation, en la sesión de Javier. **Nunca para
   escribir claves.** Acciones (detalle al principio del script):
   - `lista`, `clic:<nombre>`, `elegir:<nombre>=<opción>`, `tamano:<ancho>x<alto>`: la ventana principal.
   - `barra`: los botones de la barra de tareas y de la bandeja.
   - `bandeja:TallyBridge` abre el menú del ícono con un clic de verdad (Windows 11 guarda los íconos nuevos en
     «Mostrar íconos ocultos»: el script abre ese panel). Deja la foto del ícono en `%TEMP%\tb-icono.png` y la del
     menú en `%TEMP%\tb-menu.png`, y lista sus botones. `bandeja:TallyBridge=Salir de TallyBridge` además aprieta ese
     botón.
   - La foto del menú la toma el mismo script: cualquier otro proceso que se abra en la sesión (otro `ui.ps1`,
     `captura.ps1`) le saca el foco y el menú se cierra, como debe.
6. `./correr.sh en-sesion.ps1 B64=<script en base64>`: corre un script cualquiera en la sesión de Javier (por SSH no se
   ven las ventanas del escritorio) y muestra lo que escribe.

7. `./sesion.sh`: varias órdenes seguidas en la sesión de Javier, sin abrir un proceso por cada una (alrededor de 1 s
   en vez de 8). `--escuchar` la abre, `--orden <guion>` manda una y espera su respuesta, `--traer <archivo> <destino>` baja una
   foto de `%TEMP%` y `--fin` la cierra. Las órdenes usan `ventana.ps1`: `App`, `Textos`, `Ifb`, `Toca '<botón>'`,
   `Foto '<archivo>'`, `FotoMenu`, `Tamano`, `Aviso`. Tampoco para escribir claves.
8. `./correr.sh ifb/abrir-app.ps1 SIM=…`: abre la app para mirar el IFB. `SIM=0`, la configuración de Javier; `SIM=1`, una
   aparte, con una Osee simulada y entradas de audio de mentira; `SIM=2 URL= SALA= CLAVE=`, el evento del estudio.

**La escala de la pantalla** (24 dic 2026): la laptop está al 125 %. `Tamano` y la ventana que abre `ifb/abrir-app.ps1`
van en píxeles de la app (1200 de ancho son 1500 reales), y las fotos salen de ese tamaño real. A 1200 reales la app
apila las dos columnas y las franjas de falla quedan arriba, fuera de lo que lee `Ifb`: así fallaron tres pasos del
estudio. Las capturas de la Store (`TIENDA=`) siguen con su tamaño fijo.

**Entradas de audio de mentira:** con `TALLYBRIDGE_IFB_ENTRADAS=<archivo>`, `tallybridge-ifb.exe` lee de ahí sus entradas
(`id|nombre|canales|bus|micrófono 0/1|nivel en dBFS`, o `denied` / `failed`) y les pone un tono. Se puede cambiar el archivo
con la app abierta: quitar la línea es desenchufarla.

## Todas las marcas sin tener los equipos (29 dic 2026)

`core/cmd/marcas` hace de equipo de cada marca en su puerto de fábrica (y de TallyComm en `127.0.0.1:4788`). Se compila en
la Mac con `GOOS=windows GOARCH=amd64 go build -trimpath -o marcas.exe ./cmd/marcas`, se copia a `Downloads\TallyBridge-pruebas`
y la app se abre con una configuración aparte que apunte a ese TallyComm. Los dos recorridos aprietan los botones de la
ventana y dejan una foto por paso:

- `./sesion.sh marcas.ps1 'MARCAS=obs=OBS Studio,atem=Blackmagic ATEM'`: elige la marca, conecta, comprueba una sola cámara
  al aire y una en previa, y que al desconectar se apaguen. De a dos marcas (unos 25 s): `sesion.sh` corta a los 30 s.
- `./sesion.sh fallas.ps1 PARTE=1` y `PARTE=2`: dirección equivocada, OBS con contraseña, el equipo que se cae y vuelve,
  limpiar el registro y la búsqueda sin resultados.
- «Buscar» de verdad: `core/cmd/simular -osee 0.0.0.0:19010` en la Mac hace de Osee en la red.

## Conversiones de tipo con Native AOT

`algo.Presenter is OverlappedPresenter` o `x.Parent is Grid` pueden dar **falso sin avisar** en la app compilada (lo más
probable: .NET ya soltó su envoltorio del objeto de WinUI y arma otro de un tipo más general). Así, el 22 dic 2026 la ventana no tenía tamaño
mínimo y el menú de la bandeja salía con barra de título. Guardar siempre la referencia propia (`_marco`, `_cabeza`) en vez
de convertir lo que devuelve WinUI.

## La caída del motor

`caida/` prueba sin laptop lo que hace la app si el motor se cierra solo: el código de la app que no usa WinUI
(`Motor.cs`, `Puente.cs`) con el motor de verdad, una Osee simulada y un TallyComm falso. En la Mac,
`caida/correr-mac.sh` (unos 20 s); en GitHub, el trabajo «caida» de `windows.yml`.

En la laptop, con la app conectada: `Stop-Process -Name tallybridge-motor -Force` (no hace falta estar en la sesión de
Javier). Tiene que verse la franja naranja un instante y volver el tally; el registro anota «el motor se cerró solo» y
«motor: Bien».

## Que no se congele

`./correr.sh estres.ps1 CARPETA=app20 SEG=180`: exige a la app (la Osee simulada corta cada 40 ms, .NET limpia la memoria
muy seguido, se leen los controles todo el tiempo) y avisa si la ventana deja de contestar. Necesita `simular.exe` en
`Downloads\TallyBridge-pruebas`: `cd core && GOOS=windows GOARCH=amd64 go build -o simular.exe ./cmd/simular`. Usa una
configuración aparte: no toca la de Javier ni su sala. Correrlo al cambiar de versión de .NET o del Windows App SDK.
`GIRO=<segundos>` cambia el tamaño de la ventana solo durante ese rato, y `ANCHO=1000` lo hace sin cruzar los 960 px.

Así se confirmó el congelamiento del 22 dic 2026: con .NET 8 la app se congelaba (una vez sola, y con esta prueba a los
32 s) dentro de `ComWrappers.DetachNonPromotedObjects`, en una limpieza de memoria. Es de .NET 8 con Native AOT, no de
nuestro código: ahí la lista de objetos de WinUI no lleva candado, y desde .NET 9 sí. Con .NET 10 pasó 3 minutos con la
misma exigencia. La memoria se estabiliza en unos 100 MB (4.500 cortes, `LEER=0 GC=normal`).
Cruzando los 960 px todo el tiempo (`SEG=45 LEER=0`), 93 MB; antes de reusar las filas de entradas llegaba a 154.

## El IFB (`tallybridge-ifb.exe`, en `windows/ifb`)

El audio va en un programa aparte, con el mismo protocolo del motor. Usa el SDK oficial de LiveKit para C++ (1.13.2) y la
mezcla de la Mac portada a C++ (`mezcla.hpp`): si se cambia un valor en un lado, se cambia en el otro.

- **La mezcla:** `pruebas.exe`, las mismas pruebas de la Mac. El 22 dic 2026 se comparó además muestra por muestra con la
  de Swift, con el duck, el Cue y el limitador trabajando: diferencia máxima 0,000001.
- **De punta a punta, sin equipos:** `ifb/prueba.py <tallybridge-ifb> <simular> <livekit-server>` (unos 25 s). LiveKit
  local, TallyComm simulado, y tres copias del programa: el puente, un Talent y un Director. Mira niveles, cortes, que un
  desconocido no oiga, el duck, el lease, un Talent quitado y devuelto, la caída del servidor y los errores. `VECES=40`
  repite el caso de quitar y devolver a un Talent. Corre en
  GitHub (trabajo «ifb») y en la Mac: `cmake -S windows/ifb -B <carpeta> && cmake --build <carpeta>`.
- **Con el evento real:** `./correr.sh ifb/real.ps1` después de reemplazar `__MODO__`, `__ENTRADA__`, etc. con `sed`. Atiende
  también el Cue: el botón del Director funciona. Hay que correrlo directo por SSH, no con `en-sesion.ps1`: por SSH se ven
  las entradas reales de la laptop (el micrófono Realtek) y en la sesión de Windows App no aparece ninguna.
- **Un evento completo automático**, con el Samsung como Talent, o con la app entera en la laptop:
  `pruebas/estudio/README.md`.

Probado el 22 dic 2026 con el servidor real: un tono desde la laptop a la app 2.2.8 del Samsung, y Javier hablando cinco
veces desde el Director del iPhone (el programa baja y vuelve, sin cortes). El micrófono de la laptop, solo medido.

Dos fallas del SDK de C++ (vistas en el código de la 1.13.2 y de la 1.15.0) que el nuestro rodea: `onTrackPublished` llega
sin la publicación, y al avisar una desuscripción le dice al servidor que ya no quiere la pista. Además, dentro de un aviso
no hay que hacer llamadas que esperen respuesta (el SDK advierte que se traban): todo pasa por `TaskQueue`. `livekit.dll`
necesita el runtime de Visual C++: el armado lo deja al lado.

## El paquete de la Store (`paquete.ps1`)

`./correr.sh paquete.ps1 HACER=instalar|actualizar|abrir|ver|quitar`, con los `.msix` del artefacto `TallyBridge-Store-x64` en
`Downloads\TallyBridge-pruebas\paquete`. Usa la copia `TallyBridge-prueba-x64.msix`, con otra identidad y sin firma: se instala
con `-AllowUnsigned`, sin certificados ni modo de desarrollador. Por SSH, Windows no deja instalar (`0x80070005`, «Failed to
initialize PLM»): el guion lo hace en la sesión de Javier. El evento entero con ella: `PAQUETE=1` en `pruebas/estudio`.
Después de probar el caso de «usuario nuevo», borrar `LocalCache\Roaming\.tallybridge` y `LocalCache\Local\TallyBridge\ajustes.txt` de la
carpeta del paquete: si quedan, tapan la configuración de siempre y la app abre sin sala (`HACER=ver` los muestra).

- **La carpeta propia tapa a AppData:** si la copia instalada ya creó una configuración suya, no ve la de siempre.
- **Los avisos de Windows que oscurecen la pantalla** (Firewall, reinicio pendiente) se comen los clics de mouse; lo que va por
  UI Automation sigue funcionando. No se cierran ni se leen: los contesta Javier.

## Al salir

Al salir, el registro de la app anota lo que hace el motor («motor al salir: TALLY cam2+4 CLEAR → OK») y con qué
código termina.

Para escribir dentro de la sesión con Windows App: el portapapeles no se comparte, el texto escrito de golpe llega mal
y la «/» sale como «6». Se escribe tecla por tecla y, para algo largo, `irm <ip-de-la-Mac>:<puerto>|iex` contra un
servidor de la Mac que entregue el script en cualquier ruta.
