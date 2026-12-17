# GitLab Label 与远端写入

Label 名称是 GitLab 侧的运行时事实，不写进仓库指令。写入前用 `glab label list --per-page 100`
读取实际名称与描述；不假设 scoped label 一定存在，不自行创建（创建与认领边界见 [claim](claim.md)）。
本文件只拥有轴语义、写入权限与命令形状；MR 角色、正文模板与 Pre-MR 检查归 [submit](submit.md)，
授权门归 [interaction gates](interaction-gates.md)。

## 轴语义与写入权限

| 轴 | 含义 | agent 写入方式 |
|---|---|---|
| `status::` | Issue 生命周期 | 只切换到运行时确认存在的名称；terminal 值与 close/reopen 同属授权动作 |
| `type::` | 变更性质 | 单个 |
| `priority::` | 优先级 | 单个 |
| `risk::` | 风险面向：破坏性、安全、合规、性能、影响面 | 可多选 |
| `domain::` | 产品域 | 按实际影响的产品域多选 |
| `ai::` | AI 参与属性 | 保留已有值，不新增 |

外部 workflow 或人工流程专用的观察 label 不由 agent 写入，具体范围由消费仓声明。

同一轴内存在同义重名。写入前查重并复用已有名称，不新造第三个名称；收敛（alias 或删除）归
label owner，不在交付 MR 里顺手做。

## 机器契约

TDLE 插件的 `<ssotctl> plan frontier` 不内置项目 label 名称，只按消费仓 `docs/.ssot.json` 的
`gitlab_issue_status_labels` 配置精确匹配 `blocked` 与 `running` 数组中的名称；未配置时不从
label 推导这两种状态。`done` 只由对应 MR merged 且满足 target/ancestry 检查产生，任何
done/integrated 语义 label 都不能制造 done；没有 open/merged MR 的已 closed Child Issue
仍判 `blocked`。其余状态由 GitLab 原生 Issue/MR 状态和 DAG 依赖推导。

## 命令形状

以下命令形状以消费仓实际 `glab` 版本为准。`-l` 只追加，移除必须显式 `--unlabel`，两者都不覆盖对象上已有的其他 label。

```bash
glab issue view <iid> -F json -c
glab issue update <iid> -l <label>[,<label>] --unlabel <label> -a <username>
glab issue note <iid> -m '<markdown>'
glab issue create -t '<title>' -d '<desc>' -l <label> -a <username> -m '<milestone>'

glab mr view <iid> -F json
glab mr create -b <target> -s <source> -t '<title>' -d '<desc>' -l <label> -a <username> --draft -y
glab mr update <iid> -l <label> --unlabel <label> --ready
glab mr note create <iid> -m '<markdown>' --unique   # note 子命令标记为 EXPERIMENTAL
```

- `-F json` 是状态读取的默认出口；`text` 输出不足以判定 label、assignee 与 merge status。
- `glab mr create --copy-issue-labels` 不得使用（MR label 规则见 submit.md §Pre-MR Check）。
- 每次写入后 read-back 同一对象，确认 label 集与状态是这次写入的结果，不假设命令成功。
