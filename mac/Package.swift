// swift-tools-version: 6.2
// TallyBridge 2.0 para Mac. El motor (las 8 marcas, la búsqueda y el envío a TallyComm) es la
// librería en Go de ../core: build.sh la compila antes que la app.
import PackageDescription
import Foundation

let core = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
    .appendingPathComponent("../core/build").standardized.path

let package = Package(
    name: "TallyBridge",
    // macOS 14 o más: Liquid Glass en macOS 26 en adelante; en 14 y 15, el aspecto clásico.
    platforms: [.macOS(.v14)],
    dependencies: [
        // IFB: el retorno Program-Minus y el Cue del Director (SDK oficial de LiveKit).
        .package(url: "https://github.com/livekit/client-sdk-swift", exact: "2.21.0"),
        // Actualizaciones (Updates.swift), la misma versión que el Media Router.
        .package(url: "https://github.com/sparkle-project/Sparkle", .upToNextMinor(from: "2.10.1")),
    ],
    targets: [
        .target(
            name: "CTallyBridge",
            path: "Sources/CTallyBridge",
            linkerSettings: [
                .unsafeFlags(["-L", core]),
                .linkedLibrary("tallybridge"),
                .linkedLibrary("resolv"),
                .linkedFramework("CoreFoundation"),
                .linkedFramework("Security"),
            ]),
        .executableTarget(
            name: "TallyBridge",
            dependencies: ["CTallyBridge", "IFBDSP", .product(name: "LiveKit", package: "client-sdk-swift"),
                           .product(name: "Sparkle", package: "Sparkle")],
            path: "Sources/TallyBridge",
            swiftSettings: [.swiftLanguageMode(.v5)]),
        // El audio del IFB (duck, Cue, limitador, medidores), sin LiveKit: se prueba solo.
        .target(name: "IFBDSP", path: "Sources/IFBDSP"),
        .testTarget(name: "IFBDSPTests", dependencies: ["IFBDSP"], path: "Tests/IFBDSPTests"),
        // Un Talent y un Director de prueba contra un LiveKit local (no va en la app).
        .executableTarget(name: "ifbprueba", dependencies: [.product(name: "LiveKit", package: "client-sdk-swift")],
                          path: "Tools/ifbprueba", swiftSettings: [.swiftLanguageMode(.v5)]),
    ])
