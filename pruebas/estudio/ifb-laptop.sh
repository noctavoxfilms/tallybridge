#!/bin/zsh
exec ssh -T -i ~/.ssh/id_ed25519_windows_pruebas -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 -o LogLevel=ERROR -o HostKeyAlias=192.168.0.170 javie@$(${0:A:h}/../../windows/pruebas/donde.sh) 'Downloads\TallyBridge-pruebas\ifb\tallybridge-ifb.exe'
