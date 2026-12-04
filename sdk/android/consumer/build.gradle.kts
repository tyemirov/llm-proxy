plugins {
    id("com.android.application") version "9.2.1"
}

android {
    namespace = "com.mprlab.llmproxy.consumer"
    compileSdk = 36
    defaultConfig {
        applicationId = "com.mprlab.llmproxy.consumer"
        minSdk = 26
        targetSdk = 36
        versionCode = 1
        versionName = "1.0"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation("com.mprlab:llm-proxy-client:1.0.0")
}
