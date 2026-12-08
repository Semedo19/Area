plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

android {
    namespace = "eu.area.mobile"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        // Changing it later makes a different app on devices: keep it.
        applicationId = "eu.area.mobile"
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        // Uses the version code from pubspec.yaml. When using split APKs, 1000 * ABI_VERSION
        // is added automatically by Flutter. (https://developer.android.com/studio/build/configure-apk-splits#configure-APK-versions)
        // You can force using the value of versionCode by specifying the `-P force-version-code-ignoring-abi=true`
        // flag during build.
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    // Release signing key, given through the environment (SYS-SECRETS) and
    // never committed: the compose passes it as build secrets (#64).
    val releaseKeystore = System.getenv("AREA_KEYSTORE_FILE")
        ?.let { file(it) }
        ?.takeIf { it.isFile && it.length() > 0 }

    signingConfigs {
        if (releaseKeystore != null) {
            create("release") {
                storeFile = releaseKeystore
                storePassword = System.getenv("AREA_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("AREA_KEY_ALIAS")
                keyPassword = System.getenv("AREA_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            signingConfig = if (releaseKeystore != null) {
                signingConfigs.getByName("release")
            } else {
                // Without a keystore, the debug key of the machine that builds
                // (~/.android/debug.keystore). APKs built on two machines then
                // have different signatures, and Android refuses to update one
                // with the other (INSTALL_FAILED_UPDATE_INCOMPATIBLE): uninstall
                // first, which loses the saved server address.
                // quiet, not warn: Flutter runs Gradle with -q, which hides warnings.
                logger.quiet("WARNING: AREA_KEYSTORE_FILE not set, release APK signed with the debug key.")
                signingConfigs.getByName("debug")
            }
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}
