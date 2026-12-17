// Package rules 负责把 stele 的规则段写进 Agent 的共享主档。
//
// 这段逻辑原来在 install.sh 里用 python3 实现，等于给安装链加了一个宿主依赖。
// 现在它在这里：规则块随二进制内嵌，安装只依赖 stele 自己。
//
// 三条不变量：
//
//  1. 幂等：装两次结果一样，不会出现两段规则。
//  2. 可逆：卸载后主档逐字节回到安装前的样子。
//  3. 不越界：只动主档里带标记的那一段，其余内容一个字节都不碰。
package rules

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StartMarker 与 EndMarker 标出规则段边界。
const (
	StartMarker = "<!-- stele:start -->"
	EndMarker   = "<!-- stele:end -->"
)

//go:embed AGENTS.md.block
var defaultBlock string

// DefaultBlock 返回内嵌的规则段内容（不含尾部换行）。
func DefaultBlock() string {
	return strings.TrimRight(defaultBlock, "\n")
}

// ErrBadBlock 表示规则块自身缺少标记——宁可不写，也不要写出无法再识别的段。
var ErrBadBlock = errors.New("规则块缺少边界标记")

// Action 是这次操作实际做了什么。
type Action string

const (
	ActionInserted Action = "inserted" // 首次插入
	ActionReplaced Action = "replaced" // 已有段，被整体替换
	ActionRemoved  Action = "removed"  // 移除了段
	ActionAbsent   Action = "absent"   // 目标状态已满足，无需改动
)

// Result 是一次规则段操作的结果。
type Result struct {
	Path    string `json:"path"`
	Action  Action `json:"action"`
	Changed bool   `json:"changed"`
	Backup  string `json:"backup,omitempty"`
	Offset  int    `json:"offset"`
	Message string `json:"message"`
}

// Patch 计算主档的新内容。remove=true 表示移除规则段。
//
// 纯函数，不碰磁盘——这样往返性和边界情况都能直接测。文件级操作见 Apply。
func Patch(text, block string, remove bool) (out string, action Action, changed bool, err error) {
	block = strings.TrimRight(block, "\n")
	if !remove && (!strings.Contains(block, StartMarker) || !strings.Contains(block, EndMarker)) {
		return "", "", false, fmt.Errorf("%w: %s / %s", ErrBadBlock, StartMarker, EndMarker)
	}

	hasStart := strings.Contains(text, StartMarker)
	hasEnd := strings.Contains(text, EndMarker)

	switch {
	case hasStart && hasEnd:
		head, rest := splitOnce(text, StartMarker)
		_, tail := splitOnce(rest, EndMarker)
		if remove {
			newText := strings.TrimRight(head, "\n")
			if strings.TrimSpace(head) != "" {
				newText += "\n\n"
			}
			newText += strings.TrimLeft(tail, "\n")
			if newText == text {
				return text, ActionAbsent, false, nil
			}
			return newText, ActionRemoved, true, nil
		}
		newText := head + block + tail
		if newText == text {
			return text, ActionAbsent, false, nil
		}
		return newText, ActionReplaced, true, nil

	case hasStart != hasEnd:
		// 只有一个标记：主档被改坏或被人手删了一半。继续写只会更糟，直接停下。
		only := StartMarker
		if !hasStart {
			only = EndMarker
		}
		return "", "", false, fmt.Errorf("主档里的规则段标记不完整（只有 %s），请手工检查后重试", only)

	case remove:
		return text, ActionAbsent, false, nil

	default:
		// 首次插入：放在第一个二级标题之前。部分 harness 只读文档开头若干字节，
		// 插在前部才能保证规则真的进得了上下文。
		lines := strings.Split(text, "\n")
		insertAt := len(lines)
		for i, line := range lines {
			if i > 0 && strings.HasPrefix(line, "## ") {
				insertAt = i
				break
			}
		}
		head := strings.TrimRight(strings.Join(lines[:insertAt], "\n"), "\n")
		tail := strings.TrimLeft(strings.Join(lines[insertAt:], "\n"), "\n")
		if head == "" {
			return block + "\n\n" + tail, ActionInserted, true, nil
		}
		return head + "\n\n" + block + "\n\n" + tail, ActionInserted, true, nil
	}
}

// splitOnce 在第一次出现 sep 处切分，返回 sep 之前与之后的内容。
func splitOnce(s, sep string) (before, after string) {
	i := strings.Index(s, sep)
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i+len(sep):]
}

// Apply 对主档文件执行插入或移除，负责备份与写入。dryRun 时只算不写。
func Apply(path, block string, remove, dryRun bool) (Result, error) {
	res := Result{Path: path}

	// 主档可能是软链（有些 harness 把 AGENTS.md 链到同一份共享文件）。
	// 临时文件 + rename 会把软链本身替换成普通文件，所以先解析真实目标。
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	res.Path = target

	var data []byte
	if raw, err := os.ReadFile(target); err == nil {
		data = raw
	} else if !os.IsNotExist(err) {
		return res, err
	}

	newText, action, changed, err := Patch(string(data), block, remove)
	res.Action = action
	res.Changed = changed
	if err != nil {
		return res, err
	}
	res.Offset = strings.Index(newText, StartMarker)

	if action == ActionAbsent {
		res.Message = "规则段状态已符合要求，无需改动"
		return res, nil
	}
	if dryRun {
		verb := map[Action]string{ActionInserted: "插入规则段到", ActionReplaced: "替换规则段于", ActionRemoved: "移除规则段于"}[action]
		res.Message = "[dry-run] 将" + verb + " " + target
		return res, nil
	}

	// 备份只留第一次：反复重装不该覆盖掉安装前的原始版本。
	backup := target + ".bak-stele"
	if _, err := os.Stat(backup); os.IsNotExist(err) && len(data) > 0 {
		if err := writePreserving(backup, data, fileMode(target)); err != nil {
			return res, fmt.Errorf("写备份失败: %w", err)
		}
		res.Backup = backup
	}

	if err := writePreserving(target, []byte(newText), fileMode(target)); err != nil {
		return res, fmt.Errorf("写主档失败: %w", err)
	}
	res.Message = fmt.Sprintf("已更新主档 %s", target)
	return res, nil
}

// Status 报告主档里规则段的状态，用于排查「注入到底生效了没有」。
type Status struct {
	Path      string `json:"path"`
	Present   bool   `json:"present"`
	Offset    int    `json:"offset"`
	TotalSize int    `json:"total_size"`
	Corrupt   bool   `json:"corrupt"`
	Message   string `json:"message"`
}

// Inspect 读取主档并报告规则段状态，不写任何东西。
func Inspect(path string) (Status, error) {
	st := Status{Path: path, Offset: -1}
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	st.Path = target
	data, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			st.Message = "主档不存在"
			return st, nil
		}
		return st, err
	}
	text := string(data)
	st.TotalSize = len(data)
	hasStart := strings.Contains(text, StartMarker)
	hasEnd := strings.Contains(text, EndMarker)
	st.Corrupt = hasStart != hasEnd
	st.Present = hasStart && hasEnd
	st.Offset = strings.Index(text, StartMarker)
	switch {
	case st.Corrupt:
		st.Message = "规则段标记不完整，主档可能被改坏"
	case st.Present:
		st.Message = fmt.Sprintf("规则段在偏移 %d，主档共 %d 字节", st.Offset, st.TotalSize)
	default:
		st.Message = "主档里没有 stele 规则段"
	}
	return st, nil
}

func fileMode(path string) os.FileMode {
	fi, err := os.Stat(path)
	if err != nil {
		return 0o644
	}
	return fi.Mode().Perm()
}
