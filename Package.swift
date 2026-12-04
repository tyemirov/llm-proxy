// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "LLMProxyClient",
    platforms: [.iOS(.v16), .macOS(.v13)],
    products: [.library(name: "LLMProxyClient", targets: ["LLMProxyClient"])],
    targets: [
        .target(
            name: "LLMProxyClient",
            path: "sdk/swift/Sources/LLMProxyClient",
            resources: [.process("Resources")]
        ),
        .testTarget(
            name: "LLMProxyClientTests",
            dependencies: ["LLMProxyClient"],
            path: "sdk/swift/Tests/LLMProxyClientTests"
        ),
    ]
)
