---
name: engineering-principles
description: Opt-in 归档。覆盖设计、开发、安全韧性、数据演进、测试与发布运维的工程判断原则。默认热路径不触发；仅当用户点名，或要把反复出现的散文原则晋升进 alint 时使用。显而易见的单行小改与纯问答不触发。
---

# Engineering Principles（工程原则）

**归档 / opt-in。** 默认会话路由不加载本 skill。重新纳入热路径或把散文原则晋升进 `alint` 前，先读 [ARCHIVE.md](ARCHIVE.md) 的 A/B Holdout 协议与 `>= 2` 次真实交付复发门槛。

按需克制读取：仅在用户点名，或遇到无法用契约与测试裁决的真实设计两难时，才读取最相关的 **0–2 篇**叶子文件全文；常规明确实现、普通单测与显而易见的判错直接按常识执行，**严禁在开工前按触发词批量扫读多篇原则凑打卡**。在回复与评审结论中，仅可引用当前会话实际完整读过叶子文件的原则，并写明该原则改变了哪项具体决策。

## Core

- **[Laziness Protocol（懒惰协议）](principles/laziness-protocol.md)**。重构代码、评估改动规模，或准备新增抽象层、包装器与跨层透传参数时读取，优先删除冗余并以最小改动解决问题。
- **[Foundational Thinking（基础优先思维）](principles/foundational-thinking.md)**。编写逻辑前选择核心类型与数据结构、安排公共底座与业务功能顺序，或评估并发共享状态时读取。
- **[Redesign from First Principles（第一性原理重设计）](principles/redesign-from-first-principles.md)**。将新需求并入既有设计时读取，按该需求从第一天起就是基础假设来重整结构而非外挂补丁。
- **[Attack the Premise（质疑前提）](principles/attack-the-premise.md)**。共享同一前提的两次或以上修复连续未过同一门禁时读取，写下前提并直接验证后再决定下一步，不继续堆叠同前提补丁。
- **[Subtract Before You Add（先减后加）](principles/subtract-before-you-add.md)**。规划新功能接入、重构或重写顺序时读取，先清除死代码与冗余守卫再在简化基座上构建。
- **[Minimize Reader Load（最小化读者负担）](principles/minimize-reader-load.md)**。评审或整理难以追踪的代码时读取，统计调用层数与隐藏可变状态，内联单调用方包装器并收缩状态作用域。
- **[Outcome-Oriented Execution（面向终态执行）](principles/outcome-oriented-execution.md)**。推进具有明确阶段边界的计划性重写或迁移时读取，直接向可验证终态架构收敛，不保留注定丢弃的过渡兼容状态。
- **[Experience First（体验优先）](principles/experience-first.md)**。权衡产品形态、交互细节、接口易用性或功能范围时读取，当实现便利与使用者体验冲突时优先保障体验。
- **[Exhaust the Design Space（穷尽设计空间）](principles/exhaust-the-design-space.md)**。面对仓库内无先例的新交互、依赖体感的产品决策或关键架构分叉时读取，先构建 2 到 3 个竞争原型实测对比再定案。
- **[Build the Lever（构建杠杆工具）](principles/build-the-lever.md)**。执行非琐碎编辑、批量迁移、结构化分析或一致性检查时读取，构建供评审者可重跑的脚本、代码改写器或生成器代替人工手改。

## Architecture

- **[Model the Domain（领域建模）](principles/model-the-domain.md)**。编写有状态逻辑、密集条件分支或跨文件重复结构假设时读取，用状态机、判别联合、注册表或归约器消除散落分支与非法状态。
- **[Boundary Discipline（边界纪律）](principles/boundary-discipline.md)**。编写输入校验、错误处理或外部框架适配层时读取，在系统边界集中解析校验，内部信任强类型并让业务逻辑保持纯函数。
- **[Type System Discipline（类型系统纪律）](principles/type-system-discipline.md)**。设计静态类型或评审函数签名时读取，让非法状态不可表示、为语义原语赋予独立类型并在边界解析外部数据。
- **[Make Operations Idempotent（让操作幂等）](principles/make-operations-idempotent.md)**。设计面临崩溃、重启与重试的命令、生命周期步骤或后台循环时读取，基于现存状态施加差量以收敛到同一终态。
- **[Migrate Callers Then Delete Legacy APIs（迁移调用方并删除旧接口）](principles/migrate-callers-then-delete-legacy-apis.md)**。引入新内部接口替代旧接口且仍有内部调用方时读取，在同一波次迁走全部调用方并删净旧接口。
- **[Pull Complexity Down（复杂度下沉做深模块）](principles/pull-complexity-down.md)**。设计模块边界或新增跨层公共接口时读取，将复杂度隐藏在深模块内部而非把配置与错误仪式推给调用方。
- **[Separate Before Serializing Shared State（先拆分共享状态再串行化）](principles/separate-before-serializing-shared-state.md)**。并发执行体可能写同一文件、分支、键或状态对象时读取，优先消除共享写目标，确属共享不变量时再用结构机制强制串行化。

## Security & Resilience

- **[Fail Closed by Default（默认拒绝与失败关闭）](principles/fail-closed-by-default.md)**。编写认证、鉴权、策略判定或安全过滤分支时读取，未命中授权、超时或异常时一律默认拒绝，严禁静默放行。
- **[Bound Every Resource（外部调用与资源必有上界）](principles/bound-every-resource.md)**。编写网络调用、重试、队列、缓存、锁等待或外部输入读取时读取，显式绑定超时、退避抖动与容量上限。

## Data & Evolution

- **[Expand and Contract（跨版本先扩后缩）](principles/expand-and-contract.md)**。修改数据库 schema、持久化格式或跨进程 RPC/消息协议时读取，按先兼容扩展、再切换迁移、最后收缩删除三步演进，避免滚动升级中断。

## Verification

- **[Prove It Works（用真实产物证明有效）](principles/prove-it-works.md)**。任务收尾准备宣布完成前读取，直接核验真实运行产物、返回值与退出码，不用编译通过或代理指标代替实证。
- **[Fix Root Causes（修复根因）](principles/fix-root-causes.md)**。调试故障或异常行为时读取，先复现再沿因果链回到系统第一次出错处修复，仅在状态本身合法时才用守卫。
- **[Sequence Work into Verifiable Units（拆分为可验证的有序单元）](principles/sequence-verifiable-units.md)**。推进多步改造、批量迁移或编排提交栈时读取，拆成以检查收尾的小单元并逐个跑绿后再推进，让交付序列自证因果。
- **[Test Behavior, Not Implementation（测试行为而非实现）](principles/test-behavior-not-implementation.md)**。新增、修改或筛选自动化测试时读取，断言用户可观察行为，破坏行为必败且仅改内部实现时测试仍通过。
- **[Make Tests Deterministic（测试确定与隔离）](principles/make-tests-deterministic.md)**。编写并发、异步、时间相关或集成测试时读取，禁止用固定 `sleep` 赌时序，保持用例隔离与结果确定。
- **[Explain the Number（解释你测到的数字）](principles/explain-the-number.md)**。测量前以及采信、汇报或依据性能与评测数字决策前读取，测量前与采信数字前均须排除测量偏差与瓶颈错判并指明实测限制因素。

## Operations & Release

- **[Make Failures Diagnosable（失败必带现场上下文）](principles/make-failures-diagnosable.md)**。编写错误处理、跨边界调用与状态迁移失败路径时读取，禁止吞错并附带可脱敏的结构化因果上下文。
- **[Design for Rollback（发布可回滚与控爆炸半径）](principles/design-for-rollback.md)**。规划高风险上线、配置变更或数据迁移时读取，将部署与生效解耦并先定好分钟级止血回退路径。

## Delegation

- **[Guard the Context Window（守护上下文窗口）](principles/guard-the-context-window.md)**。长文件、大体积输出、重复读取或多路展开占用主会话上下文时读取，将重负载下沉给子代理或脚本，主线程只保留精简摘要。
- **[Never Block on the Human（不在可逆工作上阻塞等待人类）](principles/never-block-on-the-human.md)**。在可逆工程动作上想停下发问时读取，可逆工作直接推进并呈交结果供人类纠偏，不可逆外部动作照常停下取授权。

## Meta

- **[Encode Lessons in Structure（把教训编码进结构）](principles/encode-lessons-in-structure.md)**。发现同一条指令要写第二遍或同类错误反复重演时读取，将规则落成静态检查、类型、元数据标记或校验脚本而非堆叠文字。

## 项目边界

本目录是仓库唯一的工程原则入口，31 个叶子文件仅作为按需读取的原则参考，不单独注册为顶层 skill。项目 `L1` 至 `L4` 各层 SSOT owner（`MIS-*`、`OC-NNNN`、`UJ-NN.SXX`、`UJ-NN.DXX`、`US-NNNN/AC-XX`、`US-NNNN/EX-XX`、`<module>#<seam>`、`E2E-NN`、`FT-NN`、`PBT-NN`）、冻结测试与 [`ship-workflow`](../ship-workflow/SKILL.md) 的 [interaction gates](../ship-workflow/references/interaction-gates.md) 决定事实归属、已接受设计、写入范围、门禁验收与外部动作授权。任何工程原则均不覆盖项目 owner 裁决，不放宽冻结测试门禁，也不授予提交、推送、评论、合并或删除权限。
