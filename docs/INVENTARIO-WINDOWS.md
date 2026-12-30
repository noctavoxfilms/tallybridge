# La app de Windows frente al inventario de la 1.5.15 (parte B, la ventana)

Repaso del 18 dic 2026 de las 131 funciones de [INVENTARIO-1.5.15-B-ventana.md](INVENTARIO-1.5.15-B-ventana.md)
contra la app de Windows (`windows/TallyBridge`, rama `v2-nativa`). La especificación son las notas «Revisión 2.0» de
ese archivo: la app de Windows hace lo mismo que la 2.0 de la Mac, salvo lo que solo existe en macOS.

- La parte A (el motor) es el mismo código en Go en las dos apps: lo que hace el motor cuenta para Windows.
- La parte C (IFB): hecha el 22 dic 2026. El audio va en `tallybridge-ifb.exe` (`windows/ifb`) y la app lo maneja
  (`Ifb.cs`, `VistaIfb.cs`). Probada con un evento entero automático en la laptop (`pruebas/estudio`, `--app`) y, antes,
  el audio solo con el servidor real, el Samsung como Talent y Javier como Director.
- **Probada** quiere decir probada en la laptop de pruebas (Windows 11 Pro 25H2) con la Osee real y TallyComm.
- **Hecha** quiere decir que el código está pero no se probó en Windows.

## Resumen

| Marca | Cantidad |
|---|---|
| Probada | 61 |
| Hecha (21 las hace el motor) | 53 |
| Parcial | 2 |
| Falta | 0 |
| No aplica | 15 |
| **Total** | **131** |

**Probado el 29 dic 2026:** las otras 7 marcas (con equipos de mentira: `core/cmd/marcas`), BUSCAR desde la ventana, cambiar el
mapeo, OBS con contraseña, un equipo que se cae y vuelve, y un evento entero de 38 pasos con el talento en un Samsung.
La 2.0.4 armada en GitHub (corrida 52650380961), en la laptop: abre sin bloqueos, PREVIEW cabe en el ancho mínimo, y con un plan
sin IFB sale «El plan de este evento no incluye IFB y retorno de programa. El tally sigue igual.» con el tally andando. El paquete
2.0.4 se instaló encima del 2.0.0: conservó la configuración y el permiso del micrófono.
**Por comprobar en el próximo armado:** al pasar la ventana por angosta, la barra de actividad (con «Registro») desaparecía para los
lectores de pantalla y para las pruebas, aunque se viera. Ahora las rutas y la actividad son zonas propias. Con eso, ver también la
cuenta del registro al limpiar.
**Sin probar en Windows, aunque el código está:** una Osee de verdad con esta versión, y un apagado o cierre de sesión de verdad
(se probó con el aviso simulado).

## Lo que falta, de más a menos importante para un show

1. ~~El paquete (PKG-06, PKG-12, PKG-01)~~. **Armado y probado en la laptop el 22 dic 2026**: 25 MB, x64 (el SDK de LiveKit
   no existe para ARM64), pasa la certificación de Microsoft y un evento entero automático. **Falta enviarlo**, con el visto
   bueno de Javier y antes del 22 mar 2027, o se pierde la reserva del nombre. La ficha: `windows/tienda/ficha.md`.
2. ~~El IFB~~. **Hecho y probado el 22 dic 2026** en la laptop, con entradas de audio de mentira (la sesión de Windows App
   no ve las del equipo). **Falta probar sentado frente a la laptop:** una interfaz de audio de verdad elegida desde la
   app, desenchufarla al aire, «Escuchar» con audífonos y quitar el permiso de micrófono de Windows.
3. ~~El motor se cae y la ventana no se entera~~ (fuera del inventario). **Hecho y probado en la laptop con la Osee
   real el 22 dic 2026** (volvió en 0,55 s). Si `tallybridge-motor.exe` termina solo:
   - La ventana queda a oscuras con una franja y se abre otro motor, que apaga lo que dejó encendido el anterior y
     vuelve a conectar (`resume`, `core/resume.go`).
   - Tercera caída en 2 minutos: apaga las cámaras y deja de reconectar; la franja ofrece «Reconectar».
   - Cuarta, o si el motor no abre: «Tally detenido», avisa que puede haber quedado una cámara encendida y ofrece
     «Reintentar ahora». Con la ventana oculta, además una notificación.
   - No cubre un motor que sigue abierto pero deja de contestar.
   - Prueba: `windows/pruebas/caida` (CI y Mac).
4. **Actualizaciones (ELE-14).** Las da la Store. El paquete pide que nunca se actualice con la app abierta
   (`uap17:UpdateWhileInUse`), pero eso lo entiende Windows 11 24H2 en adelante. Verlo con la primera actualización real.
5. ~~Salir y Acerca de desde la ventana (ELE-15, UI-15)~~. **Hecho el 22 dic 2026**: los dos en Ajustes. «Acerca de»
   lleva las licencias de las letras (OFL) y de la biblioteca del motor. Probados en la laptop.
6. **UI-12.** La vuelta animada del destello del tally (0,2 s), como en la Mac. Solo estético.

## Dudas para decidir

- **Micrófono (ELE-05, ELE-08).**
  - Sin paquete, depende del interruptor de Windows «Permitir que las aplicaciones de escritorio accedan al micrófono».
  - Con MSIX hace falta la capacidad `microphone`.
  - La app no pregunta nada al abrir: la entrada se abre al elegirla y, si Windows no la deja, la franja ofrece «Abrir
    Configuración». Con el paquete, el permiso queda en «preguntar». El 22 dic 2026 se abrió el micrófono de la
    laptop con la identidad del paquete, por SSH: abrió en 148 ms sin preguntar, pero ahí no hay pantalla donde preguntar.
    Falta verlo sentado frente a la laptop (en Windows App no aparece ningún micrófono del equipo).
- **Firewall (SWU-21, DSC-14, DSC-16).**
  - Windows no tiene «Red local», pero su Firewall puede preguntar o bloquear cuando el motor escucha por UDP: el
    19522 de AVMatrix y las respuestas de Bonjour del ATEM. Pasa sobre todo en redes marcadas como públicas.
  - **Resuelto con el paquete (22 dic 2026):** el aviso salía al empezar a publicar el IFB (LiveKit abre puertos), tapaba
    la pantalla y habría vuelto en cada actualización. El manifiesto declara los puertos del motor y del audio.
- **Datos con MSIX (PKG-09, PKG-10, C-30).**
  - Un paquete puede virtualizar lo que la app escribe en `%APPDATA%`.
  - Entonces la 2.0 de la Store dejaría de compartir `tallybridge-config.json` con la 1.5.
  - **Verificado (22 dic 2026):** quien ya tenía la 1.5 sigue con su mismo archivo, y la app lo guarda ahí. Para un usuario
    nuevo queda en la carpeta propia del paquete, que se borra al desinstalar. Ajustes muestra cuál es.
- **Store (ELE-14).** ¿Puede la Store cerrar la app abierta para actualizarla?
- ~~**PKG-01.** ¿Qué nombre de editor y qué nombre visible?~~ **Resuelto el 22 dic 2026.** Los datos del manifiesto:
  - `Identity/Name`: `Noctavox.TallyBridge`
  - `Identity/Publisher`: `CN=10E7CB1D-CABC-47A5-AC6E-46AEDF40924E`
  - `PublisherDisplayName`: `Noctavox`
  - Store ID: `9PDH11J1PG0C`; familia: `Noctavox.TallyBridge_52zwps67ewdh2`
- ~~**MAPU-04.** ¿Se tiñe la fila de una entrada al aire?~~ **Sí, queda teñida** en las dos apps (22 dic 2026).
- **MAPU-07.** La revisión dice que «Detectar por nombre» acepta «camara» sin tilde.
  - En las dos apps la expresión es `(?:cam(?:era)?|cámara)[\s\-_#]*(\d+)`.
  - «Camara 1» sin tilde no coincide.

## Tabla

Siglas de los archivos (en `windows/TallyBridge/`):

| Sigla | Archivo |
|---|---|
| MW | `MainWindow.xaml.cs` |
| VT | `VistaTally.cs` |
| VE | `Ventanas.cs` |
| VI | `VistaIfb.cs` |
| IF | `Ifb.cs` |
| PU | `Puente.cs` |
| ID | `Idioma.cs` |
| MO | `Motor.cs` |
| BA | `Bandeja.cs` |
| MB | `MenuBandeja.cs` |
| TE | `Tema.cs` |
| AP | `App.xaml.cs` |
| CS | `TallyBridge.csproj` |

Lo que empieza con `core/` o `.github/` es del motor o del CI. Los números de línea son del 18 dic 2026; las filas del IFB, del 22 dic, van sin número.

| ID | Windows | Dónde | Nota |
|---|---|---|---|
| UI-01 | Probada | VT; VI; MW | Una sola ventana que pasa sola de configurar a operar, con la columna IFB TALENT a la derecha. |
| UI-02 | Probada | MW | TALLY blanco y BRIDGE rojo, con la versión al lado. |
| UI-03 | Probada | BA:47-64; VT:201-212 | Probado el color del ícono de la bandeja. El texto de estado del encabezado, visto en las 8 marcas (29 dic 2026). |
| UI-04 | Hecha | VT:201-212, 371-379 | Estado como texto (Conectada, Reconectando…, Sin respuesta, Sin switcher, Conectando…). |
| UI-05 | Probada | VE:445-454 | Idioma en Ajustes (Windows no tiene barra de menús). |
| UI-06 | Probada | TE:21-76 | Paleta 2.0, Barlow Condensed y Share Tech Mono. |
| UI-07 | Probada | VT; VI | Configurar: última sesión, marcas e IFB, probados. La búsqueda, desde la ventana (29 dic 2026). |
| UI-08 | Probada | VT; VI | Encabezados TALLY e IFB TALENT, cada uno con su estado. |
| UI-09 | Probada | VT; VI | Encabezado, tira y entradas con la Osee; la columna del IFB al aire con el evento automático. |
| UI-10 | Probada | PU:159-189 | Aplica cada `status` del motor. |
| UI-11 | Hecha | VT:381-382 | Error de conectar en naranja y traducido. La franja de Red local es solo de macOS. |
| UI-12 | Parcial | PU:235-242; VT:90-94, 216 | Destello de 80 ms y franja «El tally no llega». Falta la vuelta animada de 0,2 s. |
| UI-13 | Probada | MW; VT; VI | Bajo 960 px las rutas se apilan, con las franjas fijas arriba. Mínimo 600 × 460. |
| UI-14 | No aplica | MW | La da el sistema; la marca sirve para arrastrar la ventana. |
| UI-15 | Hecha | MW; VE:31 | Ctrl+E, Ctrl+Mayús+L y Enter activa el botón principal. Alt+F4 solo oculta. |
| UI-16 | Probada | VE; VI | Diálogos del evento, la marca, el registro y la guía del audio. |
| SWU-01 | Probada | VE:300-306 | Conectar se habilita con la dirección, sin PROBAR. |
| SWU-02 | Probada | VT:411-414 | «¿No aparece? Elige la marca». |
| SWU-03 | Probada | VT:531-576; PU:55-64 | Grilla 4 × 2 con logo, nombre y modelos, sin nada elegido. |
| SWU-04 | Probada | VE:159-163 | Abre la hoja de la marca y borra la prueba anterior. |
| SWU-05 | No aplica | — | La descartó la revisión 2.0. |
| SWU-06 | Probada | VE:166-195 | Hoja con logo, guía numerada, negritas y mono (Osee). |
| SWU-07 | Probada | PU:40-69; VE:176-287 | OBS: 6 pasos, host y puerto, contraseña solo en memoria. Probada el 29 dic 2026 con un OBS de mentira: sin contraseña, con otra y con la buena. |
| SWU-08 | Probada | PU:40-69; VE:176-251 | ATEM. Con el equipo de mentira (`marcas`). |
| SWU-09 | Probada | PU:40-69; VE:176-262 | vMix. Con el equipo de mentira (`marcas`). |
| SWU-10 | Probada | PU:39-69; VE:176-262 | RGBlink. Con el equipo de mentira (`marcas`). |
| SWU-11 | Probada | VE:159-360 | Osee: guía, Probar y Conectar. |
| SWU-12 | Probada | PU:46-52, 66-69; VE:264-276 | Roland, con la cantidad de entradas. Con el equipo de mentira (`marcas`). |
| SWU-13 | Probada | PU:40-52, 66-69 | TriCaster. Con el equipo de mentira (`marcas`). |
| SWU-14 | Probada | PU:46-52, 66-69 | AVMatrix. Con el equipo de mentira (`marcas`). |
| SWU-15 | Probada | VE:217-229 | La IP guardada o la de fábrica, escrita como valor. |
| SWU-16 | Hecha | VE:229-250 | Las direcciones que conectaron bien. |
| SWU-17 | Probada | VE:300-339; PU:384-413 | Exige dirección; «Probando…». |
| SWU-18 | Probada | VE:300-326 | «GoStream_90743D responde: 11 fuentes». |
| SWU-19 | Hecha | VE:300-326 | «No responde: {error}» en naranja y traducido. |
| SWU-20 | Probada | PU:318-349, 384-413, 470-478 | Tras un fallo de red busca esa marca; reconoce los errores de Windows. Probada el 29 dic 2026. |
| SWU-21 | No aplica | — | Red local es de macOS (ver Dudas: Firewall). |
| SWU-22 | Probada | VT:384-407; PU:288-297 | Última sesión y «Reconectar» con la Osee. |
| SWU-23 | Hecha | PU:318-349; VT:95-98 | Sin evento, franja «Sin evento» con «Conectar el evento». |
| SWU-24 | Hecha | VE:217-287 | La hoja conserva lo escrito mientras está abierta. |
| SWU-25 | Probada | VE:346-357 | Si falla, la hoja queda abierta con el error. Probada el 29 dic 2026: dice qué pasó y qué revisar, sin el texto técnico. |
| MAPU-01 | Probada | VT:161-245 | Tira de 8: CAM 2 al aire y CAM 4 en preview. |
| MAPU-02 | Probada | VT:147, 155; PU:69 | «Escenas de OBS» o «Entradas», con su ayuda. |
| MAPU-03 | Probada | VT:281-309 | Dos columnas, una bajo 960 px. |
| MAPU-04 | Probada | VT:255-264, 319-357 | Número, nombre recortado y luz PGM/PVW; la fila se tiñe. |
| MAPU-05 | Probada | VT:340-348; PU:360-363 | «Ninguna» y CAM 1 a 8. Cambiado con vMix: la entrada 2 a CAM 5; el tally siguió al cambio. |
| MAPU-06 | Hecha | PU:191-203; VT:288 | Fuentes del evento `scenes`; «Esperando las entradas…». |
| MAPU-07 | Probada | VT:148-153; PU:365-382 | Solo OBS. El botón sale aunque no haya escenas (la Mac lo oculta). «Detectar por nombre» asignó Cam 1 a 3. |
| MAPU-08 | Hecha (motor) | core/osee.go | Auto-mapeo del motor al conectar. |
| TCU-01 | Probada | VE:79-107 | Sala en mono y clave oculta (se ve mientras se aprieta el ojo). |
| TCU-02 | Hecha | VE:109-121 | «Ajustes avanzados» con el servidor. |
| TCU-03 | Hecha | VE:135-152; PU:457-468 | Se aplica al guardar; el motor mueve el tally (D-11). |
| TCU-04 | Hecha | VE:130-146 | Guardar deshabilitado sin sala o sin clave. |
| TCU-05 | Probada | VT:106-137 | Logo, equipo, estado, dirección y Desconectar. |
| TCU-06 | Probada | PU:353-358 | Desconectar mandó CLEAR OK. |
| IFBU-01 | Probada | VI | Columna IFB TALENT, a la vista también sin switcher. |
| IFBU-02 | Probada | IF | El motor copia la sala y la clave (D-11): el IFB usa las del evento. |
| IFBU-03 | No aplica | windows/ifb | Lo reemplaza `tallybridge-ifb.exe`, con el SDK de LiveKit para C++ (1.13.2). |
| IFBU-04 | Probada | core/i18n | Los textos del catálogo, en español y en inglés. |
| IFBU-05 | Probada | VI | Estado, medidores con pico, quién escucha, franjas y botones, en todos los estados del evento automático. |
| IFBU-06 | Hecha | IF | El IFB vive aparte del motor del tally. Desconectar la switcher con el IFB al aire, sin probar. |
| IFBU-07 | No aplica | — | Aprobado por Javier (SPK-01). |
| LOGU-01 | Probada | MW | Últimas 2 líneas (1 en vista compacta) y «Registro (n)». |
| LOGU-02 | Probada | VE:364-402 | Diálogo del registro. |
| LOGU-03 | Hecha | VE:404-427; PU:214 | Hora, ícono por tipo, texto seleccionable, tope de 500. |
| LOGU-04 | Probada | ID:149-163 | Las líneas con clave se rearman al cambiar de idioma. |
| LOGU-05 | Probada | PU; IF | Avisos propios y los del IFB (quién escucha, Cue, entrada, pausa, evento terminado). |
| LOGU-06 | Hecha | VE:390-396 | Limpiar. |
| LOGU-07 | Hecha | PU:141 | «TallyBridge {v} abierto.» |
| I18N-01 | Probada | ID:26-32, 98-105 | El idioma guardado o, si no hay, el de Windows. |
| I18N-02 | Probada | ID:98-105; MW | Cambio en vivo desde Ajustes. |
| I18N-03 | Hecha | ID:34-82 | El catálogo del motor, el mismo de la Mac. |
| I18N-04 | Probada | ID:120-132 | Variables por nombre («…responde: 11 fuentes»). |
| I18N-05 | Hecha | ID:107-124 | Sin el inglés usa el español; sin ninguno, la clave. |
| I18N-06 | Hecha | ID:136-163 | Errores y líneas del motor traducidos. |
| I18N-07 | Hecha | core/i18n/catalogo.json | Catálogo compartido. |
| PREF-01 | Probada | ID:224-260 | Idioma en `%LOCALAPPDATA%\TallyBridge\ajustes.txt`. |
| PREF-02 | Hecha (motor) | core/config.go | `%APPDATA%\.tallybridge`; de ahí sale la última sesión probada. |
| PREF-03 | Hecha | PU:118-119; VE:278-287 | Contraseña de OBS solo en memoria. |
| PREF-04 | Hecha (motor) | core/engine.go | Un solo mapa por nombre de fuente. |
| PREF-05 | Hecha (motor) | core/engine.go; VE:229-250 | Historial por marca, hasta 6. |
| PREF-06 | Hecha (motor) | core/engine.go | Credenciales del IFB = las del evento. |
| PREF-07 | Probada | MW | Tamaño y posición en `ajustes.txt` («ventana»): volvió a abrir en 900 × 640. |
| ELE-01 | Probada | AP | Una segunda copia trae al frente la primera y se cierra. |
| ELE-02 | No aplica | MO | No hay servidor local; el motor es un .exe aparte. |
| ELE-03 | No aplica | — | No hay ventana de carga. |
| ELE-04 | No aplica | MW; MO | Sin servidor. Si el motor no abre, pantalla propia con el motivo y «Reintentar», en los dos idiomas; ahí la X cierra la app. |
| ELE-05 | Hecha | IF; VI | La entrada se abre recién al elegirla. Sin permiso: franja con «Abrir Configuración» y «Reintentar» (probada con una entrada de mentira; con el permiso de Windows, sin probar). |
| ELE-06 | Probada | MW; CS | 1200 × 760, mínimo 600 × 460, título e ícono `TallyBridge.ico`. |
| ELE-07 | Probada | MW | Guarda al mover, al ocultar y al salir; no abre fuera de una pantalla conectada. |
| ELE-08 | Hecha | windows/ifb | Solo el audio, y solo lo abre `tallybridge-ifb.exe`. |
| ELE-09 | Hecha | VE | Solo tallycomm.com en «Acerca de», en el navegador. |
| ELE-10 | Probada | MW | Cerrar la ventana la oculta en la bandeja y la primera vez avisa. |
| ELE-11 | No aplica | — | Dock de la Mac; lo cubren ELE-01 y «Abrir» en la bandeja. |
| ELE-12 | Probada | BA; MB | Ícono de color, ayuda, sala, tira, IFB con su medidor, Abrir, Desconectar, Detener IFB, Ajustes y Salir. |
| ELE-13 | Probada | MW; MO; BA; core/cmd/motor | Salir con CAM 2 y 4 al aire: «cam2+4 CLEAR → OK». Con el aviso de apagado simulado (WM_ENDSESSION), lo mismo. Sin probar un apagado de verdad. |
| ELE-14 | Hecha | Package.appxmanifest | Las da la Store; el paquete pide no actualizarse con la app abierta. |
| ELE-15 | Hecha | MW; VE | «Salir» en la bandeja y en Ajustes; «Acerca de» en Ajustes. |
| DSC-01 | Probada | VT:418-478; PU:415-455 | Buscar, Buscando… y Buscar de nuevo. Encontró una Osee simulada en la red en 7,7 s. |
| DSC-02 | Hecha | VT:480-521 | Etiquetas «esta computadora», «contraseña» y «otra red». |
| DSC-03 | Probada | VT:452-475 | Sin resultados, general o de una marca. Probada el 29 dic 2026. |
| DSC-04 | Probada | VT:525-529 | Conecta directo; abre la hoja si pide contraseña o entradas. Conectó directo desde el resultado. |
| DSC-05 | Hecha (motor) | core/discover.go | Redes privadas, a lo sumo /24. |
| DSC-06 | Hecha (motor) | core/discover.go | TCP: 30 equipos a la vez. |
| DSC-07 | Hecha (motor) | core/discover.go | Osee. La prueba mínima del motor en Windows la encontró en 7,2 s. |
| DSC-08 | Hecha (motor) | core/discover.go | vMix. |
| DSC-09 | Hecha (motor) | core/discover.go | OBS. |
| DSC-10 | Hecha (motor) | core/discover.go | Roland. |
| DSC-11 | Hecha (motor) | core/discover.go | TriCaster. |
| DSC-12 | Hecha (motor) | core/discover.go | Barrido UDP. |
| DSC-13 | Hecha (motor) | core/discover.go | ATEM por UDP 9910. |
| DSC-14 | Hecha (motor) | core/discover.go | Bonjour (ver Dudas: Firewall). |
| DSC-15 | Hecha (motor) | core/discover.go | RGBlink. |
| DSC-16 | Hecha (motor) | core/discover.go | AVMatrix; reconoce el puerto ocupado también con el código de Windows (10048). |
| DSC-17 | Hecha (motor) | core/discover.go | Une resultados y marca «otra red». |
| DSC-18 | No aplica | core/engine.go | El bloqueo de Red local solo se anota en macOS. |
| DSC-19 | Hecha (motor) | core/discover.go | Resultado completo. |
| DSC-20 | Hecha (motor) | core/discover.go | Solo lectura. |
| DSC-21 | Hecha (motor) | core/engine.go | Líneas del registro con clave, traducidas. |
| PKG-01 | Hecha | CS; app.manifest; Package.appxmanifest | TallyBridge, Noctavox, 2.0.0, con la identidad de Partner Center. |
| PKG-02 | No aplica | — | Solo Mac. |
| PKG-03 | No aplica | — | Info.plist de Mac (ver Dudas: micrófono). |
| PKG-04 | No aplica | — | Entitlements de Mac. |
| PKG-05 | No aplica | — | DMG. |
| PKG-06 | Hecha | Package.appxmanifest; windows.yml | MSIX para la Store (25 MB) y copia de prueba sin firma. |
| PKG-07 | Hecha | CS; windows.yml | Logos, letras y OFL; el motor va al lado de la app. |
| PKG-08 | Hecha | CS | Windows App SDK y .NET 10 con Native AOT (con .NET 8 la app se congelaba); motor en Go. |
| PKG-09 | Hecha | core/config.go | Lee la config de la 1.5 en `%APPDATA%\.tallybridge` (ver Dudas: MSIX). |
| PKG-10 | Hecha | ID:224-260 | `%LOCALAPPDATA%\TallyBridge\ajustes.txt`: idioma, avisoBandeja, ventana. |
| PKG-11 | No aplica | — | No hay servidor local. |
| PKG-12 | Parcial | .github/workflows/windows.yml; certificacion.yml | Arma todo, el paquete y su certificación (solo x64). El envío a la Store es a mano. |
