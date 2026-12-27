package com.linuxacme.voiletbook.network

import com.linuxacme.voiletbook.model.*
import com.linuxacme.voiletbook.platform.httpRequest
import com.linuxacme.voiletbook.platform.uploadMultipart
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

class ApiException(message: String) : Exception(message)

object ApiClient {
    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    private inline fun <reified T> parseOrThrow(status: Int, body: String): T {
        if (status in 200..299) {
            return json.decodeFromString(body)
        }
        val msg = runCatching { json.decodeFromString<ApiError>(body).error }
            .getOrElse { "请求失败 (HTTP $status)" }
        throw ApiException(msg)
    }

    suspend fun getSystemInfo(): SystemInfo {
        val (code, body) = httpRequest("GET", "/api/system/info")
        return parseOrThrow(code, body)
    }

    suspend fun login(identifier: String, password: String): AuthResponse {
        val payload = buildJsonObject {
            put("identifier", identifier)
            put("password", password)
        }.toString()
        val (code, body) = httpRequest("POST", "/api/auth/login", jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun listUsers(token: String): List<User> {
        val (code, body) = httpRequest("GET", "/api/admin/users", token = token)
        return parseOrThrow(code, body)
    }

    suspend fun adminCreateUser(token: String, email: String, password: String, nickname: String): User {
        val payload = buildJsonObject {
            put("email", email)
            put("password", password)
            put("nickname", nickname)
        }.toString()
        val (code, body) = httpRequest("POST", "/api/admin/users", token = token, jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun adminResetPassword(token: String, userId: Long, password: String) {
        val payload = buildJsonObject { put("password", password) }.toString()
        val (code, body) = httpRequest("PUT", "/api/admin/users/$userId/password", token = token, jsonBody = payload)
        if (code !in 200..299) {
            val msg = runCatching { json.decodeFromString<ApiError>(body).error }.getOrElse { "重置密码失败" }
            throw ApiException(msg)
        }
    }

    suspend fun adminDeleteUser(token: String, userId: Long) {
        val (code, body) = httpRequest("DELETE", "/api/admin/users/$userId", token = token)
        if (code !in 200..299) {
            val msg = runCatching { json.decodeFromString<ApiError>(body).error }.getOrElse { "删除用户失败" }
            throw ApiException(msg)
        }
    }

    suspend fun register(email: String, password: String, nickname: String): AuthResponse {
        val payload = buildJsonObject {
            put("email", email)
            put("password", password)
            put("nickname", nickname)
        }.toString()
        val (code, body) = httpRequest("POST", "/api/auth/register", jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun getMe(token: String): User {
        val (code, body) = httpRequest("GET", "/api/auth/me", token = token)
        return parseOrThrow(code, body)
    }

    suspend fun updateProfile(token: String, nickname: String): User {
        val payload = buildJsonObject { put("nickname", nickname) }.toString()
        val (code, body) = httpRequest("PUT", "/api/me/profile", token = token, jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun uploadAvatar(token: String, file: PickedFile): User {
        val (code, body) = uploadMultipart("/api/me/avatar", token = token, fileFieldName = "avatar", file = file)
        return parseOrThrow(code, body)
    }

    suspend fun listShelves(token: String?): List<Bookshelf> {
        val (code, body) = httpRequest("GET", "/api/shelves", token = token)
        return parseOrThrow(code, body)
    }

    suspend fun createShelf(token: String, name: String, description: String): Bookshelf {
        val payload = buildJsonObject {
            put("name", name)
            put("description", description)
        }.toString()
        val (code, body) = httpRequest("POST", "/api/shelves", token = token, jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun updateShelf(token: String, id: Long, name: String, description: String): Bookshelf {
        val payload = buildJsonObject {
            put("name", name)
            put("description", description)
        }.toString()
        val (code, body) = httpRequest("PUT", "/api/shelves/$id", token = token, jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun deleteShelf(token: String, id: Long) {
        val (code, body) = httpRequest("DELETE", "/api/shelves/$id", token = token)
        if (code !in 200..299) {
            val msg = runCatching { json.decodeFromString<ApiError>(body).error }.getOrElse { "删除失败" }
            throw ApiException(msg)
        }
    }

    suspend fun listBooks(
        token: String?,
        favoritesOnly: Boolean = false,
        shelfId: Long? = null,
        query: String = ""
    ): List<Book> {
        val params = mutableListOf<String>()
        if (favoritesOnly) params += "favorites=1"
        if (shelfId != null) params += "shelf_id=$shelfId"
        if (query.isNotBlank()) params += "q=" + encodeQuery(query)
        val path = if (params.isEmpty()) "/api/books" else "/api/books?" + params.joinToString("&")
        val (code, body) = httpRequest("GET", path, token = token)
        return parseOrThrow(code, body)
    }

    suspend fun uploadBook(
        token: String,
        file: PickedFile,
        title: String,
        author: String,
        shelfId: Long?
    ): Book {
        val fields = mutableMapOf("title" to title, "author" to author)
        if (shelfId != null && shelfId > 0) {
            fields["shelf_id"] = shelfId.toString()
        }
        val (code, body) = uploadMultipart(
            path = "/api/books/upload",
            token = token,
            fileFieldName = "file",
            file = file,
            extraFields = fields
        )
        return parseOrThrow(code, body)
    }

    suspend fun deleteBook(token: String, id: Long) {
        val (code, body) = httpRequest("DELETE", "/api/books/$id", token = token)
        if (code !in 200..299) {
            val msg = runCatching { json.decodeFromString<ApiError>(body).error }.getOrElse { "删除失败" }
            throw ApiException(msg)
        }
    }

    suspend fun toggleFavorite(token: String, bookId: Long): Boolean {
        val (code, body) = httpRequest("POST", "/api/books/$bookId/favorite", token = token)
        return parseOrThrow<ToggleFavoriteResponse>(code, body).isFavorite
    }

    suspend fun getBookText(token: String?, bookId: Long): BookTextResponse {
        val (code, body) = httpRequest("GET", "/api/books/$bookId/text", token = token)
        return parseOrThrow(code, body)
    }

    suspend fun saveReadingProgress(token: String, bookId: Long, location: String, progress: Double) {
        val payload = buildJsonObject {
            put("location", location)
            put("progress", progress)
        }.toString()
        httpRequest("PUT", "/api/books/$bookId/progress", token = token, jsonBody = payload)
    }

    suspend fun getWebDAVConfig(token: String): WebDAVConfig {
        val (code, body) = httpRequest("GET", "/api/settings/webdav", token = token)
        return parseOrThrow(code, body)
    }

    suspend fun saveWebDAVConfig(
        token: String,
        url: String,
        username: String,
        password: String,
        baseDir: String
    ): WebDAVConfig {
        val payload = buildJsonObject {
            put("url", url)
            put("username", username)
            put("password", password)
            put("base_dir", baseDir)
        }.toString()
        val (code, body) = httpRequest("PUT", "/api/settings/webdav", token = token, jsonBody = payload)
        return parseOrThrow(code, body)
    }

    suspend fun testWebDAV(
        token: String,
        url: String,
        username: String,
        password: String,
        baseDir: String
    ): WebDAVTestResult {
        val payload = buildJsonObject {
            put("url", url)
            put("username", username)
            put("password", password)
            put("base_dir", baseDir)
        }.toString()
        val (code, body) = httpRequest("POST", "/api/settings/webdav/test", token = token, jsonBody = payload)
        return parseOrThrow(code, body)
    }

    private fun encodeQuery(s: String): String {
        val sb = StringBuilder()
        for (b in s.encodeToByteArray()) {
            val c = b.toInt() and 0xFF
            if ((c in 97..122) || (c in 65..90) || (c in 48..57) || c == 45 || c == 95 || c == 46) {
                sb.append(c.toChar())
            } else {
                sb.append("%")
                sb.append("0123456789ABCDEF"[c shr 4])
                sb.append("0123456789ABCDEF"[c and 0x0F])
            }
        }
        return sb.toString()
    }
}