# tallybridge-ifb: el audio del IFB como programa aparte (ver main.cpp). En Windows sale con las dos DLL de LiveKit al
# lado; en la Mac se compila solo para probarlo.
cmake_minimum_required(VERSION 3.24)
project(tallybridge_ifb CXX)
set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
if(NOT CMAKE_BUILD_TYPE AND NOT CMAKE_CONFIGURATION_TYPES)
  set(CMAKE_BUILD_TYPE Release)
endif()

# El SDK oficial de LiveKit para C++, ya compilado, y la biblioteca de JSON. Con su sello: si el archivo cambia, no se arma.
set(LK_VERSION 1.13.2)
if(WIN32)
  set(LK_FILE livekit-sdk-windows-x64-${LK_VERSION}.zip)
  set(LK_HASH 97da515974c910ab8ae499c00a7e0fb622cfe0af62bd8b105a275a38e1cc9da5)
else()
  set(LK_FILE livekit-sdk-macos-arm64-${LK_VERSION}.tar.gz)
  set(LK_HASH 1091eec1fa06d8146a4506c33a97adfbc962df0cbfe15a1287210434358dc44b)
endif()
include(FetchContent)
FetchContent_Declare(livekit_sdk
  URL https://github.com/livekit/client-sdk-cpp/releases/download/v${LK_VERSION}/${LK_FILE}
  URL_HASH SHA256=${LK_HASH})
FetchContent_MakeAvailable(livekit_sdk)
set(JSON_DIR ${CMAKE_BINARY_DIR}/json/nlohmann)
file(DOWNLOAD https://github.com/nlohmann/json/releases/download/v3.12.0/json.hpp ${JSON_DIR}/json.hpp
  EXPECTED_HASH SHA256=aaf127c04cb31c406e5b04a63f1ae89369fccde6d8fa7cdda1ed4f32dfc5de63)

set(LiveKit_DIR ${livekit_sdk_SOURCE_DIR}/lib/cmake/LiveKit)
find_package(LiveKit CONFIG REQUIRED)

add_executable(tallybridge-ifb main.cpp sala.cpp retorno.cpp cue.cpp captura_tono.cpp captura_wasapi.cpp captura_prueba.cpp salida_wasapi.cpp)
target_include_directories(tallybridge-ifb PRIVATE ${CMAKE_BINARY_DIR}/json)
target_link_libraries(tallybridge-ifb PRIVATE LiveKit::livekit)

add_executable(pruebas pruebas.cpp)

if(MSVC)
  foreach(t tallybridge-ifb pruebas)
    target_compile_options(${t} PRIVATE /W3 /utf-8 /EHsc)
    target_compile_definitions(${t} PRIVATE _WIN32_WINNT=0x0A00 _USE_MATH_DEFINES _CRT_SECURE_NO_WARNINGS)
  endforeach()
  target_link_libraries(tallybridge-ifb PRIVATE avrt ole32 propsys)
  # livekit.dll usa el runtime de Visual C++ y un Windows recién instalado puede no tenerlo: va al lado del programa
  # (Microsoft permite distribuir esas DLL así). Tiene que ser el mismo para los dos, por eso no va incorporado (/MT).
  set(CMAKE_INSTALL_SYSTEM_RUNTIME_LIBS_SKIP TRUE)
  include(InstallRequiredSystemLibraries)
  add_custom_command(TARGET tallybridge-ifb POST_BUILD COMMAND ${CMAKE_COMMAND} -E copy_if_different
    ${livekit_sdk_SOURCE_DIR}/bin/livekit.dll ${livekit_sdk_SOURCE_DIR}/bin/livekit_ffi.dll ${CMAKE_INSTALL_SYSTEM_RUNTIME_LIBS}
    $<TARGET_FILE_DIR:tallybridge-ifb>)
else()
  target_compile_options(tallybridge-ifb PRIVATE -Wall)
  target_compile_options(pruebas PRIVATE -Wall)
  set_target_properties(tallybridge-ifb PROPERTIES BUILD_RPATH ${livekit_sdk_SOURCE_DIR}/lib)
endif()
