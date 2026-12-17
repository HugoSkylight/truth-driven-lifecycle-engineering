# Surface Registration (`docs/.ssot.json`)

消费仓库在 `docs/.ssot.json` 中为每个前端 surface 声明绑定关系。`source_roots` 省略时：仓库根 `DESIGN.md` 默认取 `src`，子目录 `DESIGN.md` 优先取 `<DESIGN.md 所在目录>/src`，该目录不存在时回退到 `<DESIGN.md 所在目录>` 本身；`css_paths` 自动作为自定义属性声明豁免文件。未登记位置的 `DESIGN.md` 会被 `<ssotctl> verify design` 拒绝。

```json
{
  "design_surfaces": {
    "web/DESIGN.md": {
      "css_paths": ["web/src/styles/theme.css"],
      "source_roots": ["web/src"],
      "color_var_map": {
        "background": "--background",
        "foreground": "--foreground",
        "surface": "--card",
        "primary": "--primary",
        "primaryForeground": "--primary-foreground",
        "secondary": "--secondary",
        "secondaryForeground": "--secondary-foreground",
        "muted": "--muted",
        "mutedForeground": "--muted-foreground",
        "border": "--border",
        "ring": "--ring",
        "destructive": "--destructive",
        "destructiveForeground": "--destructive-foreground"
      },
      "radius_var_map": {
        "sm": "calc(var(--radius) - 4px)",
        "md": "calc(var(--radius) - 2px)",
        "lg": "var(--radius)",
        "xl": "calc(var(--radius) + 4px)"
      }
    }
  }
}
```
