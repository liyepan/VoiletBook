// Minimal, safe Markdown renderer: input is escaped before any markup is added.
function esc(s) {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

function inline(s) {
  let t = esc(s);
  const codes = [];
  t = t.replace(/`([^`]+)`/g, (_, c) => { codes.push(c); return `\u0000${codes.length - 1}\u0000`; });
  t = t.replace(/!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g, (_, alt) => (alt ? `<span class="md-img">[${alt}]</span>` : ""));
  t = t.replace(/\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g, (_, txt, href) => {
    const safe = /^(https?:|mailto:|#)/i.test(href) ? href : "#";
    return `<a href="${safe}" target="_blank" rel="noopener noreferrer">${txt}</a>`;
  });
  t = t.replace(/\*\*\*([^*]+)\*\*\*/g, "<strong><em>$1</em></strong>");
  t = t.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  t = t.replace(/__([^_]+)__/g, "<strong>$1</strong>");
  t = t.replace(/(^|[^*])\*([^*\n]+)\*/g, "$1<em>$2</em>");
  t = t.replace(/~~([^~]+)~~/g, "<del>$1</del>");
  t = t.replace(/\u0000(\d+)\u0000/g, (_, i) => `<code>${codes[+i]}</code>`);
  return t;
}

// Renders markdown to HTML. data-off attributes carry source character offsets
// (UTF-16 indices) so reading positions survive re-layout.
export function renderMarkdown(src, baseOffset = 0) {
  const lines = src.split("\n");
  const starts = [];
  let pos = 0;
  for (const l of lines) { starts.push(pos); pos += l.length + 1; }
  let html = "";
  let i = 0;
  let para = [];
  let paraStart = 0;
  const off = (n) => baseOffset + n;
  const flushPara = () => {
    if (para.length) {
      html += `<p data-off="${off(paraStart)}">${para.map(inline).join("<br>")}</p>`;
      para = [];
    }
  };
  while (i < lines.length) {
    const line = lines[i];
    const t = line.trim();
    const fence = t.match(/^(```|~~~)/);
    if (fence) {
      flushPara();
      const mark = fence[1];
      const start = starts[i];
      const buf = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith(mark)) { buf.push(lines[i]); i++; }
      i++;
      html += `<pre data-off="${off(start)}"><code>${esc(buf.join("\n"))}</code></pre>`;
      continue;
    }
    if (t === "") { flushPara(); i++; continue; }
    let m = t.match(/^(#{1,6})\s+(.*?)\s*#*$/);
    if (m) {
      flushPara();
      html += `<h${m[1].length} data-off="${off(starts[i])}">${inline(m[2])}</h${m[1].length}>`;
      i++; continue;
    }
    if (i + 1 < lines.length && t && /^(=+|-+)$/.test(lines[i + 1].trim()) && !/^[-*+]\s/.test(t)) {
      flushPara();
      const lvl = lines[i + 1].trim()[0] === "=" ? 1 : 2;
      html += `<h${lvl} data-off="${off(starts[i])}">${inline(t)}</h${lvl}>`;
      i += 2; continue;
    }
    if (/^([-*_])\s*(\1\s*){2,}$/.test(t)) {
      flushPara();
      html += `<hr data-off="${off(starts[i])}">`;
      i++; continue;
    }
    if (/^>/.test(t)) {
      flushPara();
      const start = starts[i];
      const buf = [];
      while (i < lines.length && /^\s*>/.test(lines[i])) { buf.push(lines[i].replace(/^\s*>\s?/, "")); i++; }
      html += `<blockquote data-off="${off(start)}">${renderMarkdown(buf.join("\n"), off(start))}</blockquote>`;
      continue;
    }
    if (/^\|.*\|\s*$/.test(t) && i + 1 < lines.length && /^\s*\|?[\s:|-]+\|?\s*$/.test(lines[i + 1]) && lines[i + 1].includes("-")) {
      flushPara();
      const start = starts[i];
      const cells = (l) => l.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());
      const head = cells(lines[i]);
      i += 2;
      let rows = "";
      while (i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i])) {
        rows += "<tr>" + cells(lines[i]).map((c) => `<td>${inline(c)}</td>`).join("") + "</tr>";
        i++;
      }
      html += `<table data-off="${off(start)}"><thead><tr>${head.map((c) => `<th>${inline(c)}</th>`).join("")}</tr></thead><tbody>${rows}</tbody></table>`;
      continue;
    }
    const li = t.match(/^([-*+]|\d+[.)])\s+(.*)$/);
    if (li) {
      flushPara();
      const ordered = /\d/.test(li[1]);
      const start = starts[i];
      let items = "";
      while (i < lines.length) {
        const mm = lines[i].trim().match(/^([-*+]|\d+[.)])\s+(.*)$/);
        if (!mm || /\d/.test(mm[1]) !== ordered) break;
        let content = mm[2].replace(/^\[ \]\s*/, "☐ ").replace(/^\[[xX]\]\s*/, "☑ ");
        items += `<li data-off="${off(starts[i])}">${inline(content)}</li>`;
        i++;
      }
      html += ordered ? `<ol data-off="${off(start)}">${items}</ol>` : `<ul data-off="${off(start)}">${items}</ul>`;
      continue;
    }
    if (!para.length) paraStart = starts[i];
    para.push(t);
    i++;
  }
  flushPara();
  return html;
}

// Plain text to HTML paragraphs, keeping rune offsets via data-off (UTF-16 index).
export function renderText(src, baseOffset = 0) {
  const lines = src.split("\n");
  let pos = 0;
  let html = "";
  for (const l of lines) {
    const t = l.replace(/\s+$/, "");
    if (t.trim() === "") {
      // skip empty lines; paragraph spacing comes from CSS
    } else {
      html += `<p data-off="${baseOffset + pos}">${esc(t.replace(/^[\u3000\s]+/, (m) => "\u3000".repeat(Math.min(2, m.length)) ))}</p>`;
    }
    pos += l.length + 1;
  }
  return html;
}
