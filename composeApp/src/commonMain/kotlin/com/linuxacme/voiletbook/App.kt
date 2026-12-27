package com.linuxacme.voiletbook

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import com.linuxacme.voiletbook.model.*
import com.linuxacme.voiletbook.network.ApiClient
import com.linuxacme.voiletbook.platform.*
import com.linuxacme.voiletbook.theme.VoiletBookTheme
import com.linuxacme.voiletbook.theme.VoiletColors
import com.linuxacme.voiletbook.ui.*
import kotlinx.coroutines.launch

@Composable
fun VoiletBookApp() {
    VoiletBookTheme {
        val scope = rememberCoroutineScope()
        val snackbarHostState = remember { SnackbarHostState() }

        var token by remember { mutableStateOf(getSavedToken()) }
        var currentUser by remember { mutableStateOf<User?>(null) }
        var systemInfo by remember { mutableStateOf(SystemInfo()) }
        var webdavConfig by remember { mutableStateOf<WebDAVConfig?>(null) }
        var webdavStatusMsg by remember { mutableStateOf<String?>(null) }
        var webdavStatusOk by remember { mutableStateOf<Boolean?>(null) }

        var selectedTab by remember { mutableStateOf(NavTab.Favorites) }
        var sidebarExpanded by remember { mutableStateOf(true) }

        var allBooks by remember { mutableStateOf<List<Book>>(emptyList()) }
        var shelves by remember { mutableStateOf<List<Bookshelf>>(emptyList()) }
        var loadingBooks by remember { mutableStateOf(false) }

        var showAuthDialog by remember { mutableStateOf(false) }
        var authBusy by remember { mutableStateOf(false) }
        var authError by remember { mutableStateOf<String?>(null) }

        var showUploadDialog by remember { mutableStateOf(false) }
        var uploadFile by remember { mutableStateOf<PickedFile?>(null) }
        var uploadBusy by remember { mutableStateOf(false) }
        var uploadError by remember { mutableStateOf<String?>(null) }

        var deleteTargetBook by remember { mutableStateOf<Book?>(null) }
        var managedUsers by remember { mutableStateOf<List<User>>(emptyList()) }
        var loadingUsers by remember { mutableStateOf(false) }

        // Native TXT reader state
        var readingTxtBook by remember { mutableStateOf<Book?>(null) }
        var txtContent by remember { mutableStateOf<String?>(null) }
        var txtLoading by remember { mutableStateOf(false) }
        var txtError by remember { mutableStateOf<String?>(null) }

        fun toast(msg: String) {
            scope.launch { snackbarHostState.showSnackbar(msg) }
        }

        fun refreshAll() {
            scope.launch {
                loadingBooks = true
                runCatching { ApiClient.getSystemInfo() }.onSuccess { systemInfo = it }
                runCatching { ApiClient.listShelves(token) }.onSuccess { shelves = it }
                runCatching { ApiClient.listBooks(token) }.onSuccess { allBooks = it }
                if (token != null && currentUser?.isAdmin == true) {
                    runCatching { ApiClient.getWebDAVConfig(token!!) }.onSuccess { webdavConfig = it }
                    runCatching { ApiClient.listUsers(token!!) }.onSuccess { managedUsers = it }
                } else {
                    webdavConfig = null
                    managedUsers = emptyList()
                }
                loadingBooks = false
            }
        }

        // Initial bootstrap
        LaunchedEffect(Unit) {
            hideLoadingSplash()
            val saved = token
            if (saved != null) {
                runCatching { ApiClient.getMe(saved) }
                    .onSuccess { currentUser = it }
                    .onFailure {
                        token = null
                        saveToken(null)
                        currentUser = null
                    }
            }
            refreshAll()
        }

        LaunchedEffect(currentUser?.role) {
            if (selectedTab == NavTab.Users && currentUser?.isAdmin != true) {
                selectedTab = NavTab.Favorites
            }
        }

        fun openBook(book: Book) {
            val fmt = book.format.lowercase()
            val tok = token.orEmpty()
            when (fmt) {
                "txt", "md" -> {
                    readingTxtBook = book
                    txtContent = null
                    txtError = null
                    txtLoading = true
                    scope.launch {
                        runCatching { ApiClient.getBookText(token, book.id) }
                            .onSuccess { txtContent = it.content }
                            .onFailure { txtError = it.message ?: "读取文本失败" }
                        txtLoading = false
                    }
                }
                "epub" -> openWebReader("/reader/epub/${book.id}?token=$tok")
                "pdf" -> openWebReader("/reader/pdf/${book.id}?token=$tok")
                else -> {
                    toast("该格式 (${fmt.uppercase()}) 暂不支持在线阅读，正在下载...")
                    openDownloadUrl("/api/books/${book.id}/content?download=1&token=$tok")
                }
            }
        }

        Scaffold(
            snackbarHost = { SnackbarHost(snackbarHostState) },
            containerColor = VoiletColors.Background
        ) { padding ->
            Box(modifier = Modifier.fillMaxSize().padding(padding).background(VoiletColors.Background)) {
                val activeTxt = readingTxtBook
                if (activeTxt != null) {
                    TxtReaderScreen(
                        book = activeTxt,
                        textContent = txtContent,
                        loading = txtLoading,
                        errorMsg = txtError,
                        onBack = {
                            readingTxtBook = null
                            refreshAll()
                        },
                        onDownload = {
                            openDownloadUrl("/api/books/${activeTxt.id}/content?download=1&token=${token.orEmpty()}")
                        },
                        onSaveProgress = { pct ->
                            val tok = token ?: return@TxtReaderScreen
                            scope.launch {
                                runCatching { ApiClient.saveReadingProgress(tok, activeTxt.id, "", pct) }
                            }
                        }
                    )
                } else {
                    Row(modifier = Modifier.fillMaxSize()) {
                        VoiletSidebar(
                            expanded = sidebarExpanded,
                            onToggleExpanded = { sidebarExpanded = !sidebarExpanded },
                            selectedTab = selectedTab,
                            onSelectTab = { selectedTab = it },
                            currentUser = currentUser,
                            onUserCardClick = {
                                if (currentUser == null) {
                                    authError = null
                                    showAuthDialog = true
                                } else {
                                    selectedTab = NavTab.Settings
                                }
                            },
                            onUploadClick = {
                                uploadFile = null
                                uploadError = null
                                showUploadDialog = true
                            }
                        )

                        Box(modifier = Modifier.weight(1f).fillMaxHeight()) {
                            when (selectedTab) {
                                NavTab.Favorites -> FavoritesScreen(
                                    currentUser = currentUser,
                                    favorites = allBooks.filter { it.isFavorite },
                                    loading = loadingBooks,
                                    onRefresh = { refreshAll() },
                                    onBookClick = { openBook(it) },
                                    onGoAllBooks = { selectedTab = NavTab.AllBooks },
                                    onOpenLogin = {
                                        authError = null
                                        showAuthDialog = true
                                    }
                                )
                                NavTab.AllBooks -> AllBooksScreen(
                                    currentUser = currentUser,
                                    books = allBooks,
                                    loading = loadingBooks,
                                    onRefresh = { refreshAll() },
                                    onBookClick = { openBook(it) },
                                    onToggleFavorite = { book ->
                                        val tok = token
                                        if (tok == null) {
                                            toast("请先登录后再收藏书籍")
                                            showAuthDialog = true
                                        } else {
                                            scope.launch {
                                                runCatching { ApiClient.toggleFavorite(tok, book.id) }
                                                    .onSuccess { fav ->
                                                        allBooks = allBooks.map { if (it.id == book.id) it.copy(isFavorite = fav) else it }
                                                        toast(if (fav) "已加入收藏夹" else "已取消收藏")
                                                    }
                                                    .onFailure { toast(it.message ?: "操作失败") }
                                            }
                                        }
                                    },
                                    onRequestDelete = { book -> deleteTargetBook = book }
                                )
                                NavTab.Shelves -> ShelvesScreen(
                                    currentUser = currentUser,
                                    shelves = shelves,
                                    allBooks = allBooks,
                                    onBookClick = { openBook(it) },
                                    onCreateShelf = { name, desc ->
                                        val tok = token ?: return@ShelvesScreen
                                        scope.launch {
                                            runCatching { ApiClient.createShelf(tok, name, desc) }
                                                .onSuccess { toast("已创建书架「${it.name}」"); refreshAll() }
                                                .onFailure { toast(it.message ?: "创建失败") }
                                        }
                                    },
                                    onRenameShelf = { id, name, desc ->
                                        val tok = token ?: return@ShelvesScreen
                                        scope.launch {
                                            runCatching { ApiClient.updateShelf(tok, id, name, desc) }
                                                .onSuccess { toast("已更新书架"); refreshAll() }
                                                .onFailure { toast(it.message ?: "更新失败") }
                                        }
                                    },
                                    onDeleteShelf = { id ->
                                        val tok = token ?: return@ShelvesScreen
                                        scope.launch {
                                            runCatching { ApiClient.deleteShelf(tok, id) }
                                                .onSuccess { toast("已删除书架"); refreshAll() }
                                                .onFailure { toast(it.message ?: "删除失败") }
                                        }
                                    }
                                )
                                NavTab.Users -> UsersScreen(
                                    currentUser = currentUser,
                                    users = managedUsers,
                                    loading = loadingUsers,
                                    onRefresh = { refreshAll() },
                                    onCreateUser = { email, password, nickname ->
                                        val tok = token ?: return@UsersScreen
                                        scope.launch {
                                            loadingUsers = true
                                            runCatching { ApiClient.adminCreateUser(tok, email, password, nickname) }
                                                .onSuccess { toast("已创建用户 @" + it.username); refreshAll() }
                                                .onFailure { toast(it.message ?: "创建用户失败") }
                                            loadingUsers = false
                                        }
                                    },
                                    onResetPassword = { user, password ->
                                        val tok = token ?: return@UsersScreen
                                        scope.launch {
                                            runCatching { ApiClient.adminResetPassword(tok, user.id, password) }
                                                .onSuccess { toast("已重置 @" + user.username + " 的密码") }
                                                .onFailure { toast(it.message ?: "重置密码失败") }
                                        }
                                    },
                                    onDeleteUser = { user ->
                                        val tok = token ?: return@UsersScreen
                                        scope.launch {
                                            runCatching { ApiClient.adminDeleteUser(tok, user.id) }
                                                .onSuccess { toast("已删除用户 @" + user.username); refreshAll() }
                                                .onFailure { toast(it.message ?: "删除用户失败") }
                                        }
                                    }
                                )
                                NavTab.Settings -> SettingsScreen(
                                    currentUser = currentUser,
                                    systemInfo = systemInfo,
                                    webdavConfig = webdavConfig,
                                    webdavStatusMsg = webdavStatusMsg,
                                    webdavStatusOk = webdavStatusOk,
                                    onOpenLogin = {
                                        authError = null
                                        showAuthDialog = true
                                    },
                                    onLogout = {
                                        token = null
                                        saveToken(null)
                                        currentUser = null
                                        webdavConfig = null
                                        toast("已退出登录")
                                        refreshAll()
                                    },
                                    onUpdateNickname = { nick ->
                                        val tok = token ?: return@SettingsScreen
                                        scope.launch {
                                            runCatching { ApiClient.updateProfile(tok, nick) }
                                                .onSuccess { currentUser = it; toast("昵称已更新") }
                                                .onFailure { toast(it.message ?: "更新失败") }
                                        }
                                    },
                                    onPickAvatar = {
                                        val tok = token ?: return@SettingsScreen
                                        scope.launch {
                                            val picked = pickFile("image/png,image/jpeg,image/webp,image/gif")
                                            if (picked != null) {
                                                runCatching { ApiClient.uploadAvatar(tok, picked) }
                                                    .onSuccess { currentUser = it; toast("头像已更新") }
                                                    .onFailure { toast(it.message ?: "上传头像失败") }
                                            }
                                        }
                                    },
                                    onSaveWebDAV = { url, user, pass, dir ->
                                        val tok = token ?: return@SettingsScreen
                                        scope.launch {
                                            runCatching { ApiClient.saveWebDAVConfig(tok, url, user, pass, dir) }
                                                .onSuccess {
                                                    webdavConfig = it
                                                    webdavStatusOk = true
                                                    webdavStatusMsg = "WebDAV 配置已保存到数据库"
                                                    refreshAll()
                                                }
                                                .onFailure {
                                                    webdavStatusOk = false
                                                    webdavStatusMsg = it.message ?: "保存失败"
                                                }
                                        }
                                    },
                                    onTestWebDAV = { url, user, pass, dir ->
                                        val tok = token ?: return@SettingsScreen
                                        scope.launch {
                                            webdavStatusMsg = "正在测试连接..."
                                            webdavStatusOk = null
                                            runCatching { ApiClient.testWebDAV(tok, url, user, pass, dir) }
                                                .onSuccess {
                                                    webdavStatusOk = it.ok
                                                    webdavStatusMsg = it.message
                                                }
                                                .onFailure {
                                                    webdavStatusOk = false
                                                    webdavStatusMsg = it.message ?: "测试连接失败"
                                                }
                                        }
                                    }
                                )
                            }
                        }
                    }
                }
            }
        }

        if (showAuthDialog) {
            AuthDialog(
                busy = authBusy,
                errorMsg = authError,
                onDismiss = { showAuthDialog = false },
                onLogin = { identifier, password ->
                    scope.launch {
                        authBusy = true
                        authError = null
                        runCatching { ApiClient.login(identifier, password) }
                            .onSuccess {
                                token = it.token
                                saveToken(it.token)
                                currentUser = it.user
                                showAuthDialog = false
                                toast("欢迎回来，${it.user.displayName}")
                                refreshAll()
                            }
                            .onFailure { authError = it.message ?: "登录失败" }
                        authBusy = false
                    }
                },
            )
        }

        if (showUploadDialog) {
            UploadBookDialog(
                shelves = shelves,
                pickedFile = uploadFile,
                busy = uploadBusy,
                errorMsg = uploadError,
                onPickFile = {
                    scope.launch {
                        val picked = pickFile(".pdf,.epub,.txt,.md,.mobi,.azw3")
                        if (picked != null) uploadFile = picked
                    }
                },
                onDismiss = { showUploadDialog = false },
                onConfirm = { title, author, shelfId ->
                    val tok = token ?: return@UploadBookDialog
                    val file = uploadFile ?: return@UploadBookDialog
                    scope.launch {
                        uploadBusy = true
                        uploadError = null
                        runCatching { ApiClient.uploadBook(tok, file, title, author, shelfId) }
                            .onSuccess {
                                showUploadDialog = false
                                toast("已上传「${it.title}」")
                                refreshAll()
                            }
                            .onFailure { uploadError = it.message ?: "上传失败" }
                        uploadBusy = false
                    }
                }
            )
        }

        deleteTargetBook?.let { target ->
            DeleteBookDialog(
                book = target,
                onDismiss = { deleteTargetBook = null },
                onConfirm = {
                    val tok = token ?: return@DeleteBookDialog
                    deleteTargetBook = null
                    scope.launch {
                        runCatching { ApiClient.deleteBook(tok, target.id) }
                            .onSuccess { toast("已删除「${target.title}」"); refreshAll() }
                            .onFailure { toast(it.message ?: "删除失败") }
                    }
                }
            )
        }
    }
}