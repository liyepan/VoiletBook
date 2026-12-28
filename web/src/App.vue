<script setup>
import { computed, onMounted, onBeforeUnmount, reactive, ref, watch } from "vue";
import { defineAsyncComponent } from "vue";
import { api, upload, getToken, setToken, fileUrl, formatSize } from "./api.js";
const Reader = defineAsyncComponent(() => import("./reader/Reader.vue"));

const token = ref(getToken());
const user = ref(null);
const isAdmin = computed(() => user.value?.role === "admin");
const tab = ref("favorites");
const collapsed = ref(false);
const mobileOpen = ref(false);
const books = ref([]);
const shelves = ref([]);
const users = ref([]);
const info = ref({ version: "0.5.1", total_books: 0, total_shelves: 0, webdav_configured: false });
const loading = ref(false);
const search = ref("");

const toasts = ref([]);
function toast(msg) {
  const id = Date.now() + Math.random();
  toasts.value.push({ id, msg });
  setTimeout(() => { toasts.value = toasts.value.filter((t) => t.id !== id); }, 2600);
}

const nav = computed(() => {
  const items = [
    { id: "favorites", label: "收藏夹", icon: "bookmark" },
    { id: "all", label: "所有书籍", icon: "book" },
    { id: "shelves", label: "书架", icon: "shelves" },
  ];
  if (isAdmin.value) items.push({ id: "users", label: "用户管理", icon: "users" });
  items.push({ id: "settings", label: "设置", icon: "settings" });
  return items;
});

function go(id) {
  tab.value = id;
  search.value = "";
  mobileOpen.value = false;
  if (id === "shelves") activeShelf.value = null;
}

async function refresh() {
  loading.value = true;
  try {
    const [i, s, b] = await Promise.all([
      api("GET", "/api/system/info"),
      api("GET", "/api/shelves"),
      api("GET", "/api/books"),
    ]);
    info.value = i;
    shelves.value = s || [];
    books.value = b || [];
    if (isAdmin.value) {
      users.value = (await api("GET", "/api/admin/users")) || [];
      try { webdav.value = await api("GET", "/api/settings/webdav"); syncWebdavForm(); } catch {}
      loadIndexStatus();
    } else {
      users.value = [];
      webdav.value = null;
    }
  } catch (e) {
    toast(e.message);
  } finally {
    loading.value = false;
  }
}

onMounted(async () => {
  if (token.value) {
    try { user.value = await api("GET", "/api/auth/me"); }
    catch { token.value = ""; setToken(""); user.value = null; }
  }
  await refresh();
  window.addEventListener("message", onReaderMessage);
  window.addEventListener("keydown", onKey);
});
onBeforeUnmount(() => {
  window.removeEventListener("message", onReaderMessage);
  window.removeEventListener("keydown", onKey);
});

watch(isAdmin, (v) => { if (!v && tab.value === "users") tab.value = "favorites"; });

/* ---------- auth ---------- */
const authOpen = ref(false);
const authBusy = ref(false);
const authErr = ref("");
const loginForm = reactive({ identifier: "", password: "" });
function openLogin() { authErr.value = ""; authOpen.value = true; }
async function doLogin() {
  authBusy.value = true; authErr.value = "";
  try {
    const res = await api("POST", "/api/auth/login", { identifier: loginForm.identifier.trim(), password: loginForm.password });
    token.value = res.token; setToken(res.token); user.value = res.user;
    authOpen.value = false; loginForm.password = "";
    toast("欢迎回来，" + (res.user.nickname || res.user.username));
    await refresh();
  } catch (e) { authErr.value = e.message; }
  finally { authBusy.value = false; }
}
function logout() {
  token.value = ""; setToken(""); user.value = null;
  toast("已退出登录");
  tab.value = "favorites";
  refresh();
}
function onUserCard() {
  if (!user.value) openLogin();
  else go("settings");
}

/* ---------- favorites / books ---------- */
const favorites = computed(() => {
  const q = search.value.trim().toLowerCase();
  return books.value.filter((b) => b.is_favorite && (!q || b.title.toLowerCase().includes(q) || (b.author || "").toLowerCase().includes(q)));
});
const sortedBooks = computed(() => {
  const q = search.value.trim().toLowerCase();
  return books.value
    .filter((b) => !q || b.title.toLowerCase().includes(q) || (b.author || "").toLowerCase().includes(q))
    .slice()
    .sort((a, b) => a.title.localeCompare(b.title, "zh-Hans-CN", { sensitivity: "base" }) || a.id - b.id);
});

const perRow = ref(6);
function updatePerRow() {
  const w = window.innerWidth - (window.innerWidth > 860 ? (collapsed.value ? 74 : 248) : 0) - 64;
  const cw = window.innerWidth <= 860 ? 118 : 148;
  perRow.value = Math.max(2, Math.min(7, Math.floor(w / cw)));
}
onMounted(() => { updatePerRow(); window.addEventListener("resize", updatePerRow); });
watch(collapsed, updatePerRow);
function chunk(list) {
  const out = [];
  for (let i = 0; i < list.length; i += perRow.value) out.push(list.slice(i, i + perRow.value));
  return out;
}

const palettes = [
  ["#4A3B8C", "#2B2058"], ["#265A4A", "#16382E"], ["#7D2E3B", "#4B1821"], ["#26426B", "#162844"],
  ["#9E5236", "#66311E"], ["#285F6B", "#173A42"], ["#8C6828", "#573E14"], ["#59385C", "#361F38"],
];
function coverStyle(b) {
  let h = 0;
  const s = b.title || "";
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
  h = Math.abs(h * 31 + (b.id | 0));
  const p = palettes[h % palettes.length];
  return { background: "linear-gradient(180deg, " + p[0] + ", " + p[1] + ")" };
}

async function toggleFav(b) {
  if (!user.value) { toast("请先登录后再收藏书籍"); openLogin(); return; }
  try {
    const res = await api("POST", "/api/books/" + b.id + "/favorite");
    b.is_favorite = res.is_favorite;
    toast(res.is_favorite ? "已加入收藏夹" : "已取消收藏");
  } catch (e) { toast(e.message); }
}

/* long press */
const deleteBook = ref(null);
const pressing = ref(null);
let pressTimer = null;
let longFired = false;
function pressStart(b) {
  longFired = false;
  if (!isAdmin.value) return;
  pressing.value = b.id;
  pressTimer = setTimeout(() => { longFired = true; pressing.value = null; deleteBook.value = b; }, 600);
}
function pressEnd() { clearTimeout(pressTimer); pressing.value = null; }
function rowClick(b) { if (longFired) { longFired = false; return; } openBook(b); }
function onContext(e, b) { if (isAdmin.value) { e.preventDefault(); deleteBook.value = b; } }
async function confirmDeleteBook() {
  const b = deleteBook.value; deleteBook.value = null;
  try { await api("DELETE", "/api/books/" + b.id); toast("已删除「" + b.title + "」"); await refresh(); }
  catch (e) { toast(e.message); }
}

/* ---------- shelves ---------- */
const activeShelf = ref(null);
const shelfDialog = ref(null); // {id?, name, description}
const shelfDelete = ref(null);
const shelfBooks = computed(() => {
  if (!activeShelf.value) return [];
  return books.value.filter((b) => b.shelf_id === activeShelf.value.id)
    .slice().sort((a, b) => a.title.localeCompare(b.title, "zh-Hans-CN"));
});
function newShelf() { shelfDialog.value = { name: "", description: "" }; }
function editShelf(s) { shelfDialog.value = { id: s.id, name: s.name, description: s.description }; }
async function saveShelf() {
  const d = shelfDialog.value;
  try {
    if (d.id) await api("PUT", "/api/shelves/" + d.id, { name: d.name.trim(), description: d.description.trim() });
    else await api("POST", "/api/shelves", { name: d.name.trim(), description: d.description.trim() });
    shelfDialog.value = null; toast("书架已保存"); await refresh();
    if (activeShelf.value) activeShelf.value = shelves.value.find((s) => s.id === activeShelf.value.id) || null;
  } catch (e) { toast(e.message); }
}
async function confirmDeleteShelf() {
  const s = shelfDelete.value; shelfDelete.value = null;
  try { await api("DELETE", "/api/shelves/" + s.id); toast("已删除书架"); await refresh(); }
  catch (e) { toast(e.message); }
}

/* ---------- upload ---------- */
const uploadOpen = ref(false);
const uploadQueue = ref([]);
const uploadShelf = ref("");
const uploadBusy = ref(false);
const uploadErr = ref("");
const dragOver = ref(false);
const fileInput = ref(null);
let queueSeq = 0;
const SUPPORTED_EXT = ["pdf", "epub", "txt", "md", "mobi", "azw3"];
const LAST_UPLOAD_SHELF = "voiletbook_upload_shelf";
function defaultUploadShelf() {
  if (activeShelf.value && shelves.value.some((s) => s.id === activeShelf.value.id)) return String(activeShelf.value.id);
  let saved = null;
  try { saved = localStorage.getItem(LAST_UPLOAD_SHELF); } catch {}
  if (saved === "") return "";
  if (saved && shelves.value.some((s) => String(s.id) === saved)) return saved;
  return "";
}
function openUpload() {
  uploadQueue.value = []; uploadErr.value = "";
  uploadShelf.value = defaultUploadShelf();
  uploadOpen.value = true;
}
function addFiles(list) {
  for (const f of Array.from(list || [])) {
    const ext = (f.name.split(".").pop() || "").toLowerCase();
    uploadQueue.value.push({
      key: ++queueSeq, file: f, name: f.name, size: f.size,
      title: f.name.replace(/\.[^.]+$/, ""), author: "",
      status: SUPPORTED_EXT.includes(ext) ? "pending" : "unsupported",
      progress: 0, error: SUPPORTED_EXT.includes(ext) ? "" : "不支持的格式",
    });
  }
}
function onFilePicked(e) {
  addFiles(e.target.files);
  e.target.value = "";
}
function onDrop(e) {
  dragOver.value = false;
  if (uploadBusy.value) return;
  addFiles(e.dataTransfer && e.dataTransfer.files);
}
function removeQueued(item) {
  if (uploadBusy.value && item.status === "uploading") return;
  uploadQueue.value = uploadQueue.value.filter((q) => q.key !== item.key);
}
async function uploadOne(item) {
  item.status = "uploading"; item.progress = 0; item.error = "";
  const fd = new FormData();
  fd.append("file", item.file);
  fd.append("title", item.title.trim() || item.name.replace(/\.[^.]+$/, ""));
  fd.append("author", item.author.trim());
  if (uploadShelf.value) fd.append("shelf_id", String(uploadShelf.value));
  try {
    await upload("/api/books/upload", fd, (p) => { item.progress = p; });
    item.status = "done"; item.progress = 1;
    return true;
  } catch (e) {
    item.status = "error"; item.error = e.message;
    return false;
  }
}
async function doUpload() {
  const todo = uploadQueue.value.filter((q) => q.status === "pending" || q.status === "error");
  if (!todo.length) return;
  uploadBusy.value = true; uploadErr.value = "";
  let ok = 0;
  for (const item of todo) {
    if (await uploadOne(item)) ok++;
  }
  uploadBusy.value = false;
  if (ok) { try { localStorage.setItem(LAST_UPLOAD_SHELF, uploadShelf.value ? String(uploadShelf.value) : ""); } catch {} }
  await refresh();
  const failed = uploadQueue.value.filter((q) => q.status === "error").length;
  if (ok) toast(`已上传 ${ok} 本书`);
  if (!failed && !uploadQueue.value.some((q) => q.status === "unsupported")) uploadOpen.value = false;
  else if (failed) uploadErr.value = `${failed} 本上传失败，可点击重试`;
}
async function retryOne(item) {
  if (uploadBusy.value) return;
  uploadBusy.value = true;
  const ok = await uploadOne(item);
  uploadBusy.value = false;
  if (ok) await refresh();
}
const uploadPendingCount = computed(() => uploadQueue.value.filter((q) => q.status === "pending" || q.status === "error").length);

/* ---------- users ---------- */
const createUserOpen = ref(false);
const newUser = reactive({ email: "", username: "", nickname: "", password: "", confirm: "" });
const editUser = ref(null);
const editUsername = ref("");
const resetUser = ref(null);
const resetForm = reactive({ password: "", confirm: "" });
const deleteUser = ref(null);
async function doCreateUser() {
  try {
    const u = await api("POST", "/api/admin/users", { email: newUser.email.trim(), username: newUser.username.trim(), password: newUser.password, nickname: newUser.nickname.trim() });
    createUserOpen.value = false;
    toast("已创建用户 @" + u.username);
    await refresh();
  } catch (e) { toast(e.message); }
}
async function doReset() {
  const u = resetUser.value;
  try { await api("PUT", "/api/admin/users/" + u.id + "/password", { password: resetForm.password }); resetUser.value = null; toast("已重置 @" + u.username + " 的密码"); }
  catch (e) { toast(e.message); }
}
async function doEditUsername() {
  const u = editUser.value;
  try {
    const updated = await api("PUT", "/api/admin/users/" + u.id + "/username", { username: editUsername.value.trim() });
    editUser.value = null;
    toast("已将用户名改为 @" + updated.username);
    await refresh();
  } catch (e) { toast(e.message); }
}
async function doDeleteUser() {
  const u = deleteUser.value; deleteUser.value = null;
  try { await api("DELETE", "/api/admin/users/" + u.id); toast("已删除用户 @" + u.username); await refresh(); }
  catch (e) { toast(e.message); }
}

/* ---------- settings ---------- */
const nickname = ref("");
watch(user, (u) => { nickname.value = u?.nickname || ""; }, { immediate: true });
const avatarInput = ref(null);
async function onAvatarPicked(e) {
  const f = e.target.files && e.target.files[0];
  e.target.value = "";
  if (!f) return;
  const fd = new FormData(); fd.append("avatar", f);
  try { user.value = await upload("/api/me/avatar", fd); toast("头像已更新"); }
  catch (err) { toast(err.message); }
}
async function saveNickname() {
  if (!nickname.value.trim()) return;
  try { user.value = await api("PUT", "/api/me/profile", { nickname: nickname.value.trim() }); toast("昵称已更新"); }
  catch (e) { toast(e.message); }
}
const webdav = ref(null);
const wd = reactive({ url: "", username: "", password: "", base_dir: "/VoiletBook" });
const wdMsg = ref("");
const wdOk = ref(null);
function syncWebdavForm() {
  if (!webdav.value) return;
  wd.url = webdav.value.url || "";
  wd.username = webdav.value.username || "";
  wd.base_dir = webdav.value.base_dir || "/VoiletBook";
}
async function saveWebdav() {
  try {
    webdav.value = await api("PUT", "/api/settings/webdav", { url: wd.url.trim(), username: wd.username.trim(), password: wd.password, base_dir: wd.base_dir.trim() });
    wd.password = ""; wdOk.value = true; wdMsg.value = "WebDAV 配置已保存到数据库";
    refresh();
  } catch (e) { wdOk.value = false; wdMsg.value = e.message; }
}
async function testWebdav() {
  wdMsg.value = "正在测试连接..."; wdOk.value = null;
  try {
    const r = await api("POST", "/api/settings/webdav/test", { url: wd.url.trim(), username: wd.username.trim(), password: wd.password, base_dir: wd.base_dir.trim() });
    wdOk.value = r.ok; wdMsg.value = r.message;
  } catch (e) { wdOk.value = false; wdMsg.value = e.message; }
}

const rebuild = ref({ running: false, total: 0, done: 0, failed: 0, failures: [] });
const indexCounts = ref(null);
let rebuildTimer = null;
const rebuildPercent = computed(() => rebuild.value.total ? Math.round(rebuild.value.done / rebuild.value.total * 100) : (rebuild.value.running ? 0 : 100));
async function loadIndexStatus() {
  if (!isAdmin.value) return;
  try {
    const r = await api("GET", "/api/settings/index");
    rebuild.value = r.rebuild || rebuild.value;
    indexCounts.value = r.counts || null;
    if (rebuild.value.running) scheduleRebuildPoll();
  } catch {}
}
function scheduleRebuildPoll() {
  clearTimeout(rebuildTimer);
  rebuildTimer = setTimeout(async () => {
    await loadIndexStatus();
    if (rebuild.value.running) scheduleRebuildPoll();
  }, 1000);
}
async function rebuildIndex() {
  try {
    const r = await api("POST", "/api/settings/index/rebuild");
    rebuild.value = r.rebuild || rebuild.value;
    indexCounts.value = r.counts || indexCounts.value;
    scheduleRebuildPoll();
  } catch (e) { toast(e.message); }
}

/* ---------- readers ---------- */
const readingBook = ref(null);

async function openBook(b) {
  const fmt = (b.format || "").toLowerCase();
  if (["txt", "md", "epub", "pdf"].includes(fmt)) {
    readingBook.value = b;
  } else {
    toast("该格式暂不支持在线阅读，正在下载...");
    window.open(fileUrl(b.id, true), "_blank");
  }
}
async function closeReader() {
  readingBook.value = null;
  await refresh();
}
function onReaderMessage() {}
function onKey() {}
function download(b) { window.open(fileUrl(b.id, true), "_blank"); }

const initial = (u) => ((u?.nickname || u?.username || "V")[0] || "V").toUpperCase();
</script>

<template>
  <div class="app">
    <div class="backdrop" :class="{ show: mobileOpen }" @click="mobileOpen = false"></div>
    <aside class="sidebar" :class="{ collapsed, open: mobileOpen }">
      <div>
        <div class="brand">
          <div class="brand-left" v-if="!collapsed || mobileOpen">
            <img src="/icon.svg" alt="VoiletBook" />
            <span class="brand-name">VoiletBook</span>
          </div>
          <button class="icon-btn collapse-btn" @click="collapsed = !collapsed" :title="collapsed ? '展开侧边栏' : '收起侧边栏'" :aria-label="collapsed ? '展开侧边栏' : '收起侧边栏'">
            <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor"><path v-if="!collapsed" d="M15.41 7.41 14 6l-6 6 6 6 1.41-1.41L10.83 12z"/><path v-else d="M10 6 8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z"/></svg>
          </button>
        </div>

        <button class="user-card" @click="onUserCard" :title="user ? (user.nickname || user.username) + (isAdmin ? '（管理员）' : '') : '登录'" :aria-label="user ? '用户：' + (user.nickname || user.username) + (isAdmin ? '（管理员）' : '') : '登录'">
          <div class="avatar">
            <img v-if="user?.avatar_url" :src="user.avatar_url" alt="头像" />
            <span v-else>{{ initial(user) }}</span>
          </div>
          <div class="user-meta">
            <template v-if="user">
              <div class="user-name"><span class="name">{{ user.nickname || user.username }}</span><span v-if="isAdmin" class="badge">管理员</span></div>
              <div class="user-sub">@{{ user.username }}</div>
            </template>
            <template v-else>
              <div class="login-title">登录</div>
              <div class="user-sub">同步收藏与阅读进度</div>
            </template>
          </div>
        </button>

        <nav class="nav">
          <button v-for="n in nav" :key="n.id" class="nav-item" :class="{ active: tab === n.id }" @click="go(n.id)" :title="n.label" :aria-label="n.label">
            <svg v-if="n.icon === 'bookmark'" viewBox="0 0 24 24" fill="currentColor"><path d="M17 3H7c-1.1 0-2 .9-2 2v16l7-3 7 3V5c0-1.1-.9-2-2-2z"/></svg>
            <svg v-else-if="n.icon === 'book'" viewBox="0 0 24 24" fill="currentColor"><path d="M21 5c-1.11-.35-2.33-.5-3.5-.5-1.95 0-4.05.4-5.5 1.5-1.45-1.1-3.55-1.5-5.5-1.5S2.45 4.9 1 6v14.65c0 .25.25.5.5.5.1 0 .15-.05.25-.05C3.1 20.45 5.05 20 6.5 20c1.95 0 4.05.4 5.5 1.5 1.35-.85 3.8-1.5 5.5-1.5 1.65 0 3.35.3 4.75 1.05.1.05.15.05.25.05.25 0 .5-.25.5-.5V6c-.6-.45-1.25-.75-2-1zm0 13.5c-1.1-.35-2.3-.5-3.5-.5-1.7 0-4.15.65-5.5 1.5V8c1.35-.85 3.8-1.5 5.5-1.5 1.2 0 2.4.15 3.5.5v11.5z"/></svg>
            <svg v-else-if="n.icon === 'shelves'" viewBox="0 0 24 24" fill="currentColor"><path d="M4 6H2v14c0 1.1.9 2 2 2h14v-2H4V6zm16-4H8c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h12c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm0 10-2.5-1.5L15 12V4h5v8z"/></svg>
            <svg v-else-if="n.icon === 'users'" viewBox="0 0 24 24" fill="currentColor"><path d="M16 11c1.66 0 2.99-1.34 2.99-3S17.66 5 16 5s-3 1.34-3 3 1.34 3 3 3zm-8 0c1.66 0 2.99-1.34 2.99-3S9.66 5 8 5 5 6.34 5 8s1.34 3 3 3zm0 2c-2.33 0-7 1.17-7 3.5V19h14v-2.5c0-2.33-4.67-3.5-7-3.5zm8 0c-.29 0-.62.02-.97.05 1.16.84 1.97 1.97 1.97 3.45V19h6v-2.5c0-2.33-4.67-3.5-7-3.5z"/></svg>
            <svg v-else viewBox="0 0 24 24" fill="currentColor"><path d="M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58c.18-.14.23-.41.12-.61l-1.92-3.32c-.12-.22-.37-.29-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54c-.04-.24-.24-.41-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96c-.22-.08-.47 0-.59.22L2.74 8.87c-.12.21-.08.47.12.61l2.03 1.58c-.05.3-.09.63-.09.94s.02.64.07.94l-2.03 1.58c-.18.14-.23.41-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32c.12-.22.07-.47-.12-.61l-2.01-1.58zM12 15.6c-1.98 0-3.6-1.62-3.6-3.6s1.62-3.6 3.6-3.6 3.6 1.62 3.6 3.6-1.62 3.6-3.6 3.6z"/></svg>
            <span>{{ n.label }}</span>
          </button>
        </nav>
      </div>
      <div v-if="isAdmin">
        <button class="upload-btn" @click="openUpload" title="上传书籍" aria-label="上传书籍">
          <svg viewBox="0 0 24 24" width="20" height="20" fill="currentColor"><path d="M19.35 10.04C18.67 6.59 15.64 4 12 4 9.11 4 6.6 5.64 5.35 8.04 2.34 8.36 0 10.91 0 14c0 3.31 2.69 6 6 6h13c2.76 0 5-2.24 5-5 0-2.64-2.05-4.78-4.65-4.96zM14 13v4h-4v-4H7l5-5 5 5h-3z"/></svg>
          <span>上传书籍</span>
        </button>
      </div>
    </aside>

    <main class="main">
      <!-- Favorites -->
      <section v-if="tab === 'favorites'" class="page">
        <div class="page-head">
          <div style="display:flex;gap:8px;align-items:flex-start">
            <button class="icon-btn mobile-menu" @click="mobileOpen = true" aria-label="菜单"><svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor"><path d="M3 18h18v-2H3v2zm0-5h18v-2H3v2zm0-7v2h18V6H3z"/></svg></button>
            <div>
              <h1>收藏夹 · 我的书架</h1>
              <p v-if="user">欢迎回来，{{ user.nickname || user.username }} · 共收藏 {{ favorites.length }} 本好书</p>
              <p v-else>登录后可将喜爱的书籍摆上专属书架</p>
            </div>
          </div>
          <div class="head-actions">
            <label class="search"><svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor"><path d="M15.5 14h-.79l-.28-.27A6.47 6.47 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg><input v-model="search" placeholder="搜索收藏书籍..." /></label>
          </div>
        </div>
        <div v-if="loading && !books.length" class="loading">加载中...</div>
        <div v-else-if="!user" class="empty">
          <div class="ico"><svg viewBox="0 0 24 24" width="32" height="32" fill="currentColor"><path d="M21 5c-1.11-.35-2.33-.5-3.5-.5-1.95 0-4.05.4-5.5 1.5-1.45-1.1-3.55-1.5-5.5-1.5S2.45 4.9 1 6v14.65c0 .25.25.5.5.5.1 0 .15-.05.25-.05C3.1 20.45 5.05 20 6.5 20c1.95 0 4.05.4 5.5 1.5 1.35-.85 3.8-1.5 5.5-1.5 1.65 0 3.35.3 4.75 1.05.1.05.15.05.25.05.25 0 .5-.25.5-.5V6c-.6-.45-1.25-.75-2-1zm0 13.5c-1.1-.35-2.3-.5-3.5-.5-1.7 0-4.15.65-5.5 1.5V8c1.35-.85 3.8-1.5 5.5-1.5 1.2 0 2.4.15 3.5.5v11.5z"/></svg></div>
          <h2>登录后开启你的私人书房</h2>
          <p>使用用户名或邮箱登录，收藏的电子书会以书架形式展示在这里，并自动同步阅读进度。</p>
          <button class="btn" style="margin-top:20px" @click="openLogin">立即登录</button>
        </div>
        <div v-else-if="!favorites.length" class="empty">
          <div class="ico"><svg viewBox="0 0 24 24" width="32" height="32" fill="currentColor"><path d="M21 5c-1.11-.35-2.33-.5-3.5-.5-1.95 0-4.05.4-5.5 1.5-1.45-1.1-3.55-1.5-5.5-1.5S2.45 4.9 1 6v14.65c0 .25.25.5.5.5.1 0 .15-.05.25-.05C3.1 20.45 5.05 20 6.5 20c1.95 0 4.05.4 5.5 1.5 1.35-.85 3.8-1.5 5.5-1.5 1.65 0 3.35.3 4.75 1.05.1.05.15.05.25.05.25 0 .5-.25.5-.5V6c-.6-.45-1.25-.75-2-1zm0 13.5c-1.1-.35-2.3-.5-3.5-.5-1.7 0-4.15.65-5.5 1.5V8c1.35-.85 3.8-1.5 5.5-1.5 1.2 0 2.4.15 3.5.5v11.5z"/></svg></div>
          <h2>{{ search ? "未找到匹配的收藏书籍" : "书架还是空的" }}</h2>
          <p>{{ search ? "试试更换关键词搜索。" : "前往「所有书籍」点击右侧星号按钮，即可把喜欢的书摆到主页书架上。" }}</p>
          <button class="btn" style="margin-top:20px" @click="go('all')">浏览所有书籍</button>
        </div>
        <template v-else>
          <div v-for="(row, ri) in chunk(favorites)" :key="ri" class="shelf-block">
            <div class="shelf-books">
              <div v-for="b in row" :key="b.id" class="cover" :style="coverStyle(b)" @click="openBook(b)">
                <div class="spine"></div>
                <div class="frame">
                  <span class="fmt-pill">{{ (b.format || "").toUpperCase() }}</span>
                  <div class="title-wrap">
                    <div class="ctitle">{{ b.title }}</div>
                    <div v-if="b.author" class="cauthor">{{ b.author }}</div>
                  </div>
                  <div v-if="b.shelf_name" class="cshelf">{{ b.shelf_name }}</div>
                </div>
                <svg v-if="b.is_favorite" class="star" viewBox="0 0 24 24" fill="currentColor"><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"/></svg>
                <div v-if="b.progress > 0.01" class="progress"><i :style="{ width: Math.min(100, b.progress * 100) + '%' }"></i></div>
              </div>
            </div>
            <div class="shelf-plank"></div>
            <div class="shelf-under"></div>
          </div>
        </template>
      </section>

      <!-- All books -->
      <section v-else-if="tab === 'all'" class="page">
        <div class="page-head">
          <div style="display:flex;gap:8px;align-items:flex-start">
            <button class="icon-btn mobile-menu" @click="mobileOpen = true" aria-label="菜单"><svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor"><path d="M3 18h18v-2H3v2zm0-5h18v-2H3v2zm0-7v2h18V6H3z"/></svg></button>
            <div>
              <h1>所有书籍</h1>
              <p>按书名排序 · 共 {{ sortedBooks.length }} 本{{ isAdmin ? " · 长按书籍可删除" : "" }}</p>
            </div>
          </div>
          <div class="head-actions">
            <label class="search"><svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor"><path d="M15.5 14h-.79l-.28-.27A6.47 6.47 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg><input v-model="search" placeholder="按书名或作者筛选..." /></label>
          </div>
        </div>
        <div v-if="!sortedBooks.length" class="empty">
          <div class="ico"><svg viewBox="0 0 24 24" width="32" height="32" fill="currentColor"><path d="M21 5c-1.11-.35-2.33-.5-3.5-.5-1.95 0-4.05.4-5.5 1.5-1.45-1.1-3.55-1.5-5.5-1.5S2.45 4.9 1 6v14.65c0 .25.25.5.5.5.1 0 .15-.05.25-.05C3.1 20.45 5.05 20 6.5 20c1.95 0 4.05.4 5.5 1.5 1.35-.85 3.8-1.5 5.5-1.5 1.65 0 3.35.3 4.75 1.05.1.05.15.05.25.05.25 0 .5-.25.5-.5V6c-.6-.45-1.25-.75-2-1zm0 13.5c-1.1-.35-2.3-.5-3.5-.5-1.7 0-4.15.65-5.5 1.5V8c1.35-.85 3.8-1.5 5.5-1.5 1.2 0 2.4.15 3.5.5v11.5z"/></svg></div>
          <h2>{{ search ? "没有找到匹配的书籍" : "书库暂无书籍" }}</h2>
          <p>{{ isAdmin ? "点击左下角「上传书籍」添加 PDF、EPUB 或 TXT 电子书。" : "等待管理员上传电子书后即可在线阅读。" }}</p>
        </div>
        <div v-else class="book-list">
          <div v-for="b in sortedBooks" :key="b.id" class="row" :class="{ pressing: pressing === b.id }"
               @click="rowClick(b)" @contextmenu="onContext($event, b)"
               @pointerdown="pressStart(b)" @pointerup="pressEnd" @pointerleave="pressEnd" @pointercancel="pressEnd">
            <div class="mini" :style="coverStyle(b)">
              <div class="spine"></div>
              <div class="mt"><b>{{ (b.title || "").slice(0, 4) }}</b><small>{{ (b.format || "").toUpperCase() }}</small></div>
            </div>
            <div class="row-main">
              <div class="row-title">{{ b.title }}</div>
              <div class="meta">
                <span class="chip primary">{{ (b.format || "").toUpperCase() }}</span>
                <span v-if="b.shelf_name" class="chip">{{ b.shelf_name }}</span>
                <span v-if="b.author">{{ b.author }}</span>
                <span style="color:var(--ink-3)">{{ formatSize(b.file_size) }}</span>
              </div>
            </div>
            <button class="star-btn" :class="{ on: b.is_favorite }" @click.stop="toggleFav(b)" @pointerdown.stop :title="b.is_favorite ? '取消收藏' : '加入收藏'">
              <svg v-if="b.is_favorite" viewBox="0 0 24 24" width="26" height="26" fill="currentColor"><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"/></svg>
              <svg v-else viewBox="0 0 24 24" width="26" height="26" fill="currentColor"><path d="M22 9.24l-7.19-.62L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21 12 17.27 18.18 21l-1.63-7.03L22 9.24zM12 15.4l-3.76 2.27 1-4.28-3.32-2.88 4.38-.38L12 6.1l1.71 4.04 4.38.38-3.32 2.88 1 4.28L12 15.4z"/></svg>
            </button>
          </div>
        </div>
      </section>

      <!-- Shelves -->
      <section v-else-if="tab === 'shelves'" class="page">
        <div class="page-head">
          <div style="display:flex;gap:8px;align-items:flex-start">
            <button class="icon-btn mobile-menu" @click="mobileOpen = true" aria-label="菜单"><svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor"><path d="M3 18h18v-2H3v2zm0-5h18v-2H3v2zm0-7v2h18V6H3z"/></svg></button>
            <button v-if="activeShelf" class="icon-btn" @click="activeShelf = null" title="返回"><svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor"><path d="M20 11H7.83l5.59-5.59L12 4l-8 8 8 8 1.41-1.41L7.83 13H20v-2z"/></svg></button>
            <div v-if="activeShelf">
              <h1>{{ activeShelf.name }}</h1>
              <p v-if="activeShelf.description">{{ activeShelf.description }}</p>
            </div>
            <div v-else>
              <h1>书架分类</h1>
              <p>按主题整理书库 · 共 {{ shelves.length }} 个书架</p>
            </div>
          </div>
          <button v-if="isAdmin && !activeShelf" class="btn" @click="newShelf">+ 新建书架</button>
        </div>
        <template v-if="activeShelf">
          <div v-if="!shelfBooks.length" class="empty"><h2>「{{ activeShelf.name }}」书架暂无书籍</h2><p>管理员上传书籍时可以选择放入此书架。</p></div>
          <template v-else>
            <div v-for="(row, ri) in chunk(shelfBooks)" :key="ri" class="shelf-block">
              <div class="shelf-books">
                <div v-for="b in row" :key="b.id" class="cover" :style="coverStyle(b)" @click="openBook(b)">
                  <div class="spine"></div>
                  <div class="frame">
                    <span class="fmt-pill">{{ (b.format || "").toUpperCase() }}</span>
                    <div class="title-wrap"><div class="ctitle">{{ b.title }}</div><div v-if="b.author" class="cauthor">{{ b.author }}</div></div>
                    <div v-if="b.shelf_name" class="cshelf">{{ b.shelf_name }}</div>
                  </div>
                  <svg v-if="b.is_favorite" class="star" viewBox="0 0 24 24" fill="currentColor"><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"/></svg>
                </div>
              </div>
              <div class="shelf-plank"></div>
              <div class="shelf-under"></div>
            </div>
          </template>
        </template>
        <div v-else-if="!shelves.length" class="empty"><h2>还没有书架分类</h2><p>管理员可以点击右上角「新建书架」来创建分类。</p></div>
        <div v-else class="shelf-list">
          <div v-for="s in shelves" :key="s.id" class="row shelf-row" @click="activeShelf = s">
            <div class="shelf-icon"><svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor"><path d="M4 6H2v14c0 1.1.9 2 2 2h14v-2H4V6zm16-4H8c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h12c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm0 10-2.5-1.5L15 12V4h5v8z"/></svg></div>
            <div class="row-main">
              <div class="row-title">{{ s.name }}</div>
              <div v-if="s.description" class="meta">{{ s.description }}</div>
            </div>
            <span class="count-pill">{{ s.book_count }} 本</span>
            <template v-if="isAdmin">
              <button class="icon-btn" title="编辑" @click.stop="editShelf(s)"><svg viewBox="0 0 24 24" width="19" height="19" fill="currentColor"><path d="M3 17.25V21h3.75L17.81 9.94l-3.75-3.75L3 17.25zM20.71 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75 1.83-1.83z"/></svg></button>
              <button class="icon-btn" title="删除" style="color:var(--danger)" @click.stop="shelfDelete = s"><svg viewBox="0 0 24 24" width="19" height="19" fill="currentColor"><path d="M6 19c0 1.1.9 2 2 2h8c1.1 0 2-.9 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z"/></svg></button>
            </template>
          </div>
        </div>
      </section>

      <!-- Users -->
      <section v-else-if="tab === 'users' && isAdmin" class="page">
        <div class="page-head">
          <div style="display:flex;gap:8px;align-items:flex-start">
            <button class="icon-btn mobile-menu" @click="mobileOpen = true" aria-label="菜单"><svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor"><path d="M3 18h18v-2H3v2zm0-5h18v-2H3v2zm0-7v2h18V6H3z"/></svg></button>
            <div>
              <h1>用户管理</h1>
              <p>共 {{ users.length }} 个账号 · 由管理员创建账号并分配密码，公开注册已关闭</p>
            </div>
          </div>
          <div class="head-actions">
            <button class="btn" @click="createUserOpen = true; Object.assign(newUser, { email: '', username: '', nickname: '', password: '', confirm: '' })">+ 新建用户</button>
          </div>
        </div>
        <div class="user-list">
          <div v-for="u in users" :key="u.id" class="row" style="cursor:default">
            <div class="avatar">
              <img v-if="u.avatar_url" :src="u.avatar_url" alt="" />
              <span v-else>{{ initial(u) }}</span>
            </div>
            <div class="row-main">
              <div class="user-name"><span class="name" style="font-size:15px">{{ u.nickname || u.username }}</span><span class="badge" :style="u.role === 'admin' ? '' : 'background:var(--surface-2);color:var(--ink-2)'">{{ u.role === "admin" ? "管理员" : "普通用户" }}</span></div>
              <div class="user-sub">@{{ u.username }} · {{ u.email }}</div>
            </div>
            <span v-if="u.role === 'admin'" class="user-sub">用户名由环境变量 ADMIN_USERNAME 管理，不能在此修改</span>
            <template v-else>
              <button class="btn outline" @click="editUser = u; editUsername = u.username">修改用户名</button>
              <button class="btn outline" @click="resetUser = u; resetForm.password = ''; resetForm.confirm = ''">重置密码</button>
              <button class="icon-btn" title="删除用户" style="color:var(--danger)" @click="deleteUser = u"><svg viewBox="0 0 24 24" width="20" height="20" fill="currentColor"><path d="M6 19c0 1.1.9 2 2 2h8c1.1 0 2-.9 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z"/></svg></button>
            </template>
          </div>
        </div>
      </section>

      <!-- Settings -->
      <section v-else-if="tab === 'settings'" class="page">
        <div class="page-head">
          <div style="display:flex;gap:8px;align-items:flex-start">
            <button class="icon-btn mobile-menu" @click="mobileOpen = true" aria-label="菜单"><svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor"><path d="M3 18h18v-2H3v2zm0-5h18v-2H3v2zm0-7v2h18V6H3z"/></svg></button>
            <div>
              <h1>设置</h1>
              <p>{{ isAdmin ? "管理个人资料与 WebDAV 电子书存储服务" : "管理个人资料、头像与昵称" }}</p>
            </div>
          </div>
        </div>
        <div class="card">
          <h2>个人资料</h2>
          <div v-if="!user" class="profile">
            <div class="grow" style="color:var(--ink-2)">当前尚未登录，登录后可自定义头像昵称并同步收藏。</div>
            <button class="btn" @click="openLogin">登录</button>
          </div>
          <template v-else>
            <div class="profile">
              <div class="avatar" style="width:60px;height:60px;font-size:24px">
                <img v-if="user.avatar_url" :src="user.avatar_url" alt="头像" />
                <span v-else>{{ initial(user) }}</span>
              </div>
              <div class="grow">
                <div style="font-weight:700">{{ user.nickname || user.username }}</div>
                <div class="user-sub">用户名: @{{ user.username }} · 邮箱: {{ user.email }}</div>
              </div>
              <button class="btn outline" @click="avatarInput.click()">更换头像</button>
              <button class="btn outline danger-text" @click="logout">退出登录</button>
              <input ref="avatarInput" type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden @change="onAvatarPicked" />
            </div>
            <div style="display:flex;gap:12px;margin-top:14px;align-items:flex-end">
              <div class="field" style="flex:1"><label>昵称</label><input class="input" v-model="nickname" /></div>
              <button class="btn" style="height:44px" @click="saveNickname">保存昵称</button>
            </div>
          </template>
        </div>

        <div v-if="isAdmin" class="card">
          <h2>WebDAV 图书存储配置</h2>
          <p class="hint">WebDAV 账号与密码会加密保存在 SQLite 数据库中；普通用户只需登录 VoiletBook 即可无缝阅读，无需知晓 WebDAV 凭据。</p>
          <div class="field"><label>WebDAV 服务器地址 (URL)</label><input class="input" v-model="wd.url" placeholder="例如 https://dav.example.com/dav" /></div>
          <div class="grid-2" style="margin-top:10px">
            <div class="field"><label>WebDAV 用户名</label><input class="input" v-model="wd.username" /></div>
            <div class="field"><label>WebDAV 密码</label><input class="input" type="password" v-model="wd.password" :placeholder="webdav?.has_password ? '已保存（留空保持不变）' : '请输入密码'" /></div>
          </div>
          <div class="field" style="margin-top:10px"><label>存储目录路径</label><input class="input" v-model="wd.base_dir" placeholder="/VoiletBook" /></div>
          <p v-if="wdMsg" :class="wdOk === true ? 'ok' : wdOk === false ? 'err' : 'hint'" style="margin-top:10px">{{ wdMsg }}</p>
          <div style="display:flex;gap:12px;margin-top:14px">
            <button class="btn outline" @click="testWebdav">测试连接</button>
            <button class="btn" @click="saveWebdav">保存配置</button>
          </div>
          <div class="rebuild-box">
            <div class="rebuild-head">
              <div>
                <b>重建索引</b>
                <p class="hint" style="margin:4px 0 0">重新解析本软件上传的书籍，保存目录和内容，之后打开更快。不会导入 WebDAV 里其他文件，也不会删除书籍或阅读记录。</p>
              </div>
              <button class="btn outline" :disabled="rebuild.running" @click="rebuildIndex">{{ rebuild.running ? "正在重建..." : "重建索引" }}</button>
            </div>
            <div v-if="rebuild.total || rebuild.running || indexCounts" class="rebuild-status">
              <div class="bar"><i :style="{ width: rebuildPercent + '%' }"></i></div>
              <p class="hint" style="margin:6px 0 0">
                <template v-if="rebuild.total">已完成 {{ rebuild.done }} / {{ rebuild.total }}<template v-if="rebuild.failed">，失败 {{ rebuild.failed }}</template><template v-if="!rebuild.running">（已结束）</template></template>
                <template v-if="indexCounts"> · 已索引 {{ indexCounts.ready || 0 }}，等待 {{ (indexCounts.pending || 0) + (indexCounts.indexing || 0) }}，失败 {{ indexCounts.failed || 0 }}</template>
              </p>
              <ul v-if="rebuild.failures && rebuild.failures.length" class="rebuild-failures">
                <li v-for="(f, i) in rebuild.failures" :key="i">{{ f }}</li>
              </ul>
            </div>
          </div>
        </div>

        <div class="card">
          <h2>系统信息</h2>
          <div class="stats">
            <div class="stat"><small>版本</small><b>v{{ info.version }}</b></div>
            <div class="stat"><small>藏书总数</small><b>{{ info.total_books }} 本</b></div>
            <div class="stat"><small>书架分类</small><b>{{ info.total_shelves }} 个</b></div>
            <div v-if="isAdmin" class="stat"><small>WebDAV 状态</small><b>{{ info.webdav_configured ? "已配置" : "未配置" }}</b></div>
          </div>
        </div>
      </section>
    </main>

    <!-- Login -->
    <div v-if="authOpen" class="overlay" @click.self="authOpen = false">
      <form class="dialog" @submit.prevent="doLogin">
        <h3>登录 VoiletBook</h3>
        <div class="body">
          <p class="hint" style="margin:0">支持使用用户名或绑定邮箱登录。账号由管理员创建。</p>
          <input class="input" v-model="loginForm.identifier" placeholder="用户名或邮箱" autocomplete="username" />
          <input class="input" type="password" v-model="loginForm.password" placeholder="密码" autocomplete="current-password" />
          <p v-if="authErr" class="err">{{ authErr }}</p>
        </div>
        <div class="actions">
          <button type="button" class="btn ghost" @click="authOpen = false">取消</button>
          <button class="btn" :disabled="authBusy || !loginForm.identifier || !loginForm.password">{{ authBusy ? "请稍候..." : "登录" }}</button>
        </div>
      </form>
    </div>

    <!-- Upload -->
    <div v-if="uploadOpen" class="overlay" @click.self="!uploadBusy && (uploadOpen = false)">
      <div class="dialog upload-dialog">
        <h3>上传电子书</h3>
        <div class="body">
          <div class="field upload-shelf">
            <label for="upload-shelf">放入书架（本批全部）</label>
            <select id="upload-shelf" class="input select" v-model="uploadShelf" :disabled="uploadBusy">
              <option value="">未分类</option>
              <option v-for="s in shelves" :key="s.id" :value="String(s.id)">{{ s.name }}</option>
            </select>
          </div>
          <div class="drop" :class="{ over: dragOver }" @click="fileInput.click()"
               @dragover.prevent="dragOver = true" @dragleave.prevent="dragOver = false" @drop.prevent="onDrop">
            <svg viewBox="0 0 24 24" width="28" height="28" fill="currentColor"><path d="M19.35 10.04C18.67 6.59 15.64 4 12 4 9.11 4 6.6 5.64 5.35 8.04 2.34 8.36 0 10.91 0 14c0 3.31 2.69 6 6 6h13c2.76 0 5-2.24 5-5 0-2.64-2.05-4.78-4.65-4.96zM14 13v4h-4v-4H7l5-5 5 5h-3z"/></svg>
            <div>
              <div class="t">点击选择文件，或把文件拖到这里</div>
              <div class="s">支持一次选择多本 · PDF、EPUB、TXT、MD、MOBI、AZW3 · 单本最大 2GB</div>
            </div>
          </div>
          <input ref="fileInput" type="file" multiple accept=".pdf,.epub,.txt,.md,.mobi,.azw3" hidden @change="onFilePicked" />
          <div v-if="uploadQueue.length" class="queue">
            <div v-for="q in uploadQueue" :key="q.key" class="queue-item" :class="'st-' + q.status">
              <div class="queue-fields">
                <input class="input" v-model="q.title" placeholder="书名" :disabled="q.status === 'done' || q.status === 'uploading'" aria-label="书名" />
                <input class="input" v-model="q.author" placeholder="作者（可选）" :disabled="q.status === 'done' || q.status === 'uploading'" aria-label="作者" />
              </div>
              <div class="queue-meta">
                <span class="queue-name" :title="q.name">{{ q.name }} · {{ formatSize(q.size) }}</span>
                <span class="queue-state">
                  <template v-if="q.status === 'done'">已上传</template>
                  <template v-else-if="q.status === 'uploading'">{{ Math.round(q.progress * 100) }}%</template>
                  <template v-else-if="q.status === 'error'">失败：{{ q.error }}</template>
                  <template v-else-if="q.status === 'unsupported'">{{ q.error }}</template>
                  <template v-else>等待上传</template>
                </span>
                <button v-if="q.status === 'error'" class="btn small" :disabled="uploadBusy" @click="retryOne(q)">重试</button>
                <button v-if="q.status !== 'uploading' && q.status !== 'done'" class="icon-btn" title="移除" aria-label="移除" @click="removeQueued(q)">✕</button>
              </div>
              <div v-if="q.status === 'uploading' || q.status === 'done'" class="bar"><i :style="{ width: Math.round(q.progress * 100) + '%' }"></i></div>
            </div>
          </div>
          <p v-if="uploadErr" class="err">{{ uploadErr }}</p>
        </div>
        <div class="actions">
          <button class="btn ghost" :disabled="uploadBusy" @click="uploadOpen = false">{{ uploadQueue.some((q) => q.status === 'done') ? '完成' : '取消' }}</button>
          <button class="btn" :disabled="uploadBusy || !uploadPendingCount" @click="doUpload">{{ uploadBusy ? "正在上传..." : (uploadQueue.length > 1 ? `上传 ${uploadPendingCount} 本` : "开始上传") }}</button>
        </div>
      </div>
    </div>

    <!-- Delete book -->
    <div v-if="deleteBook" class="overlay" @click.self="deleteBook = null">
      <div class="dialog">
        <h3>删除书籍</h3>
        <p>确定要删除「{{ deleteBook.title }}」吗？该操作将同时删除数据库记录与 WebDAV 中的对应文件。</p>
        <div class="actions"><button class="btn ghost" @click="deleteBook = null">取消</button><button class="btn danger" @click="confirmDeleteBook">确认删除</button></div>
      </div>
    </div>

    <!-- Shelf edit -->
    <div v-if="shelfDialog" class="overlay" @click.self="shelfDialog = null">
      <div class="dialog">
        <h3>{{ shelfDialog.id ? "编辑书架" : "新建书架" }}</h3>
        <div class="body">
          <div class="field"><label>书架名称</label><input class="input" v-model="shelfDialog.name" /></div>
          <div class="field"><label>简介（可选）</label><input class="input" v-model="shelfDialog.description" /></div>
        </div>
        <div class="actions"><button class="btn ghost" @click="shelfDialog = null">取消</button><button class="btn" :disabled="!shelfDialog.name.trim()" @click="saveShelf">保存</button></div>
      </div>
    </div>
    <div v-if="shelfDelete" class="overlay" @click.self="shelfDelete = null">
      <div class="dialog">
        <h3>删除书架</h3>
        <p>确认删除书架「{{ shelfDelete.name }}」吗？书架中的书籍不会被删除，将自动变为未分类。</p>
        <div class="actions"><button class="btn ghost" @click="shelfDelete = null">取消</button><button class="btn danger" @click="confirmDeleteShelf">确认删除</button></div>
      </div>
    </div>

    <!-- Create user -->
    <div v-if="createUserOpen" class="overlay" @click.self="createUserOpen = false">
      <div class="dialog">
        <h3>新建用户</h3>
        <div class="body">
          <p class="hint" style="margin:0">用户名留空则随机生成（vb_xxxxxxxx）。用户可使用用户名或邮箱登录。公开注册已关闭，只能由管理员新建。</p>
          <div class="field"><label>用户名（可选）</label><input class="input" v-model="newUser.username" placeholder="留空则随机生成" /></div>
          <div class="field"><label>邮箱</label><input class="input" v-model="newUser.email" /></div>
          <div class="field"><label>昵称（可选）</label><input class="input" v-model="newUser.nickname" /></div>
          <div class="field"><label>密码（至少 6 位）</label><input class="input" type="password" v-model="newUser.password" /></div>
          <div class="field"><label>确认密码</label><input class="input" type="password" v-model="newUser.confirm" /></div>
          <p v-if="newUser.confirm && newUser.confirm !== newUser.password" class="err">两次输入的密码不一致</p>
        </div>
        <div class="actions"><button class="btn ghost" @click="createUserOpen = false">取消</button><button class="btn" :disabled="!newUser.email.trim() || newUser.password.length < 6 || newUser.confirm !== newUser.password" @click="doCreateUser">创建</button></div>
      </div>
    </div>
    <div v-if="editUser" class="overlay" @click.self="editUser = null">
      <div class="dialog">
        <h3>修改用户名</h3>
        <div class="body">
          <p class="hint" style="margin:0">修改「{{ editUser.nickname || editUser.username }}」的登录用户名。阅读进度和收藏会保留。</p>
          <div class="field"><label>用户名</label><input class="input" v-model="editUsername" /></div>
        </div>
        <div class="actions"><button class="btn ghost" @click="editUser = null">取消</button><button class="btn" :disabled="!editUsername.trim()" @click="doEditUsername">保存</button></div>
      </div>
    </div>

    <div v-if="resetUser" class="overlay" @click.self="resetUser = null">
      <div class="dialog">
        <h3>重置密码</h3>
        <div class="body">
          <p class="hint" style="margin:0">为「{{ resetUser.nickname || resetUser.username }}」(@{{ resetUser.username }}) 设置新密码。</p>
          <div class="field"><label>新密码（至少 6 位）</label><input class="input" type="password" v-model="resetForm.password" /></div>
          <div class="field"><label>确认新密码</label><input class="input" type="password" v-model="resetForm.confirm" /></div>
        </div>
        <div class="actions"><button class="btn ghost" @click="resetUser = null">取消</button><button class="btn" :disabled="resetForm.password.length < 6 || resetForm.confirm !== resetForm.password" @click="doReset">保存</button></div>
      </div>
    </div>
    <div v-if="deleteUser" class="overlay" @click.self="deleteUser = null">
      <div class="dialog">
        <h3>删除用户</h3>
        <p>确定要删除用户「{{ deleteUser.nickname || deleteUser.username }}」(@{{ deleteUser.username }}) 吗？该用户的收藏与阅读进度也会一并删除。</p>
        <div class="actions"><button class="btn ghost" @click="deleteUser = null">取消</button><button class="btn danger" @click="doDeleteUser">确认删除</button></div>
      </div>
    </div>

    <Reader v-if="readingBook" :book="readingBook" @close="closeReader" />

    <div class="toasts"><div v-for="t in toasts" :key="t.id" class="toast">{{ t.msg }}</div></div>
  </div>
</template>
