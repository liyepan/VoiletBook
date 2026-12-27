package booktext

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

func titles(chs []Chapter) []string {
	var out []string
	for _, c := range chs {
		out = append(out, strings.Repeat("-", c.Level)+c.Title)
	}
	return out
}

func TestParseTXTChineseChapters(t *testing.T) {
	text := `书名：测试小说
作者：某人

序章 开端

　　这是序章的内容，提到第一章并不是标题。

第一卷 风起

第一章 少年

　　正文内容。他说第三章的事情。

第二章 出发

　　内容。

正文 第三章 归来

【第四章】决战

第12章 数字章节

第一回 回目

第一节 小节

尾声

番外一 后来
`
	chs, ok := ParseTXTChapters(text)
	if !ok {
		t.Fatalf("expected chapters, got fallback %v", titles(chs))
	}
	got := titles(chs)
	want := []string{"开始", "序章 开端", "第一卷 风起", "-第一章 少年", "-第二章 出发", "-正文 第三章 归来", "-【第四章】决战", "-第12章 数字章节", "-第一回 回目", "-第一节 小节", "尾声", "番外一 后来"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("chapters = %v\nwant %v", got, want)
	}
	run := []rune(text)
	for _, c := range chs {
		if c.Title == "开始" {
			continue
		}
		if !strings.HasPrefix(string(run[c.Offset:]), c.Title) {
			t.Errorf("offset %d does not point at %q", c.Offset, c.Title)
		}
	}
}

func TestParseTXTEnglishAndNumbered(t *testing.T) {
	en := "Prologue text\n\nChapter 1 The Beginning\n\nText.\n\nChapter 2: Next\n\nMore.\n\nPART II\n\nChapter 3\n"
	chs, ok := ParseTXTChapters(en)
	if !ok || len(chs) < 4 {
		t.Fatalf("english chapters: ok=%v %v", ok, titles(chs))
	}

	num := "前言\n\n1. 缘起\n\n这是正文，1. 不是标题因为它在段落中。\n继续。\n\n2. 相遇\n\n正文。\n\n3、离别\n\n正文。\n\n4. 重逢\n\n正文。\n"
	chs, ok = ParseTXTChapters(num)
	if !ok {
		t.Fatalf("numbered chapters not detected: %v", titles(chs))
	}
	if len(chs) != 5 || chs[0].Title != "开始" {
		t.Fatalf("numbered chapters = %v, want 开始 + 4", titles(chs))
	}

	cn := "一、春\n\n正文。\n\n二、夏\n\n正文。\n\n三、秋\n\n正文。\n\n四、冬\n\n正文。\n"
	chs, ok = ParseTXTChapters(cn)
	if !ok || len(chs) != 4 {
		t.Fatalf("chinese numbered = ok %v %v", ok, titles(chs))
	}
}

func TestParseTXTAvoidsFalsePositivesAndFallback(t *testing.T) {
	body := strings.Repeat("他翻开书，读到第三章的时候笑了。这不是标题。\n", 50)
	chs, ok := ParseTXTChapters(body)
	if ok {
		t.Fatalf("body text detected as chapters: %v", titles(chs))
	}
	if len(chs) != 1 || chs[0].Title != "全文" {
		t.Fatalf("short fallback = %v", titles(chs))
	}
	long := strings.Repeat("这是一段没有任何章节标题的文字，用来测试回退分段。\n", 3000)
	chs, ok = ParseTXTChapters(long)
	if ok || len(chs) < 3 {
		t.Fatalf("long fallback = ok %v, %d sections", ok, len(chs))
	}
	// Numbered list that is not consistent should not become a TOC.
	inconsistent := "\n7. 苹果\n\n正文\n\n3. 香蕉\n\n正文\n\n9. 梨\n\n正文\n\n2. 桃\n\n正文\n"
	if _, ok := ParseTXTChapters(inconsistent); ok {
		t.Fatalf("inconsistent numbering detected as chapters")
	}
}

func TestMarkdownHeadingsIgnoreCode(t *testing.T) {
	md := "# 标题一\n\ntext\n\n```\n# not a heading\n```\n\n## 二级\n\n~~~\n## also not\n~~~\n\nSetext\n======\n\n### 三级\n"
	chs := ParseMarkdownHeadings(md)
	got := strings.Join(titles(chs), "|")
	want := "标题一|-二级|Setext|--三级"
	if got != want {
		t.Fatalf("md headings = %q, want %q", got, want)
	}
	run := []rune(md)
	if !strings.HasPrefix(string(run[chs[1].Offset:]), "## 二级") {
		t.Fatalf("offset mismatch")
	}
}

func TestDecodeEncodings(t *testing.T) {
	src := "第一章 测试\n中文内容，编码检测。\nHello world\n"
	gbk, _, err := transform.Bytes(simplifiedchinese.GB18030.NewEncoder(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	big5src := "第一章 測試\n中文內容，編碼檢測。繁體小說。\n"
	b5, _, err := transform.Bytes(traditionalchinese.Big5.NewEncoder(), []byte(big5src))
	if err != nil {
		t.Fatal(err)
	}
	var u16le, u16be []byte
	u16le = append(u16le, 0xFF, 0xFE)
	u16be = append(u16be, 0xFE, 0xFF)
	for _, r := range src {
		u16le = append(u16le, byte(r), byte(r>>8))
		u16be = append(u16be, byte(r>>8), byte(r))
	}
	cases := []struct {
		name string
		raw  []byte
		want string
		enc  string
	}{
		{"utf8", []byte(src), src, "UTF-8"},
		{"utf8bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte(src)...), src, "UTF-8"},
		{"gbk", gbk, src, "GB18030"},
		{"big5", b5, big5src, "Big5"},
		{"utf16le", u16le, src, "UTF-16LE"},
		{"utf16be", u16be, src, "UTF-16BE"},
	}
	for _, c := range cases {
		got, enc := Decode(c.raw)
		if got != c.want || enc != c.enc {
			t.Errorf("%s: enc=%s match=%v", c.name, enc, got == c.want)
		}
	}
}
