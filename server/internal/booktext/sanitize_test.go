package booktext

import (
	"strings"
	"testing"
)

func TestSanitizeChapterAllowlist(t *testing.T) {
	in := []byte(`<html><head><meta http-equiv="refresh" content="0;url=https://evil"><style>p{}</style></head><body>
<p onclick="alert(1)">正文</p>
<img/src=x onerror=alert(1)>
<img src="pic.png">
<a href=javascript:alert(2)>bad</a>
<a href="java&#9;script:alert(3)">bad2</a>
<a href="ch2.xhtml#a">good</a>
<form action="https://evil"><input name="x"></form>
<script>alert(4)</script>
<iframe src="https://evil"></iframe>
<p style="background:url(https://evil/x)">s</p>
<svg><image xlink:href="pic2.png"/></svg>
</body></html>`)
	out := SanitizeChapter(in, "OEBPS/ch1.xhtml", func(p string) string { return "/res/" + p })
	for _, bad := range []string{"onclick", "onerror", "javascript", "alert", "<form", "<input", "<script", "iframe", "refresh", "url("} {
		if strings.Contains(strings.ToLower(out), bad) {
			t.Errorf("sanitized output still contains %q: %s", bad, out)
		}
	}
	for _, good := range []string{"正文", `src="/res/OEBPS/x"`, `src="/res/OEBPS/pic.png"`, `href="ch2.xhtml#a"`, `href="/res/OEBPS/pic2.png"`} {
		if !strings.Contains(out, good) {
			t.Errorf("sanitized output lost %q: %s", good, out)
		}
	}
}

func TestSanitizeSVG(t *testing.T) {
	out := string(SanitizeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(2)</script><foreignObject><body>x</body></foreignObject><image href="https://evil/x.png"/><rect width="10" height="10"/></svg>`)))
	for _, bad := range []string{"onload", "script", "foreignobject", "evil"} {
		if strings.Contains(strings.ToLower(out), bad) {
			t.Errorf("svg still contains %q: %s", bad, out)
		}
	}
	if !strings.Contains(out, "<rect") {
		t.Errorf("svg lost rect: %s", out)
	}
}

func TestSanitizeKeepsSVGViewBoxCaseInsensitive(t *testing.T) {
	inputs := []string{
		`<html><body><svg height="100%" width="100%" viewBox="0 0 800 1200" preserveAspectRatio="xMidYMid meet"><image width="800" height="1200" href="cover.png"/></svg></body></html>`,
		`<html><body><svg height="100%" width="100%" VIEWBOX="0 0 800 1200" PRESERVEASPECTRATIO="xMidYMid meet"><image width="800" height="1200" href="cover.png"/></svg></body></html>`,
		`<html><body><svg height="100%" width="100%" viewbox="0 0 800 1200" preserveaspectratio="xMidYMid meet"><image width="800" height="1200" href="cover.png"/></svg></body></html>`,
	}
	for _, in := range inputs {
		out := SanitizeChapter([]byte(in), "OEBPS/cover.xhtml", func(p string) string { return "/res/" + p })
		low := strings.ToLower(out)
		if !strings.Contains(low, `viewbox="0 0 800 1200"`) {
			t.Errorf("viewBox lost: %s", out)
		}
		if !strings.Contains(low, `preserveaspectratio="xmidymid meet"`) {
			t.Errorf("preserveAspectRatio lost: %s", out)
		}
	}
}
