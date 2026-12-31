// Приложение модуля VPN Tethering Ultra (KernelSU / Magisk / APatch): Kotlin, Jetpack Compose, CameraX и ZXing для QR.
// Сборка: gradle assembleRelease (Gradle 9.9.1, JDK 17+, Android SDK 37).
import java.util.Properties

buildscript {
    // AGP 9 собирает Kotlin сам; версия — под плагин Compose
    dependencies { classpath("org.jetbrains.kotlin:kotlin-gradle-plugin:2.4.21") }
}

plugins {
    id("com.android.application") version "9.3.2"
    id("org.jetbrains.kotlin.plugin.compose") version "2.4.21"
}

// Подпись release: keystore.properties рядом (локально) или переменные окружения (Actions).
// Ключ должен быть всегда один — иначе новая версия не встанет поверх старой.
// Пустое значение (в файле или в секрете) = не задано.
fun env(k: String) = System.getenv(k)?.takeIf { it.isNotEmpty() }
val ks = Properties().apply {
    val f = file("keystore.properties")
    if (f.isFile) f.inputStream().use { load(it) }
    env("VT_KEYSTORE")?.let { setProperty("storeFile", it) }
    env("VT_KEYSTORE_PASS")?.let { setProperty("storePassword", it); setProperty("keyPassword", it) }
    env("VT_KEY_ALIAS")?.let { setProperty("keyAlias", it) }
    env("VT_KEY_PASS")?.let { setProperty("keyPassword", it) }   // если у ключа свой пароль
}
fun ksProp(k: String): String? = ks.getProperty(k)?.takeIf { it.isNotEmpty() }   // без trim: пробел может быть частью пароля
val hasKey = ksProp("storeFile")?.let { file(it).isFile } == true && ksProp("storePassword") != null && ksProp("keyAlias") != null
// Ключ задан, но не полностью (нет файла, пароля или alias) — release не собираем:
// иначе тихо вышел бы APK с отладочной подписью, и следующая версия не встала бы поверх.
// Отладочная подпись — только когда ключ не задан совсем.
val keyConfigured = env("VT_KEYSTORE") != null || file("keystore.properties").isFile
val releaseRequested = gradle.startParameter.taskNames.any { it.contains("release", ignoreCase = true) }
if (keyConfigured && !hasKey && releaseRequested)
    throw GradleException("Подпись: ключ задан не полностью (нет файла ключа, пароля или alias) — проверьте keystore.properties или секреты VT_KEYSTORE_*")

android {
    namespace = "io.github.jagkubarev.vpntether"
    compileSdk = 37

    defaultConfig {
        applicationId = "io.github.jagkubarev.vpntether"
        minSdk = 26          // Android 8.0 (MT6580 — 8.1)
        targetSdk = 35   // 36 требует своих отступов и «Назад» в окнах WebUI и входа
        versionCode = 201
        versionName = "2.0.1"
    }

    signingConfigs {
        if (hasKey) create("release") {
            storeFile = file(ksProp("storeFile")!!)
            storePassword = ksProp("storePassword")
            keyAlias = ksProp("keyAlias")
            keyPassword = ksProp("keyPassword") ?: ksProp("storePassword")
        }
    }

    buildTypes {
        debug { applicationIdSuffix = ".debug" }   // встаёт рядом с обычным: подпись другая, поверх не ляжет
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            // без ключа — отладочным, чтобы APK всё равно ставился
            signingConfig = if (hasKey) signingConfigs.getByName("release") else signingConfigs.getByName("debug")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    androidResources { localeFilters += "ru" }   // строки библиотек на прочих языках не нужны
    dependenciesInfo { includeInApk = false; includeInBundle = false }
    packaging {
        resources.excludes += setOf("/META-INF/*.version", "/META-INF/**/LICENSE.txt", "kotlin/**", "DebugProbesKt.bin", "/META-INF/*.kotlin_module")
    }

    lint {
        abortOnError = false
        checkReleaseBuilds = false
    }
}

dependencies {
    testImplementation("junit:junit:4.13.2")
    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended:1.7.8")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.11.0")
    implementation("androidx.camera:camera-camera2:1.6.2")
    implementation("androidx.camera:camera-lifecycle:1.6.2")
    implementation("androidx.camera:camera-view:1.6.2")
    implementation("com.google.zxing:core:3.5.4")
}

base.archivesName.set("VPN_Tether")
