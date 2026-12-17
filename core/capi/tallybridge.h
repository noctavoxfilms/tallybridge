// Motor de TallyBridge (Go). Lo usan la app de Mac (Swift) y la de Windows. Todo va en JSON (UTF-8).
// Lo compila core/build-lib.sh como librería estática.
#ifndef TALLYBRIDGE_H
#define TALLYBRIDGE_H
#include <stdint.h>

// Abre el motor (una vez). configPath: el archivo de configuración ("" = el de la 1.5,
// ~/.tallybridge/tallybridge-config.json). version: la de la app. Devuelve 0 bien.
int32_t tb_open(const char *configPath, const char *version);

// Llama a un método (ver core/api.go: status, connect, disconnect, mapping, probe, discover, ifbConfig,
// ifbReturnGrant, ifbCueGrant, ifbCueLease, shutdown) con sus argumentos en JSON. Puede bloquear (connect,
// probe, discover): llamarla fuera del hilo principal. Devuelve 0 bien (out = JSON) o 1 error
// (out = mensaje). out se libera con tb_free.
int32_t tb_call(const char *method, const char *argsJSON, char **out, int32_t *outLen);

// Próximo evento ({"type": "status"|"scenes"|"log"|"tally", "data": …}). Espera hasta timeoutMs.
// Devuelve 1 si hay (out se libera con tb_free) o 0 si no llegó ninguno.
int32_t tb_next_event(char **out, int32_t *outLen, int32_t timeoutMs);

void tb_free(char *p);

#endif
