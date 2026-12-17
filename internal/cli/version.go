package cli

import (
	"fmt"
	"strings"

	"stele/internal/version"
)

// runVersion 打印版本与构建身份。
// 单行形式给脚本用；--verbose 给需要排查「我装的是哪一版」的人用。
func (c *ctx) runVersion(argv []string) int {
	p, err := parseFlags(flagSpec{"verbose": false, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) > 0 {
		return c.usage("version 不接受位置参数（收到了 %q）", strings.Join(p.pos, " "))
	}
	info := version.Get()
	if p.boolean("json") {
		return c.writeJSON(info)
	}
	if p.boolean("verbose") {
		fmt.Fprint(c.out, info.Detail())
		return 0
	}
	fmt.Fprintln(c.out, info.String())
	return 0
}
