package com.linuxacme.voiletbook.platform

import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.toComposeImageBitmap
import com.linuxacme.voiletbook.model.PickedFile
import kotlinx.browser.document
import kotlinx.browser.localStorage
import kotlinx.browser.window
import kotlinx.coroutines.await
import kotlinx.coroutines.suspendCancellableCoroutine
import org.jetbrains.skia.Image
import org.khronos.webgl.ArrayBuffer
import org.khronos.webgl.Int8Array
import org.w3c.dom.HTMLInputElement
import org.w3c.fetch.Headers
import org.w3c.fetch.RequestInit
import org.w3c.files.File
import org.w3c.xhr.FormData
import kotlin.coroutines.resume

private const val TOKEN_KEY = "voiletbook_jwt_token"

actual fun getSavedToken(): String? {
    return localStorage.getItem(TOKEN_KEY)?.takeIf { it.isNotBlank() }
}

actual fun saveToken(token: String?) {
    if (token.isNullOrBlank()) {
        localStorage.removeItem(TOKEN_KEY)
    } else {
        localStorage.setItem(TOKEN_KEY, token)
    }
}

actual suspend fun httpRequest(
    method: String,
    path: String,
    token: String?,
    jsonBody: String?
): Pair<Int, String> {
    val headers = Headers()
    if (!token.isNullOrBlank()) {
        headers.append("Authorization", "Bearer $token")
    }
    if (jsonBody != null) {
        headers.append("Content-Type", "application/json")
    }
    val init = RequestInit(
        method = method,
        headers = headers,
        body = jsonBody
    )
    val resp = window.fetch(path, init).await()
    val text = resp.text().await()
    return resp.status.toInt() to text
}

actual suspend fun uploadMultipart(
    path: String,
    token: String?,
    fileFieldName: String,
    file: PickedFile,
    extraFields: Map<String, String>
): Pair<Int, String> {
    val form = FormData()
    extraFields.forEach { (k, v) -> form.append(k, v) }
    form.append(fileFieldName, file.nativeRef.unsafeCast<File>())

    val headers = Headers()
    if (!token.isNullOrBlank()) {
        headers.append("Authorization", "Bearer $token")
    }
    val init = RequestInit(
        method = "POST",
        headers = headers,
        body = form
    )
    val resp = window.fetch(path, init).await()
    val text = resp.text().await()
    return resp.status.toInt() to text
}

actual suspend fun pickFile(accept: String): PickedFile? = suspendCancellableCoroutine { cont ->
    val input = document.createElement("input") as HTMLInputElement
    input.type = "file"
    input.accept = accept
    input.style.display = "none"
    document.body?.appendChild(input)

    var resumed = false
    fun finish(result: PickedFile?) {
        if (!resumed) {
            resumed = true
            input.remove()
            if (cont.isActive) cont.resume(result)
        }
    }

    input.onchange = {
        val f = input.files?.item(0)
        if (f != null) {
            finish(PickedFile(name = f.name, size = f.size.toLong(), nativeRef = f))
        } else {
            finish(null)
        }
    }
    input.addEventListener("cancel", { finish(null) })
    input.click()
}

actual suspend fun loadImageBitmap(url: String): ImageBitmap? {
    return runCatching {
        val resp = window.fetch(url).await()
        if (!resp.ok) return null
        val buf: ArrayBuffer = resp.arrayBuffer().await()
        val int8 = Int8Array(buf)
        val bytes = ByteArray(int8.length) { i -> int8.asDynamic()[i] as Byte }
        Image.makeFromEncoded(bytes).toComposeImageBitmap()
    }.getOrNull()
}

actual fun openWebReader(url: String) {
    window.asDynamic().__voiletOpenReader(url)
}

actual fun openDownloadUrl(url: String) {
    window.open(url, "_blank")
}

actual fun hideLoadingSplash() {
    window.asDynamic().__voiletHideSplash()
}