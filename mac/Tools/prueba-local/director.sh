#!/bin/bash
# director.sh <log> <segundos>: un Director de prueba que publica el Cue (tono de 500 Hz, 2 s sí y 2 s no).
J=$(curl -s "http://127.0.0.1:4788/sim/ifb/token?room=PRUEBA-ifb-cue&identity=prueba-director-ifb-cue&publish=1")
URL=$(echo "$J" | python3 -c "import json,sys;print(json.load(sys.stdin)['url'])")
TOK=$(echo "$J" | python3 -c "import json,sys;print(json.load(sys.stdin)['token'])")
exec "$(cd "$(dirname "$0")/../.." && pwd)/.build/debug/ifbprueba" director "$URL" "$TOK" 500 -20 2 2 "$2" > "$1" 2>&1
