<template>
  <div class="vr" :class="'theme-' + theme" ref="root">
    <header class="vr-bar">
      <div class="vr-left">
        <button class="vr-btn" @click="close" title="返回书库" aria-label="返回书库">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor"><path d="M20 11H7.83l5.59-5.59L12 4l-8 8 8 8 1.41-1.41L7.83 13H20v-2z"/></svg>
        </button>
        <span class="vr-title">{{ book.title }}</span>
      </div>
      <div class="vr-right">
        <span class="vr-status">{{ statusText }}</span>
        <button class="vr-btn" @click="sidebar = !sidebar" title="目录" aria-label="目录" :aria-expanded="sidebar">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor"><path d="M3 5h2v2H3V5zm4 0h14v2H7V5zM3 11h2v2H3v-2zm4 0h14v2H7v-2zM3 17h2v2H3v-2zm4 0h14v2H7v-2z"/></svg>
        </button>
      </div>
    </header>

    <div class="vr-stage" ref="stage"
         @pointerdown="onPointerDown" @pointermove="onPointerMove" @pointerup="onPointerUp" @pointercancel="onPointerUp"
         @wheel="onWheel" @dblclick.prevent>
      <div v-if="loading" class="vr-msg">正在打开…</div>
      <div v-else-if="error" class="vr-msg">{{ error }}</div>
      <template v-else>
        <div class="vr-book" :style="[pageBoxStyle, zoomStyle]">
          <div class="vr-page vr-under">
            <div class="vr-content" :style="contentStyle"><img v-if="underImage" :src="underImage" class="vr-img" draggable="false" alt="" /><div v-else class="vr-flow" :style="[flowStyle, underFlowStyle]" v-html="underHtml"></div></div>
          </div>
          <svg v-if="turning && curlGeom.foldA" class="vr-fx vr-fx-shadow" :viewBox="`0 0 ${pageW} ${pageH}`" aria-hidden="true">
            <defs>
              <linearGradient id="vrShadowGrad" gradientUnits="userSpaceOnUse" :x1="shadowGrad.x1" :y1="shadowGrad.y1" :x2="shadowGrad.x2" :y2="shadowGrad.y2">
                <stop offset="0" stop-color="#000" stop-opacity="0.38" />
                <stop offset="0.35" stop-color="#000" stop-opacity="0.16" />
                <stop offset="1" stop-color="#000" stop-opacity="0" />
              </linearGradient>
            </defs>
            <polygon :points="foldedPoints" fill="url(#vrShadowGrad)" />
          </svg>
          <div class="vr-page vr-current" :style="currentStyle">
            <div class="vr-content" :style="contentStyle"><img v-if="sheetImage" :src="sheetImage" class="vr-img" draggable="false" alt="" /><div v-else class="vr-flow" :style="[flowStyle, sheetFlowStyle]" v-html="sheetHtml"></div></div>
          </div>
          <div v-if="turning" class="vr-flap" :style="flapStyle">
            <div class="vr-flap-inner">
              <div class="vr-content" :style="contentStyle"><img v-if="sheetImage" :src="sheetImage" class="vr-img" draggable="false" alt="" /><div v-else class="vr-flow" :style="[flowStyle, sheetFlowStyle]" v-html="sheetHtml"></div></div>
            </div>
          </div>
          <svg v-if="turning && curlGeom.foldA" class="vr-fx vr-fx-flap" :viewBox="`0 0 ${pageW} ${pageH}`" aria-hidden="true">
            <defs>
              <linearGradient id="vrFlapGrad" gradientUnits="userSpaceOnUse" :x1="flapGrad.x1" :y1="flapGrad.y1" :x2="flapGrad.x2" :y2="flapGrad.y2">
                <stop offset="0" stop-color="#ffffff" stop-opacity="0.85" />
                <stop offset="0.08" stop-color="#ffffff" stop-opacity="0.35" />
                <stop offset="0.45" stop-color="#000000" stop-opacity="0.05" />
                <stop offset="0.8" stop-color="#000000" stop-opacity="0.16" />
                <stop offset="1" stop-color="#000000" stop-opacity="0.05" />
              </linearGradient>
              <linearGradient id="vrEdgeGrad" gradientUnits="userSpaceOnUse" :x1="flapGrad.x1" :y1="flapGrad.y1" :x2="flapGrad.x2" :y2="flapGrad.y2">
                <stop offset="0" stop-color="#000" stop-opacity="0" />
                <stop offset="1" stop-color="#000" stop-opacity="0.22" />
              </linearGradient>
            </defs>
            <polygon :points="flapPoints" fill="url(#vrFlapGrad)" />
            <polyline :points="foldLinePoints" fill="none" stroke="rgba(255,255,255,0.9)" stroke-width="2" />
            <polyline :points="foldLinePoints" fill="none" stroke="rgba(60,45,30,0.28)" stroke-width="1" transform="translate(0,0)" />
          </svg>
        </div>
      </template>
    </div>

    <footer class="vr-foot">
      <button class="vr-btn" @click="turn(-1)" :disabled="!canPrev" aria-label="上一页">‹</button>
      <span class="vr-pages">{{ pageLabel }}</span>
      <div class="vr-progress"><i :style="{ width: Math.round(percent * 100) + '%' }"></i></div>
      <span class="vr-pct">{{ Math.round(percent * 100) }}%</span>
      <button class="vr-btn" @click="turn(1)" :disabled="!canNext" aria-label="下一页">›</button>
      <span class="vr-zoom" role="group" :aria-label="format === 'pdf' ? '缩放' : '字号'">
        <button class="vr-btn vr-zbtn" @click="zoomOut" :aria-label="format === 'pdf' ? '缩小' : '减小字号'">−</button>
        <button class="vr-zlabel" @click="format === 'pdf' ? fitPage() : resetFont()" :title="format === 'pdf' ? '恢复整页' : '恢复默认字号'">{{ zoomLabel }}</button>
        <button class="vr-btn vr-zbtn" @click="zoomIn" :aria-label="format === 'pdf' ? '放大' : '增大字号'">+</button>
        <button v-if="format === 'pdf'" class="vr-zfit" @click="fitWidth">适宽</button>
        <button v-if="format === 'pdf'" class="vr-zfit" @click="fitPage">整页</button>
      </span>
    </footer>

    <transition name="slide">
      <aside v-if="sidebar" class="vr-side" aria-label="目录">
        <div class="vr-side-head">
          <b>目录</b>
          <button class="vr-btn" @click="sidebar = false" aria-label="关闭目录">✕</button>
        </div>
        <form class="vr-jump" @submit.prevent="jumpPage">
          <label>跳转到第</label>
          <input v-model="jumpInput" inputmode="numeric" aria-label="页码" />
          <span>页 / 共 {{ totalPages }} 页</span>
          <button class="vr-go" type="submit">跳转</button>
        </form>
        <div class="vr-toc" ref="tocEl" @scroll="onTocScroll">
          <div v-if="!toc.length" class="vr-toc-empty">本书没有目录</div>
          <div :style="{ height: toc.length * TOC_ROW + 'px', position: 'relative' }">
            <button v-for="it in visibleToc" :key="it.i" class="vr-toc-item" :class="{ on: it.i === currentToc }"
                    :style="{ top: it.i * TOC_ROW + 'px', paddingLeft: 14 + Math.min(it.level, 5) * 14 + 'px' }"
                    @click="gotoToc(it)">
              <span class="t">{{ it.title }}</span>
              <small v-if="it.page">{{ it.page }}</small>
            </button>
          </div>
        </div>
        <div class="vr-themes" role="radiogroup" aria-label="阅读主题">
          <button v-for="t in themes" :key="t.id" class="vr-theme" :class="['th-' + t.id, { on: theme === t.id }]" role="radio" :aria-checked="theme === t.id" @click="setTheme(t.id)">{{ t.label }}</button>
        </div>
      </aside>
    </transition>
    <div v-if="sidebar" class="vr-side-backdrop" @click="sidebar = false"></div>
  </div>
</template>

<script setup>
import { computed, nextTick, watch, onBeforeUnmount, onMounted, ref, shallowRef } from "vue";
import { api, getToken } from "../api.js";
import { renderMarkdown, renderText } from "./markdown.js";

const props = defineProps({ book: { type: Object, required: true } });
const emit = defineEmits(["close"]);

const TOC_ROW = 40;
const root = ref(null);
const stage = ref(null);
const tocEl = ref(null);
const loading = ref(true);
const error = ref("");
const theme = ref(localStorage.getItem("voiletbook_reader_theme") || "paper");
const themes = [{ id: "paper", label: "纸张" }, { id: "sepia", label: "护眼" }, { id: "night", label: "夜间" }];
if (!themes.some((t) => t.id === theme.value)) theme.value = "paper";
function setTheme(id) {
  theme.value = id;
  try { localStorage.setItem("voiletbook_reader_theme", id); } catch {}
}
const sidebar = ref(false);
const manifest = shallowRef(null);
const format = computed(() => (props.book.format || "").toLowerCase());

// ---------- layout ----------
const pageW = ref(600);
const pageHpx = computed(() => pageH.value + "px");
const halfPage = computed(() => pageW.value / 2 + "px");
const pageH = ref(800);
const padX = ref(28);
const padY = ref(24);
const COL_GAP = 40;
const colW = computed(() => pageW.value - padX.value * 2);
const colStride = computed(() => colW.value + COL_GAP);
const flowStyle = computed(() => ({
  "--vr-fit-h": Math.max(80, pageH.value - padY.value * 2 - 8) + "px",
  fontSize: fontPx.value + "px",
  width: colW.value + "px",
  height: pageH.value - padY.value * 2 + "px",
  columnWidth: colW.value + "px",
  columnGap: COL_GAP + "px",
}));
const pageBoxStyle = computed(() => ({ width: pageW.value + "px", height: pageH.value + "px" }));
const contentStyle = computed(() => (
  format.value === "pdf"
    ? { top: "0px", right: "0px", bottom: "0px", left: "0px" }
    : { top: padY.value + "px", right: padX.value + "px", bottom: padY.value + "px", left: padX.value + "px" }
));

function measure() {
  const el = stage.value;
  if (!el) return;
  const W = el.clientWidth, H = el.clientHeight;
  const mobile = W < 700;
  pageW.value = Math.max(240, Math.min(W - (mobile ? 0 : 32), 980));
  pageH.value = Math.max(240, H - (mobile ? 0 : 20));
  // PDF: size the page box to the PDF page's aspect ratio so the curl folds
  // the actual page instead of empty side margins.
  const pw = manifest.value?.page_width, ph = manifest.value?.page_height;
  if (format.value === "pdf" && pw > 0 && ph > 0) {
    const availW = Math.max(200, W - (mobile ? 0 : 32));
    const availH = Math.max(200, H - (mobile ? 0 : 20));
    const scale = Math.min(availW / pw, availH / ph);
    pageW.value = Math.round(pw * scale);
    pageH.value = Math.round(ph * scale);
  }
  padX.value = mobile ? 20 : 48;
  padY.value = mobile ? 18 : 36;
}

// ---------- content model ----------
// units: PDF => pages; TXT/MD => chapters (rune offsets); EPUB => spine chapters
const units = ref([]); // {start, end} or {index}
const unitIndex = ref(0);
const pageInUnit = ref(0);
const unitPages = ref([]); // pages per unit (null if unknown)
const unitHtml = ref("");
const unitText = ref("");
const pdfImages = new Map();
const currentImage = ref("");
const underImage = ref("");
const currentHtml = ref("");
const underHtml = ref("");
const underShift = ref(0);
const shift = ref(0);
const contentStyleShift = computed(() => shift.value);

// Page counts per unit: measured when the unit has been laid out, otherwise
// estimated from stored character counts so jumps and numbering agree without
// laying out the whole book first.
const measuredUnits = ref([]);
function unitChars(i) {
  if (format.value === "epub") return (units.value[i] && units.value[i].chars) || 0;
  const u = units.value[i];
  return u ? Math.max(0, u.end - u.start) : 0;
}
function charsPerPage() {
  let chars = 0, pages = 0;
  for (let i = 0; i < units.value.length; i++) {
    if (measuredUnits.value[i] && unitPages.value[i]) {
      chars += unitChars(i);
      pages += unitPages.value[i];
    }
  }
  if (pages > 0 && chars > 0) return chars / pages;
  // Fallback before anything is measured: roughly fill the page.
  const cols = Math.max(1, Math.floor(((pageW.value - padX.value * 2) || 600) / 18));
  const rows = Math.max(1, Math.floor(((pageH.value - 80) || 700) / 34));
  return cols * rows;
}
function displayUnitPages(i) {
  if (measuredUnits.value[i] && unitPages.value[i]) return unitPages.value[i];
  const c = unitChars(i);
  if (!c) return unitPages.value[i] || 1;
  return Math.max(1, Math.round(c / charsPerPage()));
}
const totalPages = computed(() => {
  if (format.value === "pdf") return manifest.value?.pages || 0;
  let n = 0;
  for (let i = 0; i < units.value.length; i++) n += displayUnitPages(i);
  return n;
});
const currentPage = computed(() => {
  if (format.value === "pdf") return unitIndex.value + 1;
  let p = 0;
  for (let i = 0; i < unitIndex.value; i++) p += displayUnitPages(i);
  return p + pageInUnit.value + 1;
});
const pageLabel = computed(() => `${currentPage.value} / ${totalPages.value || "…"}`);
const percent = ref(0);
const statusText = computed(() => (loading.value ? "加载中" : ""));

const canPrev = computed(() => {
  if (format.value === "pdf") return unitIndex.value > 0;
  return unitIndex.value > 0 || pageInUnit.value > 0;
});
const canNext = computed(() => {
  if (format.value === "pdf") return unitIndex.value + 1 < (manifest.value?.pages || 0);
  return pageInUnit.value + 1 < (unitPages.value[unitIndex.value] || 1) || unitIndex.value + 1 < units.value.length;
});
function canTurn(dir) {
  if (dir > 0) return canNext.value;
  if (dir < 0) return canPrev.value;
  return false;
}

// ---------- helpers ----------
function authHeaders() {
  return { Authorization: "Bearer " + getToken() };
}
async function getJSON(url) {
  const res = await fetch(url, { headers: authHeaders() });
  if (!res.ok) throw new Error("加载失败 (HTTP " + res.status + ")");
  return res.json();
}

// rune <-> utf16 conversions for offsets from the server (rune offsets)
function runeToIndex(str, runeOffset) {
  let i = 0, r = 0;
  while (i < str.length && r < runeOffset) {
    const c = str.codePointAt(i);
    i += c > 0xffff ? 2 : 1;
    r++;
  }
  return i;
}

// ---------- PDF ----------
function pdfWidth() {
  // Pages are pre-rendered on the server at one standard resolution.
  return manifest.value?.render_width || 2800;
}
async function pdfImage(page) {
  const key = page + "@" + pdfWidth();
  if (pdfImages.has(key)) return pdfImages.get(key);
  const p = fetch(`/api/reader/${props.book.id}/pdf/page/${page}?w=${pdfWidth()}`, { headers: authHeaders() }).then(async (res) => {
    if (!res.ok) throw new Error("页面加载失败 (HTTP " + res.status + ")");
    return URL.createObjectURL(await res.blob());
  });
  pdfImages.set(key, p);
  p.catch(() => pdfImages.delete(key));
  // bound memory: keep at most 12 images
  if (pdfImages.size > 5) {
    const first = pdfImages.keys().next().value;
    const old = pdfImages.get(first);
    pdfImages.delete(first);
    old.then((u) => URL.revokeObjectURL(u)).catch(() => {});
  }
  return p;
}
function prefetchPdf(page) {
  const total = manifest.value?.pages || 0;
  for (const p of [page + 1, page + 2, page - 1]) {
    if (p >= 1 && p <= total) pdfImage(p).catch(() => {});
  }
}

// ---------- reflowable units ----------
const unitCache = new Map();

// EPUB inline styles may set a fixed font-size (px/pt/keywords). Convert those
// to em so the reader's font-size control still scales the text. Relative units stay.
function scaleEpubFontSizes(html) {
  const kw = { "xx-small": 0.6, "x-small": 0.75, small: 0.89, medium: 1, large: 1.2, "x-large": 1.5, "xx-large": 2, "xxx-large": 3 };
  return html.replace(/font-size\s*:\s*([^;"']+)/gi, (m, raw) => {
    const v = raw.trim().toLowerCase();
    let em = null;
    let n;
    if ((n = v.match(/^([\d.]+)px$/))) em = +n[1] / 16;
    else if ((n = v.match(/^([\d.]+)pt$/))) em = +n[1] * 96 / 72 / 16;
    else if ((n = v.match(/^([\d.]+)rem$/))) em = +n[1];
    else if (kw[v] != null) em = kw[v];
    if (em == null || !isFinite(em) || em <= 0) return m;
    return "font-size:" + em.toFixed(3) + "em";
  });
}


// Older indexes dropped SVG viewBox, so a cover wrapped in <svg width="100%" height="100%">
// falls back to the SVG default height of 150px and only a strip is visible.
// Rebuild viewBox from the wrapped image size when it is missing.
function restoreSvgViewBox(html) {
  if (!/<svg\b/i.test(html)) return html;
  const doc = new DOMParser().parseFromString(html, "text/html");
  let changed = false;
  for (const svg of doc.querySelectorAll("svg")) {
    if (svg.getAttribute("viewBox")) continue;
    const img = svg.querySelector("image");
    const w = parseFloat((img && img.getAttribute("width")) || "");
    const h = parseFloat((img && img.getAttribute("height")) || "");
    if (w > 0 && h > 0) {
      svg.setAttribute("viewBox", `0 0 ${w} ${h}`);
      changed = true;
    }
  }
  return changed ? doc.body.innerHTML : html;
}

async function loadUnit(i) {
  if (unitCache.has(i)) return unitCache.get(i);
  let html = "";
  if (format.value === "epub") {
    const r = await getJSON(`/api/reader/${props.book.id}/epub/chapter/${i}?token=${encodeURIComponent(getToken())}`);
    // Stored chapter HTML has no user token; add the current user's token so
    // images and other resources can be fetched.
    const tok = encodeURIComponent(getToken());
    const withTok = r.html.replace(/(src|href)="(\/api\/reader\/[^"]+)"/g, (m, a, u) => `${a}="${u}${u.includes("?") ? "&" : "?"}token=${tok}"`);
    html = `<div class="epub-body">${restoreSvgViewBox(scaleEpubFontSizes(withTok))}</div>`;
    unitCache.set(i, { html, start: 0 });
  } else {
    const u = units.value[i];
    const r = await getJSON(`/api/reader/${props.book.id}/text?start=${u.start}&end=${u.end}`);
    const base = u.start;
    // convert rune offsets to UTF-16 indices relative to chunk: data-off uses chunk-relative rune offsets
    html = format.value === "md" ? renderMarkdown(r.text, 0) : renderText(r.text, 0);
    unitCache.set(i, { html: addOffsets(html, r.text, base), text: r.text, start: base });
  }
  if (unitCache.size > 8) unitCache.delete(unitCache.keys().next().value);
  return unitCache.get(i);
}

// data-off currently holds UTF-16 index within the chunk; convert to absolute rune offset.
function addOffsets(html, text, baseRune) {
  const map = [];
  let r = 0;
  for (let i = 0; i < text.length; ) {
    map[i] = r;
    const c = text.codePointAt(i);
    i += c > 0xffff ? 2 : 1;
    r++;
  }
  map[text.length] = r;
  return html.replace(/data-off="(\d+)"/g, (_, n) => `data-off="${baseRune + (map[+n] ?? 0)}"`);
}

const measureHost = document.createElement("div");
for (const old of document.querySelectorAll(".vr-measure")) old.remove();

async function waitForImages(html) {
  const urls = [];
  const re = /<(?:img|image)\b[^>]*?(?:src|href)="([^"]+)"/gi;
  let m;
  while ((m = re.exec(html))) urls.push(m[1].replace(/&amp;/g, "&"));
  if (!urls.length) return;
  const load = (src) => new Promise((resolve) => {
    const img = new Image();
    img.onload = img.onerror = () => resolve();
    img.src = src;
  });
  await Promise.race([
    Promise.all(urls.map(load)),
    new Promise((resolve) => setTimeout(resolve, 4000)),
  ]);
}

function layoutUnit(html) {
  measureHost.className = "vr-flow vr-measure " + (format.value === "epub" ? "is-epub" : "");
  Object.assign(measureHost.style, {
    position: "fixed", left: "-100000px", top: "0", visibility: "hidden",
    width: pageW.value - padX.value * 2 + "px",
    height: pageH.value - padY.value * 2 + "px",
    columnWidth: colW.value + "px",
    columnGap: COL_GAP + "px", columnFill: "auto",
    fontSize: fontPx.value + "px",
  });
  measureHost.style.setProperty("--vr-fit-h", Math.max(80, pageH.value - padY.value * 2 - 8) + "px");
  measureHost.innerHTML = html;
  if (readerDisposed) return { pages: 1, colW: colW.value, stride: colStride.value };
  if (!measureHost.parentNode) document.body.appendChild(measureHost);
  const stride = colStride.value;
  const pages = Math.max(1, Math.round((measureHost.scrollWidth + COL_GAP) / stride));
  return { pages, colW: colW.value, stride };
}

// Find rune offset at the start of a page within the laid-out unit.
function offsetAtPage(page) {
  const stride = colStride.value;
  const hostRect = measureHost.getBoundingClientRect();
  const left = hostRect.left + page * stride;
  const walker = document.createTreeWalker(measureHost, NodeFilter.SHOW_ELEMENT);
  let best = null;
  let n;
  while ((n = walker.nextNode())) {
    if (!n.hasAttribute || !n.hasAttribute("data-off")) continue;
    const r = n.getBoundingClientRect();
    const col = Math.floor((r.left - hostRect.left + 2) / stride);
    if (col >= page && (best === null || col < best.col)) best = { col, off: +n.getAttribute("data-off") };
    if (col === page) break;
  }
  void left;
  return best ? best.off : null;
}

function columnFromRect(rect, hostRect, stride, fallbackEl) {
  const usable = (r) => r && (r.width > 0 || r.height > 0) && !(r.left === 0 && r.top === 0 && r.width === 0 && r.height === 0);
  let r = usable(rect) ? rect : null;
  if (!r && fallbackEl) {
    const fr = fallbackEl.getBoundingClientRect();
    if (usable(fr)) r = fr;
    else if (fallbackEl.parentElement) {
      const pr = fallbackEl.parentElement.getBoundingClientRect();
      if (usable(pr)) r = pr;
    }
  }
  if (!r) return null;
  // A missing rect reports left 0 while the measure host sits far off-screen.
  if (r.left === 0 && hostRect.left < -1000) return null;
  const col = Math.floor((r.left - hostRect.left + 2) / stride);
  if (!Number.isFinite(col) || col < 0) return null;
  return col;
}

function pageForOffset(off) {
  const stride = colStride.value;
  const hostRect = measureHost.getBoundingClientRect();
  const walker = document.createTreeWalker(measureHost, NodeFilter.SHOW_ELEMENT);
  let page = 0;
  let n;
  let prevOff = -1;
  while ((n = walker.nextNode())) {
    if (!n.hasAttribute || !n.hasAttribute("data-off")) continue;
    const o = +n.getAttribute("data-off");
    if (o > off) break;
    if (o >= prevOff) {
      prevOff = o;
      const r = n.getBoundingClientRect();
      const col = columnFromRect(r, hostRect, stride, n);
      if (col != null) page = col;
      // If the element spans multiple columns and the offset is inside, refine by text position.
      if (n.textContent && r.width > colW.value) {
        const rr = document.createRange();
        rr.selectNodeContents(n);
        const rects = [...rr.getClientRects()];
        if (rects.length) page = Math.max(0, Math.floor((rects[rects.length - 1].left - hostRect.left + 2) / stride)) >= page ? page : page;
      }
    }
  }
  return page;
}

// EPUB: compute text-character offset of page start and page for char offset.
function epubCharAtPage(page) {
  const stride = colStride.value;
  const hostRect = measureHost.getBoundingClientRect();
  const walker = document.createTreeWalker(measureHost, NodeFilter.SHOW_TEXT);
  let count = 0;
  let n;
  while ((n = walker.nextNode())) {
    const r = document.createRange();
    r.selectNodeContents(n);
    const rects = [...r.getClientRects()];
    const first = rects[0];
    if (first && Math.floor((first.left - hostRect.left + 2) / stride) >= page) return count;
    count += n.data.length;
  }
  return count;
}
function epubPageForChar(target) {
  const stride = colStride.value;
  const hostRect = measureHost.getBoundingClientRect();
  const walker = document.createTreeWalker(measureHost, NodeFilter.SHOW_TEXT);
  let count = 0;
  let n;
  let lastNode = null;
  while ((n = walker.nextNode())) {
    const len = n.data.length;
    // target exactly at a node boundary belongs to the next node
    if (count + len > target) {
      const idx = Math.max(0, Math.min(len - 1, target - count));
      const r = document.createRange();
      r.setStart(n, idx);
      r.setEnd(n, Math.min(len, idx + 1));
      let col = columnFromRect(r.getBoundingClientRect(), hostRect, stride, n.parentElement);
      if (col == null) {
        const rects = [...r.getClientRects()];
        col = columnFromRect(rects.find((x) => x.width > 0 || x.height > 0), hostRect, stride, n.parentElement);
      }
      return col == null ? 0 : col;
    }
    count += len;
    lastNode = n;
  }
  if (lastNode) {
    const col = columnFromRect(lastNode.parentElement && lastNode.parentElement.getBoundingClientRect(), hostRect, stride, lastNode.parentElement);
    if (col != null) return col;
  }
  return 0;
}
function epubAnchorPage(anchor) {
  if (!anchor) return 0;
  const el = measureHost.querySelector(`#${CSS.escape(anchor)}, [name="${CSS.escape(anchor)}"]`);
  if (!el) return 0;
  const stride = colStride.value;
  const hostRect = measureHost.getBoundingClientRect();
  const col = columnFromRect(el.getBoundingClientRect(), hostRect, stride, el);
  return col == null ? 0 : col;
}

// ---------- rendering current page ----------
let pageOffsets = []; // rune/char offset at start of each page in current unit

async function showUnit(i, page, opts = {}) {
  unitIndex.value = i;
  if (format.value === "pdf") {
    updatePercent();
    currentImage.value = await pdfImage(i + 1);
    currentHtml.value = "";
    syncSheet();
    prefetchPdf(i + 1);
    if (!opts.silent) scheduleSave();
    return;
  }
  const u = await loadUnit(i);
  await waitForImages(u.html);
  const { pages } = layoutUnit(u.html);
  unitPages.value[i] = pages;
  unitPages.value = [...unitPages.value];
  measuredUnits.value[i] = true;
  pageOffsets = [];
  for (let p = 0; p < pages; p++) {
    pageOffsets.push(format.value === "epub" ? epubCharAtPage(p) : offsetAtPage(p));
  }
  if (opts.offset != null) {
    page = format.value === "epub" ? epubPageForChar(opts.offset) : pageForOffset(opts.offset);
  }
  if (opts.anchor != null) page = epubAnchorPage(opts.anchor);
  if (opts.last) page = pages - 1;
  page = Math.max(0, Math.min(pages - 1, page || 0));
  pageInUnit.value = page;
  unitHtml.value = u.html;
  currentHtml.value = u.html;
  currentImage.value = "";
  shift.value = page * colStride.value;
  applyShift();
  syncSheet();
  updatePercent();
  if (!opts.silent) scheduleSave();
}

function applyShift() {
  nextTick(() => {
    const flows = stage.value?.querySelectorAll(".vr-current .vr-flow");
    flows && flows.forEach((f) => { f.style.transform = `translateX(${-shift.value}px)`; });
  });
}
const contentShiftStyle = computed(() => ({ transform: `translateX(${-shift.value}px)` }));

// The flow element is translated via CSS variable for both current and under pages.
function setFlowShift(sel, px) {
  const flows = stage.value?.querySelectorAll(sel);
  flows && flows.forEach((f) => { f.style.transform = `translateX(${-px}px)`; });
}

async function showPageInUnit(page) {
  pageInUnit.value = page;
  shift.value = page * colStride.value;
  await nextTick();
  setFlowShift(".vr-current .vr-flow", shift.value);
  syncSheet();
  updatePercent();
  scheduleSave();
}

function updatePercent() {
  if (format.value === "pdf") {
    const t = manifest.value?.pages || 1;
    percent.value = Math.min(1, (unitIndex.value + 1) / t);
    return;
  }
  const pagesInU = Math.max(1, unitPages.value[unitIndex.value] || 1);
  const atEnd = unitIndex.value >= units.value.length - 1 && pageInUnit.value >= pagesInU - 1;
  if (atEnd) { percent.value = 1; return; }
  const total = totalChars.value;
  if (total > 0) {
    const rawNext = pageOffsets[pageInUnit.value + 1];
    const nextOff = rawNext != null ? (format.value === "epub" ? epubBase.value + rawNext : rawNext) : null;
    const curOff = currentOffset();
    const pos = nextOff != null ? Math.max(curOff, Math.round((curOff + nextOff) / 2)) : curOff;
    percent.value = Math.min(1, Math.max(0, pos / total));
    return;
  }
  // Fallback estimate before exact character counts finish (e.g. EPUB initial open)
  const chTotal = Math.max(1, units.value.length);
  percent.value = Math.min(1, Math.max(0, (unitIndex.value + (pageInUnit.value + 1) / pagesInU) / chTotal));
}
const totalChars = ref(0);

function currentOffset() {
  if (format.value === "epub") {
    // global char estimate: chapters before * average unknown; use chapter index + fraction
    const within = pageOffsets[pageInUnit.value] || 0;
    return epubBase.value + within;
  }
  const off = pageOffsets[pageInUnit.value];
  if (off != null) return off;
  return units.value[unitIndex.value]?.start || 0;
}
const epubBase = ref(0);
const epubCharCounts = ref([]);

// ---------- navigation ----------
async function goNext() {
  if (format.value === "pdf") {
    if (unitIndex.value + 1 < manifest.value.pages) await showUnit(unitIndex.value + 1, 0);
    return;
  }
  if (pageInUnit.value + 1 < (unitPages.value[unitIndex.value] || 1)) {
    await showPageInUnit(pageInUnit.value + 1);
  } else if (unitIndex.value + 1 < units.value.length) {
    await showUnit(unitIndex.value + 1, 0);
  }
}
async function goPrev() {
  if (format.value === "pdf") {
    if (unitIndex.value > 0) await showUnit(unitIndex.value - 1, 0);
    return;
  }
  if (pageInUnit.value > 0) {
    await showPageInUnit(pageInUnit.value - 1);
  } else if (unitIndex.value > 0) {
    await showUnit(unitIndex.value - 1, 0, { last: true });
  }
}

// Prepare the pages involved in a turn.
// Forward: the sheet being folded is the current page, underneath is the next page.
// Backward: the sheet being unfolded is the previous page, underneath is the current page.
const sheetImage = ref("");
const sheetHtml = ref("");
const sheetShift = ref(0);
const sheetFlowStyle = computed(() => ({ transform: `translateX(${-sheetShift.value}px)` }));
const underFlowStyle = computed(() => ({ transform: `translateX(${-underShift.value}px)` }));

async function prepareUnder(dir) {
  if (!canTurn(dir)) return false;
  const stride = colStride.value;
  if (format.value === "pdf") {
    const p = unitIndex.value + 1 + dir;
    if (p < 1 || p > (manifest.value?.pages || 0)) return false;
    const img = await pdfImage(p);
    if (dir > 0) {
      sheetImage.value = currentImage.value;
      underImage.value = img;
    } else {
      sheetImage.value = img;
      underImage.value = currentImage.value;
    }
    return true;
  }
  if (dir > 0) {
    let nextHtml, nextShift;
    if (pageInUnit.value + 1 < (unitPages.value[unitIndex.value] || 1)) {
      nextHtml = currentHtml.value;
      nextShift = (pageInUnit.value + 1) * stride;
    } else if (unitIndex.value + 1 < units.value.length) {
      const u = await loadUnit(unitIndex.value + 1);
      nextHtml = u.html;
      nextShift = 0;
    } else return false;
    sheetImage.value = "";
    underImage.value = "";
    sheetHtml.value = currentHtml.value;
    sheetShift.value = shift.value;
    underHtml.value = nextHtml;
    underShift.value = nextShift;
  } else {
    let prevHtml, prevShift;
    if (pageInUnit.value > 0) {
      prevHtml = currentHtml.value;
      prevShift = (pageInUnit.value - 1) * stride;
    } else if (unitIndex.value > 0) {
      const u = await loadUnit(unitIndex.value - 1);
      await waitForImages(u.html);
      const { pages } = layoutUnit(u.html);
      unitPages.value[unitIndex.value - 1] = pages;
      measuredUnits.value[unitIndex.value - 1] = true;
      prevHtml = u.html;
      prevShift = (pages - 1) * stride;
      layoutUnit(currentHtml.value);
    } else return false;
    sheetImage.value = "";
    underImage.value = "";
    underHtml.value = currentHtml.value;
    underShift.value = shift.value;
    sheetHtml.value = prevHtml;
    sheetShift.value = prevShift;
  }
  return true;
}


// ---------- zoom (PDF) and font size (TXT/MD/EPUB) ----------
const zoom = ref(1);
const panX = ref(0);
const panY = ref(0);
const zoomed = computed(() => format.value === "pdf" && zoom.value > 1.001);
const savedFont = parseInt(localStorage.getItem("voiletbook_reader_font") || "", 10);
const fontPx = ref(savedFont >= 12 && savedFont <= 32 ? savedFont : 18);
const zoomLabel = computed(() => format.value === "pdf" ? Math.round(zoom.value * 100) + "%" : fontPx.value + "px");
const zoomStyle = computed(() => format.value === "pdf"
  ? { transform: `translate(${panX.value}px, ${panY.value}px) scale(${zoom.value})`, transformOrigin: "center center" }
  : {});

function clampPan() {
  const el = stage.value;
  if (!el) return;
  const maxX = Math.max(0, (pageW.value * zoom.value - el.clientWidth) / 2);
  const maxY = Math.max(0, (pageH.value * zoom.value - el.clientHeight) / 2);
  panX.value = Math.min(maxX, Math.max(-maxX, panX.value));
  panY.value = Math.min(maxY, Math.max(-maxY, panY.value));
}
function setZoom(next, cx, cy) {
  if (format.value !== "pdf") return;
  next = Math.min(4, Math.max(1, next));
  const el = stage.value;
  if (el && cx != null && cy != null) {
    // Keep the point under the cursor/fingers fixed while scaling.
    const r = el.getBoundingClientRect();
    const px = cx - (r.left + r.width / 2);
    const py = cy - (r.top + r.height / 2);
    const k = next / zoom.value;
    panX.value = px - (px - panX.value) * k;
    panY.value = py - (py - panY.value) * k;
  }
  zoom.value = next;
  if (next <= 1.001) { zoom.value = 1; panX.value = 0; panY.value = 0; }
  clampPan();
}
let fontAnchor = null; // original offset kept across consecutive font-size changes
let fontChangeChain = Promise.resolve();
function changeFont(delta) {
  const run = fontChangeChain.then(() => applyFontChange(delta), () => applyFontChange(delta));
  fontChangeChain = run.catch(() => {});
  return run;
}
async function applyFontChange(delta) {
  const next = Math.min(32, Math.max(12, fontPx.value + delta));
  if (next === fontPx.value) return;
  const here = format.value === "epub" ? pageOffsets[pageInUnit.value] || 0 : currentOffset();
  if (!fontAnchor || fontAnchor.unit !== unitIndex.value || fontAnchor.page !== pageInUnit.value) {
    fontAnchor = { unit: unitIndex.value, page: pageInUnit.value, off: here };
  }
  const off = fontAnchor.off;
  fontPx.value = next;
  try { localStorage.setItem("voiletbook_reader_font", String(next)); } catch {}
  unitPages.value = units.value.map(() => null);
  measuredUnits.value = units.value.map(() => false);
  if (format.value === "epub") computeEpubBase(unitIndex.value);
  await nextTick();
  await showUnit(unitIndex.value, 0, { offset: off, silent: true });
  fontAnchor = { unit: unitIndex.value, page: pageInUnit.value, off };
  countAllUnits();
}
function zoomIn() {
  if (format.value === "pdf") setZoom(Math.round((zoom.value + 0.25) * 100) / 100);
  else changeFont(1);
}
function zoomOut() {
  if (format.value === "pdf") setZoom(Math.round((zoom.value - 0.25) * 100) / 100);
  else changeFont(-1);
}
function fitPage() { setZoom(1); }
function fitWidth() {
  const el = stage.value;
  if (!el) return;
  setZoom(Math.max(1, el.clientWidth / pageW.value));
}
function resetFont() {
  if (fontPx.value !== 18) changeFont(18 - fontPx.value);
}
function onWheel(e) {
  if (format.value !== "pdf") return;
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault();
    const factor = Math.exp(-e.deltaY * 0.0025);
    setZoom(zoom.value * factor, e.clientX, e.clientY);
    return;
  }
  if (zoomed.value) {
    e.preventDefault();
    panX.value -= e.deltaX;
    panY.value -= e.deltaY;
    clampPan();
  }
}
function preventGesture(e) { e.preventDefault(); }

const pointers = new Map();
let pinch = null;
let panDrag = null;
let lastTap = null;
let pendingTap = null;
function cancelPendingTap() {
  if (pendingTap) { clearTimeout(pendingTap.timer); pendingTap = null; }
}
function toggleZoomAt(x, y) {
  if (zoom.value > 1.001) setZoom(1);
  else setZoom(2, x, y);
}

// ---------- page curl ----------
// The fold is the perpendicular bisector of the segment from the dragged corner C
// to the point P where that corner has been moved. The sheet is clipped to the
// side of the fold away from C; the flap is the folded part reflected across the
// fold line, drawn as the opaque back of the paper with a faint mirrored imprint.
const turning = ref(false);
const turnDir = ref(1);
const turnProgress = ref(0);
const animating = ref(false);
const cornerTop = ref(false);
const curlP = ref({ x: 0, y: 0 });

function cornerPoint() {
  return { x: pageW.value, y: cornerTop.value ? 0 : pageH.value };
}

// Keep P so that the fold stays on the page and the corner never crosses the spine.
function constrainP(p) {
  const W = pageW.value, H = pageH.value;
  const C = cornerPoint();
  let x = p.x, y = p.y;
  // corner cannot go beyond the left edge by more than the page width
  const dx = x - C.x, dy = y - C.y;
  const d = Math.hypot(dx, dy);
  const maxD = 2 * W;
  if (d > maxD) { x = C.x + dx * maxD / d; y = C.y + dy * maxD / d; }
  // keep the other corner of the same edge from being pulled impossibly
  const other = { x: W, y: cornerTop.value ? H : 0 };
  const d2 = Math.hypot(x - other.x, y - other.y);
  if (d2 > 2 * H) {
    // pull back toward the circle around the other corner... skip, rare
  }
  return { x, y };
}

function lineClip(poly, M, N, keepFoldedSide) {
  // keep points where (X-M)·N >= 0 for folded side, <= 0 otherwise
  const side = (pt) => {
    const v = (pt.x - M.x) * N.x + (pt.y - M.y) * N.y;
    return keepFoldedSide ? v : -v;
  };
  const out = [];
  for (let i = 0; i < poly.length; i++) {
    const A = poly[i], B = poly[(i + 1) % poly.length];
    const sa = side(A), sb = side(B);
    if (sa >= -1e-6) out.push(A);
    if ((sa > 1e-6 && sb < -1e-6) || (sa < -1e-6 && sb > 1e-6)) {
      const t = sa / (sa - sb);
      out.push({ x: A.x + (B.x - A.x) * t, y: A.y + (B.y - A.y) * t });
    }
  }
  return out;
}

function polyCss(poly) {
  if (!poly.length) return "polygon(0 0, 0 0, 0 0)";
  return "polygon(" + poly.map((p) => `${p.x.toFixed(2)}px ${p.y.toFixed(2)}px`).join(", ") + ")";
}

const curlGeom = computed(() => {
  const W = pageW.value, H = pageH.value;
  const C = cornerPoint();
  const P = curlP.value;
  const rect = [{ x: 0, y: 0 }, { x: W, y: 0 }, { x: W, y: H }, { x: 0, y: H }];
  let Nx = C.x - P.x, Ny = C.y - P.y;
  const len = Math.hypot(Nx, Ny);
  if (len < 0.5) {
    return { remaining: rect, folded: [], matrix: "", m: null, foldA: null, foldB: null, nx: 1, ny: 0, amount: 0 };
  }
  const M = { x: (C.x + P.x) / 2, y: (C.y + P.y) / 2 };
  const N = { x: Nx, y: Ny };
  const folded = lineClip(rect, M, N, true);
  const remaining = lineClip(rect, M, N, false);
  const nx = Nx / len, ny = Ny / len;
  // reflection across the fold line (through M, normal n)
  const a = 1 - 2 * nx * nx;
  const b = -2 * nx * ny;
  const d = 1 - 2 * ny * ny;
  const k = nx * M.x + ny * M.y;
  const e = 2 * nx * k;
  const f = 2 * ny * k;
  // fold segment: intersections of the fold line with rect edges
  const hits = [];
  const edges = [[rect[0], rect[1]], [rect[1], rect[2]], [rect[2], rect[3]], [rect[3], rect[0]]];
  for (const [A, B] of edges) {
    const sa = (A.x - M.x) * N.x + (A.y - M.y) * N.y;
    const sb = (B.x - M.x) * N.x + (B.y - M.y) * N.y;
    if ((sa >= 0 && sb < 0) || (sa < 0 && sb >= 0)) {
      const t = sa / (sa - sb);
      hits.push({ x: A.x + (B.x - A.x) * t, y: A.y + (B.y - A.y) * t });
    }
  }
  return {
    remaining, folded,
    matrix: `matrix(${a}, ${b}, ${b}, ${d}, ${e}, ${f})`,
    m: [a, b, b, d, e, f],
    foldA: hits[0] || null, foldB: hits[1] || null,
    nx, ny, amount: Math.min(1, len / (W * 0.6)),
  };
});

const currentStyle = computed(() => {
  if (!turning.value) return {};
  return { clipPath: polyCss(curlGeom.value.remaining) };
});

function reflectPt(p, g) {
  const m = g.m;
  if (!m) return p;
  return { x: m[0] * p.x + m[2] * p.y + m[4], y: m[1] * p.x + m[3] * p.y + m[5] };
}
const flapStyle = computed(() => {
  const g = curlGeom.value;
  const poly = g.folded.map((p) => reflectPt(p, g));
  return {
    // clip-path is applied before the transform, so clip to the unreflected
    // folded region; the reflection then lays it onto the folded-over side.
    clipPath: polyCss(g.folded),
    transform: g.matrix || "none",
    transformOrigin: "0 0",
  };
});
const foldedPoints = computed(() => curlGeom.value.folded.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" "));
const flapPoints = computed(() => curlGeom.value.folded.map((p) => reflectPt(p, curlGeom.value)).map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" "));
const foldLinePoints = computed(() => {
  const g = curlGeom.value;
  if (!g.foldA || !g.foldB) return "";
  return `${g.foldA.x.toFixed(1)},${g.foldA.y.toFixed(1)} ${g.foldB.x.toFixed(1)},${g.foldB.y.toFixed(1)}`;
});
function foldMid(g) {
  return { x: (g.foldA.x + g.foldB.x) / 2, y: (g.foldA.y + g.foldB.y) / 2 };
}
// Shadow gradient starts on the fold and fades into the revealed page (the folded side, direction +n).
const shadowGrad = computed(() => {
  const g = curlGeom.value;
  if (!g.foldA) return { x1: 0, y1: 0, x2: 1, y2: 0 };
  const m = foldMid(g);
  const len = Math.min(140, Math.max(50, pageW.value * 0.16));
  return { x1: m.x, y1: m.y, x2: m.x + g.nx * len, y2: m.y + g.ny * len };
});
// Flap shading starts at the fold and goes across the flap, toward the reflected corner (-n side).
const flapGrad = computed(() => {
  const g = curlGeom.value;
  if (!g.foldA) return { x1: 0, y1: 0, x2: 1, y2: 0 };
  const m = foldMid(g);
  const rp = reflectPt(cornerPoint(), g);
  const dist = Math.max(40, Math.abs((rp.x - m.x) * g.nx + (rp.y - m.y) * g.ny));
  return { x1: m.x, y1: m.y, x2: m.x - g.nx * dist, y2: m.y - g.ny * dist };
});
const flapInnerStyle = computed(() => ({}));
const flapTintStyle = computed(() => {
  // highlight near the fold: gradient along the normal, bright close to the fold line
  const g = curlGeom.value;
  const ang = Math.atan2(g.nx, -g.ny) * 180 / Math.PI; // direction
  void ang;
  return {};
});

const shadowStyle = computed(() => {
  const g = curlGeom.value;
  if (!g.foldA || !g.foldB) return { opacity: 0 };
  // Shadow on the revealed (folded-away) area, fading away from the fold.
  // Build a gradient whose direction is the normal pointing to the revealed side (-n).
  const dx = -g.nx, dy = -g.ny;
  const deg = Math.atan2(dx, -dy) * 180 / Math.PI;
  const strength = 0.32 * Math.sin(Math.PI * Math.min(1, g.amount));
  return {
    clipPath: polyCss(g.folded),
    background: `linear-gradient(${deg}deg, rgba(0,0,0,${strength.toFixed(3)}), rgba(0,0,0,0) 90px)`,
    // gradient origin: hard to anchor; use background position via fold midpoint
    opacity: 1,
  };
});

// Position of the curl during a programmatic turn.
function animPoint(t, dir) {
  const W = pageW.value, H = pageH.value;
  const C = cornerPoint();
  // t: 0 = flat at corner, 1 = fully turned
  const k = dir > 0 ? t : 1 - t;
  const px = C.x - k * W * 1.85;
  const lift = Math.sin(Math.PI * k) * H * 0.38;
  const py = cornerTop.value ? C.y + lift : C.y - lift;
  return { x: px, y: py };
}

function setProgress(t) {
  turnProgress.value = t;
  curlP.value = constrainP(animPoint(t, turnDir.value));
}

async function turn(dir) {
  if (animating.value || loading.value || error.value || drag || !canTurn(dir)) return;
  if (zoomed.value) {
    // While zoomed the curl geometry would be scaled, so turn without animation.
    animating.value = true;
    try {
      if (dir > 0) await goNext();
      else await goPrev();
      await nextTick();
      syncSheet();
    } finally {
      turning.value = false;
      animating.value = false;
    }
    return;
  }
  animating.value = true;
  try {
    const ok = await prepareUnder(dir);
    if (!ok) return;
    turnDir.value = dir;
    cornerTop.value = false;
    turning.value = true;
    if (dir > 0) {
      setProgress(0);
      await animate(0, 1, 620);
    } else {
      setProgress(0);
      await animate(0, 1, 620);
    }
    await finishTurn(dir);
  } finally {
    turning.value = false;
    animating.value = false;
    syncSheet();
  }
}

function syncSheet() {
  sheetImage.value = format.value === "pdf" ? currentImage.value : "";
  underImage.value = "";
  sheetHtml.value = currentHtml.value;
  sheetShift.value = shift.value;
}

function animate(from, to, ms) {
  return new Promise((resolve) => {
    const t0 = performance.now();
    const step = (t) => {
      const k = Math.min(1, (t - t0) / ms);
      const e = k < 0.5 ? 2 * k * k : 1 - Math.pow(-2 * k + 2, 2) / 2;
      setProgress(from + (to - from) * e);
      if (k < 1) requestAnimationFrame(step);
      else resolve();
    };
    setProgress(from);
    requestAnimationFrame(step);
  });
}

async function finishTurn(dir) {
  if (dir > 0) await goNext();
  else await goPrev();
  await nextTick();
  setFlowShift(".vr-current .vr-flow", shift.value);
  syncSheet();
}

// pointer / swipe
let drag = null;
let dragSeq = 0;

function pagePoint(e) {
  const book = stage.value.querySelector(".vr-book");
  const r = (book || stage.value).getBoundingClientRect();
  return { x: e.clientX - r.left, y: e.clientY - r.top };
}

function onPointerDown(e) {
  if (loading.value || error.value) return;
  if (e.pointerType === "mouse" && e.button !== 0) return;
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  if (format.value === "pdf" && pointers.size === 2) {
    // Second finger: start pinch, abandon any single-finger drag.
    if (drag) { drag.cancelled = true; drag = null; }
    if (turning.value && !animating.value) { turning.value = false; syncSheet(); }
    panDrag = null;
    cancelPendingTap();
    const [a, b] = [...pointers.values()];
    pinch = { dist: Math.hypot(a.x - b.x, a.y - b.y), zoom: zoom.value };
    return;
  }
  if (pinch) return;
  if (zoomed.value) {
    panDrag = { id: e.pointerId, x: e.clientX, y: e.clientY, sx: e.clientX, sy: e.clientY, t: performance.now(), moved: false };
    return;
  }
  if (animating.value || drag) return;
  if (e.pointerType === "mouse" && e.button !== 0) return;
  const pt = pagePoint(e);
  drag = {
    x: e.clientX, y: e.clientY, t: performance.now(), dir: 0, active: false,
    id: e.pointerId, preparing: false, released: false, cancelled: false, moved: false,
    px: pt.x, py: pt.y, lastX: e.clientX, lastT: performance.now(), vx: 0,
    seq: ++dragSeq, cornerTop: pt.y < pageH.value * 0.35,
  };
}

function updateDragCurl(d, e) {
  const pt = pagePoint(e);
  const W = pageW.value;
  if (d.dir > 0) {
    // forward: dragged corner follows the finger
    curlP.value = constrainP(pt);
    const C = cornerPoint();
    turnProgress.value = Math.min(1, Math.max(0, (C.x - curlP.value.x) / (W * 1.6)));
  } else {
    // backward: the previous page's corner follows the finger from the left
    curlP.value = constrainP(pt);
    const C = cornerPoint();
    // progress 0 = folded away (corner near left), 1 = flat (corner at C)
    turnProgress.value = Math.min(1, Math.max(0, 1 - (C.x - curlP.value.x) / (W * 1.6)));
  }
}

function onPointerMove(e) {
  if (pointers.has(e.pointerId)) pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  if (pinch && pointers.size >= 2) {
    const [a, b] = [...pointers.values()];
    const dist = Math.hypot(a.x - b.x, a.y - b.y);
    if (pinch.dist > 0) setZoom(pinch.zoom * dist / pinch.dist, (a.x + b.x) / 2, (a.y + b.y) / 2);
    return;
  }
  if (panDrag && e.pointerId === panDrag.id) {
    const dx = e.clientX - panDrag.x, dy = e.clientY - panDrag.y;
    if (Math.abs(e.clientX - panDrag.sx) > 6 || Math.abs(e.clientY - panDrag.sy) > 6) panDrag.moved = true;
    panDrag.x = e.clientX; panDrag.y = e.clientY;
    panX.value += dx; panY.value += dy;
    clampPan();
    return;
  }
  if (!drag || animating.value || e.pointerId !== drag.id) return;
  const d = drag;
  const now = performance.now();
  const dt = Math.max(1, now - d.lastT);
  d.vx = (e.clientX - d.lastX) / dt;
  d.lastX = e.clientX;
  d.lastT = now;
  const dx = e.clientX - d.x;
  const dy = e.clientY - d.y;
  if (!d.active) {
    if (d.preparing) return;
    if (Math.abs(dx) < 12 || Math.abs(dx) < Math.abs(dy) * 0.5) return;
    d.moved = true;
    const dir = dx < 0 ? 1 : -1;
    if (!canTurn(dir)) return;
    d.preparing = true;
    d.dir = dir;
    cornerTop.value = d.cornerTop;
    prepareUnder(dir).then((ok) => {
      if (!drag || drag.seq !== d.seq) {
        // released or cancelled while preparing
        if (d.released && !d.cancelled && ok && !animating.value && d.seq === dragSeq && canTurn(d.dir)) {
          finishDrag(d, true);
        } else if (!animating.value) {
          syncSheet();
        }
        return;
      }
      d.preparing = false;
      if (!ok || !canTurn(dir)) {
        drag = null;
        syncSheet();
        return;
      }
      d.active = true;
      turning.value = true;
      turnDir.value = dir;
      try { stage.value.setPointerCapture(d.id); } catch {}
      updateDragCurl(d, e);
    }, () => {
      if (drag && drag.seq === d.seq) drag = null;
      if (!animating.value) syncSheet();
    });
    return;
  }
  updateDragCurl(d, e);
}

async function finishDrag(d, releasedDuringPrepare) {
  animating.value = true;
  try {
    if (releasedDuringPrepare) {
      // gesture ended before pages were ready: treat as a flick/turn if it moved
      turnDir.value = d.dir;
      turning.value = true;
      cornerTop.value = d.cornerTop;
      if (d.dir > 0) { setProgress(0); await animate(0, 1, 520); }
      else { setProgress(0); await animate(0, 1, 520); }
      await finishTurn(d.dir);
      return;
    }
    const dt = performance.now() - d.t;
    const dist = Math.abs(d.lastX - d.x);
    const flick = dt < 350 && dist > 28 && ((d.dir > 0 && d.vx < -0.35) || (d.dir < 0 && d.vx > 0.35));
    const complete = flick || turnProgress.value > 0.32;
    if (complete) {
      await animate(turnProgress.value, 1, 240 * (1 - turnProgress.value) + 120);
      await finishTurn(d.dir);
    } else {
      await animate(turnProgress.value, 0, 220);
    }
  } finally {
    turning.value = false;
    animating.value = false;
    syncSheet();
  }
}

async function onPointerUp(e) {
  pointers.delete(e.pointerId);
  if (pinch) {
    if (pointers.size < 2) pinch = null;
    return;
  }
  if (panDrag && e.pointerId === panDrag.id) {
    const pd = panDrag;
    panDrag = null;
    if (!pd.moved && e.type !== "pointercancel" && format.value === "pdf") handleTapZoom(e);
    return;
  }
  if (!drag || e.pointerId !== drag.id) return;
  const d = drag;
  const cancelled = e.type === "pointercancel";
  if (d.preparing && !d.active) {
    drag = null;
    d.released = true;
    d.cancelled = cancelled;
    return;
  }
  drag = null;
  if (cancelled) {
    if (d.active) {
      animating.value = true;
      try { await animate(turnProgress.value, 0, 180); } finally {
        turning.value = false;
        animating.value = false;
        syncSheet();
      }
    }
    return;
  }
  if (!d.active) {
    if (d.moved) return;
    if (format.value === "pdf" && e.pointerType !== "mouse") {
      handleTapZoom(e, true);
      return;
    }
    doTapTurn(e);
    return;
  }
  d.lastX = e.clientX;
  await finishDrag(d, false);
}

function doTapTurn(e) {
  const rect = stage.value.getBoundingClientRect();
  const x = e.clientX - rect.left;
  if (x < rect.width * 0.3) turn(-1);
  else if (x > rect.width * 0.7) turn(1);
  else sidebar.value = false;
}

// Touch taps: a second tap within 300ms toggles zoom; otherwise the single tap
// turns the page (after the double-tap window) so edge taps still work.
function handleTapZoom(e, mayTurn) {
  const now = performance.now();
  if (lastTap && now - lastTap.t < 300 && Math.hypot(e.clientX - lastTap.x, e.clientY - lastTap.y) < 40) {
    cancelPendingTap();
    lastTap = null;
    toggleZoomAt(e.clientX, e.clientY);
    return;
  }
  lastTap = { t: now, x: e.clientX, y: e.clientY };
  if (!mayTurn) return;
  cancelPendingTap();
  const x = e.clientX, y = e.clientY;
  pendingTap = { timer: setTimeout(() => {
    pendingTap = null;
    doTapTurn({ clientX: x, clientY: y });
  }, 300) };
}

function onKey(e) {
  if (e.target && /input|textarea/i.test(e.target.tagName)) return;
  if (e.key === "ArrowRight" || e.key === "PageDown" || e.key === " ") { e.preventDefault(); turn(1); }
  else if (e.key === "ArrowLeft" || e.key === "PageUp") { e.preventDefault(); turn(-1); }
  else if (e.key === "Escape") { if (sidebar.value) sidebar.value = false; else close(); }
}

// ---------- progress ----------
let restored = false;
let saveTimer = null;
let lastSaved = "";

function locationString() {
  if (format.value === "pdf") return `p:${unitIndex.value + 1}`;
  if (format.value === "epub") return `e:${unitIndex.value}:${pageOffsets[pageInUnit.value] || 0}`;
  return `c:${currentOffset()}`;
}

function scheduleSave() {
  if (!restored) return;
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => saveProgress(false), 800);
}

function saveProgress(flush) {
  if (!restored) return;
  clearTimeout(saveTimer);
  const body = JSON.stringify({ location: locationString(), progress: percent.value });
  if (!flush && body === lastSaved) return;
  lastSaved = body;
  const url = `/api/books/${props.book.id}/progress`;
  if (flush && navigator.sendBeacon) {
    // sendBeacon cannot set headers; use fetch keepalive with auth header.
  }
  fetch(url, { method: "PUT", headers: { ...authHeaders(), "Content-Type": "application/json" }, body, keepalive: true }).catch(() => {});
}

function onVisibility() {
  if (document.visibilityState === "hidden") saveProgress(true);
}

async function restore() {
  const loc = manifest.value.location || "";
  try {
    if (format.value === "pdf") {
      let page = 1;
      const m = loc.match(/^p:(\d+)/);
      if (m) page = +m[1];
      else if (manifest.value.progress > 0) page = Math.round(manifest.value.progress * manifest.value.pages) || 1;
      page = Math.max(1, Math.min(manifest.value.pages, page));
      await showUnit(page - 1, 0, { silent: true });
    } else if (format.value === "epub") {
      let ch = 0, off = 0;
      const m = loc.match(/^e:(\d+):(\d+)/);
      if (m) { ch = +m[1]; off = +m[2]; }
      else if (/^epubcfi/.test(loc)) {
        // legacy CFI from the old reader: map spine index if present
        const s = loc.match(/\/(\d+)(?:\[.*\])?!/);
        if (s) ch = Math.max(0, Math.floor(+s[1] / 2) - 1);
      }
      ch = Math.max(0, Math.min(units.value.length - 1, ch));
      computeEpubBase(ch);
      await showUnit(ch, 0, { offset: off, silent: true });
    } else {
      let off = 0;
      const m = loc.match(/^c:(\d+)/);
      if (m) off = +m[1];
      else if (!loc && manifest.value.progress > 0) off = Math.floor(manifest.value.progress * totalChars.value);
      let ui = 0;
      for (let i = 0; i < units.value.length; i++) if (units.value[i].start <= off) ui = i;
      await showUnit(ui, 0, { offset: off, silent: true });
    }
  } finally {
    restored = true;
    updatePercent();
  }
}

function computeEpubBase(ch) {
  let base = 0;
  for (let i = 0; i < ch; i++) base += epubCharCounts.value[i] || 0;
  epubBase.value = base;
}

// ---------- TOC ----------
const toc = ref([]);
const tocScroll = ref(0);
const visibleToc = computed(() => {
  const start = Math.max(0, Math.floor(tocScroll.value / TOC_ROW) - 8);
  const count = 40;
  return toc.value.slice(start, start + count).map((t, k) => ({ ...t, i: start + k }));
});
function onTocScroll(e) { tocScroll.value = e.target.scrollTop; }
const currentToc = computed(() => {
  let idx = -1;
  if (format.value === "pdf") {
    toc.value.forEach((t, i) => { if (t.page && t.page <= unitIndex.value + 1) idx = i; });
  } else if (format.value === "epub") {
    toc.value.forEach((t, i) => { if (t.chapter >= 0 && t.chapter <= unitIndex.value) idx = i; });
  } else {
    const off = currentOffset();
    toc.value.forEach((t, i) => { if (t.offset <= off) idx = i; });
  }
  return idx;
});

async function gotoToc(it) {
  sidebar.value = false;
  if (format.value === "pdf") {
    if (it.page) await showUnit(Math.max(0, it.page - 1), 0);
  } else if (format.value === "epub") {
    if (it.chapter >= 0) {
      computeEpubBase(it.chapter);
      await showUnit(it.chapter, 0, { anchor: it.anchor || "" });
    }
  } else {
    let ui = 0;
    for (let i = 0; i < units.value.length; i++) if (units.value[i].start <= it.offset) ui = i;
    await showUnit(ui, 0, { offset: it.offset });
  }
}

watch(sidebar, async (open) => {
  if (!open) return;
  await nextTick();
  const el = tocEl.value;
  if (!el) return;
  const i = currentToc.value;
  if (i < 0) return;
  el.scrollTop = Math.max(0, i * TOC_ROW - el.clientHeight / 2 + TOC_ROW / 2);
  tocScroll.value = el.scrollTop;
});

const jumpInput = ref("");
async function ensureUnitCounted(i) {
  if (unitPages.value[i] != null) return unitPages.value[i];
  try {
    const u = await loadUnit(i);
    await waitForImages(u.html);
    const { pages } = layoutUnit(u.html);
    unitPages.value[i] = pages;
    measuredUnits.value[i] = true;
    if (format.value === "epub") {
      const walker = document.createTreeWalker(measureHost, NodeFilter.SHOW_TEXT);
      let c = 0, node;
      while ((node = walker.nextNode())) c += node.data.length;
      epubCharCounts.value[i] = c;
    }
    unitPages.value = [...unitPages.value];
    return pages;
  } catch {
    unitPages.value[i] = 1;
    unitPages.value = [...unitPages.value];
    return 1;
  }
}

async function jumpPage() {
  const n = parseInt(jumpInput.value, 10);
  if (!n || n < 1) return;
  jumpInput.value = "";
  sidebar.value = false;
  if (format.value === "pdf") {
    const target = Math.min(n, manifest.value?.pages || n);
    await showUnit(target - 1, 0);
    return;
  }
  // Use the same page counts that the page label shows. Units before the
  // target are laid out only if still estimated, so the landing page matches
  // the displayed numbering without waiting for the whole book.
  let acc = 0;
  for (let i = 0; i < units.value.length; i++) {
    if (!measuredUnits.value[i]) await ensureUnitCounted(i);
    const pc = displayUnitPages(i);
    if (n <= acc + pc || i === units.value.length - 1) {
      if (format.value === "epub") computeEpubBase(i);
      await showUnit(i, Math.min(pc - 1, Math.max(0, n - acc - 1)));
      return;
    }
    acc += pc;
  }
}

// Background: count pages of all units so total pages and jumps are accurate.
let bgCancelled = false;
let readerDisposed = false;
async function countAllUnits() {
  for (let i = 0; i < units.value.length && !bgCancelled; i++) {
    if (unitPages.value[i]) continue;
    try {
      const u = await loadUnit(i);
      await waitForImages(u.html);
      const { pages } = layoutUnit(u.html);
      unitPages.value[i] = pages;
      measuredUnits.value[i] = true;
      if (format.value === "epub") {
        const walker = document.createTreeWalker(measureHost, NodeFilter.SHOW_TEXT);
        let c = 0, n;
        while ((n = walker.nextNode())) c += n.data.length;
        epubCharCounts.value[i] = c;
      }
      unitPages.value = [...unitPages.value];
    } catch { unitPages.value[i] = 1; }
    await new Promise((r) => setTimeout(r, 0));
  }
  if (!bgCancelled && format.value !== "pdf") {
    if (format.value === "epub") {
      totalChars.value = epubCharCounts.value.reduce((a, b) => a + (b || 0), 0);
      computeEpubBase(unitIndex.value);
    }
    // restore measurement host to current unit
    layoutUnit(currentHtml.value);
    updatePercent();
  }
}

// ---------- lifecycle ----------
let resizeTimer = null;
async function onResize() {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(async () => {
    const off = format.value === "pdf" ? null : (format.value === "epub" ? pageOffsets[pageInUnit.value] || 0 : currentOffset());
    measure();
    clampPan();
    if (loading.value || error.value) return;
    if (format.value === "pdf") {
      await showUnit(unitIndex.value, 0);
    } else {
      unitPages.value = units.value.map(() => null);
      measuredUnits.value = units.value.map(() => false);
      if (format.value === "epub") computeEpubBase(unitIndex.value);
      await showUnit(unitIndex.value, 0, { offset: off, silent: true });
      countAllUnits();
    }
  }, 200);
}

async function close() {
  saveProgress(true);
  emit("close");
}

function onPageHide() { saveProgress(true); }

onMounted(async () => {
  measure();
  window.addEventListener("keydown", onKey);
  window.addEventListener("resize", onResize);
  document.addEventListener("visibilitychange", onVisibility);
  window.addEventListener("pagehide", onPageHide);
  stage.value?.addEventListener("gesturestart", preventGesture);
  stage.value?.addEventListener("gesturechange", preventGesture);
  try {
    const m = await getJSON(`/api/reader/${props.book.id}`);
    manifest.value = m;
    if (format.value === "pdf") {
      units.value = Array.from({ length: m.pages }, (_, i) => i);
      toc.value = (m.toc || []).map((t) => ({ title: t.title, page: t.page, level: t.level || 0 }));
    } else if (format.value === "epub") {
      units.value = (m.chapters || []).map((c) => ({ index: c.index, chars: c.chars || 0 }));
      toc.value = (m.toc || []).map((t) => ({ title: t.title, chapter: t.chapter, anchor: t.anchor, level: t.level || 0 }));
    } else if (format.value === "txt" || format.value === "md") {
      totalChars.value = m.total_chars || 0;
      const chs = m.toc || [];
      const us = [];
      if (!chs.length) us.push({ start: 0, end: totalChars.value });
      chs.forEach((c, i) => us.push({ start: c.offset, end: i + 1 < chs.length ? chs[i + 1].offset : totalChars.value }));
      if (chs.length && chs[0].offset > 0) us.unshift({ start: 0, end: chs[0].offset });
      // Merge tiny leading sections (e.g. just the book title, whether or not the
      // parser labels them "开始") into the following chapter so the first page
      // is not nearly blank.
      while (us.length > 1 && us[0].end - us[0].start <= 400) {
        us[1] = { start: us[0].start, end: us[1].end };
        us.shift();
      }
      // Split very long chapters so one layout pass never handles a huge block.
      const MAX_UNIT = 30000;
      const split = [];
      for (const u of us) {
        if (u.end - u.start <= MAX_UNIT) { split.push(u); continue; }
        for (let st = u.start; st < u.end; st += MAX_UNIT) split.push({ start: st, end: Math.min(u.end, st + MAX_UNIT) });
      }
      units.value = split;
      toc.value = chs.map((c) => ({ title: c.title, offset: c.offset, level: c.level || 0 }));
    } else {
      throw new Error("该格式暂不支持在线阅读");
    }
    unitPages.value = units.value.map(() => null);
    measuredUnits.value = units.value.map(() => false);
    loading.value = false;
    await nextTick();
    measure();
    await restore();
    if (format.value !== "pdf") countAllUnits();
  } catch (e) {
    loading.value = false;
    error.value = e.message || "打开失败";
  }
});

onBeforeUnmount(() => {
  bgCancelled = true;
  readerDisposed = true;
  saveProgress(true);
  window.removeEventListener("keydown", onKey);
  window.removeEventListener("resize", onResize);
  document.removeEventListener("visibilitychange", onVisibility);
  window.removeEventListener("pagehide", onPageHide);
  stage.value?.removeEventListener("gesturestart", preventGesture);
  stage.value?.removeEventListener("gesturechange", preventGesture);
  cancelPendingTap();
  measureHost.remove();
  for (const p of pdfImages.values()) p.then((u) => URL.revokeObjectURL(u)).catch(() => {});
});
</script>
<style>
.vr { position: fixed; inset: 0; z-index: 200; display: flex; flex-direction: column; background: var(--vr-bg); color: var(--vr-fg); font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif; }
.vr.theme-paper { --vr-bg: #efe8dc; --vr-page: #fbf7f0; --vr-fg: #2b2620; --vr-bar: #f6f0e6; --vr-border: #e2d6c3; --vr-accent: #6b4eff; }
.vr.theme-sepia { --vr-bg: #e9dfc6; --vr-page: #f4ecd8; --vr-fg: #3b2f1e; --vr-bar: #efe5cf; --vr-border: #d9cca8; --vr-accent: #8a5a2b; }
.vr.theme-night { --vr-bg: #0f0f12; --vr-page: #1b1b20; --vr-fg: #d6d6dc; --vr-bar: #18181d; --vr-border: #2c2c35; --vr-accent: #a78bfa; }
.vr-bar { height: 50px; flex-shrink: 0; display: flex; align-items: center; justify-content: space-between; padding: 0 10px; background: var(--vr-bar); border-bottom: 1px solid var(--vr-border); gap: 8px; }
.vr-left, .vr-right { display: flex; align-items: center; gap: 6px; min-width: 0; }
.vr-title { font-weight: 600; font-size: 15px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.vr-btn { border: none; background: transparent; color: inherit; width: 38px; height: 38px; border-radius: 10px; display: inline-flex; align-items: center; justify-content: center; font-size: 24px; cursor: pointer; }
.vr-btn:hover { background: rgba(127,127,127,.14); }
.vr-btn:disabled { opacity: .3; cursor: default; }
.vr-stage { flex: 1; position: relative; overflow: hidden; display: flex; align-items: center; justify-content: center; touch-action: none; user-select: none; -webkit-user-select: none; }
.vr-msg { font-size: 15px; opacity: .75; }
.vr-book { position: relative; overflow: hidden; background: var(--vr-page); box-shadow: 0 6px 28px rgba(40,30,20,.16); }
.vr-page { position: absolute; inset: 0; background: var(--vr-page); overflow: hidden; }
.vr-under { z-index: 1; }
.vr-current { z-index: 2; }
.vr-content { position: absolute; overflow: hidden; box-sizing: border-box; }
.vr-img { width: 100%; height: 100%; object-fit: contain; display: block; pointer-events: none; }
.theme-night .vr-img { filter: invert(.9) hue-rotate(180deg); }
.vr-flow { column-gap: 0; column-fill: auto; overflow: visible; font-size: 18px; line-height: 1.85; text-align: justify; word-break: break-word; will-change: transform; }
.vr-flow p { margin: 0 0 .55em; text-indent: 0; }
.vr-flow h1, .vr-flow h2, .vr-flow h3, .vr-flow h4 { line-height: 1.35; margin: .6em 0 .5em; break-after: avoid; }
.vr-flow h1 { font-size: 1.5em; } .vr-flow h2 { font-size: 1.3em; } .vr-flow h3 { font-size: 1.15em; }
.vr-flow pre { white-space: pre-wrap; background: rgba(127,127,127,.1); padding: 8px 10px; border-radius: 8px; font-size: .85em; }
.vr-flow code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: .9em; }
.vr-flow blockquote { margin: .5em 0; padding-left: 12px; border-left: 3px solid var(--vr-border); opacity: .9; }
/* Fit images and SVG covers inside one page, keeping aspect ratio. width/height auto
   overrides EPUB width="100%" height="100%" so max-height scales instead of cropping. */
.vr-flow img, .vr-flow svg { max-width: 100%; max-height: var(--vr-fit-h, 70vh); width: auto; height: auto; object-fit: contain; }
.vr-flow svg { display: block; margin-left: auto; margin-right: auto; }
.vr-flow svg image { max-width: none; max-height: none; }
.vr-flow table { border-collapse: collapse; font-size: .9em; }
.vr-flow td, .vr-flow th { border: 1px solid var(--vr-border); padding: 3px 6px; }
.vr-flow a { color: var(--vr-accent); }
.epub-body { font-size: inherit; }
.vr-fx { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; overflow: visible; }
.vr-fx-shadow { z-index: 2; }
.vr-fx-flap { z-index: 5; }
.vr-flap { position: absolute; inset: 0; z-index: 4; pointer-events: none; background: var(--vr-page); overflow: hidden; }
.vr-flap-inner { position: absolute; inset: 0; opacity: .28; filter: grayscale(.2); }
.vr-flap-tint { position: absolute; inset: 0; pointer-events: none; background: linear-gradient(115deg, rgba(255,255,255,.0), rgba(255,255,255,.35) 45%, rgba(0,0,0,.06)); mix-blend-mode: multiply; opacity: .55; }
.theme-night .vr-flap-tint { mix-blend-mode: screen; opacity: .25; }
.vr-themes { display: flex; gap: 8px; padding: 10px 14px; border-top: 1px solid var(--vr-border); }
.vr-theme { flex: 1; height: 34px; border-radius: 8px; border: 1px solid var(--vr-border); cursor: pointer; font-size: 13px; }
.vr-theme.th-paper { background: #fbf7f0; color: #2b2620; }
.vr-theme.th-sepia { background: #f4ecd8; color: #3b2f1e; }
.vr-theme.th-night { background: #1b1b20; color: #d6d6dc; }
.vr-theme.on { outline: 2px solid var(--vr-accent); outline-offset: 1px; font-weight: 700; }
.vr-zoom { display: inline-flex; align-items: center; gap: 2px; margin-left: 6px; }
.vr-zbtn { width: 32px; height: 32px; font-size: 20px; }
.vr-zlabel { border: 1px solid var(--vr-border); background: transparent; color: inherit; min-width: 52px; height: 28px; border-radius: 8px; font-size: 12px; cursor: pointer; }
.vr-zfit { border: 1px solid var(--vr-border); background: transparent; color: inherit; height: 28px; padding: 0 8px; border-radius: 8px; font-size: 12px; cursor: pointer; }
.vr-foot { height: 44px; flex-shrink: 0; display: flex; align-items: center; justify-content: center; gap: 12px; background: var(--vr-bar); border-top: 1px solid var(--vr-border); font-size: 13px; }
.vr-progress { width: 160px; height: 4px; border-radius: 2px; background: rgba(127,127,127,.22); overflow: hidden; }
.vr-progress i { display: block; height: 100%; background: var(--vr-accent); }
.vr-side { position: absolute; top: 0; right: 0; bottom: 0; width: min(360px, 88vw); z-index: 6; background: var(--vr-bar); border-left: 1px solid var(--vr-border); display: flex; flex-direction: column; box-shadow: -10px 0 30px rgba(0,0,0,.12); }
.vr-side-head { display: flex; align-items: center; justify-content: space-between; padding: 8px 8px 8px 16px; border-bottom: 1px solid var(--vr-border); }
.vr-jump { display: flex; align-items: center; gap: 6px; padding: 10px 14px; border-bottom: 1px solid var(--vr-border); font-size: 13px; flex-wrap: wrap; }
.vr-jump input { width: 64px; height: 32px; border: 1px solid var(--vr-border); border-radius: 8px; background: var(--vr-page); color: inherit; padding: 0 8px; }
.vr-go { height: 32px; border: none; border-radius: 8px; background: var(--vr-accent); color: #fff; padding: 0 12px; cursor: pointer; }
.vr-toc { flex: 1; overflow-y: auto; }
.vr-toc-empty { padding: 20px; opacity: .6; font-size: 14px; }
.vr-toc-item { position: absolute; left: 0; right: 0; height: 40px; border: none; background: transparent; color: inherit; display: flex; align-items: center; justify-content: space-between; gap: 8px; padding-right: 12px; text-align: left; cursor: pointer; font-size: 14px; }
.vr-toc-item .t { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.vr-toc-item small { opacity: .55; }
.vr-toc-item:hover { background: rgba(127,127,127,.1); }
.vr-toc-item.on { color: var(--vr-accent); font-weight: 700; background: rgba(107,78,255,.08); }
.vr-side-backdrop { position: absolute; inset: 0; z-index: 5; background: rgba(0,0,0,.18); }
.slide-enter-active, .slide-leave-active { transition: transform .22s ease; }
.slide-enter-from, .slide-leave-to { transform: translateX(100%); }
@media (max-width: 700px) {
  .vr-book { box-shadow: none; }
  .vr-progress { width: 36px; }
  .vr-foot { gap: 4px; padding: 0 4px; white-space: nowrap; }
  .vr-foot > * { flex-shrink: 0; white-space: nowrap; }
  .vr-zfit { padding: 0 5px; white-space: nowrap; }
  .vr-zbtn { width: 28px; }
  .vr-foot .vr-btn { width: 32px; }
  .vr-flow { font-size: 17px; }
}
</style>
