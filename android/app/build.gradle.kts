plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
    id("com.google.devtools.ksp")
}

// In-place bridge for existing pilot installs; the signing certificate must match.
val legacyInstall = providers.gradleProperty("legacyInstall").orElse("false").get().also {
    require(it == "true" || it == "false") { "legacyInstall must be true or false" }
}.toBoolean()

android {
    namespace = "id.lame.app"
    compileSdk = 36
    defaultConfig {
        applicationId = if (legacyInstall) "id.pengepul.app" else "id.lame.app"
        buildConfigField("String", "LOCAL_DATABASE_NAME", if (legacyInstall) "\"pengepul.db\"" else "\"lame.db\"")
        minSdk = 23
        // Keep the tested API 36 contract until a separately verified target-SDK migration.
        // Hosted run 37745443171: suppress only this release-policy advisory, not lint errors.
        //noinspection OldTargetApi
        targetSdk = 36
        versionCode = 1
        versionName = "0.0.1"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            val port = providers.environmentVariable("ANDROID_API_PORT").orElse("8080").get().toInt()
            require(port in 1..65535) { "ANDROID_API_PORT must be a valid TCP port" }
            // Physical pilot: -PandroidApiHost=127.0.0.1 + adb reverse.
            // Only the existing debug network-security allowlist is supported.
            val host = providers.gradleProperty("androidApiHost").orElse("10.0.2.2").get()
            require(host in setOf("10.0.2.2", "127.0.0.1", "localhost")) { "androidApiHost must be a local debug host" }
            buildConfigField("String", "API_BASE_URL", "\"http://$host:$port/\"")
        }
        release {
            // Intentionally unusable until a deployment is configured. No production API exists in Phase 0.
            buildConfigField("String", "API_BASE_URL", "\"https://api.example.invalid/\"")
            isMinifyEnabled = false
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures { compose = true; buildConfig = true }
    sourceSets.getByName("test").resources.srcDir("../../testdata/purchase")
    sourceSets.getByName("test").resources.srcDir("../../testdata/owner")
    sourceSets.getByName("androidTest").assets.srcDir("../../testdata/owner")
    sourceSets.getByName("androidTest").assets.srcDir("schemas")
    lint {
        abortOnError = true
        warningsAsErrors = true
        // Upgrade pinned versions through reviewed dependency PRs rather than
        // chasing newer major/minor versions during every build.
        disable += setOf("GradleDependency", "NewerVersionAvailable", "AndroidGradlePluginVersion")
    }
}
kotlin { jvmToolchain(17) }
ksp { arg("room.schemaLocation", "$projectDir/schemas") }
// Both variants export the same Room file. Serialize exporters to avoid reading
// a partially written schema when a new database version is first generated.
tasks.matching { it.name == "kspReleaseKotlin" }.configureEach { mustRunAfter("kspDebugKotlin") }

dependencies {
    implementation(platform("androidx.compose:compose-bom:2025.12.01"))
    implementation("androidx.activity:activity-compose:1.10.1")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.ui:ui-tooling-preview")
    debugImplementation("androidx.compose.ui:ui-tooling")
    implementation("androidx.navigation:navigation-compose:2.10.2")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.9.4")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.9.4")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    implementation("androidx.room:room-runtime:2.8.5")
    implementation("androidx.room:room-ktx:2.8.5")
    ksp("androidx.room:room-compiler:2.8.5")
    implementation("androidx.work:work-runtime-ktx:2.12.0")
    implementation("androidx.datastore:datastore-preferences:1.3.0")
    implementation("com.squareup.retrofit2:retrofit:3.0.0")
    implementation("com.squareup.retrofit2:converter-kotlinx-serialization:3.0.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.13.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
    // M4 drives the real Compose screens; versions follow the existing Compose BOM.
    androidTestImplementation(platform("androidx.compose:compose-bom:2025.12.01"))
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
}
