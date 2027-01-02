# `high_risk_paths`（ssot-lint 配置约定）

TDLE 2.0 已在 `tools/ssot-lint/internal/config` 解析并校验本字段（冻结基线唯一新增配置面）。`truth-mode` / `ctl` / Agent 命中时必须强制升级，不得静默跳过。

## 字段

在仓库根目录 `.ssot-lint.json` 增加可选字段：

```json
{
  "high_risk_paths": [
    "pkg/auth/",
    "services/billing/**",
    "internal/ledger/*.go"
  ]
}
```

| 项 | 约定 |
| :--- | :--- |
| 字段名 | `high_risk_paths` |
| 类型 | `string[]` |
| 元素 | 路径前缀或 glob。前缀建议带尾 `/`（如 `pkg/auth/`）。glob 使用仓库相对路径，分隔符为 `/`。 |
| 缺省 | 字段省略或空数组：无额外强制升级路径。 |
| 匹配 | 变更路径命中任一前缀或 glob，即视为高风险。 |
| 旧配置 | 继续兼容现有 `.ssot-lint.json` 字段；未知字段策略以实现落地时的 spec 为准。在实现前，多写该字段不应被文档读者忽略。 |

示例：同时保留现有扫描根：

```json
{
  "product_roots": ["src/"],
  "source_roots": ["src"],
  "scan_roots": ["src", "tests"],
  "high_risk_paths": ["src/auth/", "src/billing/**"]
}
```

## 行为期望

1. **`truth-mode`**：工作区或 diff 触及 `high_risk_paths` 时，强制升级到完整 L1–L4，不得因“看起来像小改”走最轻档。
2. **`ssot-lint`**：`Load()` 解析 `high_risk_paths`；提供 `PathMatchesHighRisk` 给 Agent/`ctl` 做强制升级判定。除本字段外，Go 规则基线冻结，不再新增 lint 规则。
3. **`code-review`**：命中路径时，第 3 阶段盲审不得省略；高风险安全事实停在 L1–L2 仍判 `unproven`。
4. **静默跳过禁止**：Agent 不得以“字段尚未被当前二进制识别”为由忽略仓库已经写下的 `high_risk_paths`。

## 与 Decision Card 的关系

命中 `high_risk_paths` 的动作，Decision Card 的 `risk` 必须写明命中的 glob/前缀，且 `snapshot_fingerprint` 必须是当前 HEAD SHA（或无 git 时的目录内容哈希）。批准后的任何命中路径改动都使批准失效。
