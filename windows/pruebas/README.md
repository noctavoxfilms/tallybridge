# Probar la 2.0 en la laptop Windows

Laptop de pruebas de Javier: Windows 11 Pro 25H2, `192.168.0.170`, usuario `javie`, con el Control inteligente de
aplicaciones **apagado** para desarrollar (18 dic 2026; se vuelve a encender en Seguridad de Windows para probar la
versión de la Store). Se entra por SSH con la llave `~/.ssh/id_ed25519_windows_pruebas` (solo desde la red de la casa).
Si el SSH no contesta, la laptop se reinició: el servicio arranca a mano (`Start-Service sshd` en una terminal de
administrador). **No desinstalar OpenSSH.Server**: reinstalarlo tarda más de 15 minutos.

1. Bajar el artefacto del último armado: `gh run download <id> -n TallyBridge-Windows-x64-prueba -D <carpeta>/app`,
   comprimirlo como `app20.zip` y copiarlo: `scp … app20.zip javie@192.168.0.170:Downloads/TallyBridge-pruebas/app20.zip`.
2. `./correr.sh abrir.ps1 MOTW=0`: lo descomprime en `Downloads\TallyBridge-pruebas\app20`, lo abre en la sesión de
   Javier (una tarea programada «Interactive») y muestra los procesos, el registro de la app
   (`%LOCALAPPDATA%\TallyBridge\prueba-windows.txt`), los bloqueos de Windows (CodeIntegrity 3077/3033) y los errores
   del visor de eventos. `MOTW=1` marca cada archivo como bajado de internet, como el Explorador al descomprimir.
3. `./correr.sh captura.ps1`: captura **solo la ventana** de TallyBridge (PrintWindow) en `%TEMP%\tb-ventana.png`;
   traerla con `scp 'javie@192.168.0.170:AppData/Local/Temp/tb-ventana.png' .`. Con `CUAL=menu` captura la ventana más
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

## La caída del motor

`caida/` prueba sin laptop lo que hace la app si el motor se cierra solo: el código de la app que no usa WinUI
(`Motor.cs`, `Puente.cs`) con el motor de verdad, una Osee simulada y un TallyComm falso. En la Mac,
`caida/correr-mac.sh` (unos 20 s); en GitHub, el trabajo «caida» de `windows.yml`.

En la laptop, con la app conectada: `Stop-Process -Name tallybridge-motor -Force` (no hace falta estar en la sesión de
Javier). Tiene que verse la franja naranja un instante y volver el tally; el registro anota «el motor se cerró solo» y
«motor: Bien».

## Al salir

Al salir, el registro de la app anota lo que hace el motor («motor al salir: TALLY cam2+4 CLEAR → OK») y con qué
código termina.

Para escribir dentro de la sesión con Windows App: el portapapeles no se comparte, el texto escrito de golpe llega mal
y la «/» sale como «6». Se escribe tecla por tecla y, para algo largo, `irm <ip-de-la-Mac>:<puerto>|iex` contra un
servidor de la Mac que entregue el script en cualquier ruta.
