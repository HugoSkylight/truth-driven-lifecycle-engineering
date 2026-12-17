# Show Me Your Work（仓外可审计决策轨迹）

为长周期、自主循环、多阶段或用户离开后回来验收的任务维护唯一一份可逐行核查的 TSV 决策日志。

严守本仓库零过程手稿铁律，日志一律放在仓库外的 `/tmp/<slug>-decisions.tsv`，严禁写入或提交进 Git 工作树。其他工作流与 playbook 统一复用本卡片格式，不另起炉灶。

## 六列格式

首行表头固定为 `ts\tphase\tdecision\twhy\tevidence\tresult`，单元格内禁含制表符或换行，以 `=`、`+`、`-`、`@`、`"` 开头的文本前置单引号防公式注入，行文遵守 [unslop (writing)](../../unslop/references/writing.md)：

- **`ts`。** ISO8601 时间戳。
- **`phase`。** 当前阶段名或工作流分支名。
- **`decision`。** 单行写清本次选定或执行的动作。
- **`why`。** 用大白话写明原因；受工程原则驱动时直写具体取舍，不堆术语标签。
- **`evidence`。** 可解析证据指针（commit SHA、MR 编号、`file:line` 或 `/tmp` 产物路径），绝不写段落散文。
- **`result`。** 谓词或验证结果（如 `tests green`、`reverted`、`INCONCLUSIVE`、`open`）。

## 记账与复核纪律

1. **只记分叉与检查点，只增不改。** 在敲定方案分叉、完成单元验真、触发回退或转向、暴露阻塞、修补门禁时随步追加一行；循环任务每轮迭代记一行，跳过琐碎动作。日志严格只追加不删改，前序判断有误时追加新行覆盖旧行，优先用确定性脚本生成证据（[encode-lessons-in-structure](../../engineering-principles/principles/encode-lessons-in-structure.md)）。
2. **跨会话续接打 `start` 边界。** 单次代理会话算一次 run；接手已有日志或穿插其他代理写入后首次落笔，先写 `phase` 为 `start` 的边界行，写明此前非本轮产出的时间段并在 `evidence` 填入当前代理标识，`start` 不作他用。
3. **对照会话真实轨迹自审。** 交付前将本轮 `start` 区间内的每行与真实工具调用逐一核对，确认动作真实、证据指针可解析且支撑结论，补齐漏记的关键转向，失实记录用新行如实更正。
4. **异族模型独立扫雷。** 结束前按 [能力适配](../references/capabilities.md) 派发异于执行模型家族的子代理审阅 `/tmp/<slug>-decisions.tsv` 与会话摘要，排查弱证据决策、无实证通过宣称、范围蔓延与掩盖症状动作；最终回复末尾首行写 `reviewed by <model>` 并列出风险行号（无风险亦保留模型名并写 `No flags`）。
