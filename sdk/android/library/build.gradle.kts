import com.android.build.api.variant.HostTestBuilder

plugins {
    id("com.android.library")
    id("maven-publish")
}

group = "com.mprlab"
version = "1.0.0"

val sdkRepositoryRoot = rootProject.file("../..")
val generatedSdk = layout.buildDirectory.dir("generated/llmProxySdk")

abstract class GenerateSdk : Exec() {
    @get:OutputDirectory abstract val mainKotlin: DirectoryProperty
    @get:OutputDirectory abstract val mainResources: DirectoryProperty
    @get:OutputDirectory abstract val testKotlin: DirectoryProperty
    @get:OutputDirectory abstract val consumerKotlin: DirectoryProperty
}

val generateSdk = tasks.register<GenerateSdk>("generateSdk") {
    workingDir(sdkRepositoryRoot)
    inputs.files(
        sdkRepositoryRoot.resolve("docs/openapi.yaml"),
        sdkRepositoryRoot.resolve("package-lock.json"),
        sdkRepositoryRoot.resolve("scripts/generate_sdk_contract.mjs"),
        sdkRepositoryRoot.resolve("scripts/sync_sdk_bindings.mjs"),
        sdkRepositoryRoot.resolve("sdk/android/generate-models.mjs"),
    )
    mainKotlin.set(generatedSdk.map { it.dir("main/kotlin") })
    mainResources.set(generatedSdk.map { it.dir("main/resources") })
    testKotlin.set(generatedSdk.map { it.dir("test/kotlin") })
    consumerKotlin.set(generatedSdk.map { it.dir("consumer/kotlin") })
    commandLine(
        "node", "scripts/sync_sdk_bindings.mjs", "--target", "android",
        "--output", generatedSdk.get().asFile.absolutePath,
    )
}

android {
    namespace = "com.mprlab.llmproxy.sdk"
    compileSdk = 36
    defaultConfig {
        minSdk = 26
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    publishing {
        singleVariant("release") {
            withSourcesJar()
        }
    }
}

androidComponents {
    onVariants { variant ->
        variant.sources.kotlin?.addGeneratedSourceDirectory(generateSdk, GenerateSdk::mainKotlin)
        variant.sources.resources?.addGeneratedSourceDirectory(generateSdk, GenerateSdk::mainResources)
        variant.hostTests[HostTestBuilder.UNIT_TEST_TYPE]?.sources?.kotlin
            ?.addGeneratedSourceDirectory(generateSdk, GenerateSdk::testKotlin)
    }
}

dependencies {
    api("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")
}

afterEvaluate {
    publishing {
        publications {
            register<MavenPublication>("release") {
                from(components["release"])
                artifactId = "llm-proxy-client"
            }
        }
        repositories {
            maven {
                name = "Conformance"
                url = uri(rootProject.layout.buildDirectory.dir("repository"))
            }
        }
    }
}
