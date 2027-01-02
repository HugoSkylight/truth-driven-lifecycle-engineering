# alint 松耦合接入

TDLE 与 [alint](https://github.com/moeru-ai/alint)（`@alint-js/cli` **0.13.x**）只通过两件事耦合：

1. 消费仓里的**声明式规则文件**与 `alint.config.toml`
2. CLI **退出码**与诊断文本

禁止 `import` `@alint-js/core`、禁止调用 alint 内部 JS API、禁止把 alint 缓存或中间 JSON 当成 TDLE 协议。`code-review` 第 2 阶段只跑命令、读退出码。

## 已核实的 CLI 事实（v0.13.0）

| 项目 | 事实 |
| :--- | :--- |
| 脏文件模式 | 真实旗标就是 **`--dirty`**。不要另造 `--changed` 之类别名。 |
| `--dirty` 用法 | `alint --dirty`，**不得**再附带文件路径。相对 `HEAD` 的 staged / unstaged / untracked 现存文件；忽略文件、已删除文件、子模块工作树排除。干净仓库静默退出 `0`。 |
| `--dirty` 前提 | 必须在 Git 仓库内。无 `.git` 时不要用 `--dirty`，改为 `alint <paths...>`。 |
| `--dirty` 与 `--base` | 二者互斥。 |
| 退出码 | `0`：无 error（仅 warning 也是 0）。`1`：至少一条 error。`2`：配置、输入或运行失败。 |
| 规则文件名 | 必须是 **`rule.alint.toml`**（或 `.yaml` / `.yml` / `.json` / `.jsonc` / `.json5`）。`l1-goals.rule.alint.toml` 这种前缀名**不会被加载**。 |
| 规则 `name` | 仅字母、数字、`.`、`_`、`-`。插件内不可重名。 |
| `builtInAgent` | `basic-structured`（只看当前目标文本）或 `basic-coding-agent`（可再读相关文件）。 |
| 静态配置 | 根文件 `alint.config.toml`，必须使用 `[[config.group]]`。 |
| 语言 | 文档与契约用 `language = "plaintext"`。 |
| 缓存 | 默认写入仓库根 `.alintcache`，加入 `.gitignore`，不要提交。 |
| 插件安装 | 改 plugin 路径后跑 `alint plugin install`。同一目录内改 `instruction` 下次进程即生效。 |

`--rule` 可只跑部分规则，例如 `alint --rule tdle/l1-goal-boundaries --dirty`。

## 消费仓落地步骤

1. 安装 CLI：`npm install -g @alint-js/cli` 或使用 GitHub Release 独立二进制。需要至少一个 OpenAI 兼容端点；第 2 阶段优先本地小模型。
2. 配置模型（项目级示例）：

```bash
alint setup -N --local \
  --provider-endpoint http://localhost:11434/v1 \
  --provider-model qwen:8b
```

3. 把本目录的规则树复制到消费仓，例如 `alint/tdle-rules/`，保持每个规则位于 `.../<rule-id>/rule.alint.toml`。
4. 把 [`alint.config.toml.example`](alint.config.toml.example) 复制为消费仓根目录的 `alint.config.toml`，按实际路径改 `plugins`。
5. 运行 `alint plugin install`。
6. 把 `.alintcache` 写入 `.gitignore`。
7. 评审或收口时执行：

```bash
alint --dirty
echo $?   # 0 通过或仅 warning；1 有 error；2 未能完成
```

无 git 的目录：

```bash
alint docs src
```

## 松耦合边界

- TDLE skill 可以写“跑 `alint --dirty`，按退出码决定是否进入强模型盲审”。
- TDLE **不**包装 alint Node API，**不**解析 `.alintcache`，**不**要求消费仓安装 TDLE 才能跑 alint。
- 规则晋升：散文规则进入本目录前，须满足对应 skill `ARCHIVE.md` 的 A/B Holdout，以及 **`>= 2` 次真实交付复发**。
- `ssot-lint` 仍负责 0 token 确定性契约/归属检查；alint 只做低成本文档、接缝与 Slop 预筛。

## 本目录文件

- [`alint.config.toml.example`](alint.config.toml.example)：消费仓根配置模板（文件名带 `.example`，避免 TDLE 插件仓自己被 nested config 发现）。
- [`examples/consumer-root.alint.config.toml`](examples/consumer-root.alint.config.toml)：同一模板的示例副本。
- [`rules/`](rules/)：L1–L4 声明式规则。每条规则一个子目录，文件名固定为 `rule.alint.toml`。
