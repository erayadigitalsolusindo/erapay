plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "id.co.erayadigital.listener"
    compileSdk = 36

    defaultConfig {
        applicationId = "id.co.erayadigital.listener"
        minSdk = 26
        targetSdk = 35
        versionCode = 5
        versionName = "1.3.0"
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    // Keystore rilis di luar repo: LISTENER_KEYSTORE (path) + LISTENER_KEYSTORE_PASSWORD; tanpa keduanya APK rilis tidak bertanda tangan.
    val ksPath = System.getenv("LISTENER_KEYSTORE")
    if (ksPath != null) {
        signingConfigs.create("release") {
            storeFile = file(ksPath)
            storePassword = System.getenv("LISTENER_KEYSTORE_PASSWORD")
            keyAlias = "listener"
            keyPassword = System.getenv("LISTENER_KEYSTORE_PASSWORD")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            if (ksPath != null) signingConfig = signingConfigs.getByName("release")
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

dependencies {
    // Antrean kirim yang tahan restart dan offline (retry + backoff); satu-satunya dependency runtime.
    implementation("androidx.work:work-runtime-ktx:2.10.0")
    testImplementation("junit:junit:4.13.2")
}
