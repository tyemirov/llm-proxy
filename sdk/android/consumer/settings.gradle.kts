pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}
dependencyResolutionManagement {
    repositories {
        maven {
            url = uri(providers.gradleProperty("sdkRepository").get())
        }
        google()
        mavenCentral()
    }
}
rootProject.name = "llm-proxy-packaged-consumer"
