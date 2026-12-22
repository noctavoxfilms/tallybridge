# La app de Windows frente al inventario de la 1.5.15 (parte B, la ventana)

Repaso del 18 dic 2026 de las 131 funciones de [INVENTARIO-1.5.15-B-ventana.md](INVENTARIO-1.5.15-B-ventana.md)
contra la app de Windows (`windows/TallyBridge`, rama `v2-nativa`). La especificación son las notas «Revisión 2.0» de
ese archivo: la app de Windows hace lo mismo que la 2.0 de la Mac, salvo lo que solo existe en macOS.

- La parte A (el motor) es el mismo código en Go en las dos apps: lo que hace el motor cuenta para Windows.
- La parte C (IFB): el programa del audio (`windows/ifb`) ya captura, mezcla, publica y recibe el Cue, probado en Windows
  con LiveKit local (22 dic 2026). Falta la app: la columna, los permisos y la bandeja.
- **Probada** quiere decir probada en la laptop de pruebas (Windows 11 Pro 25H2) con la Osee real y TallyComm.
- **Hecha** quiere decir que el código está pero no se probó en Windows.

## Resumen

| Marca | Cantidad |
|---|---|
| Probada | 25 |
| Probada, falta la parte del IFB | 4 |
| Probada a medias (una parte sin probar) | 1 |
| Hecha (incluye lo que hace el motor) | 71 |
| Parcial | 6 |
| Falta | 2 |
| IFB (espera al IFB de Windows) | 8 |
| No aplica | 14 |
| **Total** | **131** |

**Sin probar en Windows, aunque el código está:** BUSCAR desde la ventana, cambiar el mapeo de una entrada, las otras
7 marcas, la vista compacta con entradas, y un apagado o cierre de sesión de verdad (se probó con el aviso simulado).

## Lo que falta, de más a menos importante para un show

1. **El paquete (PKG-06, PKG-12, PKG-01).** Un MSIX para la Microsoft Store, firmado por Microsoft, para x64 y ARM64.
   Sin firma, el Control inteligente de aplicaciones bloquea la app y el motor. Espera a la cuenta de Partner Center
   de Javier.
2. **El IFB** (IFBU-01 a 05, ELE-05, ELE-08 y la parte IFB de UI-01/07/08/09/13/16 y ELE-12):
   - la columna IFB TALENT;
   - Program-Minus y Cue con el SDK de LiveKit en C++;
   - el permiso de micrófono;
   - la fila del IFB y «Detener IFB» en el menú de la bandeja;
   - la guía del audio.
3. ~~El motor se cae y la ventana no se entera~~ (fuera del inventario). **Hecho y probado en la laptop con la Osee
   real el 22 dic 2026** (volvió en 0,55 s). Si `tallybridge-motor.exe` termina solo:
   - La ventana queda a oscuras con una franja y se abre otro motor, que apaga lo que dejó encendido el anterior y
     vuelve a conectar (`resume`, `core/resume.go`).
   - Tercera caída en 2 minutos: apaga las cámaras y deja de reconectar; la franja ofrece «Reconectar».
   - Cuarta, o si el motor no abre: «Tally detenido», avisa que puede haber quedado una cámara encendida y ofrece
     «Reintentar ahora». Con la ventana oculta, además una notificación.
   - No cubre un motor que sigue abierto pero deja de contestar.
   - Prueba: `windows/pruebas/caida` (CI y Mac).
4. **Actualizaciones (ELE-14).** Con la Store las da la Store. Hay que confirmar que nunca cierre la app en medio de un
   show. Si no hay Store, hace falta un aviso propio.
5. ~~Salir y Acerca de desde la ventana (ELE-15, UI-15)~~. **Hecho el 22 dic 2026**: los dos en Ajustes. «Acerca de»
   lleva las licencias de las letras (OFL) y de la biblioteca del motor. Probados en la laptop.
6. **UI-12.** La vuelta animada del destello del tally (0,2 s), como en la Mac. Solo estético.

## Dudas para decidir

- **Micrófono (ELE-05, ELE-08).**
  - Sin paquete, depende del interruptor de Windows «Permitir que las aplicaciones de escritorio accedan al micrófono».
  - Con MSIX hace falta la capacidad `microphone`.
  - Falta definir cuándo se pide y con qué texto.
- **Firewall (SWU-21, DSC-14, DSC-16).**
  - Windows no tiene «Red local», pero su Firewall puede preguntar o bloquear cuando el motor escucha por UDP: el
    19522 de AVMatrix y las respuestas de Bonjour del ATEM. Pasa sobre todo en redes marcadas como públicas.
  - Sin probar. ¿Hace falta una ayuda?
- **Datos con MSIX (PKG-09, PKG-10, C-30).**
  - Un paquete puede virtualizar lo que la app escribe en `%APPDATA%`.
  - Entonces la 2.0 de la Store dejaría de compartir `tallybridge-config.json` con la 1.5.
  - Verificarlo con el paquete real.
- **Store (ELE-14).** ¿Puede la Store cerrar la app abierta para actualizarla?
- **PKG-01.** En Windows no se usa `com.tallycomm.tallybridge`: la identidad la asigna Partner Center. ¿Qué nombre de
  editor y qué nombre visible?
- **MAPU-04.** La revisión dice que la fila de una entrada al aire no se tiñe, pero la Mac (`TallyColumn.swift`) y
  Windows (`VistaTally.cs`) la tiñen. ¿Cuál vale?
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
| PU | `Puente.cs` |
| ID | `Idioma.cs` |
| MO | `Motor.cs` |
| BA | `Bandeja.cs` |
| MB | `MenuBandeja.cs` |
| TE | `Tema.cs` |
| AP | `App.xaml.cs` |
| CS | `TallyBridge.csproj` |

Lo que empieza con `core/` o `.github/` es del motor o del CI. Los números de línea son del 18 dic 2026.

| ID | Windows | Dónde | Nota |
|---|---|---|---|
| UI-01 | Parcial (IFB) | VT:53-68; MW | Una sola ventana que pasa sola de configurar a operar. Falta la columna IFB. |
| UI-02 | Hecha | MW | TALLY blanco y BRIDGE rojo, con la versión al lado. |
| UI-03 | Probada a medias | BA:47-64; VT:201-212 | Probado el color del ícono de la bandeja. Sin probar: el texto de estado del encabezado TALLY. |
| UI-04 | Hecha | VT:201-212, 371-379 | Estado como texto (Conectada, Reconectando…, Sin respuesta, Sin switcher, Conectando…). |
| UI-05 | Probada | VE:445-454 | Idioma en Ajustes (Windows no tiene barra de menús). |
| UI-06 | Probada | TE:21-76 | Paleta 2.0, Barlow Condensed y Share Tech Mono. |
| UI-07 | Parcial (IFB) | VT:361-416 | Configurar: última sesión, búsqueda y marcas. Falta el IFB. |
| UI-08 | Parcial (IFB) | VT:106-137, 371-379 | Encabezado TALLY con su estado. Falta «IFB TALENT». |
| UI-09 | Probada, falta IFB | VT:103-159, 196-265 | Encabezado, tira y entradas, con la Osee. |
| UI-10 | Probada | PU:159-189 | Aplica cada `status` del motor. |
| UI-11 | Hecha | VT:381-382 | Error de conectar en naranja y traducido. La franja de Red local es solo de macOS. |
| UI-12 | Parcial | PU:235-242; VT:90-94, 216 | Destello de 80 ms y franja «El tally no llega». Falta la vuelta animada de 0,2 s. |
| UI-13 | Probada, falta IFB | MW; VT:281-309 | Corte a 960 px y mínimo 600 × 460. Apilar las dos rutas espera al IFB. |
| UI-14 | No aplica | MW | La da el sistema; la marca sirve para arrastrar la ventana. |
| UI-15 | Hecha | MW; VE:31 | Ctrl+E, Ctrl+Mayús+L y Enter activa el botón principal. Alt+F4 solo oculta. |
| UI-16 | Probada, falta IFB | VE | Diálogos del evento, la marca y el registro. La guía del audio es del IFB. |
| SWU-01 | Hecha | VE:300-306 | Conectar se habilita con la dirección, sin PROBAR. |
| SWU-02 | Hecha | VT:411-414 | «¿No aparece? Elige la marca». |
| SWU-03 | Hecha | VT:531-576; PU:55-64 | Grilla 4 × 2 con logo, nombre y modelos, sin nada elegido. |
| SWU-04 | Hecha | VE:159-163 | Abre la hoja de la marca y borra la prueba anterior. |
| SWU-05 | No aplica | — | La descartó la revisión 2.0. |
| SWU-06 | Probada | VE:166-195 | Hoja con logo, guía numerada, negritas y mono (Osee). |
| SWU-07 | Hecha | PU:40-69; VE:176-287 | OBS: 6 pasos, host y puerto, contraseña solo en memoria. |
| SWU-08 | Hecha | PU:40-69; VE:176-251 | ATEM. |
| SWU-09 | Hecha | PU:40-69; VE:176-262 | vMix. |
| SWU-10 | Hecha | PU:39-69; VE:176-262 | RGBlink. |
| SWU-11 | Probada | VE:159-360 | Osee: guía, Probar y Conectar. |
| SWU-12 | Hecha | PU:46-52, 66-69; VE:264-276 | Roland, con la cantidad de entradas. |
| SWU-13 | Hecha | PU:40-52, 66-69 | TriCaster. |
| SWU-14 | Hecha | PU:46-52, 66-69 | AVMatrix. |
| SWU-15 | Hecha | VE:217-229 | La IP guardada o la de fábrica, escrita como valor. |
| SWU-16 | Hecha | VE:229-250 | Las direcciones que conectaron bien. |
| SWU-17 | Probada | VE:300-339; PU:384-413 | Exige dirección; «Probando…». |
| SWU-18 | Probada | VE:300-326 | «GoStream_90743D responde: 11 fuentes». |
| SWU-19 | Hecha | VE:300-326 | «No responde: {error}» en naranja y traducido. |
| SWU-20 | Hecha | PU:318-349, 384-413, 470-478 | Tras un fallo de red busca esa marca; reconoce los errores de Windows. |
| SWU-21 | No aplica | — | Red local es de macOS (ver Dudas: Firewall). |
| SWU-22 | Probada | VT:384-407; PU:288-297 | Última sesión y «Reconectar» con la Osee. |
| SWU-23 | Hecha | PU:318-349; VT:95-98 | Sin evento, franja «Sin evento» con «Conectar el evento». |
| SWU-24 | Hecha | VE:217-287 | La hoja conserva lo escrito mientras está abierta. |
| SWU-25 | Hecha | VE:346-357 | Si falla, la hoja queda abierta con el error. |
| MAPU-01 | Probada | VT:161-245 | Tira de 8: CAM 2 al aire y CAM 4 en preview. |
| MAPU-02 | Hecha | VT:147, 155; PU:69 | «Escenas de OBS» o «Entradas», con su ayuda. |
| MAPU-03 | Hecha | VT:281-309 | Dos columnas, una bajo 960 px. |
| MAPU-04 | Hecha | VT:255-264, 319-357 | Número, nombre recortado y luz PGM/PVW (ver Dudas). |
| MAPU-05 | Hecha | VT:340-348; PU:360-363 | «Ninguna» y CAM 1 a 8. Cambiar el mapeo no se probó en Windows. |
| MAPU-06 | Hecha | PU:191-203; VT:288 | Fuentes del evento `scenes`; «Esperando las entradas…». |
| MAPU-07 | Hecha | VT:148-153; PU:365-382 | Solo OBS. El botón sale aunque no haya escenas (la Mac lo oculta). |
| MAPU-08 | Hecha (motor) | core/osee.go | Auto-mapeo del motor al conectar. |
| TCU-01 | Probada | VE:79-107 | Sala en mono y clave oculta (se ve mientras se aprieta el ojo). |
| TCU-02 | Hecha | VE:109-121 | «Ajustes avanzados» con el servidor. |
| TCU-03 | Hecha | VE:135-152; PU:457-468 | Se aplica al guardar; el motor mueve el tally (D-11). |
| TCU-04 | Hecha | VE:130-146 | Guardar deshabilitado sin sala o sin clave. |
| TCU-05 | Probada | VT:106-137 | Logo, equipo, estado, dirección y Desconectar. |
| TCU-06 | Probada | PU:353-358 | Desconectar mandó CLEAR OK. |
| IFBU-01 | IFB | — | Columna IFB TALENT. |
| IFBU-02 | IFB | — | El motor ya copia la sala y la clave (D-11). |
| IFBU-03 | IFB | — | En Windows, el SDK de LiveKit en C++. |
| IFBU-04 | IFB | — | Los textos `ui.ifb*` ya están en el catálogo. |
| IFBU-05 | IFB | — | Estado, medidores y franjas. |
| IFBU-06 | IFB | — | Sin IFB no hay qué mantener separado. |
| IFBU-07 | No aplica | — | Aprobado por Javier (SPK-01). |
| LOGU-01 | Probada | MW | Últimas 2 líneas (1 en vista compacta) y «Registro (n)». |
| LOGU-02 | Probada | VE:364-402 | Diálogo del registro. |
| LOGU-03 | Hecha | VE:404-427; PU:214 | Hora, ícono por tipo, texto seleccionable, tope de 500. |
| LOGU-04 | Probada | ID:149-163 | Las líneas con clave se rearman al cambiar de idioma. |
| LOGU-05 | Hecha | PU:141, 380-381 | Avisos propios; los del IFB faltan con el IFB. |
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
| ELE-05 | IFB | — | El micrófono se pediría al elegir la entrada del IFB. |
| ELE-06 | Probada | MW; CS | 1200 × 760, mínimo 600 × 460, título e ícono `TallyBridge.ico`. |
| ELE-07 | Probada | MW | Guarda al mover, al ocultar y al salir; no abre fuera de una pantalla conectada. |
| ELE-08 | IFB | — | Solo el micrófono, y solo para el IFB. |
| ELE-09 | Hecha | VE | Solo tallycomm.com en «Acerca de», en el navegador. |
| ELE-10 | Probada | MW | Cerrar la ventana la oculta en la bandeja y la primera vez avisa. |
| ELE-11 | No aplica | — | Dock de la Mac; lo cubren ELE-01 y «Abrir» en la bandeja. |
| ELE-12 | Probada, falta IFB | BA; MB | Ícono de color, ayuda, sala, tira, Abrir, Desconectar, Ajustes y Salir. Faltan la fila del IFB y «Detener IFB». |
| ELE-13 | Probada | MW; MO; BA; core/cmd/motor | Salir con CAM 2 y 4 al aire: «cam2+4 CLEAR → OK». Con el aviso de apagado simulado (WM_ENDSESSION), lo mismo. Sin probar un apagado de verdad. |
| ELE-14 | Falta | — | No hay aviso de versión. Con la Store, las da la Store. |
| ELE-15 | Hecha | MW; VE | «Salir» en la bandeja y en Ajustes; «Acerca de» en Ajustes. |
| DSC-01 | Hecha | VT:418-478; PU:415-455 | Buscar, Buscando… y Buscar de nuevo. No se probó desde la ventana. |
| DSC-02 | Hecha | VT:480-521 | Etiquetas «esta computadora», «contraseña» y «otra red». |
| DSC-03 | Hecha | VT:452-475 | Sin resultados, general o de una marca. |
| DSC-04 | Hecha | VT:525-529 | Conecta directo; abre la hoja si pide contraseña o entradas. |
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
| PKG-01 | Parcial | CS; app.manifest | TallyBridge, Noctavox, 2.0.0. Copyright y Description puestos; falta la identidad de Partner Center. |
| PKG-02 | No aplica | — | Solo Mac. |
| PKG-03 | No aplica | — | Info.plist de Mac (ver Dudas: micrófono). |
| PKG-04 | No aplica | — | Entitlements de Mac. |
| PKG-05 | No aplica | — | DMG. |
| PKG-06 | Falta | CS; .github/workflows/windows.yml | Sin MSIX ni instalador: el CI deja una carpeta x64 de prueba. |
| PKG-07 | Hecha | CS; windows.yml | Logos, letras y OFL; el motor va al lado de la app. |
| PKG-08 | Hecha | CS | Windows App SDK y .NET 10 con Native AOT (con .NET 8 la app se congelaba); motor en Go. |
| PKG-09 | Hecha | core/config.go | Lee la config de la 1.5 en `%APPDATA%\.tallybridge` (ver Dudas: MSIX). |
| PKG-10 | Hecha | ID:224-260 | `%LOCALAPPDATA%\TallyBridge\ajustes.txt`: idioma, avisoBandeja, ventana. |
| PKG-11 | No aplica | — | No hay servidor local. |
| PKG-12 | Parcial | .github/workflows/windows.yml | Arma el motor y la app (solo x64). Sin ARM64, paquete ni publicación. |
