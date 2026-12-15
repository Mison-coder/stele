package store

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Doc 是主题文件的解析结果。
type Doc struct {
	Name           string
	Description    string
	Type           string
	Body           string
	HasFrontmatter bool
}

// ParseDoc 解析主题文件内容。容忍无 frontmatter、多余字段、CRLF。
func ParseDoc(fileName, content string) Doc {
	content = strings.TrimPrefix(content, "\ufeff")
	d := Doc{}
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && strings.TrimRight(lines[0], "\r") == "---" {
		if end := closingFrontmatter(lines); end > 0 {
			for _, raw := range lines[1:end] {
				key, value, ok := strings.Cut(strings.TrimRight(raw, "\r"), ":")
				if !ok {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(key)) {
				case "name":
					d.Name = strings.TrimSpace(value)
				case "description":
					d.Description = strings.TrimSpace(value)
				case "type":
					d.Type = strings.TrimSpace(value)
				}
			}
			d.HasFrontmatter = true
			d.Body = trimBody(strings.Join(lines[end+1:], "\n"))
		}
	}
	if !d.HasFrontmatter {
		d.Body = trimBody(content)
	}
	if d.Name == "" {
		d.Name = strings.TrimSuffix(filepath.Base(fileName), ".md")
	}
	if d.Description == "" {
		d.Description = TruncateRunes(firstLine(d.Body), DescriptionLimit)
	}
	return d
}

// RenderDoc 生成固定字段顺序的完整文件内容。
func RenderDoc(d Doc) string {
	body := trimBody(d.Body)
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", singleLine(d.Name))
	fmt.Fprintf(&b, "description: %s\n", singleLine(d.Description))
	fmt.Fprintf(&b, "type: %s\n", singleLine(d.Type))
	b.WriteString("---\n\n")
	b.WriteString(body)
	if body != "" {
		b.WriteString("\n")
	}
	return b.String()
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
	s = strings.Trim(s, "\n")
	return s
}

func firstLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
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
