package com.linuxacme.voiletbook.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class User(
    val id: Long = 0,
    val username: String = "",
    val email: String = "",
    val nickname: String = "",
    @SerialName("avatar_url") val avatarUrl: String = "",
    val role: String = "user",
    @SerialName("created_at") val createdAt: String = ""
) {
    val isAdmin: Boolean get() = role == "admin"
    val displayName: String get() = nickname.ifBlank { username }
}

@Serializable
data class AuthResponse(
    val token: String,
    val user: User
)

@Serializable
data class Bookshelf(
    val id: Long = 0,
    val name: String = "",
    val description: String = "",
    @SerialName("book_count") val bookCount: Int = 0,
    @SerialName("created_at") val createdAt: String = ""
)

@Serializable
data class Book(
    val id: Long = 0,
    val title: String = "",
    val author: String = "",
    val format: String = "",
    @SerialName("file_size") val fileSize: Long = 0,
    @SerialName("shelf_id") val shelfId: Long? = null,
    @SerialName("shelf_name") val shelfName: String = "",
    @SerialName("is_favorite") val isFavorite: Boolean = false,
    val progress: Double = 0.0,
    val location: String = "",
    @SerialName("created_at") val createdAt: String = ""
)

@Serializable
data class BookTextResponse(
    val book: Book,
    val content: String,
    val progress: Double = 0.0,
    val location: String = ""
)

@Serializable
data class ToggleFavoriteResponse(
    @SerialName("is_favorite") val isFavorite: Boolean
)

@Serializable
data class WebDAVConfig(
    val url: String = "",
    val username: String = "",
    @SerialName("base_dir") val baseDir: String = "/VoiletBook",
    val configured: Boolean = false,
    @SerialName("has_password") val hasPassword: Boolean = false,
    @SerialName("updated_at") val updatedAt: String = ""
)

@Serializable
data class WebDAVTestResult(
    val ok: Boolean = false,
    val message: String = ""
)

@Serializable
data class SystemInfo(
    val version: String = "0.1.0",
    @SerialName("total_books") val totalBooks: Int = 0,
    @SerialName("total_shelves") val totalShelves: Int = 0,
    @SerialName("total_users") val totalUsers: Int = 0,
    @SerialName("webdav_configured") val webdavConfigured: Boolean = false
)

@Serializable
data class ApiError(
    val error: String = "请求失败"
)

data class PickedFile(
    val name: String,
    val size: Long,
    val nativeRef: Any
)

enum class NavTab(val label: String) {
    Favorites("收藏夹"),
    AllBooks("所有书籍"),
    Shelves("书架"),
    Settings("设置"),
    Users("用户管理")
}

fun formatFileSize(bytes: Long): String {
    if (bytes <= 0) return "0 B"
    val kb = 1024.0
    val mb = kb * 1024.0
    val gb = mb * 1024.0
    return when {
        bytes >= gb -> "${((bytes / gb) * 10).toInt() / 10.0} GB"
        bytes >= mb -> "${((bytes / mb) * 10).toInt() / 10.0} MB"
        bytes >= kb -> "${(bytes / kb).toInt()} KB"
        else -> "$bytes B"
    }
}