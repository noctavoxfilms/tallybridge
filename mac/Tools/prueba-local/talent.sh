#!/bin/bash
# talent.sh <log> <segundos>: un Talent de prueba (prueba-talent-ifb) que escucha el retorno.
J=$(curl -s "http://127.0.0.1:4788/sim/ifb/token?room=PRUEBA-ifb-return&identity=prueba-talent-ifb&subscribe=1")
URL=$(echo "$J" | python3 -c "import json,sys;print(json.load(sys.stdin)['url'])")
TOK=$(echo "$J" | python3 -c "import json,sys;print(json.load(sys.stdin)['token'])")
exec "$(cd "$(dirname "$0")/../.." && pwd)/.build/debug/ifbprueba" talent "$URL" "$TOK" "$2" > "$1" 2>&1
