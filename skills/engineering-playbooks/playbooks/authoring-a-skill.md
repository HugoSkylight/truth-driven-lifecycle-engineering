# Authoring a skill

**你负责 skill 的声音。** 只留改变决策的文字。拿不准就删。

1. 改 `AGENTS.md` 或其它项目指令前，先取得 [interaction-gates](../../ship-workflow/references/interaction-gates.md) 的授权。
2. 宿主有 skill 写作指导时使用它并说明来源，同时遵守本仓库 [unslop (writing)](../../unslop/references/writing.md)。
3. 直接说做什么，跳过理由。只有规则不解释就会被误解时才解释。语气匹配范围。
4. 指向结构化来源（类型、README、配置）。反复出现的纠正按 [encode-lessons-in-structure](../../engineering-principles/principles/encode-lessons-in-structure.md) 写进门禁或脚本，不靠文字重复。
5. 委派给其它 skill 时写相对路径链接，不复述对方内容。不写环境特定事实（主机、核数、个人路径）。
6. 每个文件独立可读。不引入 vendored 快照，不写字符串锚点覆盖层。
7. 校验 frontmatter 含 `name` 与 `description`，每个相对链接指向的文件都存在，跨 skill 链接可解析。
8. 运行 `python3 -m unittest discover -s <tdle-skills>/truth-mode/tests -p 'test_*.py'`，在插件仓内再跑 `node --test test/tdle-contract.test.mjs`；仓库接入了文档治理门禁时一并运行（见[变更验证](../../implement/references/validation.md)）。改动 `ssotctl` Go 代码时运行 `test -z "$(gofmt -l .)" && go vet ./... && go test ./cli/internal/...`。结构性改动补测试用例，主观改动跳过。
9. 反复遇到但没有被收录的流程，提议新建 skill。
10. 已授权时走 [ship-workflow](../../ship-workflow/SKILL.md)。

**回复内容。** skill 摘要、关键设计决定、校验命令与结果。
