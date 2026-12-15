package store

import (
	"fmt"
	"strings"
)

const (
	// IndexFileName 是索引文件名。
	IndexFileName = "MEMORY.md"
	// IndexMaxLines 是索引行数上限。
	IndexMaxLines = 200
	// IndexMaxBytes 是索引字节上限。
	IndexMaxBytes = 25 * 1024
	// DescriptionLimit 是索引与降级读取里 description 的截断长度。
	DescriptionLimit = 140
)

// IndexEntry 是一行索引的可解析形态。
type IndexEntry struct {
	Name        string
	File        string
	Description string
	Raw         string
}

// encodeLinkTarget 转义 Markdown 链接目标里的圆括号，否则含 "(" 或 ")" 的
// 手写文件名会把索引行解析错位（索引自愈会来回震荡）。
func encodeLinkTarget(f string) string {
	return strings.NewReplacer("(", "%28", ")", "%29").Replace(f)
}

func decodeLinkTarget(f string) string {
	return strings.NewReplacer("%28", "(", "%29", ")").Replace(f)
}

// IndexLine 生成一行索引；description 为空时省略「 — 」段。
func IndexLine(name, file, description string) string {
	name = singleLine(name)
	description = singleLine(description)
	file = encodeLinkTarget(file)
	if description == "" {
		return fmt.Sprintf("- [%s](%s)", name, file)
	}
	return fmt.Sprintf("- [%s](%s) — %s", name, file, TruncateRunes(description, DescriptionLimit))
}

// SplitIndexLines 返回索引的有效行（不含尾部空行产生的空元素）。
func SplitIndexLines(content string) []string {
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return nil
	}
	return strings.Split(content, "\n")
}

// ParseIndexLine 抽出索引行的文件名；不是链接行则返回 false。
func ParseIndexLine(line string) (IndexEntry, bool) {
	open := strings.Index(line, "](")
	if open < 0 {
		return IndexEntry{}, false
	}
	rest := line[open+2:]
	closing := strings.Index(rest, ")")
	if closing < 0 {
		return IndexEntry{}, false
	}
	entry := IndexEntry{
		File: decodeLinkTarget(strings.TrimSpace(rest[:closing])),
		Raw:  line,
	}
	if start := strings.Index(line, "["); start >= 0 && start < open {
		entry.Name = line[start+1 : open]
	}
	if entry.File == "" {
		return IndexEntry{}, false
	}
	return entry, true
}

// UpsertIndex 替换与 file 匹配的索引行，没有则追加；其他行原样保留。
func UpsertIndex(content, name, file, description string) (string, int) {
	lines := SplitIndexLines(content)
	entry := IndexLine(name, file, description)
	kept := make([]string, 0, len(lines)+1)
	replaced := false
	for _, line := range lines {
		if existing, ok := ParseIndexLine(line); ok && existing.File == file {
			if replaced {
				continue // 同一文件的重复登记行直接丢掉
			}
			kept = append(kept, entry)
			replaced = true
			continue
		}
		kept = append(kept, line)
	}
	if !replaced {
		kept = append(kept, entry)
	}
	lines = kept
	out := strings.Join(lines, "\n")
	if out != "" {
		out += "\n"
	}
	return out, len(lines)
}

// RemoveIndexLine 删掉所有指向 file 的索引行。
func RemoveIndexLine(content, file string) (string, int) {
	lines := SplitIndexLines(content)
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if existing, ok := ParseIndexLine(line); ok && existing.File == file {
			continue
		}
		kept = append(kept, line)
	}
	out := strings.Join(kept, "\n")
	if out != "" {
		out += "\n"
	}
	return out, len(kept)
}

// IndexTargets 返回索引里登记的所有文件名。
func IndexTargets(content string) []string {
	var files []string
	for _, line := range SplitIndexLines(content) {
		if entry, ok := ParseIndexLine(line); ok {
			files = append(files, entry.File)
		}
	}
	return files
}

// IndexWarning 在索引超出行数或字节上限时返回一句警告，不截断内容。
func IndexWarning(content string) string {
	if content == "" {
		return ""
	}
	lines := len(SplitIndexLines(content))
	if lines > IndexMaxLines {
		return fmt.Sprintf("索引超过 %d 行上限（当前 %d 行），已照常写入", IndexMaxLines, lines)
	}
	if size := len(content); size > IndexMaxBytes {
		return fmt.Sprintf("索引超过 %d KB 上限（当前 %d 字节），已照常写入", IndexMaxBytes/1024, size)
	}
	return ""
}
