import org.gradle.api.GradleException
import org.jetbrains.kotlin.gradle.dsl.JvmTarget
import java.io.File
import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

val DEFAULT_APP_VERSION_NAME = "1.2.11"

val defaultServerUrl: String = (
    providers.gradleProperty("droprelay.serverUrl").orNull
        ?: System.getenv("DROPRELAY_SERVER_URL")
        ?: "http://154.88.65.173:8090"
    ).trim()

fun escapeBuildConfigString(raw: String): String =
    "\"" + raw.replace("\\", "\\\\").replace("\"", "\\\"") + "\""

fun computeMonotonicVersionCode(versionName: String): Int {
    val core = versionName
        .trim()
        .removePrefix("android-v")
        .removePrefix("v")
        .substringBefore('-')
        .substringBefore('+')
    val parts = core.split('.')
    val major = parts.getOrNull(0)?.toIntOrNull() ?: 1
    val minor = parts.getOrNull(1)?.toIntOrNull() ?: 0
    val patch = parts.getOrNull(2)?.toIntOrNull() ?: 0
    return (major * 10_000 + minor * 100 + patch).coerceAtLeast(1)
}

val resolvedVersionName: String = (
    providers.gradleProperty("droprelay.versionName").orNull
        ?: System.getenv("ANDROID_VERSION_NAME")
    )?.trim()?.takeIf { it.isNotEmpty() } ?: DEFAULT_APP_VERSION_NAME

val resolvedVersionCode: Int = (
    providers.gradleProperty("droprelay.versionCode").orNull
        ?: System.getenv("ANDROID_VERSION_CODE")
    )?.trim()?.toIntOrNull()?.takeIf { it >= 1 }
    ?: computeMonotonicVersionCode(resolvedVersionName)

val keystoreProps = Properties().apply {
    val propsFile = rootProject.file("keystore.properties")
    if (propsFile.isFile) {
        propsFile.inputStream().use { load(it) }
    }
}

fun resolveSigningValue(vararg gradleKeys: String, envKey: String, fileKey: String): String? {
    for (gKey in gradleKeys) {
        val fromGradle = providers.gradleProperty(gKey).orNull?.trim()
        if (!fromGradle.isNullOrEmpty()) return fromGradle
    }
    val fromEnv = System.getenv(envKey)?.trim()
    if (!fromEnv.isNullOrEmpty()) return fromEnv
    val fromFile = keystoreProps.getProperty(fileKey)?.trim()
    if (!fromFile.isNullOrEmpty()) return fromFile
    return null
}

fun resolveKeystoreFile(rawPath: String?): File? {
    val cleaned = rawPath?.trim()?.takeIf { it.isNotEmpty() } ?: return null
    val direct = File(cleaned)
    if (direct.isAbsolute) return direct
    val relativeToRoot = rootProject.file(cleaned)
    if (relativeToRoot.isFile) return relativeToRoot
    val strippedParent = rootProject.file(cleaned.removePrefix("../"))
    if (strippedParent.isFile) return strippedParent
    val relativeToModule = project.file(cleaned)
    if (relativeToModule.isFile) return relativeToModule
    return relativeToRoot
}

val ksRawPath = resolveSigningValue(
    "droprelay.keystore.storeFile",
    "droprelay.keystore.file",
    envKey = "ANDROID_KEYSTORE_PATH",
    fileKey = "storeFile",
)
val ksFile = resolveKeystoreFile(ksRawPath)
val ksStorePassword = resolveSigningValue(
    "droprelay.keystore.storePassword",
    envKey = "ANDROID_KEYSTORE_PASSWORD",
    fileKey = "storePassword",
)
val ksKeyAlias = resolveSigningValue(
    "droprelay.keystore.keyAlias",
    envKey = "ANDROID_KEY_ALIAS",
    fileKey = "keyAlias",
)
val ksKeyPassword = resolveSigningValue(
    "droprelay.keystore.keyPassword",
    envKey = "ANDROID_KEY_PASSWORD",
    fileKey = "keyPassword",
) ?: ksStorePassword

val hasCompleteReleaseSigning =
    ksFile != null &&
        ksFile.isFile &&
        !ksStorePassword.isNullOrEmpty() &&
        !ksKeyAlias.isNullOrEmpty() &&
        !ksKeyPassword.isNullOrEmpty()

val requireReleaseSigning = (
    providers.gradleProperty("droprelay.requireReleaseSigning").orNull
        ?: System.getenv("DROPRELAY_REQUIRE_RELEASE_SIGNING")
    )?.trim()?.lowercase() in setOf("true", "1", "yes")

if (requireReleaseSigning && !hasCompleteReleaseSigning) {
    val requestedRelease = gradle.startParameter.taskNames.any {
        val lower = it.lowercase()
        "assemblerelease" in lower || "bundlerelease" in lower || "packagerelease" in lower
    }
    if (requestedRelease) {
        throw GradleException(
            "Release signing is required (DROPRELAY_REQUIRE_RELEASE_SIGNING=1), " +
                "but keystore configuration is incomplete. Run ./scripts/generate-keystore.sh first."
        )
    }
}

android {
    namespace = "com.droprelay.app"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.droprelay.app"
        minSdk = 26
        targetSdk = 36
        versionCode = resolvedVersionCode
        versionName = resolvedVersionName
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"

        ndk {
            abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64")
        }

        buildConfigField("String", "DEFAULT_SERVER_URL", escapeBuildConfigString(defaultServerUrl))
        buildConfigField("String", "GITHUB_REPO", "\"SakurajimMai/drop-relay\"")
    }

    signingConfigs {
        if (hasCompleteReleaseSigning && ksFile != null) {
            create("release") {
                storeFile = ksFile
                storePassword = ksStorePassword
                keyAlias = ksKeyAlias
                keyPassword = ksKeyPassword
                enableV1Signing = false
                enableV2Signing = true
                enableV3Signing = true
                enableV4Signing = true
            }
        }
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            if (hasCompleteReleaseSigning) {
                signingConfig = signingConfigs.getByName("release")
            }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }

    testOptions {
        unitTests {
            isReturnDefaultValues = true
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_21)
    }
}

composeCompiler {
    stabilityConfigurationFiles.add(layout.projectDirectory.file("compose-stability.conf"))
}

dependencies {
    implementation(project(":droprelay-kit"))

    val composeBom = platform(libs.androidx.compose.bom)
    implementation(composeBom)
    debugImplementation(composeBom)

    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.compose.foundation)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.material.icons.extended)
    debugImplementation(libs.androidx.compose.ui.tooling)

    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.appcompat)
    implementation(libs.androidx.core.splashscreen)
    implementation(libs.androidx.browser)
    implementation(libs.androidx.activity.compose)

    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.ktx)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.lifecycle.process)
    implementation(libs.androidx.navigation.compose)

    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)

    implementation(libs.coil.compose)
    implementation(libs.coil.network.okhttp)
    implementation(libs.coil.svg)

    implementation(libs.zxing.core)
    implementation(libs.webrtc.android)

    implementation(libs.androidx.camera.core)
    implementation(libs.androidx.camera.camera2)
    implementation(libs.androidx.camera.lifecycle)
    implementation(libs.androidx.camera.view)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.okhttp.mockwebserver)
}
