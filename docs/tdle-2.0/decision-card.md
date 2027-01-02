# Decision Card

平台无关的人工裁决卡片。适用于 GitHub、GitLab、Jira 以及其他工单或评审系统。卡片绑定 **Target** 与 **Snapshot Fingerprint**；批准之后任何改动都使旧批准失效。

本文件是模板，不是仓库内的持久审批数据库。把填好的卡片贴到对应 PR/MR/Issue/工单评论即可。

## 字段

| 字段 | 含义 |
| :--- | :--- |
| `decision_id` | 本次裁决的短标识，便于评论引用 |
| `target` | 被裁决对象：分支、PR/MR、工单、契约路径或发布动作 |
| `action` | 请求批准的具体动作（合入、改契约、删数据、发版等） |
| `snapshot_fingerprint` | 见下一节。批准只对这一指纹有效 |
| `scope` | 写面、路径或工单范围 |
| `risk` | 是否命中跨模块、不可逆、契约变更或 `high_risk_paths` |
| `evidence` | 命令、退出码、评审结论指针。禁止只写“已自测” |
| `alternatives` | 未选方案与放弃原因，一行即可 |
| `expiry` | 指纹变化即过期；也可写明确截止时间 |
| `approver` | 作出批准的人。代理不得自批 |
| `decision` | `approved` / `rejected` / `needs-evidence` |

## Snapshot Fingerprint

批准绑定当时的内容快照，而不是绑定“这个 PR 以后怎么改都行”。

**有 Git：**

```text
snapshot_fingerprint = git rev-parse HEAD
```

同时记录 `target` 分支名。若评审的是 `base...HEAD`，把 base SHA 一并写入 `scope`。

**无 `.git`：**

对目标目录做内容哈希，作为指纹：

```text
snapshot_fingerprint = sha256(sorted relative paths + file bytes)
```

计算时排除临时文件与缓存（如 `.alintcache`）。目录内任一文件增删改都会改变哈希。

## 批准失效

出现以下任一情况，旧 `approved` 立即失效，必须重出卡片并重新取得批准：

- `HEAD` SHA 变化
- 无 git 目录的内容哈希变化
- `target`、`action` 或 `scope` 变化
- 批准所依据的证据被替换或无法复跑

把新提交推进已批准分支、在批准后改契约、或在批准后补“小修复”，都算改动。评论里写“顺便改了一点”不能延续旧批准。

## 粘贴模板

```markdown
## Decision Card
- decision_id:
- target:
- action:
- snapshot_fingerprint:
- scope:
- risk:
- evidence:
- alternatives:
- expiry: fingerprint change invalidates this approval
- approver:
- decision: needs-evidence
```

## 使用纪律

- 一张卡片只批准一个 `action` + 一个指纹。
- 未填指纹的批准无效。
- 工单或 PR 正文可以链接卡片，但批准效力以带指纹的那条评论为准。
- 本模板不授予 merge、关单或发版权限；那些动作仍走各平台自己的授权门。
