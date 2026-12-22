#!/bin/zsh
exec ssh -T -i ~/.ssh/id_ed25519_windows_pruebas -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 -o LogLevel=ERROR javie@192.168.0.170 'Downloads\TallyBridge-pruebas\ifb\tallybridge-ifb.exe'
