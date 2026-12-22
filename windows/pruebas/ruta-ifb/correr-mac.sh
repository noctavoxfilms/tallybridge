#!/bin/zsh
# Corre la prueba de la ruta del IFB en la Mac (necesita Go, .NET, CMake y livekit-server). No toca la configuración ni
# los ajustes de nadie: todo va a una carpeta temporal. Los puertos 7880, 19010 y 4788 de 127.0.0.1 tienen que estar
# libres. IFB_BUILD=<carpeta> reutiliza el tallybridge-ifb ya compilado (el SDK de LiveKit se baja una sola vez).
set -e
export DOTNET_NOLOGO=1 DOTNET_GENERATE_ASPNET_CERTIFICATE=false DOTNET_CLI_TELEMETRY_OPTOUT=1
aqui=${0:A:h}; raiz=$aqui/../../..; t=$(mktemp -d)
dotnet=${DOTNET:-$(command -v dotnet || echo ~/.dotnet/dotnet)}
ifb=${IFB_BUILD:-$t/ifb}
$dotnet build $aqui/ruta-ifb.csproj -c Release -o $t/bin --nologo -v quiet -clp:ErrorsOnly -p:BaseIntermediateOutputPath=$t/obj/ -p:MSBuildProjectExtensionsPath=$t/obj/ &
b=$!
(cmake -S $raiz/windows/ifb -B $ifb >/dev/null && cmake --build $ifb -j 8 >/dev/null) &
c=$!
(cd $raiz/core && go build -o $t/bin/tallybridge-motor.exe ./cmd/motor && go build -o $t/simular ./cmd/simular)
wait $b; wait $c
cp $ifb/tallybridge-ifb $t/bin/tallybridge-ifb.exe
$t/simular -cada 1h -ifb clave-prueba 2>$t/simular.log & s=$!
trap 'kill $s 2>/dev/null; rm -rf $t' EXIT
sleep 0.5
mkdir -p $t/casa
HOME=$t/casa DOTNET_ROOT=${dotnet:A:h} $dotnet $t/bin/ruta-ifb.dll $t/casa $(command -v livekit-server) "$@"
