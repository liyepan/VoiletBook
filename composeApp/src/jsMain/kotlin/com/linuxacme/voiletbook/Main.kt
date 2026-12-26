package com.linuxacme.voiletbook

import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.window.CanvasBasedWindow
import org.jetbrains.skiko.wasm.onWasmReady

@OptIn(ExperimentalComposeUiApi::class)
fun main() {
    onWasmReady {
        CanvasBasedWindow(title = "VoiletBook", canvasElementId = "ComposeTarget") {
            VoiletBookApp()
        }
    }
}