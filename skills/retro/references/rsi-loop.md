# Harness RSI 闭环细则（遥测、Dreaming 修剪与 Holdout 验证）

本文件承接 [`retro`](../SKILL.md) 的自进化（Recursive Self-Improvement）方法细则，确保 Harness 越用越薄、越用越准，而不是在历次复盘中堆砌过拟合补丁。

---

## 1. 遥测与用户摩擦度闭环

### 只读采集命令
复盘涉及跨 Harness 派发、跨宿主会话排查、长会话或周期体检时，先跑轻量只读索引（均不写入状态，不把全量原文灌进上下文）：

```sh
# 1. 跨宿主对等调用遥测与外部先验新鲜度（~/.config/tdle/，可用 TDLE_CONFIG_DIR 覆盖）
<ssotctl> peer stats --days 14 [--repo-only] [--dimension <dim>] --json
<ssotctl> peer priors show --json

# 2. 跨 Harness 原生会话索引（默认锁当前仓库 + 最近 7 天 + 按异常分排序）
<ssotctl> retro sessions [--days 7] [--harness claude,codex,omp,antigravity] [--extra-dir <label>=<dir>] [--all-repos] [--sort anomaly|recent] [--limit 20] --json
```

**跨宿主会话索引边界与用法**：
- **隐私与范围隔离**：默认只匹配当前仓库路径及最近 7 天，避免把其他私人项目的历史聊天拉入当前上下文；仅在用户明确要求全盘巡检时加 `--all-repos`。
- **先榜单、后定向深挖**：索引只提取路径指针与机械摩擦信号（`tool_errors`、`aborted_turns`、`max_no_edit_streak`，以及 `exploration_thrash` / `zero_edit_long_run` / `high_tool_errors` / `turn_aborted` 标签），不输出对话正文。按榜单挑出最异常的 1–2 条会话后再定向读取对应片段。
- **可扩展与诚实跳过**：通过 `--extra-dir label=/path` 支持未来任意输出 JSONL 的新宿主；对非 JSONL 存储（如 SQLite）如实写入 `skipped_sources`，不静默伪称已扫描。

关注五项实证指标：
- **`failed_runs` 与 `error_kinds`**：连续超时、命令失败或 `read_only_violation` 指向传输/沙箱/提示词配置缺陷，而非模型能力不足。
- **`first_try_passes / feedback_runs`**：带反馈样本里的一次通过率，区分“未填反馈”与“真实未一次通过”。
- **`avg_friction` 与 `high_friction_runs`**：用户摩擦度是比纯 CI 通过更早的退化信号；`avg_friction >= 0.8` 或近期连续出现 `friction = 2` 时，优先定位造成返工的指令/路由原因。
- **`priors.stale`**：外部先验超过 TTL 时标注待刷新，不阻塞复盘。
- **探索空转信号**：会话中连续 3+ 轮只读检索却未落盘锚点、或反复重读同文件却无新结论，视为 Harness 导航或任务切片缺口（对照 [`worker.md`](../../truth-mode/worker.md) 有界探索纪律）。

### User Friction 判定标尺（与 `<ssotctl> peer feedback` 对齐）

| 分值 | 含义 | 典型证据 |
| :--- | :--- | :--- |
| `0` | **顺畅** | 一次采纳或仅例行确认，无方向性纠偏 |
| `1` | **小修** | 出现 1–2 次局部纠正、补充遗漏条件或小范围重跑 |
| `2` | **返工 / 重来** | 偏离需求或架构边界、长时间探索空转、破坏只读/护栏约束，需推翻重做 |

若本轮复盘中存在已产出明确结果、尚未回写反馈的对端调用，在报告末尾生成**待用户确认执行的回写命令**（不自动执行写操作）：

```sh
<ssotctl> peer feedback --peer <id> --dimension <dim> --passed-first-try=<true|false> --friction <0|1|2>
```

---

## 2. Dreaming 周期性规则修剪（减法优先）

Harness 的默认失败模式是**熵增**：每次踩坑加一条散文规则，数月后上下文塞满过时、冲突、模型早已默认做到的废话，反而稀释关键护栏。周期性 Dreaming 反向执行**减法清理**：

### 四类扫描对象
1. **陈旧 / 失效规则**：指向已删除文件、废弃命令、旧目录拓扑，或已由更强底层模型默认稳定满足的泛泛常识叮嘱。
2. **重复 / 冲突规则**：同一约束在根 `AGENTS.md`、模块 `AGENTS.md`、多个 skill 与 CI 配置里重复维护，或彼此口径矛盾。
3. **应结构化的散文禁令**：历史复盘或评审里反复出现 2+ 次的同义警告，按[把教训编码进结构](../../engineering-principles/principles/encode-lessons-in-structure.md) 升格为静态检查、类型约束、测试或 gate，并**同步删除原散文**。
4. **低信噪比 / 误阻断规则与失灵路由**：导致频繁误报、无意义仪式步骤、探索空转或高 `avg_friction` 的规则与路由策略。

### 四种标准处置动作

| 动作 | 含义 | 采纳门槛 |
| :--- | :--- | :--- |
| `PRUNE` | 删除过时、冗余或 no-op 的指令/规则/陈旧先验 | 确认无活跃依赖且留出对照样本不退化 |
| `MERGE` | 把多处重复或打架的规则收拢到唯一 owner | 指明保留的唯一 owner 与被删除的重复源 |
| `PROMOTE` | 把重复失效的散文升格为确定性 lint/类型/测试/gate，并**删除原散文** | 必须提供拒绝的非法样本与放行的合法样本 |
| `TUNE` | 收窄过宽触发条件、缩短探索预算，或刷新过期外部先验 | 写明调整前后差异与预期降低的摩擦/耗时 |

**预算守恒红线**：每提议新增 1 条散文规则，必须先说明为何无法 `PROMOTE` 为结构化检查，并同步检查同文件中能否 `PRUNE` 或 `MERGE` 至少 1 条等价或过时规则。

**2 次成类与独立演进红线**：单次偶发异常是孤例不是规则（同类失误累计出现 ≥2 次才成类立项）；严禁在功能或修复任务中途夹带改 Skill，所有 Skill/规则修订必须独立成单并通过下节 Holdout 验证。

---

## 3. Holdout 留出验证（防过拟合）

单次事故极易诱发“写死特判补丁”：把触发它的那个例子修绿了，却在别的日常任务上制造误阻断或过度保守。任何对指令、skill、模板或门禁的修订候选，都必须配齐**两套样本**：

1. **Trigger 样本（触发集）**：暴露原问题的最小真实场景（或门禁要拒绝的非法 case），验证改动确实消除该类故障。
2. **Holdout 样本（留出对照集）**：**至少 1–2 个未参与起草本次改动的历史或例行合法场景**（尽量跨模块或跨任务形态），验证改动后：
   - 不误阻断合法变更；
   - 不增加额外无效探索轮次或用户摩擦；
   - `PRUNE` 删除旧规则后，留出场景的关键护栏仍由结构化门禁或剩余指令兜住，零行为退化。

### 独立执行与诚实判定
- 需要实证 Agent 行为改善时，复用[本地 Harness 复查 · SSOT 修订场景验证](../../implement/references/harness-checkpoints.md#ssot-修订场景验证) 的匿名独立上下文纪律：同一模型与工具权限，不向被测上下文泄露新旧标签或判据，评判看实际产物与执行记录而非自述。
- **通过门槛**：仅当「Trigger 样本修复」**且**「Holdout 样本零退化」时推荐采纳。
- **诚实降级**：受环境或时间限制未能实跑留出验证的候选，必须显式标注 **`UNVERIFIED_CANDIDATE`** 并附上最小可复跑方案，绝不宣称“已验证有效”。
