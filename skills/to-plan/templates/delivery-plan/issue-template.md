# Delivery Plan: <outcome>

## Design baseline

- L3 modules: `docs/architecture/modules/<module>.md`、...
- Contracts:
- `<single contract path in this Plan's implementation scope>`
- Upward closure: 契约 `FT/PBT` 账本锚定的每个 `US-NNNN/AC-XX` 均被有效 `FT/PBT` 覆盖，且全仓无孤儿 AC
- Human semantic review: `<current GitLab comment/MR review>`
- Target: `<branch>@<sha>`

未满足任一项时，本 Parent 是 draft，不得启动 Unit。

## Delivery carrier

- Scope: `<US/AC pointers or complete function>`
- Root MR: none

仅多 Unit 功能使用本节。`Target` 声明集成分支。根 MR 创建后用 `!IID` 替换 `none`，根 MR 指向默认分支。单 Unit direct 省略本节。

## Scale gate

按 [Unit 拆分规则](../../SKILL.md) 从原子改动和互斥写面推导 DAG。仅有真实底座依赖才设置 `U-00`。每个任务必须在单个子代理一次上下文内完成（预算由宿主模型与消费仓库 `AGENTS.md` 决定），并为验证和返工留余量。

## Delivery DAG

| Unit | Modules | Write surface | Contract checks | Regression checks | Depends on | Target | Track |
|---|---|---|---|---|---|---|---|
| `U-00` | `<module>` | `<dir>/**`; `<file>` | `<contract>/FT-XX` | none | none | | `!<mr>` |
| `U-01` | `<module>`, `<module>` | `<dir>/**` | `<contract>/FT-XX`; `<contract>/PBT-XX` | `<peer-contract>/FT-XX` | `U-00` | | `!<mr>` |

- `Modules` 可填 1..N 个强耦合的 L3 模块；跨模块改动（含 seam 签名迁移调用方）归同一个 Unit。
- `Write surface` 是物理目录/文件列表；同波次（无相互 `Depends on`）的两个 Unit，其写面前缀与
  认领的 `<contract>/(FT|PBT)-NN` 不得重叠。
- `Contract checks` 是本 Unit 的实现认领项；覆盖核算按“契约账本 − 已认领”自动推导，不手写。
- `Regression checks` 只运行存在且唯一的 `E2E/FT/PBT`，不授予写权限。
- Unit `Target` 可填 `<parent-unit-branch>@<sha>`；留空继承 `Design baseline` 的 `Target`。只在需要从父 Unit 分支集成时覆写。
- `Track` 默认写 `!MR`；确需跨人异步派单才建 `#Child`，Child 只写指向本表的指针，不复制本行字段。
- Design baseline 的 Contracts 下，顶格且整行只有一个契约路径的列表项声明本 Plan 实现范围；已声明的
  契约必须至少有一个 Unit 认领其检查项。

## Plan gates

- [ ] 契约校验通过（若已接入 Tier 3 `ssot-lint`，执行 `ssot-lint contract <contracts>`；否则完成契约结构与语义评审）
- [ ] Delivery DAG 无循环依赖、同波次写面与认领检查项互斥（发布后通过 `glab` / `gh` 与 `git merge-base --is-ancestor` 实时核对前沿）
- [ ] 每个 Unit 的 owner-native 检查命令明确
- [ ] 最终 production E2E 入口、真实配置与业务终态 readback 明确

## Completion

- [ ] 所有 Unit MR 已合入各自声明的 target，Git ancestry 可达；多 Unit 时根 MR 包含全部 Unit 并已合入默认分支
- [ ] 本 Plan 各 Unit 认领的 `E2E/FT/PBT` 通过
- [ ] 静态、行为、系统三层结果已按命令逐项报告
- [ ] SSOT impact audit 已确认下游无未处理断链
