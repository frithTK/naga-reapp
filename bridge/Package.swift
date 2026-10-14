// swift-tools-version: 6.4
import PackageDescription

let package = Package(
    name: "NagaAppleBridge",
    products: [.executable(name: "naga-apple-bridge", targets: ["NagaAppleBridge"])],
    dependencies: [
        .package(url: "https://github.com/xtool-org/xtool", revision: "d802c719e43fb2d66a7c7879f7dff75bfdd96a27"),
        .package(url: "https://github.com/xtool-org/SwiftyMobileDevice", exact: "1.7.0"),
    ],
    targets: [
        .target(name: "BridgeProtocol"),
        .executableTarget(name: "NagaAppleBridge", dependencies: [
            "BridgeProtocol",
            .product(name: "XKit", package: "xtool"),
            .product(name: "SwiftyMobileDevice", package: "SwiftyMobileDevice"),
        ]),
        .testTarget(name: "BridgeProtocolTests", dependencies: ["BridgeProtocol"]),
    ]
)
