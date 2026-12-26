plugins {
    kotlin("multiplatform")
    kotlin("plugin.serialization")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.compose")
}

kotlin {
    js(IR) {
        moduleName = "voiletbook"
        browser {
            commonWebpackConfig {
                outputFileName = "voiletbook.js"
            }
            webpackTask {
                mainOutputFileName = "voiletbook.js"
            }
        }
        binaries.executable()
    }

    sourceSets {
        commonMain.dependencies {
            implementation(compose.runtime)
            implementation(compose.foundation)
            implementation(compose.material3)
            implementation(compose.ui)
            implementation(compose.components.resources)
            implementation("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.9.0")
            implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.7.3")
        }
        jsMain.dependencies {
            implementation(compose.html.core)
        }
    }
}

compose.resources {
    publicResClass = true
    packageOfResClass = "com.linuxacme.voiletbook.resources"
    generateResClass = always
}