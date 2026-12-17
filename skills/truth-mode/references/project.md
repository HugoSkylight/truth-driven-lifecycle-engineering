# 项目绑定

**Truth-Driven Lifecycle Engineering（TDLE）** 是可复用的 SSOT 生命周期治理插件。所有消费仓库共用
四层语义、模板、稳定 ID 和设计方法；每个消费仓库只在自己的仓库根登记下列绑定，业务事实仍由该
项目自己的 owner 维护，不分叉治理规则。下表路径均为消费仓库根目录下的路径，不是插件内文件。

## 消费仓库绑定

| 输入 | 唯一入口 | 读取目的 |
|---|---|---|
| 产品身份、价值与业务边界 | `docs/MISSION.md` | 确认本项目的受益者、取舍、范围与负边界 |
| 统一业务语言 | `docs/GLOSSARY.md` | 定位 canonical 含义与别名，不把实现名称当成业务概念 |
| 事实入口 | `docs/README.md` | 按问题找到当前 L1-L4 owner；使用共享默认目录与模板 |
| 治理授权与交付载体 | `AGENTS.md`、[环节识别](../SKILL.md#当前环节)、[交付](../../ship-workflow/SKILL.md) | 确认谁能批准什么、事实何时生效、过程和运行结果存在哪里 |
| 业务角色与约束 | Mission 及当前任务相关 User Story、Domain、module 的 owner 声明 | 从真实 owner 读取业务权限、外部约束和责任，不在适配中复制 |
| 原生命令与检查 | `Makefile`、CI 配置（如 `.gitlab-ci.yml`）及对应 Contract | 读取实际可运行的检查；语义评审不能被工具成功替代 |
| 机械检查的仓库布局（可选） | `docs/.ssot.json` | 覆盖 `ssotctl` 的默认目录约定；缺失时使用默认值 |

## 绑定步骤

1. 在仓库根建立 `docs/MISSION.md`、`docs/GLOSSARY.md` 与 `docs/README.md`，按 [Mission 模板](../templates/mission/template.md)
   与各 `to-*` skill 的默认目录（`docs/outcome/`、`docs/user-journey/`、`docs/user-story/`、`docs/domain/`、
   `docs/architecture/`、`docs/contracts/`）组织事实 owner。
2. 在根 `AGENTS.md` 写明治理授权、过程载体与知识卫生规则，以及本项目各语言/模块的原生 lint、构建、
   测试与 E2E 入口。
3. 在 `Makefile` 或 CI 中按需接入[变更验证](../../implement/references/validation.md#gate-命令清单)约定的门禁目标（如 `outcome-check`、`story-check`、`domain-check`、`contract-check` 等封装目标），调用该表“建议工具”列给出的 `ssotctl` 命令（各层结构校验为 `<ssotctl> verify <layer>`，实现就绪度为 `<ssotctl> readiness`，改动范围为 `<ssotctl> scope`）；校验入口不再按层拆分为 Python 脚本。
   仓库未提供某个目标时，如实报告 `NOT_RUN`，不以其它检查冒充。
4. 仓库布局偏离默认约定时，在 `docs/.ssot.json` 用纯 JSON 声明下列可选键，未声明的键沿用默认值：
   - `product_roots`：需要 carrier 归属覆盖的产品代码根前缀，默认
     `apps/`、`services/`、`pkg/`、`api/`、`src/`、`cmd/`、`internal/`。未显式设置时，生产归属检查从 `ownership.md` 的 Runtime Root 推导扫描范围。
   - `non_production_roots`：产品根下不进入产品产物的目录（开发工具、样例等），默认为空。
   - `unowned_exempt_roots`：豁免归属检查的目录到豁免理由的映射，默认为空。
   - `unowned_pending`：暂未裁决归属的路径到 Issue 与清退条件的映射，默认为空。
   - `source_roots`：L1/L2 反向源码路径泄漏检查识别的源码根目录，默认
     `apps`、`services`、`pkg`、`src`、`cmd`、`internal`、`lib`、`api`、`tools`、`gen`。
   - `parsed_anchor_markers`：解析契约锚点时识别的项目非类名标记，默认为空。
   - `scan_roots`：`@covers(...)` 扫描器遍历的源码/测试根目录，默认
     `apps`、`services`、`pkg`、`src`、`cmd`、`internal`、`lib`、`api`、`tools`、`deploy`、`tests`、`e2e`。
   - `shared_prefixes`：跨 carrier 共享目录通配前缀，默认 `pkg/**`、`gen/**`、`tools/**`、`deploy/**`、`tests/**`、`e2e/**`。
   - `e2e_proto_service_map`：Go gRPC 客户端导入路径或包名到 `ownership.md` Runtime 的映射，默认为空。优先精确匹配完整路径，再匹配末尾的包名（末段为 `vN` 时取前一段）。
   - `e2e_runtime_peer_patterns`：进程级外部调用测试识别对端 Runtime 的可选正则映射，默认为空。
   - `e2e_harness_runtimes`：`ownership.md` 中有实际 `Root` 的专用测试 Runtime 名称，默认为空。登记的测试 Runtime 不计入 E2E 跨越的产品 Runtime 数量。承载领域 Context 的 Runtime 不可登记为测试 Runtime。
   - `gitlab_issue_status_labels`：`plan frontier` 识别的 `blocked` 和 `running` 标签数组，默认为空。相同标签只能绑定一种状态。合入事实仍由 GitLab MR 判定。
   - `legacy_contract_root`：可选的历史契约根，默认为空。填 `docs/` 下、`docs/contracts/` 之外的仓库相对路径，用于比较旧 Git 基线和读取已有 Plan 的契约引用。现行契约根固定为 `docs/contracts/`。
   - `legacy_unclaimed_allowlist`：已接受设计、尚未实现的 `FT/PBT` 行登记表，取值为 `<slug>/FT-NN` 或 `<slug>/PBT-NN` 数组。配置该键即启用严格落地审计：
     - 全量审计对名单中仍未认领的行告警，对名单外未认领的行报违规。行被认领或删除后必须移出名单，否则报违规。
     - 只改文档的增量审计中，新增且没有 `@covers` 认领的行必须在同一 MR 登记进名单，否则报违规。
     - 含代码改动的增量审计只放过名单中已有的未认领行。
     - 空数组表示启用严格审计且当前没有未实现行。省略该键沿用默认审计策略，以上登记要求都不生效。

   ```json
   {
     "product_roots": ["src/", "cmd/"],
     "unowned_exempt_roots": {"src/devtools": "本地开发工具，不进入产品产物"},
     "unowned_pending": {"src/legacy": "#123：待拆分后归属"},
     "e2e_harness_runtimes": ["scenario-runner"],
     "gitlab_issue_status_labels": {"blocked": ["workflow: waiting"], "running": ["workflow: active"]}
   }
   ```

脚本以当前工作目录所在 Git 仓库根为消费仓库根，不从插件安装位置推导。

从依赖旧默认值的版本升级时，显式登记仍在用的扫描根、非类名锚点、E2E 对端、GitLab 标签和历史契约根。在 `system-overview.md` 与 `ownership.md` 中按 [L3 产出顺序](../../to-architecture/SKILL.md#产出顺序) 更新仍在使用的架构表标题。旧 ID 的禁止规则由消费仓自身的文档治理检查维护。

## 生效与边界

当前事实进入默认分支后才生效；用户已接受的候选决定与实际执行授权分别按 workflow 判断。
治理角色绑定（谁批准设计）不等于产品权限（谁能操作业务对象）。额外外部约束回其真实 owner，
不能在本文件或 `docs/.ssot.json` 放业务规则正文、阈值、状态机、批准状态或绕过通用约束的例外。

绑定缺失或冲突时，指出入口和受影响工作，回项目 owner 修正；不要用推测补齐，也不要为了
一次项目差异扩张通用核心。历史来源可查 Git 与原始 commit/MR；当前规范仍从对应事实 owner 读取。
