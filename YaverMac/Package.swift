// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Yaver",
    platforms: [.macOS(.v14)],
    targets: [
        .executableTarget(
            name: "Yaver",
            path: "Sources/Yaver",
            // Pakete dagitim/kaynaklar.sh koyar. SwiftPM kaynak sayarsa ayrı bir .bundle üretir;
            // o klasör pakete girmez ve onu arayan `Bundle.module` uygulamayı çökertir.
            exclude: ["Resources"]
        ),
        .testTarget(
            name: "YaverTests",
            dependencies: ["Yaver"],
            path: "Tests/YaverTests"
        ),
    ]
)
