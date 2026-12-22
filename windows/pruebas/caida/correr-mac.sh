#!/bin/zsh
# Corre la prueba de la caída del motor en la Mac (necesita Go y .NET). No toca la configuración de nadie: todo va a
# una carpeta temporal. Los puertos 19010, 4788 y 4799 de 127.0.0.1 tienen que estar libres.
set -e
export DOTNET_NOLOGO=1 DOTNET_GENERATE_ASPNET_CERTIFICATE=false DOTNET_CLI_TELEMETRY_OPTOUT=1
aqui=${0:A:h}; raiz=$aqui/../../..; t=$(mktemp -d)
dotnet=${DOTNET:-$(command -v dotnet || echo ~/.dotnet/dotnet)}
$dotnet build $aqui/caida.csproj -c Release -o $t/bin --nologo -v quiet -clp:ErrorsOnly -p:BaseIntermediateOutputPath=$t/obj/ -p:MSBuildProjectExtensionsPath=$t/obj/ &
b=$!
(cd $raiz/core && go build -o $t/bin/tallybridge-motor.exe ./cmd/motor && go build -o $t/simular ./cmd/simular)
wait $b
$t/simular -cada 1h 2>$t/simular.log & s=$!
trap 'kill $s 2>/dev/null; rm -rf $t' EXIT
sleep 0.5
mkdir -p $t/casa
HOME=$t/casa DOTNET_ROOT=${dotnet:A:h} $dotnet $t/bin/caida.dll $t/casa
