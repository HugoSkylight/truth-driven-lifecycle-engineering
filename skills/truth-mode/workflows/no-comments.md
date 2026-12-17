# No comments

触发场景：进入代码评审前，或被要求审查新增/修改代码中的废话注释、防御性注释与失配约束注释。

## Scope

默认取调用方指定文件，否则取相对目标分支的当前 diff（含未提交工作区改动）。不得越出范围修改无关业务代码。

## Steps

1. 仓库接入了注释门禁时先运行它（见[变更验证](../../implement/references/validation.md)），清理门禁直接拦截的散文标签、阶段播报注释和未对齐行内指令（例如带散文后缀的 `//nolint:...`）。
2. 对范围内的注释启动独立子代理审查（角色取 `knowledge` 或 `swarm`，参见 [`../references/capabilities.md`](../references/capabilities.md)），逐条分类：
   - **删除（KILL）**：重复代码字面含义的注释、阶段播报注释（如 `// Phase 1: ...`）、已删逻辑残留注释、掩盖坏命名的解释性注释。
   - **保留（HOLD）**：指向外部依赖、操作系统、硬件、协议或供应商契约的不可变事实且给出核查入口的注释。除非找到文档或源码证伪，否则保留。
   - **根因重塑（RESHAPE）**：为绕行代码、隐式前提或脆弱顺序打补丁的注释（`do not remove`、`IMPORTANT`、奇怪的抑制指令）。在删除或保留前先查源码语义与 Git/Issue 历史（参见 [`../../engineering-principles/principles/fix-root-causes.md`](../../engineering-principles/principles/fix-root-causes.md)）。
3. 对接受的轻微问题直接做最小根因修复（删死分支、改清晰命名、改调真实接口）；若需调整结构边界，先对齐调用方接口与类型边界再实施。范围外的根因不越界扩改，留作明确未决项。
4. 对原本靠文字叮嘱维持的内部约束（如“切勿改顺序”“改此处须同步改 X”），优先编码成类型、断言、单测或 CI 检查后再删注释（参见 [`../../engineering-principles/principles/encode-lessons-in-structure.md`](../../engineering-principles/principles/encode-lessons-in-structure.md)）。
5. 复跑注释门禁（已接入时）与受影响最小测试，汇报删除数、保留的 `HOLD` 注释、根因修复与结构化编码项。
