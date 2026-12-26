package com.linuxacme.voiletbook.platform

import androidx.compose.ui.graphics.ImageBitmap
import com.linuxacme.voiletbook.model.PickedFile

expect fun getSavedToken(): String?
expect fun saveToken(token: String?)

expect suspend fun httpRequest(
    method: String,
    path: String,
    token: String? = null,
    jsonBody: String? = null
): Pair<Int, String>

expect suspend fun uploadMultipart(
    path: String,
    token: String? = null,
    fileFieldName: String,
    file: PickedFile,
    extraFields: Map<String, String> = emptyMap()
): Pair<Int, String>

expect suspend fun pickFile(accept: String): PickedFile?
expect suspend fun loadImageBitmap(url: String): ImageBitmap?
expect fun openWebReader(url: String)
expect fun openDownloadUrl(url: String)
expect fun hideLoadingSplash()