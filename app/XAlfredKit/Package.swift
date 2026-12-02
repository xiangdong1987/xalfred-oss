// swift-tools-version:5.10
import PackageDescription

let package = Package(
    name: "XAlfredKit",
    defaultLocalization: "en",
    platforms: [.iOS(.v17), .watchOS(.v10), .macOS(.v14)],
    products: [.library(name: "XAlfredKit", targets: ["XAlfredKit"])],
    targets: [
        .target(name: "XAlfredKit", resources: [.process("Resources")]),
        .testTarget(name: "XAlfredKitTests", dependencies: ["XAlfredKit"]),
    ]
)
