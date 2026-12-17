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
            dependencies: ["CTallyBridge"],
            path: "Sources/TallyBridge",
            swiftSettings: [.swiftLanguageMode(.v5)]),
    ])
