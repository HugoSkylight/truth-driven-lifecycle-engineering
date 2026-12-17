# 项目适配（零反向依赖）

**Truth-Driven Lifecycle Engineering（TDLE）** 是开发者/Agent 侧的可选生命周期方法论插件。**依赖方向永远是 TDLE 适配业务仓库，业务仓库绝不反向依赖 TDLE**：
- 业务仓库的 `AGENTS.md` 与项目 skill **不得**硬编码 TDLE 插件名或内部 skill 名，也**不得**写入“缺少 TDLE 插件则停工”条款；
- 业务仓库**无需**维护 TDLE 私有配置文件，也**无需**在 CI 中绑定 TDLE 插件二进制；
- 业务事实、门禁工具与交付拓扑全部归仓库自身 owner，卸载 TDLE 后仓库仍可 100% 独立开发、测试与过 CI。

## 消费仓库事实入口（全为仓库原生文件）

| 输入 | 仓库原生入口 | 读取目的 |
|---|---|---|
| 产品身份、价值与业务边界 | `docs/MISSION.md`（按档位可选） | 确认本项目的受益者、取舍、范围与负边界 |
| 统一业务语言 | `docs/GLOSSARY.md`（按档位可选） | 定位 canonical 含义与别名，不把实现名称当成业务概念 |
| 事实入口 | `docs/README.md`（按档位可选） | 按问题找到当前 L1-L4 owner |
| 治理授权与交付拓扑 | `AGENTS.md`、项目自有交付规则 | 确认谁能批准什么、分支与发版拓扑、过程载体 |
| 业务角色与约束 | Mission 及当前任务相关 User Story、Domain、module 的 owner 声明 | 从真实 owner 读取业务权限、外部约束和责任，不在适配中复制 |
| 原生命令与检查 | `Makefile`、CI 配置（`.gitlab-ci.yml` / `.github/workflows/`）及对应 Contract | 读取实际可运行的标准工具与项目门禁；语义评审不能被工具成功替代 |
| 独立契约 Linter 配置（仅 Tier 3 可选） | `.ssot-lint.json`（兼容旧 `docs/.ssot.json` 只读） | 仅在项目显式接入独立中立 `ssot-lint` 且存在非推导业务映射/存量债务白名单时按需使用 |

## 接入步骤（零侵入）

1. **只按当前档位建文档**：参见 [全场景渐进接入指南](adoption.md)（档 A 零文档；档 B 仅 1 份契约；档 C/D 再按需建 `docs/MISSION.md`、`docs/GLOSSARY.md`、`docs/README.md` 与对应层目录）。
2. **保持 `AGENTS.md` 自包含**：只写本项目自己的工程规范、原生 lint/构建/测试/E2E 命令、授权与交付拓扑，不点名外部插件。
3. **按需固化 CI 护栏**：按 [分层 CI 护栏配方](../../implement/references/ci-guardrails.md) 为项目固化 Tier 0–2 业界标准工具（lint / 复杂度 / 重复率 / 依赖边界 / 变异测试 / 前端 token 单测）；重度契约仓如确需 Tier 3 机械闭合，再按需接入独立中立的开源 Linter `ssot-lint`（与 TDLE 插件彻底解耦，无需插件环境或跨仓 PAT）。
4. **仅当接入 Tier 3 `ssot-lint` 且存在无法自动推导的项目映射/债务白名单时**，可在仓库根放中立配置 `.ssot-lint.json`（省略则全用默认约定；历史项目既有 `docs/.ssot.json` 仍可由 `ssot-lint` 只读兼容）：
   - `product_roots` / `non_production_roots` / `unowned_exempt_roots` / `unowned_pending`：L3 归属覆盖与存量目录豁免；
   - `source_roots` / `scan_roots` / `shared_prefixes` / `parsed_anchor_markers`：源码扫描范围与跨模块共享前缀；
   - `e2e_proto_service_map` / `e2e_runtime_peer_patterns` / `e2e_harness_runtimes`：跨载体 E2E 的非推导业务服务映射；
   - `legacy_contract_root` / `legacy_unclaimed_allowlist`：存量未认领 `FT/PBT` 显式债务账本（绝不以删配置变成静默放行）。

```json
{
  "product_roots": ["src/", "cmd/"],
  "unowned_exempt_roots": {"src/devtools": "本地开发工具，不进入产品产物"},
  "unowned_pending": {"src/legacy": "#123：待拆分后归属"},
  "legacy_unclaimed_allowlist": []
}
```

校验器以当前工作目录所在 Git 仓库根为目标仓库根，不从任何插件安装位置推导。

## 生效与边界

当前事实进入默认分支后才生效；用户已接受的候选决定与实际执行授权分别按 workflow 判断。
治理角色绑定（谁批准设计）不等于产品权限（谁能操作业务对象）。额外外部约束回其真实 owner，
不能在配置里放业务规则正文、阈值、状态机、批准状态或绕过通用约束的例外。

绑定缺失或冲突时，指出入口和受影响工作，回项目 owner 修正；不要用推测补齐，也不要为了
一次项目差异扩张通用核心。历史来源可查 Git 与原始 commit/MR；当前规范仍从对应事实 owner 读取。
