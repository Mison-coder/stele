# Changelog

## [Unreleased]

### Added
- `tests/docker/`：Linux 容器验收（`run.sh` 只读挂载仓库，镜像只含工具链）。
  覆盖 `verify.sh` + `acceptance.sh` + 6 项 Linux 专项（大小写 ID 碰撞、并发 add、
  同标题竞争、软链、权限、孤儿目录）。
- 脚本跨平台：哈希命令自动选 `sha256sum` / `shasum -a 256`。

## [0.3.0] - 2026-12-16

### Added
- `stele sync`：把 global 记忆同步到私有 git 仓库；提交前对全部文件做密钥扫描，
  命中即整体拒绝（`--push` 才推送，永不 force）。
- `tests/acceptance.sh`：隔离安装验收，在临时 HOME 里跑完整安装并验证
  omp 真实系统提示、规则段注入位置与卸载逐字节还原。

## [0.2.1] - 2026-12-16

### Changed
- 作用域进入 id（`project/<id>`、`global/<id>`）；跨作用域同名即歧义，
  读不再静默选一条，写必须显式指定，etag 归属错误会被单独诊断。
- 写操作在唯一作用域时自动定位，不需要 `--scope`。
- `add` 缺 `--when` 报错，`--no-when` 显式省略；`when` 降级跳过结构性行。
- `doctor` 判 `StoredWhen`；新增 `id_collision` / `cross_scope_dup` /
  `orphan_project` / `unfinished_rename`；发现问题文本模式 exit 1。
- 改标题走点文件暂存，消除新旧并存的读取窗口。
- 别名键（name/desc）写回保留原键名；frontmatter 值按 YAML 规则转义。
- 规则段 925 → 777 字节；明确禁止直接编辑记忆文件。

### Fixed
- 正文以 `---` 分隔线开头的手写文件被吃成 frontmatter（内容对读取不可见）。
- 跨作用域同名且内容相同时 etag 相同，写操作会零报错改错对象。
- `doctor` 在密钥命中文件上回显原文（含 when 降级值预览）。
- find 同分时 project 不优先；非 git 目录读操作静默降级为 global。

## [0.2.0] - 2026-12-16

### Changed
- 去掉 `MEMORY.md` 索引：目录里任何 `*.md` 就是一条记忆，`ls` 现场渲染。
- 存储格式改为 `title` + `when` 两个字段，均可省略并降级；未知键保留。
- `write` 拆成 `add` / `edit`；`ls` 打印的 id 可直接用于 `cat`/`edit`/`rm`。
- `doctor` 改为只读体检；repo-id 改为 10 位 hash，不再追求与 SMem 兼容。

### Added
- 17 类凭证规则；`verify.sh` 八步验收；`tests/` 隔离安装验收。

## [0.1.0] - 2026-12-15

### Added
- 首个版本：`mem` 命名，CLI + SKILL.md + 全局规则段三件套，
  无索引纯 Markdown 存储（当时仍带索引）、五 harness 投递设计。
