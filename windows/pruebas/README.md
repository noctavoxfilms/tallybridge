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
   traerla con `scp 'javie@192.168.0.170:AppData/Local/Temp/tb-ventana.png' .`
4. `./correr.sh motor.ps1`: corre el motor solo (`status`) y dice si Windows lo bloqueó y en qué estado está el
   Control inteligente.

Para escribir dentro de la sesión con Windows App: el portapapeles no se comparte, el texto escrito de golpe llega mal
y la «/» sale como «6». Se escribe tecla por tecla y, para algo largo, `irm <ip-de-la-Mac>:<puerto>|iex` contra un
servidor de la Mac que entregue el script en cualquier ruta.
