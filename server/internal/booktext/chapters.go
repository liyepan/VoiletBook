package booktext

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Chapter is a TOC entry. Offset is a rune offset into the decoded text.
type Chapter struct {
	Title  string `json:"title"`
	Offset int    `json:"offset"`
	Level  int    `json:"level"`
}

type line struct {
	text      string // trimmed
	start     int    // rune offset of line start
	prevBlank bool
}

func splitLines(text string) []line {
	var out []line
	off := 0
	prevBlank := true
	for _, raw := range strings.SplitAfter(text, "\n") {
		if raw == "" {
			continue
		}
		trimmed := strings.TrimSpace(strings.TrimRight(raw, "\r\n"))
		out = append(out, line{text: trimmed, start: off, prevBlank: prevBlank})
		prevBlank = trimmed == ""
		off += utf8.RuneCountInString(raw)
	}
	return out
}

const numChars = `0-9０-９零〇一二两兩三四五六七八九十百千万萬`

var (
	reDiUnit    = regexp.MustCompile(`^(?:正文\s*)?[【\[\(（]?\s*第\s*[` + numChars + `]+\s*([章回卷节節部集篇幕])\s*[】\]\)）]?(.*)$`)
	reSpecial   = regexp.MustCompile(`^[【\[\(（]?\s*(序章|序言|序幕|序|楔子|引子|前言|引言|自序|代序|尾声|尾聲|后记|後記|后序|跋|终章|終章|大结局|结语|結語|番外(?:篇)?[` + numChars + `]*|附录|附錄|上卷|中卷|下卷|上部|中部|下部)(?:\s*[】\]\)）])?(?:$|[\s:：、.．\-—]+.*$)`)
	reEnglish   = regexp.MustCompile(`(?i)^(chapter|part|book|volume|section)\s+([0-9]+|[ivxlcdm]+|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|twenty)\b(.*)$`)
	reArabic    = regexp.MustCompile(`^([0-9]{1,4})\s*[.、．]\s*(\S.*)$`)
	reArabicSp  = regexp.MustCompile(`^([0-9]{1,4})\s+(\S.*)$`)
	reChineseN  = regexp.MustCompile(`^([一二三四五六七八九十百]{1,5})\s*[、.．]\s*(\S.*)$`)
	reVolume    = regexp.MustCompile(`^(?:正文\s*)?[【\[\(（]?\s*第\s*[` + numChars + `]+\s*[卷部集篇]|^[上中下][卷部]$`)
	reSentEnd   = regexp.MustCompile(`[。！？!?，,；;…”」』]$`)
	reBracketed = regexp.MustCompile(`^[【\[（(]`)
)

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func looksLikeHeading(s string, maxLen int) bool {
	if s == "" || runeLen(s) > maxLen {
		return false
	}
	// Headings rarely end with sentence punctuation; body sentences do.
	if reSentEnd.MatchString(s) && !reBracketed.MatchString(s) {
		return false
	}
	return true
}

func startsWithDigit(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func cnToInt(s string) int {
	digits := map[rune]int{'一': 1, '二': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	total, cur := 0, 0
	for _, r := range s {
		switch r {
		case '十':
			if cur == 0 {
				cur = 1
			}
			total += cur * 10
			cur = 0
		case '百':
			if cur == 0 {
				cur = 1
			}
			total += cur * 100
			cur = 0
		default:
			cur = digits[r]
		}
	}
	return total + cur
}

type cand struct {
	ch  Chapter
	num int
}

// consistentSeq keeps numbered headings that increase, allowing restarts
// (e.g. numbering restarting at 1 in a new volume). It rejects lists whose
// numbers do not mostly increase.
func consistentSeq(cs []cand) []cand {
	if len(cs) < 3 {
		return nil
	}
	good := 0
	for i := 1; i < len(cs); i++ {
		if cs[i].num == cs[i-1].num+1 || cs[i].num <= 1 {
			good++
		}
	}
	if good*10 < (len(cs)-1)*7 {
		return nil
	}
	return cs
}

// ParseTXTChapters detects chapter headings in a plain-text novel.
// The boolean reports whether real chapters were detected; otherwise the
// returned entries are fixed-length fallback sections.
func ParseTXTChapters(text string) ([]Chapter, bool) {
	lines := splitLines(text)
	total := utf8.RuneCountInString(text)

	var primary []Chapter
	var arabic, chinese []cand
	diCount := 0
	for _, ln := range lines {
		s := ln.text
		if s == "" {
			continue
		}
		if m := reDiUnit.FindStringSubmatch(s); m != nil && looksLikeHeading(s, 40) {
			level := 0
			if m[1] == "节" || m[1] == "節" {
				level = 1
			}
			primary = append(primary, Chapter{Title: s, Offset: ln.start, Level: level})
			diCount++
			continue
		}
		if reSpecial.MatchString(s) && looksLikeHeading(s, 30) && (ln.prevBlank || runeLen(s) <= 12) {
			primary = append(primary, Chapter{Title: s, Offset: ln.start, Level: 0})
			continue
		}
		if m := reEnglish.FindStringSubmatch(s); m != nil && looksLikeHeading(s, 60) {
			level := 1
			if k := strings.ToLower(m[1]); k == "part" || k == "book" || k == "volume" {
				level = 0
			}
			primary = append(primary, Chapter{Title: s, Offset: ln.start, Level: level})
			diCount++
			continue
		}
		if !ln.prevBlank {
			continue
		}
		if m := reArabic.FindStringSubmatch(s); m != nil && looksLikeHeading(s, 30) {
			arabic = append(arabic, cand{Chapter{Title: s, Offset: ln.start, Level: 1}, atoi(m[1])})
			continue
		}
		if m := reArabicSp.FindStringSubmatch(s); m != nil && looksLikeHeading(s, 30) && !startsWithDigit(m[2]) {
			arabic = append(arabic, cand{Chapter{Title: s, Offset: ln.start, Level: 1}, atoi(m[1])})
			continue
		}
		if m := reChineseN.FindStringSubmatch(s); m != nil && looksLikeHeading(s, 30) {
			chinese = append(chinese, cand{Chapter{Title: s, Offset: ln.start, Level: 1}, cnToInt(m[1])})
			continue
		}
	}

	var chapters []Chapter
	switch {
	case diCount >= 2 || (diCount >= 1 && len(primary) >= 2):
		hasVol := false
		for _, c := range primary {
			if reVolume.MatchString(c.Title) {
				hasVol = true
			}
		}
		for _, c := range primary {
			if reVolume.MatchString(c.Title) {
				c.Level = 0
			} else if hasVol && c.Level == 0 && !reSpecial.MatchString(c.Title) {
				c.Level = 1
			}
			chapters = append(chapters, c)
		}
	case len(consistentSeq(arabic)) >= 3:
		for _, c := range arabic {
			chapters = append(chapters, c.ch)
		}
	case len(consistentSeq(chinese)) >= 3:
		for _, c := range chinese {
			chapters = append(chapters, c.ch)
		}
	}

	if len(chapters) >= 2 {
		if chapters[0].Offset > 0 {
			run := []rune(text)
			if strings.TrimSpace(string(run[:chapters[0].Offset])) != "" {
				chapters = append([]Chapter{{Title: "开始", Offset: 0, Level: 0}}, chapters...)
			}
		}
		return chapters, true
	}
	return fallbackSections(text, lines, total), false
}

// fallbackSections splits text into sections of roughly sectionSize runes,
// breaking at line boundaries.
func fallbackSections(text string, lines []line, total int) []Chapter {
	const sectionSize = 6000
	if total <= sectionSize*3/2 {
		return []Chapter{{Title: "全文", Offset: 0, Level: 0}}
	}
	var out []Chapter
	next := 0
	for _, ln := range lines {
		if ln.start >= next {
			out = append(out, Chapter{Title: "第 " + strconv.Itoa(len(out)+1) + " 部分", Offset: ln.start, Level: 0})
			next = ln.start + sectionSize
		}
	}
	if len(out) == 0 {
		out = append(out, Chapter{Title: "全文", Offset: 0, Level: 0})
	}
	return out
}

// ParseMarkdownHeadings extracts ATX and Setext headings outside code blocks.
func ParseMarkdownHeadings(text string) []Chapter {
	lines := splitLines(text)
	rawLines := strings.Split(text, "\n")
	var out []Chapter
	inFence := false
	fenceMark := ""
	reATX := regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	for i, ln := range lines {
		s := ln.text
		if strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
			mark := s[:3]
			if !inFence {
				inFence, fenceMark = true, mark
			} else if mark == fenceMark {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		if m := reATX.FindStringSubmatch(s); m != nil && m[2] != "" {
			out = append(out, Chapter{Title: m[2], Offset: ln.start, Level: len(m[1]) - 1})
			continue
		}
		if i+1 < len(rawLines) && s != "" && !strings.HasPrefix(s, ">") {
			next := strings.TrimSpace(rawLines[i+1])
			if len(next) >= 2 && (strings.Trim(next, "=") == "" || strings.Trim(next, "-") == "") {
				level := 0
				if next[0] == '-' {
					level = 1
				}
				out = append(out, Chapter{Title: s, Offset: ln.start, Level: level})
			}
		}
	}
	_ = rawLines
	return out
}
