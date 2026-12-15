package store

import (
	"path/filepath"
	"strings"
)

// WhenLimit 是 when 降级读取时的截断长度（字符数）。
const WhenLimit = 120

// Doc 是一份记忆文件的解析结果。
//
// Title / When 是「生效值」，已经包含降级（frontmatter → 标题行 → 文件名 /
// 首个非空非标题行）。StoredTitle / StoredWhen 是 frontmatter 里实际写着的值，
// 更新时用它做继承，避免把降级出来的值固化成 frontmatter。
// fm 保存 frontmatter 原始行的顺序，人写的自定义键在改写时原样保留。
type Doc struct {
	Title          string
	When           string
	Body           string
	HasFrontmatter bool
	StoredTitle    string
	StoredWhen     string
	fm             []fmLine
}

// fmLine 是 frontmatter 里的一行。canon 非空表示这是工具认识的键
// （title 或 when 的各种别名），其余键只保留原文。
type fmLine struct {
	raw   string
	canon string
	value string
}

// ParseDoc 解析记忆文件内容。容忍无 frontmatter、多余字段、CRLF。
func ParseDoc(fileName, content string) Doc {
	content = strings.TrimPrefix(content, "\ufeff")
	d := Doc{}
	body := content
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && strings.TrimRight(lines[0], "\r") == "---" {
		if end := closingFrontmatter(lines); end > 0 {
			d.fm = parseFrontmatterLines(lines[1:end])
			d.HasFrontmatter = true
			body = strings.Join(lines[end+1:], "\n")
			for _, l := range d.fm {
				switch l.canon {
				case "title":
					if d.StoredTitle == "" {
						d.StoredTitle = l.value
					}
				case "when":
					if d.StoredWhen == "" {
						d.StoredWhen = l.value
					}
				}
			}
		}
	}

	d.Body = trimBody(body)
	d.Title = d.StoredTitle
	if d.Title == "" {
		d.Title = headingText(d.Body)
	}
	if d.Title == "" {
		d.Title = strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	}

	d.When = d.StoredWhen
	if d.When == "" {
		d.When = TruncateRunes(firstMeaningfulLine(d.Body), WhenLimit)
	}
	return d
}

// FrontmatterLines 返回 frontmatter 的原始行（不含 --- 分隔行），供体检与测试使用。
func (d Doc) FrontmatterLines() []string {
	out := make([]string, 0, len(d.fm))
	for _, l := range d.fm {
		out = append(out, l.raw)
	}
	return out
}

// RenderDoc 生成文件内容：frontmatter 保留原有行序，title/when 就地更新，
// 缺失时补在开头。
func RenderDoc(d Doc) string {
	body := trimBody(d.Body)
	var b strings.Builder
	if fm := renderFrontmatter(d.fm, d.Title, d.When); fm != "" {
		b.WriteString("---\n")
		b.WriteString(fm)
		b.WriteString("---\n\n")
	}
	b.WriteString(body)
	if body != "" {
		b.WriteString("\n")
	}
	return b.String()
}

func renderFrontmatter(fm []fmLine, title, when string) string {
	lines := make([]string, 0, len(fm)+2)
	titleAt, whenAt := -1, -1
	for _, l := range fm {
		switch l.canon {
		case "title":
			if title == "" || titleAt >= 0 {
				continue
			}
			titleAt = len(lines)
			lines = append(lines, keyValue("title", title))
		case "when":
			if when == "" || whenAt >= 0 {
				continue
			}
			whenAt = len(lines)
			lines = append(lines, keyValue("when", when))
		default:
			lines = append(lines, l.raw)
		}
	}
	if title != "" && titleAt < 0 {
		lines = append([]string{keyValue("title", title)}, lines...)
		titleAt = 0
		if whenAt >= 0 {
			whenAt++
		}
	}
	if when != "" && whenAt < 0 {
		at := 0
		if titleAt >= 0 {
			at = titleAt + 1
		}
		lines = append(lines, "")
		copy(lines[at+1:], lines[at:])
		lines[at] = keyValue("when", when)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func keyValue(key, value string) string {
	return key + ": " + singleLine(value)
}

func parseFrontmatterLines(raw []string) []fmLine {
	out := make([]fmLine, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimRight(line, "\r")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			out = append(out, fmLine{raw: line})
			continue
		}
		canon := canonicalKey(key)
		if canon == "" {
			out = append(out, fmLine{raw: line})
			continue
		}
		out = append(out, fmLine{raw: line, canon: canon, value: unquote(strings.TrimSpace(value))})
	}
	return out
}

// canonicalKey 把工具认识的键（含历史别名）归一到 title / when。
// 不认识的键返回空，读写都原样保留。
func canonicalKey(key string) string {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" || strings.ContainsAny(k, " \t") {
		return ""
	}
	switch k {
	case "title", "name":
		return "title"
	case "when", "desc", "description":
		return "when"
	}
	return ""
}

func unquote(v string) string {
	if len(v) < 2 {
		return v
	}
	if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
		return strings.TrimSpace(v[1 : len(v)-1])
	}
	return v
}

func closingFrontmatter(lines []string) int {
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(strings.TrimRight(lines[i], "\r")) == "---" {
			return i
		}
	}
	return -1
}

func trimBody(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Trim(s, "\n")
}

// HeadingText 取正文里第一个 Markdown 标题的文本；没有标题行时返回空串。
func HeadingText(body string) string { return headingText(body) }

// headingText 取正文里第一个 Markdown 标题的文本。
func headingText(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#") {
			continue
		}
		if text := strings.TrimSpace(strings.TrimLeft(line, "#")); text != "" {
			return text
		}
	}
	return ""
}

// firstMeaningfulLine 取正文里第一个非空、非标题行。
func firstMeaningfulLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return line
	}
	return ""
}

func singleLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// TruncateRunes 按字符截断，不切坏多字节字符。
func TruncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
