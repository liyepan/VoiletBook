package api

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
)

func (s *Server) handleEpubReaderPage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "无效书籍 ID", http.StatusBadRequest)
		return
	}
	var userID int64
	if claims := s.currentClaims(r); claims != nil {
		userID = claims.UserID
	}
	book, err := s.Store.GetBookByID(id, userID)
	if err != nil {
		http.Error(w, "书籍不存在", http.StatusNotFound)
		return
	}
	token := r.URL.Query().Get("token")
	safeTitle := html.EscapeString(book.Title)
	safeToken := html.EscapeString(token)
	safeLoc := html.EscapeString(book.Location)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>%s - VoiletBook EPUB 阅读器</title>
<script src="/reader/vendor/jszip.min.js"></script>
<script src="/reader/vendor/epub.min.js"></script>
<style>
  :root { --bg: #faf6ef; --fg: #2b2620; --bar: #f2eadc; --border: #e2d6c3; --accent: #7c4dff; }
  body.sepia { --bg: #f4ecd8; --fg: #3b2f1e; --bar: #eae0c8; --border: #d9cca8; }
  body.dark { --bg: #18181b; --fg: #e4e4e7; --bar: #202024; --border: #2e2e36; --accent: #a78bfa; }
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { background: var(--bg); color: var(--fg); font-family: -apple-system, BlinkMacSystemFont, "Noto Sans SC", "PingFang SC", sans-serif; height: 100vh; display: flex; flex-direction: column; overflow: hidden; }
  header { height: 52px; background: var(--bar); border-bottom: 1px solid var(--border); display: flex; align-items: center; justify-content: space-between; padding: 0 16px; gap: 12px; flex-shrink: 0; }
  .left, .right { display: flex; align-items: center; gap: 8px; }
  .title { font-weight: 600; font-size: 15px; max-width: 40vw; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  button, a.btn { background: transparent; color: var(--fg); border: 1px solid var(--border); border-radius: 8px; padding: 6px 11px; font-size: 13px; cursor: pointer; text-decoration: none; transition: all .15s; }
  button:hover, a.btn:hover { background: var(--border); }
  .main { flex: 1; display: flex; position: relative; overflow: hidden; }
  #toc { width: 260px; background: var(--bar); border-right: 1px solid var(--border); overflow-y: auto; padding: 12px; display: none; flex-shrink: 0; }
  #toc.open { display: block; }
  #toc h3 { font-size: 13px; opacity: .7; margin-bottom: 10px; }
  #toc a { display: block; padding: 7px 8px; color: var(--fg); text-decoration: none; border-radius: 6px; font-size: 13px; line-height: 1.4; }
  #toc a:hover { background: var(--border); }
  #viewer { flex: 1; height: 100%%; position: relative; }
  .nav-btn { position: absolute; top: 50%%; transform: translateY(-50%%); z-index: 10; width: 42px; height: 64px; border-radius: 10px; font-size: 20px; opacity: .55; background: var(--bar); }
  .nav-btn:hover { opacity: 1; }
  #prev { left: 12px; }
  #next { right: 12px; }
  #status { font-size: 12px; opacity: .7; }
</style>
</head>
<body>
<header>
  <div class="left">
    <button onclick="closeReader()">← 返回书库</button>
    <button onclick="toggleToc()">目录</button>
    <span class="title">%s</span>
  </div>
  <div class="right">
    <span id="status">加载中...</span>
    <button onclick="changeFont(-10)">A-</button>
    <button onclick="changeFont(10)">A+</button>
    <button onclick="setTheme('')">纸张</button>
    <button onclick="setTheme('sepia')">护眼</button>
    <button onclick="setTheme('dark')">夜间</button>
    <a class="btn" href="/api/books/%d/content?download=1&token=%s">下载</a>
  </div>
</header>
<div class="main">
  <aside id="toc"><h3>目录</h3><div id="toc-list"></div></aside>
  <div id="viewer">
    <button id="prev" class="nav-btn" onclick="rendition && rendition.prev()">‹</button>
    <button id="next" class="nav-btn" onclick="rendition && rendition.next()">›</button>
  </div>
</div>
<script>
const bookId = %d;
const token = "%s";
const savedLocation = "%s";
let fontSize = 105;
let rendition = null;

function closeReader() {
  if (window.parent && window.parent !== window) {
    window.parent.postMessage({ type: "voiletbook-close-reader" }, "*");
  } else {
    window.location.href = "/";
  }
}
function toggleToc() { document.getElementById("toc").classList.toggle("open"); }
function applyThemeToRendition() {
  if (!rendition) return;
  const cls = document.body.className;
  const bg = cls === "dark" ? "#18181b" : (cls === "sepia" ? "#f4ecd8" : "#faf6ef");
  const fg = cls === "dark" ? "#e4e4e7" : (cls === "sepia" ? "#3b2f1e" : "#2b2620");
  rendition.themes.override("color", fg);
  rendition.themes.override("background", bg);
  rendition.themes.fontSize(fontSize + "%%");
}
function setTheme(name) { document.body.className = name; applyThemeToRendition(); }
function changeFont(delta) { fontSize = Math.max(70, Math.min(200, fontSize + delta)); applyThemeToRendition(); }

async function init() {
  try {
    const res = await fetch("/api/books/" + bookId + "/content?token=" + encodeURIComponent(token));
    if (!res.ok) throw new Error("获取书籍失败: HTTP " + res.status);
    const buf = await res.arrayBuffer();
    const book = ePub(buf);
    rendition = book.renderTo("viewer", { width: "100%%", height: "100%%", spread: "auto" });
    await rendition.display(savedLocation || undefined);
    applyThemeToRendition();
    document.getElementById("status").textContent = "就绪";

    const nav = await book.loaded.navigation;
    const tocEl = document.getElementById("toc-list");
    (nav.toc || []).forEach(item => {
      const a = document.createElement("a");
      a.href = "#";
      a.textContent = item.label.trim();
      a.onclick = (e) => { e.preventDefault(); rendition.display(item.href); };
      tocEl.appendChild(a);
    });

    rendition.on("relocated", (loc) => {
      const cfi = loc && loc.start ? loc.start.cfi : "";
      const pct = loc && loc.start && typeof loc.start.percentage === "number" ? loc.start.percentage : 0;
      document.getElementById("status").textContent = Math.round(pct * 100) + "%%";
      if (token) {
        fetch("/api/books/" + bookId + "/progress", {
          method: "PUT",
          headers: { "Content-Type": "application/json", "Authorization": "Bearer " + token },
          body: JSON.stringify({ location: cfi, progress: pct })
        }).catch(() => {});
      }
    });

    document.addEventListener("keydown", (e) => {
      if (e.key === "ArrowLeft") rendition.prev();
      if (e.key === "ArrowRight") rendition.next();
      if (e.key === "Escape") closeReader();
    });
  } catch (err) {
    document.getElementById("status").textContent = err.message || "加载失败";
  }
}
init();
</script>
</body>
</html>`, safeTitle, safeTitle, id, safeToken, id, safeToken, safeLoc)
}

func (s *Server) handlePdfReaderPage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "无效书籍 ID", http.StatusBadRequest)
		return
	}
	var userID int64
	if claims := s.currentClaims(r); claims != nil {
		userID = claims.UserID
	}
	book, err := s.Store.GetBookByID(id, userID)
	if err != nil {
		http.Error(w, "书籍不存在", http.StatusNotFound)
		return
	}
	token := r.URL.Query().Get("token")
	safeTitle := html.EscapeString(book.Title)
	safeToken := html.EscapeString(token)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>%s - VoiletBook PDF 阅读器</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { background: #1e1e22; color: #f4f4f5; font-family: -apple-system, BlinkMacSystemFont, "Noto Sans SC", sans-serif; height: 100vh; display: flex; flex-direction: column; overflow: hidden; }
  header { height: 52px; background: #26262c; border-bottom: 1px solid #35353f; display: flex; align-items: center; justify-content: space-between; padding: 0 16px; gap: 12px; flex-shrink: 0; }
  .left, .right { display: flex; align-items: center; gap: 10px; }
  .title { font-weight: 600; font-size: 15px; max-width: 50vw; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  button, a.btn { background: #32323a; color: #f4f4f5; border: 1px solid #454552; border-radius: 8px; padding: 6px 12px; font-size: 13px; cursor: pointer; text-decoration: none; }
  button:hover, a.btn:hover { background: #3f3f4a; }
  iframe { flex: 1; width: 100%%; border: none; background: #525659; }
</style>
</head>
<body>
<header>
  <div class="left">
    <button onclick="closeReader()">← 返回书库</button>
    <span class="title">%s</span>
  </div>
  <div class="right">
    <a class="btn" href="/api/books/%d/content?download=1&token=%s">下载 PDF</a>
  </div>
</header>
<iframe src="/api/books/%d/content?token=%s" title="%s"></iframe>
<script>
function closeReader() {
  if (window.parent && window.parent !== window) {
    window.parent.postMessage({ type: "voiletbook-close-reader" }, "*");
  } else {
    window.location.href = "/";
  }
}
document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeReader(); });
</script>
</body>
</html>`, safeTitle, safeTitle, id, safeToken, id, safeToken, safeTitle)
}
