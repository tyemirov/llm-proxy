# LLM Proxy Android SDK

The Kotlin SDK exposes the generated application operation inventory through suspending calls. An application backend authenticates the application token and holds the tenant API key.

```kotlin
val client = Client(ClientConfig("https://app.example") { session.accessToken() })
val result = client.getTenantAsset(GetTenantAssetRequest(GetTenantAssetPath(assetId)))
if (result is GetTenantAssetResult.Status200ApplicationJson) {
    val asset = result.body
}
```

Generated operations accept their declared request models, including multipart files, compressed TypeSafe input, and binary transfers. Results expose typed status and media variants and retain the original HTTP response. The default transport follows coroutine cancellation by disconnecting its HTTP request.

For an `application/json` asset, pass the original `ByteArray` to `UploadTenantAssetBody.ApplicationJson`. A successful download returns the same bytes in `DownloadTenantAssetResult.Status200ApplicationJson.body`. Its `jsonBody` is `null`.

Use `recoverStatus` with the original key or resource ID and a bounded policy. `submitAndRecoverNative` reconciles an accepted or ambiguous native request. A `RecoveryHandle` retains the last complete HTTP response and identity across coroutine cancellation. Request server cancellation through the media cancellation operation.

The library builds with Gradle 9.9.2, Android Gradle Plugin 9.2.1, JDK 17, and Android SDK 36. Its minimum API level is 26. The Maven coordinates are `com.mprlab:llm-proxy-client:1.0.0`.

Run the package and emulator qualification from the repository root.

```sh
make test-sdk-conformance-android
```

The command prepares the Node.js build dependencies and generates the Kotlin bindings in Gradle's build directory. It builds the AAR, publishes it to local Maven, installs it in an independent consumer, and runs the full suite in an Android emulator. The report and build logs are in `sdk/android/build/`. Set `ANDROID_HOME`, `JAVA_HOME`, and `LLM_PROXY_ANDROID_SYSTEM_IMAGE` to select another installed toolchain or emulator image.
