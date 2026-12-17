#!/usr/bin/env python3
"""Render ux-acceptance visual-report.json into a self-contained HTML report and Markdown summary; stdlib only."""

from __future__ import annotations

import argparse
import base64
import html
import importlib.util
import json
import mimetypes
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys

SCRIPT_DIR = Path(__file__).resolve().parent


def _load_audit_module():
    audit_path = SCRIPT_DIR / "audit-ux-records.py"
    spec = importlib.util.spec_from_file_location("ux_audit_records", audit_path)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load {audit_path}")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def probe_ffmpeg() -> str | None:
    if os.environ.get("UX_REPORT_DISABLE_FFMPEG") == "1":
        return None
    return shutil.which("ffmpeg")


def _parse_seconds(label: str) -> float | None:
    m = re.search(r"(\d+(?:\.\d+)?)\s*(ms|s)\b", label.strip(), re.I)
    if not m:
        return None
    val = float(m.group(1))
    return val / 1000.0 if m.group(2).lower() == "ms" else val


def _mime_for(path: Path) -> str:
    ext = path.suffix.lower()
    explicit = {
        ".png": "image/png",
        ".jpg": "image/jpeg",
        ".jpeg": "image/jpeg",
        ".webp": "image/webp",
        ".gif": "image/gif",
        ".svg": "image/svg+xml",
        ".webm": "video/webm",
        ".mp4": "video/mp4",
        ".mov": "video/quicktime",
    }
    if ext in explicit:
        return explicit[ext]
    guess, _ = mimetypes.guess_type(str(path))
    return guess or "application/octet-stream"


def _media_src(path: Path, *, mode: str, html_dir: Path) -> str:
    if mode == "relative":
        return Path(os.path.relpath(path, html_dir)).as_posix()
    raw = path.read_bytes()
    b64 = base64.b64encode(raw).decode("ascii")
    return f"data:{_mime_for(path)};base64,{b64}"


def _convert_video_to_gif(video_path: Path, ffmpeg_bin: str) -> Path | None:
    if video_path.suffix.lower() == ".gif":
        return video_path
    gif_path = video_path.with_suffix(".gif")
    palette = video_path.with_suffix(".palette.png")
    try:
        vf = "fps=12,scale='min(960,iw)':-1:flags=lanczos"
        r1 = subprocess.run(
            [ffmpeg_bin, "-y", "-i", str(video_path), "-vf", f"{vf},palettegen", str(palette)],
            capture_output=True,
            check=False,
        )
        if r1.returncode != 0 or not palette.is_file():
            return None
        r2 = subprocess.run(
            [
                ffmpeg_bin,
                "-y",
                "-i",
                str(video_path),
                "-i",
                str(palette),
                "-lavfi",
                f"{vf}[x];[x][1:v]paletteuse=dither=bayer:bayer_scale=3",
                str(gif_path),
            ],
            capture_output=True,
            check=False,
        )
        if r2.returncode == 0 and gif_path.is_file() and gif_path.stat().st_size > 0:
            return gif_path
        return None
    finally:
        if palette.exists():
            palette.unlink(missing_ok=True)


def _esc(val: object) -> str:
    return html.escape(str(val or ""), quote=True)


def _resolve_path(raw: str, base_dir: Path) -> Path:
    p = Path(raw)
    return p if p.is_absolute() else (base_dir / p)


def _render_svg_overlay(annotations: list[dict], fid: str = "ux") -> str:
    marker_id = f"ux-arrow-{re.sub(r'[^A-Za-z0-9_-]', '-', fid)}"
    parts: list[str] = [
        '<svg class="ann-svg" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">',
        "<defs>",
        f'<marker id="{marker_id}" viewBox="0 0 10 10" refX="8" refY="5" markerUnits="userSpaceOnUse" markerWidth="2.8" markerHeight="2.8" orient="auto-start-reverse">',
        '<path d="M 0 1 L 10 5 L 0 9 z" fill="#dc2626"/>',
        "</marker>",
        "</defs>",
    ]
    pins: list[str] = ['<div class="ann-pins" aria-hidden="true">']
    for idx, ann in enumerate(annotations, start=1):
        color = ann.get("color") or "#dc2626"
        if not re.match(r"^#[0-9a-fA-F]{3,8}$", str(color)):
            color = "#dc2626"
        atype = ann.get("type")
        if atype == "box":
            x, y, w, h = ann["x"], ann["y"], ann["w"], ann["h"]
            parts.append(
                f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="0.4" '
                f'fill="{color}" fill-opacity="0.12" stroke="{color}" stroke-width="2.4" vector-effect="non-scaling-stroke"/>'
            )
            bx = min(max(x, 1.5), 97.5)
            by = min(max(y, 2.0), 97.5)
            pins.append(
                f'<span class="ann-pin" style="left:{bx}%;top:{by}%;background:{color}">{idx}</span>'
            )
        elif atype == "arrow":
            x1, y1, x2, y2 = ann["x1"], ann["y1"], ann["x2"], ann["y2"]
            parts.append(
                f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" '
                f'stroke-width="2.4" marker-end="url(#{marker_id})" vector-effect="non-scaling-stroke"/>'
            )
            pins.append(
                f'<span class="ann-pin" style="left:{x1}%;top:{y1}%;background:{color}">{idx}</span>'
            )
        elif atype == "callout":
            x, y = ann["x"], ann["y"]
            pins.append(
                f'<span class="ann-pin" style="left:{x}%;top:{y}%;background:{color}">{idx}</span>'
            )
    parts.append("</svg>")
    pins.append("</div>")
    return "".join(parts) + "".join(pins)


def _render_timestamps(timestamps: list[dict], video_dom_id: str) -> str:
    chips: list[str] = []
    for item in timestamps:
        t_str = str(item.get("time", ""))
        lbl = str(item.get("label", ""))
        secs = _parse_seconds(t_str)
        if secs is not None:
            chips.append(
                f'<button type="button" class="ts-chip" data-seek-target="{_esc(video_dom_id)}" data-seek-sec="{secs:.3f}">'
                f'<span class="ts-time">{_esc(t_str)}</span><span>{_esc(lbl)}</span></button>'
            )
        else:
            chips.append(
                f'<span class="ts-chip ts-static"><span class="ts-time">{_esc(t_str)}</span><span>{_esc(lbl)}</span></span>'
            )
    return f'<div class="ts-bar">{"".join(chips)}</div>'


def _render_filmstrip(frames: list[dict], *, base_dir: Path, mode: str, html_dir: Path) -> str:
    items: list[str] = []
    for idx, frame in enumerate(frames, start=1):
        fpath = _resolve_path(frame["file"], base_dir)
        src = _media_src(fpath, mode=mode, html_dir=html_dir)
        items.append(
            '<figure class="film-frame">'
            f'<div class="film-head"><span class="ts-time">{_esc(frame["time"])}</span><span class="film-idx">#{idx}</span></div>'
            f'<img src="{src}" alt="{_esc(frame["caption"])}" class="zoomable" loading="lazy">'
            f'<figcaption>{_esc(frame["caption"])}</figcaption>'
            "</figure>"
        )
    return f'<div class="filmstrip">{"".join(items)}</div>'


def _render_before_panel(
    finding: dict,
    *,
    base_dir: Path,
    mode: str,
    html_dir: Path,
    gif_map: dict[Path, Path],
) -> tuple[str, str | None]:
    before = finding.get("before")
    fid = finding["id"]
    if not before:
        return '<div class="empty-box">未附可视化现状素材（体验瑕疵可选）</div>', None

    bkind = before["kind"]
    caption = before.get("caption", "")
    extra_note = ""
    if before.get("motion_fallback_reason"):
        extra_note = f'<p class="meta-note">动效静态降级说明：{_esc(before["motion_fallback_reason"])}</p>'

    if bkind == "annotated_image":
        raw_path = _resolve_path(before["raw_file"], base_dir)
        raw_src = _media_src(raw_path, mode=mode, html_dir=html_dir)
        ann_file = before.get("annotated_file")
        anns = before.get("annotations") or []
        if ann_file:
            ann_path = _resolve_path(ann_file, base_dir)
            ann_src = _media_src(ann_path, mode=mode, html_dir=html_dir)
            visual = (
                f'<div class="img-stage" data-has-toggle="swap" data-raw-src="{raw_src}" data-ann-src="{ann_src}" data-showing="ann">'
                f'<img src="{ann_src}" alt="{_esc(fid)} 现状标注图" class="stage-img zoomable">'
                '<div class="stage-tools">'
                '<button type="button" class="mini-btn" data-toggle-ann>查看原图</button>'
                "</div></div>"
            )
            slider_before = ann_src
        else:
            svg = _render_svg_overlay(anns, fid=fid)
            legend_items = "".join(
                f'<li><span class="ann-dot" style="background:{_esc(a.get("color") or "#dc2626")}">{i}</span>{_esc(a["label"])}</li>'
                for i, a in enumerate(anns, start=1)
            )
            visual = (
                '<div class="img-stage" data-has-toggle="svg">'
                f'<div class="svg-wrap"><img src="{raw_src}" alt="{_esc(fid)} 现状原图" class="stage-img zoomable">{svg}</div>'
                '<div class="stage-tools">'
                '<button type="button" class="mini-btn" data-toggle-svg>隐藏标注</button>'
                "</div></div>"
                f'<ol class="ann-legend">{legend_items}</ol>'
            )
            slider_before = raw_src
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        return f"{visual}{cap_html}{extra_note}", slider_before

    if bkind == "video":
        vpath = _resolve_path(before["file"], base_dir)
        display_path = gif_map.get(vpath.resolve(), vpath)
        src = _media_src(display_path, mode=mode, html_dir=html_dir)
        vid_id = f"vid-before-{fid}"
        if display_path.suffix.lower() == ".gif":
            media_tag = f'<img src="{src}" alt="{_esc(fid)} 现状录屏 GIF" class="stage-img zoomable">'
        else:
            media_tag = (
                f'<video id="{_esc(vid_id)}" class="stage-video" controls loop muted playsinline preload="metadata">'
                f'<source src="{src}" type="{_esc(_mime_for(display_path))}">'
                "</video>"
            )
        ts_html = _render_timestamps(before.get("timestamps") or [], vid_id)
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        return f'<div class="video-stage">{media_tag}{ts_html}</div>{cap_html}', None

    if bkind == "filmstrip":
        strip = _render_filmstrip(before["frames"], base_dir=base_dir, mode=mode, html_dir=html_dir)
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        return f"{strip}{cap_html}", None

    return '<div class="empty-box">未知现状素材类型</div>', None


def _render_after_panel(
    finding: dict,
    *,
    base_dir: Path,
    mode: str,
    html_dir: Path,
    gif_map: dict[Path, Path],
) -> tuple[str, str | None]:
    after = finding.get("after")
    fid = finding["id"]
    if not after:
        return '<div class="empty-box">未附优化示意（体验瑕疵可选）</div>', None

    akind = after["kind"]
    if akind == "unfeasible":
        return (
            '<div class="unfeasible-box">'
            '<div class="unfeasible-title">无法可视化示意（已注明原因）</div>'
            f'<p>{_esc(after["reason"])}</p>'
            "</div>",
            None,
        )

    disclaimer = after.get("disclaimer") or "建议示意，未实现"
    method_labels = {
        "live_override_image": "真实页面只读临时覆盖截图",
        "live_override_video": "真实页面只读临时覆盖录屏",
        "live_override_filmstrip": "真实页面只读临时覆盖帧序列",
        "html_mockup": "独立 HTML/CSS 交互小样",
    }
    method_text = after.get("method_note") or method_labels.get(akind, "")
    caption = after.get("caption", "")
    badge_bar = (
        '<div class="after-banner">'
        '<span class="pill pill-demo">建议示意，未实现</span>'
        f'<span class="method-tag">{_esc(method_text)}</span>'
        "</div>"
    )
    footer = (
        f'<p class="demo-disclaimer">{_esc(disclaimer)}'
        "；本示意不等于修复完成，关闭仍以真实修复部署后同一 Persona 复跑为准。</p>"
    )

    if akind == "live_override_image":
        apath = _resolve_path(after["file"], base_dir)
        src = _media_src(apath, mode=mode, html_dir=html_dir)
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        body = (
            f"{badge_bar}"
            f'<div class="img-stage"><img src="{src}" alt="{_esc(fid)} 优化后示意" class="stage-img zoomable"></div>'
            f"{cap_html}{footer}"
        )
        return body, src

    if akind == "live_override_video":
        vpath = _resolve_path(after["file"], base_dir)
        display_path = gif_map.get(vpath.resolve(), vpath)
        src = _media_src(display_path, mode=mode, html_dir=html_dir)
        vid_id = f"vid-after-{fid}"
        if display_path.suffix.lower() == ".gif":
            media_tag = f'<img src="{src}" alt="{_esc(fid)} 优化后录屏 GIF" class="stage-img zoomable">'
        else:
            media_tag = (
                f'<video id="{_esc(vid_id)}" class="stage-video" controls loop muted playsinline preload="metadata">'
                f'<source src="{src}" type="{_esc(_mime_for(display_path))}">'
                "</video>"
            )
        ts_html = _render_timestamps(after.get("timestamps") or [], vid_id)
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        return f'{badge_bar}<div class="video-stage">{media_tag}{ts_html}</div>{cap_html}{footer}', None

    if akind == "live_override_filmstrip":
        strip = _render_filmstrip(after["frames"], base_dir=base_dir, mode=mode, html_dir=html_dir)
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        return f"{badge_bar}{strip}{cap_html}{footer}", None

    if akind == "html_mockup":
        if after.get("html_file"):
            raw_html = _resolve_path(after["html_file"], base_dir).read_text(encoding="utf-8")
        else:
            raw_html = str(after.get("html", ""))
        height = int(after.get("height", 340))
        cap_html = f'<p class="media-cap">{_esc(caption)}</p>' if caption else ""
        return (
            f"{badge_bar}"
            f'<iframe class="mockup-frame" style="height:{height}px" sandbox="allow-scripts" srcdoc="{_esc(raw_html)}" title="{_esc(fid)} 交互小样"></iframe>'
            f"{cap_html}{footer}",
            None,
        )

    return '<div class="empty-box">未知优化示意类型</div>', None


def _severity_class(sev: str) -> str:
    return {
        "阻断目标": "sev-blocker",
        "明显卡顿": "sev-friction",
        "体验瑕疵": "sev-polish",
    }.get(sev, "sev-polish")


def _render_finding_card(
    finding: dict,
    *,
    base_dir: Path,
    mode: str,
    html_dir: Path,
    gif_map: dict[Path, Path],
) -> str:
    fid = finding["id"]
    sev = finding["severity"]
    tag = finding["root_cause_tag"]
    is_motion = tag.startswith("M")
    before_html, slider_before = _render_before_panel(
        finding, base_dir=base_dir, mode=mode, html_dir=html_dir, gif_map=gif_map
    )
    after_html, slider_after = _render_after_panel(
        finding, base_dir=base_dir, mode=mode, html_dir=html_dir, gif_map=gif_map
    )

    slider_block = ""
    view_switch = ""
    if slider_before and slider_after:
        view_switch = (
            '<div class="compare-switch" role="group" aria-label="对比视图">'
            '<button type="button" class="mini-btn active" data-compare-mode="side">并排对比</button>'
            '<button type="button" class="mini-btn" data-compare-mode="slider">滑块对比</button>'
            "</div>"
        )
        slider_block = (
            '<div class="slider-compare" hidden>'
            '<div class="slider-box">'
            f'<img src="{slider_after}" alt="{_esc(fid)} 优化后" class="slider-after">'
            f'<div class="slider-before-clip" style="width:50%"><img src="{slider_before}" alt="{_esc(fid)} 现状"></div>'
            '<div class="slider-divider" style="left:50%"></div>'
            '<span class="slider-tag slider-tag-left">现状 Before</span>'
            '<span class="slider-tag slider-tag-right">优化示意（未实现）After</span>'
            "</div>"
            '<input type="range" min="0" max="100" value="50" class="slider-range" aria-label="拖拽对比优化前后">'
            "</div>"
        )

    why = finding.get("why") or {}
    refs_html = "".join(
        '<div class="persona-ref">'
        f'<div class="ref-head"><strong>{_esc(r["persona"])} 节点 {_esc(r["node"])}</strong>'
        + (f' · <span>{_esc(r["location"])}</span>' if r.get("location") else "")
        + "</div>"
        f'<dl class="ref-dl"><dt>原本预期</dt><dd>{_esc(r["expected"])}</dd>'
        f'<dt>实际发生</dt><dd>{_esc(r["actual"])}</dd>'
        f'<dt>即时感受</dt><dd class="quote">{_esc(r["feeling"])}</dd></dl>'
        "</div>"
        for r in (why.get("persona_refs") or [])
    )
    motion_criteria = why.get("motion_criteria") or []
    motion_html = ""
    if motion_criteria:
        chips = "".join(f'<span class="pill pill-motion">{_esc(c)}</span>' for c in motion_criteria)
        motion_html = f'<div class="criteria-row"><span class="criteria-lbl">对照 to-design 动效标准：</span>{chips}</div>'

    rec = finding.get("recommendation") or {}
    changes_li = "".join(f"<li>{_esc(c)}</li>" for c in (rec.get("changes") or []))
    affected = finding.get("affected_personas") or []
    route_note = f'（{finding["route_note"]}）' if finding.get("route_note") else ""
    disposal = finding.get("disposal") or "待回流处置"

    return (
        f'<article class="finding-card {_severity_class(sev)}" id="{_esc(fid)}" '
        f'data-severity="{_esc(sev)}" data-motion="{"1" if is_motion else "0"}">'
        '<header class="card-head">'
        '<div class="card-title-row">'
        f'<span class="fid">{_esc(fid)}</span>'
        f'<h3>{_esc(finding["title"])}</h3>'
        "</div>"
        '<div class="card-pills">'
        f'<span class="pill {_severity_class(sev)}">{_esc(sev)}</span>'
        f'<span class="pill pill-tag">{_esc(tag)}</span>'
        f'<span class="pill pill-route">回流：{_esc(finding["route_target"])}{_esc(route_note)}</span>'
        f'<span class="pill pill-meta">影响 {len(affected)} 个 Persona（{_esc("、".join(affected))}）</span>'
        f'<span class="pill pill-meta">锚点：<code>{_esc(finding.get("anchor") or "none")}</code></span>'
        "</div>"
        "</header>"
        '<section class="visual-band">'
        f'<div class="band-bar"><span>现状证据 vs 优化后示意</span>{view_switch}</div>'
        '<div class="compare-grid">'
        '<div class="pane pane-before"><div class="pane-title">现状 Before（原始证据派生）</div>'
        f"{before_html}</div>"
        '<div class="pane pane-after"><div class="pane-title">优化后 After</div>'
        f"{after_html}</div>"
        "</div>"
        f"{slider_block}"
        "</section>"
        '<section class="detail-grid">'
        '<div class="detail-col">'
        "<h4>为什么是问题</h4>"
        f'<p class="detail-summary">{_esc(why.get("summary", ""))}</p>'
        f"{motion_html}"
        f"{refs_html}"
        "</div>"
        '<div class="detail-col">'
        "<h4>优化建议</h4>"
        f'<p class="detail-summary">{_esc(rec.get("summary", "体验瑕疵：按需排期优化"))}</p>'
        + (f'<ul class="change-list">{changes_li}</ul>' if changes_li else "")
        + f'<p class="disposal-line"><strong>处置状态：</strong>{_esc(disposal)}</p>'
        "</div>"
        "</section>"
        "</article>"
    )


def render_html(
    data: dict,
    *,
    base_dir: Path,
    out_html: Path,
    mode: str,
    gif_map: dict[Path, Path],
    runtime_notes: list[str],
) -> str:
    findings = data.get("findings") or []
    blockers = [f for f in findings if f.get("severity") == "阻断目标"]
    non_blockers = [f for f in findings if f.get("severity") != "阻断目标"]
    friction_count = sum(1 for f in findings if f.get("severity") == "明显卡顿")
    polish_count = sum(1 for f in findings if f.get("severity") == "体验瑕疵")
    motion_count = sum(1 for f in findings if str(f.get("root_cause_tag", "")).startswith("M"))

    verdict = data.get("gate_verdict", "NOT_RUN")
    verdict_cls = {"PASS": "verdict-pass", "FAIL": "verdict-fail", "NOT_RUN": "verdict-notrun"}.get(verdict, "verdict-notrun")
    gate_mode = data.get("gate_mode", "preview-sandbox")

    sandbox_warn = ""
    if gate_mode == "preview-sandbox":
        sandbox_warn = (
            '<div class="banner banner-warn"><strong>preview-sandbox 前置边界红线：</strong>'
            "本次运行于预览沙箱，未接入全部真实外部依赖；门禁通过仅覆盖交互闭环、状态机、布局与诚实预览标识，不得宣称生产质量验收通过。</div>"
        )

    tooling = data.get("tooling") or {}
    notes: list[str] = list(runtime_notes)
    if tooling.get("degradation_note"):
        notes.append(str(tooling["degradation_note"]))
    tooling_banner = ""
    if notes:
        tooling_banner = (
            '<div class="banner banner-info"><strong>媒体与工具降级说明：</strong>'
            f'{_esc("；".join(dict.fromkeys(notes)))}</div>'
        )

    clauses_rows = "".join(
        f'<tr><td>{_esc(c.get("clause"))}</td><td><span class="pill">{_esc(c.get("result"))}</span></td><td>{_esc(c.get("basis"))}</td></tr>'
        for c in (data.get("gate_clauses") or [])
    )
    clauses_section = (
        '<section id="sec-gate" class="section"><h2>1. 门禁条款</h2>'
        '<div class="tbl-wrap"><table><thead><tr><th>条款</th><th>结果</th><th>依据</th></tr></thead>'
        f"<tbody>{clauses_rows}</tbody></table></div></section>"
        if clauses_rows
        else ""
    )

    matrix = data.get("matrix") or {}
    matrix_section = ""
    if matrix.get("personas") and matrix.get("rows"):
        ths = "<th>功能</th>" + "".join(f"<th>{_esc(p)}</th>" for p in matrix["personas"])
        trs = "".join(
            "<tr><td><strong>"
            + _esc(r.get("feature"))
            + "</strong></td>"
            + "".join(f"<td>{_esc(cell)}</td>" for cell in (r.get("cells") or []))
            + "</tr>"
            for r in matrix["rows"]
        )
        matrix_section = (
            '<section id="sec-matrix" class="section"><h2>2. 跨角色对比</h2>'
            f'<div class="tbl-wrap"><table><thead><tr>{ths}</tr></thead><tbody>{trs}</tbody></table></div></section>'
        )

    html_dir = out_html.parent
    blocker_cards = "".join(
        _render_finding_card(f, base_dir=base_dir, mode=mode, html_dir=html_dir, gif_map=gif_map) for f in blockers
    )
    non_blocker_cards = "".join(
        _render_finding_card(f, base_dir=base_dir, mode=mode, html_dir=html_dir, gif_map=gif_map) for f in non_blockers
    )

    fix_rows = "".join(
        "<tr>"
        f'<td><code>{_esc(u.get("id"))}</code></td>'
        f'<td>{_esc(u.get("priority"))}</td>'
        f'<td>{_esc("、".join(u.get("findings") or []))}</td>'
        f'<td><span class="pill pill-tag">{_esc(u.get("root_cause_tag"))}</span></td>'
        f'<td>{_esc(u.get("route_target"))}</td>'
        f'<td>{_esc(u.get("rerun_personas"))}</td>'
        f'<td>{_esc(u.get("close_condition"))}</td>'
        "</tr>"
        for u in (data.get("fix_units") or [])
    )
    fix_section = (
        '<section id="sec-units" class="section"><h2>4. 回流单元（按根因合并，分批收敛）</h2>'
        '<div class="tbl-wrap"><table><thead><tr><th>单元</th><th>优先级</th><th>包含问题</th><th>根因标签</th><th>回流入口</th><th>复跑名单</th><th>关闭条件</th></tr></thead>'
        f"<tbody>{fix_rows}</tbody></table></div></section>"
        if fix_rows
        else ""
    )

    not_run_items = "".join(f"<li>{_esc(item)}</li>" for item in (data.get("not_run") or []))
    not_run_section = (
        '<section id="sec-notrun" class="section"><h2>5. 未运行项（NOT_RUN 与前置边界）</h2>'
        f'<ul class="notrun-list">{not_run_items or "<li>none</li>"}</ul></section>'
    )

    return f"""<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>UX Acceptance 可视化报告 — {_esc(data.get("scope", ""))}</title>
<style>
:root {{
  --bg: #f4f6f9;
  --surface: #ffffff;
  --ink: #0f172a;
  --muted: #475569;
  --border: #e2e8f0;
  --blocker: #dc2626;
  --blocker-bg: #fef2f2;
  --friction: #b45309;
  --friction-bg: #fffbeb;
  --polish: #334155;
  --polish-bg: #f1f5f9;
  --demo: #047857;
  --demo-bg: #ecfdf5;
  --accent: #0f766e;
}}
* {{ box-sizing: border-box; }}
[hidden] {{ display: none !important; }}
body {{
  margin: 0;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Noto Sans SC", sans-serif;
  background: var(--bg);
  color: var(--ink);
  line-height: 1.55;
}}
.page {{ max-width: 1360px; margin: 0 auto; padding: 24px 20px 64px; }}
.hero {{
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 22px 24px;
  margin-bottom: 18px;
}}
.hero-top {{ display: flex; flex-wrap: wrap; gap: 12px; align-items: center; justify-content: space-between; }}
.hero h1 {{ margin: 0; font-size: 22px; letter-spacing: -0.01em; }}
.verdict {{ font-weight: 700; font-size: 13px; padding: 5px 12px; border-radius: 999px; letter-spacing: 0.03em; }}
.verdict-pass {{ background: #dcfce7; color: #166534; }}
.verdict-fail {{ background: #fee2e2; color: #991b1b; }}
.verdict-notrun {{ background: #e2e8f0; color: #334155; }}
.meta-grid {{
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 8px 16px;
  margin-top: 14px;
  font-size: 13px;
  color: var(--muted);
}}
.meta-grid strong {{ color: var(--ink); }}
.meta-grid code {{ background: #f1f5f9; padding: 1px 5px; border-radius: 4px; font-size: 12px; }}
.kpi-strip {{ display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 10px; margin-top: 16px; }}
.kpi {{ background: #f8fafc; border: 1px solid var(--border); border-radius: 10px; padding: 10px 12px; }}
.kpi .num {{ font-size: 22px; font-weight: 700; line-height: 1.1; }}
.kpi .lbl {{ font-size: 12px; color: var(--muted); margin-top: 4px; }}
.kpi-blocker .num {{ color: var(--blocker); }}
.kpi-friction .num {{ color: var(--friction); }}
.kpi-motion .num {{ color: var(--accent); }}
.banner {{ border-radius: 10px; padding: 11px 14px; font-size: 13px; margin-bottom: 14px; border: 1px solid; }}
.banner-warn {{ background: #fffbeb; border-color: #fde68a; color: #92400e; }}
.banner-info {{ background: #eff6ff; border-color: #bfdbfe; color: #1e40af; }}
.toolbar {{
  position: sticky; top: 0; z-index: 20;
  background: rgba(244, 246, 249, 0.94);
  backdrop-filter: blur(8px);
  padding: 10px 0;
  margin-bottom: 12px;
  display: flex; flex-wrap: wrap; gap: 8px; align-items: center; justify-content: space-between;
  border-bottom: 1px solid var(--border);
}}
.filters, .nav-links {{ display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }}
.filter-btn, .mini-btn {{
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--ink);
  font-size: 12px;
  padding: 5px 11px;
  border-radius: 999px;
  cursor: pointer;
}}
.filter-btn.active, .mini-btn.active {{ background: var(--ink); color: #ffffff; border-color: var(--ink); }}
.nav-links a {{ font-size: 12px; color: var(--accent); text-decoration: none; padding: 4px 8px; }}
.nav-links a:hover {{ text-decoration: underline; }}
.section {{ margin-top: 26px; }}
.section h2 {{ font-size: 18px; margin: 0 0 12px; }}
.subhead {{ font-size: 15px; margin: 18px 0 10px; color: var(--muted); display: flex; align-items: center; gap: 8px; }}
.finding-card {{
  background: var(--surface);
  border: 1px solid var(--border);
  border-left: 4px solid var(--border);
  border-radius: 12px;
  margin-bottom: 20px;
  overflow: hidden;
}}
.finding-card.sev-blocker {{ border-left-color: var(--blocker); }}
.finding-card.sev-friction {{ border-left-color: var(--friction); }}
.finding-card.sev-polish {{ border-left-color: var(--polish); }}
.card-head {{ padding: 16px 20px 12px; border-bottom: 1px solid var(--border); }}
.card-title-row {{ display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; }}
.fid {{ font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-weight: 700; font-size: 14px; color: var(--accent); }}
.card-head h3 {{ margin: 0; font-size: 17px; }}
.card-pills {{ display: flex; flex-wrap: wrap; gap: 6px; margin-top: 8px; }}
.pill {{ display: inline-block; font-size: 12px; padding: 2px 9px; border-radius: 999px; border: 1px solid var(--border); background: #f8fafc; }}
.pill.sev-blocker {{ background: var(--blocker-bg); color: var(--blocker); border-color: #fecaca; font-weight: 600; }}
.pill.sev-friction {{ background: var(--friction-bg); color: var(--friction); border-color: #fde68a; font-weight: 600; }}
.pill.sev-polish {{ background: var(--polish-bg); color: var(--polish); border-color: #cbd5e1; }}
.pill-tag {{ background: #eef2ff; color: #3730a3; border-color: #c7d2fe; font-weight: 600; }}
.pill-route {{ background: #f0fdfa; color: #115e59; border-color: #99f6e4; }}
.pill-demo {{ background: var(--demo-bg); color: var(--demo); border-color: #a7f3d0; font-weight: 700; }}
.pill-motion {{ background: #ecfeff; color: #155e75; border-color: #a5f3fc; }}
.pill-meta {{ color: var(--muted); }}
.visual-band {{ padding: 14px 20px 18px; background: #fafbfd; border-bottom: 1px solid var(--border); }}
.band-bar {{ display: flex; justify-content: space-between; align-items: center; margin-bottom: 10px; font-size: 13px; font-weight: 600; color: var(--muted); }}
.compare-switch {{ display: flex; gap: 6px; }}
.compare-grid {{ display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; align-items: start; }}
@media (max-width: 920px) {{ .compare-grid {{ grid-template-columns: 1fr; }} }}
.pane {{ background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 12px; }}
.pane-after {{ border-color: #a7f3d0; }}
.pane-title {{ font-size: 12px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.03em; color: var(--muted); margin-bottom: 8px; }}
.after-banner {{ display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin-bottom: 8px; }}
.method-tag {{ font-size: 12px; color: var(--muted); }}
.img-stage {{ position: relative; border: 1px solid var(--border); border-radius: 8px; overflow: hidden; background: #0f172a08; }}
.svg-wrap {{ position: relative; line-height: 0; }}
.stage-img, .stage-video {{ width: 100%; height: auto; display: block; border-radius: 6px; }}
.zoomable {{ cursor: zoom-in; }}
.ann-svg {{ position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }}
.ann-pins {{ position: absolute; inset: 0; pointer-events: none; }}
.ann-pin {{
  position: absolute; transform: translate(-50%, -50%);
  width: 22px; height: 22px; border-radius: 999px;
  color: #ffffff; border: 2px solid #ffffff;
  font-size: 11px; font-weight: 800; line-height: 1;
  display: inline-flex; align-items: center; justify-content: center;
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.35);
}}
.img-stage.hide-ann .ann-svg, .img-stage.hide-ann .ann-pins {{ opacity: 0; }}
.stage-tools {{ position: absolute; right: 8px; bottom: 8px; display: flex; gap: 6px; }}
.ann-legend {{ margin: 8px 0 0; padding: 0; list-style: none; font-size: 12px; display: flex; flex-direction: column; gap: 4px; }}
.ann-legend li {{ display: flex; align-items: flex-start; gap: 6px; }}
.ann-dot {{
  flex: 0 0 18px; height: 18px; border-radius: 999px; color: #fff;
  font-size: 11px; font-weight: 700; display: inline-flex; align-items: center; justify-content: center;
}}
.video-stage {{ display: flex; flex-direction: column; gap: 8px; }}
.ts-bar {{ display: flex; flex-wrap: wrap; gap: 6px; }}
.ts-chip {{
  display: inline-flex; align-items: center; gap: 5px;
  border: 1px solid var(--border); background: #f8fafc; color: var(--ink);
  border-radius: 6px; padding: 4px 8px; font-size: 12px; cursor: pointer;
}}
.ts-chip:hover {{ border-color: var(--accent); }}
.ts-static {{ cursor: default; }}
.ts-time {{ font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-weight: 700; color: var(--accent); }}
.filmstrip {{ display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 10px; }}
.film-frame {{ margin: 0; border: 1px solid var(--border); border-radius: 8px; overflow: hidden; background: #fff; }}
.film-head {{ display: flex; justify-content: space-between; padding: 4px 8px; background: #f8fafc; font-size: 11px; border-bottom: 1px solid var(--border); }}
.film-idx {{ color: var(--muted); }}
.film-frame img {{ width: 100%; display: block; }}
.film-frame figcaption {{ font-size: 11.5px; color: var(--muted); padding: 6px 8px; }}
.mockup-frame {{ width: 100%; border: 1px solid #a7f3d0; border-radius: 8px; background: #ffffff; }}
.media-cap {{ margin: 8px 0 0; font-size: 12.5px; color: var(--muted); }}
.meta-note {{ margin: 6px 0 0; font-size: 12px; color: var(--friction); }}
.demo-disclaimer {{
  margin: 8px 0 0; padding: 6px 9px; border-radius: 6px;
  background: var(--demo-bg); color: #065f46; font-size: 12px; border: 1px solid #a7f3d0;
}}
.unfeasible-box, .empty-box {{
  border: 1px dashed #cbd5e1; border-radius: 8px; padding: 14px;
  font-size: 13px; color: var(--muted); background: #f8fafc;
}}
.unfeasible-title {{ font-weight: 700; color: var(--ink); margin-bottom: 4px; }}
.slider-compare {{ margin: 8px auto 0; max-width: 960px; }}
.slider-box {{ position: relative; overflow: hidden; border-radius: 10px; border: 1px solid var(--border); user-select: none; }}
.slider-after {{ width: 100%; display: block; }}
.slider-before-clip {{ position: absolute; inset: 0 auto 0 0; overflow: hidden; }}
.slider-before-clip img {{ height: 100%; max-width: none; object-fit: cover; object-position: left top; display: block; }}
.slider-divider {{ position: absolute; top: 0; bottom: 0; width: 2px; background: #0f172a; pointer-events: none; }}
.slider-tag {{
  position: absolute; top: 10px; font-size: 11px; font-weight: 700; padding: 3px 8px;
  border-radius: 999px; background: rgba(15, 23, 42, 0.78); color: #ffffff; pointer-events: none;
}}
.slider-tag-left {{ left: 10px; }}
.slider-tag-right {{ right: 10px; background: rgba(4, 120, 87, 0.88); }}
.slider-range {{ width: 100%; margin-top: 8px; cursor: ew-resize; }}
.detail-grid {{ display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; padding: 16px 20px 18px; }}
@media (max-width: 920px) {{ .detail-grid {{ grid-template-columns: 1fr; }} }}
.detail-col h4 {{ margin: 0 0 8px; font-size: 14px; }}
.detail-summary {{ margin: 0 0 10px; font-size: 13.5px; }}
.criteria-row {{ display: flex; flex-wrap: wrap; gap: 5px; align-items: center; margin-bottom: 10px; }}
.criteria-lbl {{ font-size: 12px; color: var(--muted); }}
.persona-ref {{ background: #f8fafc; border: 1px solid var(--border); border-radius: 8px; padding: 10px 12px; margin-bottom: 8px; font-size: 12.5px; }}
.ref-head {{ margin-bottom: 6px; color: var(--muted); }}
.ref-head strong {{ color: var(--ink); }}
.ref-dl {{ margin: 0; display: grid; grid-template-columns: 64px 1fr; gap: 4px 8px; }}
.ref-dl dt {{ color: var(--muted); font-weight: 600; }}
.ref-dl dd {{ margin: 0; }}
.ref-dl dd.quote {{ color: #991b1b; font-weight: 500; }}
.change-list {{ margin: 0 0 10px; padding-left: 18px; font-size: 13px; }}
.change-list li {{ margin-bottom: 5px; }}
.disposal-line {{ margin: 0; font-size: 12.5px; color: var(--muted); }}
.tbl-wrap {{ overflow-x: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; }}
table {{ width: 100%; border-collapse: collapse; font-size: 13px; }}
th, td {{ padding: 10px 12px; border-bottom: 1px solid var(--border); text-align: left; vertical-align: top; }}
th {{ background: #f8fafc; font-weight: 600; white-space: nowrap; }}
tr:last-child td {{ border-bottom: none; }}
.notrun-list {{ background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 14px 18px 14px 32px; margin: 0; font-size: 13px; }}
.notrun-list li {{ margin-bottom: 6px; }}
.lightbox {{
  position: fixed; inset: 0; z-index: 100; background: rgba(15, 23, 42, 0.85);
  display: flex; align-items: center; justify-content: center; padding: 24px;
}}
.lightbox[hidden] {{ display: none; }}
.lightbox img {{ max-width: 95vw; max-height: 92vh; border-radius: 8px; background: #fff; }}
@media (prefers-reduced-motion: reduce) {{
  *, *::before, *::after {{ animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }}
}}
</style>
</head>
<body>
<main class="page">
  <header class="hero">
    <div class="hero-top">
      <h1>UX Acceptance 可视化报告：{_esc(data.get("scope", ""))}</h1>
      <span class="verdict {verdict_cls}">门禁结论：{_esc(verdict)}</span>
    </div>
    <div class="meta-grid">
      <div><strong>部署版本：</strong><code>{_esc(data.get("deployed_version", ""))}</code></div>
      <div><strong>门禁模式：</strong><code>{_esc(gate_mode)}</code></div>
      <div><strong>被测环境：</strong>{_esc(data.get("environment", ""))}</div>
      <div><strong>账号隔离：</strong>{_esc(data.get("account_isolation") or "独立账号与浏览器上下文")}</div>
      <div><strong>视觉检视：</strong>{_esc(data.get("visual_inspection") or "多模态视觉检视")}</div>
      <div><strong>资源打包：</strong><code>{_esc(mode)}</code></div>
    </div>
    {f'<p style="margin:10px 0 0;font-size:13px;color:var(--muted)">{_esc(data["gate_summary"])}</p>' if data.get("gate_summary") else ""}
    <div class="kpi-strip">
      <div class="kpi kpi-blocker"><div class="num">{len(blockers)}</div><div class="lbl">阻断目标（挡验收）</div></div>
      <div class="kpi kpi-friction"><div class="num">{friction_count}</div><div class="lbl">明显卡顿（非阻断）</div></div>
      <div class="kpi"><div class="num">{polish_count}</div><div class="lbl">体验瑕疵（非阻断）</div></div>
      <div class="kpi kpi-motion"><div class="num">{motion_count}</div><div class="lbl">状态变化动效类（M1–M4）</div></div>
      <div class="kpi"><div class="num">{len(data.get("fix_units") or [])}</div><div class="lbl">按根因合并回流单元</div></div>
    </div>
  </header>

  {sandbox_warn}
  {tooling_banner}

  <nav class="toolbar" aria-label="报告筛选与导航">
    <div class="filters">
      <button type="button" class="filter-btn active" data-filter="all">全部问题 ({len(findings)})</button>
      <button type="button" class="filter-btn" data-filter="阻断目标">阻断目标 ({len(blockers)})</button>
      <button type="button" class="filter-btn" data-filter="明显卡顿">明显卡顿 ({friction_count})</button>
      <button type="button" class="filter-btn" data-filter="体验瑕疵">体验瑕疵 ({polish_count})</button>
      <button type="button" class="filter-btn" data-filter="motion">动效类 M1–M4 ({motion_count})</button>
    </div>
    <div class="nav-links">
      <a href="#sec-findings">问题图解</a>
      <a href="#sec-gate">门禁条款</a>
      <a href="#sec-matrix">跨角色对比</a>
      <a href="#sec-units">回流单元</a>
      <a href="#sec-notrun">NOT_RUN</a>
    </div>
  </nav>

  <section id="sec-findings" class="section">
    <h2>3. 问题图解与优化前后对比（先分表定级，再按根因合并）</h2>
    <p class="media-cap" style="margin-bottom:12px">每条问题均展示「现状证据 → 为什么是问题 → 优化建议与优化后示意」。所有优化后素材均标注 <strong>建议示意，未实现</strong>，仅作改法参考，不替代真实修复与同一 Persona 复跑闭环。</p>

    <h3 class="subhead">3.1 阻断项（挡验收 / 挡合入）</h3>
    {blocker_cards or '<div class="empty-box">本次走查无阻断项。</div>'}

    <h3 class="subhead">3.2 非阻断项（可排期 / 可裁决）</h3>
    {non_blocker_cards or '<div class="empty-box">本次走查无非阻断项。</div>'}
  </section>

  {clauses_section}
  {matrix_section}
  {fix_section}
  {not_run_section}
</main>

<div class="lightbox" id="ux-lightbox" hidden role="dialog" aria-label="图片放大预览">
  <img src="" alt="">
</div>

<script>
(() => {{
  document.querySelectorAll('.filter-btn').forEach((btn) => {{
    btn.addEventListener('click', () => {{
      document.querySelectorAll('.filter-btn').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      const mode = btn.dataset.filter;
      document.querySelectorAll('.finding-card').forEach((card) => {{
        const show = mode === 'all' || (mode === 'motion' ? card.dataset.motion === '1' : card.dataset.severity === mode);
        card.hidden = !show;
      }});
    }});
  }});

  document.querySelectorAll('[data-toggle-svg]').forEach((btn) => {{
    btn.addEventListener('click', () => {{
      const stage = btn.closest('.img-stage');
      const hidden = stage.classList.toggle('hide-ann');
      btn.textContent = hidden ? '显示标注' : '隐藏标注';
    }});
  }});

  document.querySelectorAll('[data-toggle-ann]').forEach((btn) => {{
    btn.addEventListener('click', () => {{
      const stage = btn.closest('.img-stage');
      const img = stage.querySelector('img');
      const showRaw = stage.dataset.showing === 'ann';
      img.src = showRaw ? stage.dataset.rawSrc : stage.dataset.annSrc;
      stage.dataset.showing = showRaw ? 'raw' : 'ann';
      btn.textContent = showRaw ? '查看标注图' : '查看原图';
    }});
  }});

  document.querySelectorAll('[data-seek-target]').forEach((btn) => {{
    btn.addEventListener('click', () => {{
      const vid = document.getElementById(btn.dataset.seekTarget);
      if (!vid) return;
      vid.currentTime = Number(btn.dataset.seekSec || 0);
      vid.play().catch(() => {{}});
    }});
  }});

  document.querySelectorAll('.compare-switch').forEach((grp) => {{
    grp.addEventListener('click', (e) => {{
      const btn = e.target.closest('[data-compare-mode]');
      if (!btn) return;
      const band = grp.closest('.visual-band');
      const grid = band.querySelector('.compare-grid');
      const slider = band.querySelector('.slider-compare');
      grp.querySelectorAll('[data-compare-mode]').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      const isSlider = btn.dataset.compareMode === 'slider';
      grid.hidden = isSlider;
      slider.hidden = !isSlider;
      if (isSlider) {{
        const box = slider.querySelector('.slider-box');
        const img = slider.querySelector('.slider-before-clip img');
        if (box && img) img.style.width = box.clientWidth + 'px';
      }}
    }});
  }});

  document.querySelectorAll('.slider-range').forEach((range) => {{
    const sync = () => {{
      const wrap = range.closest('.slider-compare');
      const box = wrap.querySelector('.slider-box');
      const clip = box.querySelector('.slider-before-clip');
      const div = box.querySelector('.slider-divider');
      const img = clip.querySelector('img');
      img.style.width = box.clientWidth + 'px';
      clip.style.width = range.value + '%';
      div.style.left = range.value + '%';
    }};
    range.addEventListener('input', sync);
    window.addEventListener('resize', sync);
  }});

  const lb = document.getElementById('ux-lightbox');
  const lbImg = lb.querySelector('img');
  document.addEventListener('click', (e) => {{
    const img = e.target.closest('img.zoomable');
    if (img) {{
      lbImg.src = img.src;
      lbImg.alt = img.alt;
      lb.hidden = false;
    }}
  }});
  lb.addEventListener('click', () => {{ lb.hidden = true; lbImg.src = ''; }});
  document.addEventListener('keydown', (e) => {{ if (e.key === 'Escape') {{ lb.hidden = true; lbImg.src = ''; }} }});
}})();
</script>
</body>
</html>
"""


def _describe_media(entry: dict | None, *, is_after: bool) -> str:
    if not entry:
        return "—（体验瑕疵可选）"
    kind = entry.get("kind", "")
    if is_after:
        if kind == "unfeasible":
            return f"无法示意：{entry.get('reason', '')}"
        label = {
            "live_override_image": f"真页只读覆盖图 `{entry.get('file', '')}`",
            "live_override_video": f"真页只读覆盖录屏 `{entry.get('file', '')}`",
            "live_override_filmstrip": f"真页只读覆盖帧序列（{len(entry.get('frames') or [])} 帧）",
            "html_mockup": f"独立 HTML/CSS 小样（{entry.get('html_file') or '内联'}）",
        }.get(kind, kind)
        return f"{label}（**建议示意，未实现**）"
    if kind == "annotated_image":
        ann = f"`{entry['annotated_file']}`" if entry.get("annotated_file") else f"{len(entry.get('annotations') or [])} 处矢量标注"
        return f"原图 `{entry.get('raw_file', '')}` + {ann}"
    if kind == "video":
        ts = " / ".join(f"{t.get('time')} {t.get('label')}" for t in (entry.get("timestamps") or []))
        return f"录屏 `{entry.get('file', '')}`（{ts}）"
    if kind == "filmstrip":
        times = " → ".join(str(f.get("time", "")) for f in (entry.get("frames") or []))
        return f"帧序列（{len(entry.get('frames') or [])} 帧：{times}）"
    return kind


def render_markdown_summary(data: dict, *, html_path: Path, runtime_notes: list[str]) -> str:
    findings = data.get("findings") or []
    blockers = [f for f in findings if f.get("severity") == "阻断目标"]
    non_blockers = [f for f in findings if f.get("severity") != "阻断目标"]
    lines: list[str] = [
        f"## UX Acceptance：{data.get('scope', '')}",
        "",
        f"- 部署版本：`{data.get('deployed_version', '')}`；环境：{data.get('environment', '')}",
        f"- 门禁模式：`{data.get('gate_mode', '')}`（`preview-sandbox` 通过不代表真实外部依赖与生产质量验收通过）",
        f"- 名册与隔离：{data.get('roster_summary') or '见 roster.md'}；账号隔离：{data.get('account_isolation') or '独立'}；视觉检视：{data.get('visual_inspection') or '多模态视觉'}",
        f"- 门禁结论：**{data.get('gate_verdict', 'NOT_RUN')}**",
        f"- 可视化 HTML 报告：`{html_path}`（内嵌图文/动效对比；所有优化后素材均标注「建议示意，未实现」，不替代真实修复与同 Persona 复跑）",
    ]
    tooling = data.get("tooling") or {}
    notes = list(runtime_notes)
    if tooling.get("degradation_note"):
        notes.append(str(tooling["degradation_note"]))
    if notes:
        lines.append(f"- 媒体与工具降级：{'；'.join(dict.fromkeys(notes))}")

    if data.get("gate_clauses"):
        lines.extend(["", "### 1. 门禁条款", "", "| 条款 | 结果 | 依据 |", "|---|---|---|"])
        for c in data["gate_clauses"]:
            lines.append(f"| {c.get('clause', '')} | {c.get('result', '')} | {c.get('basis', '')} |")

    matrix = data.get("matrix") or {}
    if matrix.get("personas") and matrix.get("rows"):
        lines.extend(["", "### 2. 跨角色对比", ""])
        lines.append("| 功能 | " + " | ".join(str(p) for p in matrix["personas"]) + " |")
        lines.append("|---|" + "---|" * len(matrix["personas"]))
        for r in matrix["rows"]:
            lines.append("| " + str(r.get("feature", "")) + " | " + " | ".join(str(c) for c in (r.get("cells") or [])) + " |")

    def _table(title: str, items: list[dict]) -> None:
        lines.extend(["", f"#### {title}", ""])
        if not items:
            lines.append("无。")
            return
        lines.extend(
            [
                "| ID | 严重度 | 根因标签 | 问题 | 受影响 Persona | 现状证据 | 优化后示意 | 锚点 | 回流入口 |",
                "|---|---|---|---|---|---|---|---|---|",
            ]
        )
        for f in items:
            route = f"{f['route_target']}（{f['route_note']}）" if f.get("route_note") else f["route_target"]
            lines.append(
                f"| `{f['id']}` | {f['severity']} | `{f['root_cause_tag']}` | {f['title']} | "
                f"{'、'.join(f.get('affected_personas') or [])} | {_describe_media(f.get('before'), is_after=False)} | "
                f"{_describe_media(f.get('after'), is_after=True)} | `{f.get('anchor') or 'none'}` | {route} |"
            )

    lines.extend(["", "### 3. 问题清单（先分表定级，再按根因合并）"])
    _table("3.1 阻断项（挡验收 / 挡合入）", blockers)
    _table("3.2 非阻断项（可排期 / 可裁决）", non_blockers)

    if findings:
        lines.extend(["", "#### 问题图解与优化建议摘要"])
        for f in findings:
            why = f.get("why") or {}
            rec = f.get("recommendation") or {}
            lines.extend(["", f"##### {f['id']} {f['title']}"])
            lines.append(f"- 为什么是问题：{why.get('summary', '')}")
            for r in why.get("persona_refs") or []:
                lines.append(
                    f"  - 引用 {r['persona']} 节点 {r['node']}：预期「{r['expected']}」，实际「{r['actual']}」，即时感受：{r['feeling']}"
                )
            lines.append(f"- 现状证据：{_describe_media(f.get('before'), is_after=False)}")
            if rec:
                lines.append(f"- 优化建议：{rec.get('summary', '')}（{'；'.join(rec.get('changes') or [])}）")
            lines.append(f"- 优化后示意：{_describe_media(f.get('after'), is_after=True)}")
            lines.append(f"- 处置：{f.get('disposal') or '待回流处置'}")

    if data.get("fix_units"):
        lines.extend(
            [
                "",
                "### 4. 回流单元（按根因合并，分批收敛）",
                "",
                "| 修复单元 | 优先级 | 包含问题 | 根因标签 | 回流入口 | 复跑名单 | 关闭条件 |",
                "|---|---|---|---|---|---|---|",
            ]
        )
        for u in data["fix_units"]:
            lines.append(
                f"| `{u.get('id', '')}` | {u.get('priority', '')} | {'、'.join(f'`{x}`' for x in (u.get('findings') or []))} | "
                f"`{u.get('root_cause_tag', '')}` | {u.get('route_target', '')} | {u.get('rerun_personas', '')} | {u.get('close_condition', '')} |"
            )

    lines.extend(["", "### 5. 未运行项（NOT_RUN 与前置边界）", ""])
    for item in data.get("not_run") or ["none"]:
        lines.append(f"- {item}")
    lines.append("")
    return "\n".join(lines)


def build_report(
    manifest_path: Path,
    *,
    out_html: Path | None = None,
    out_md: Path | None = None,
    assets_mode: str = "inline",
    export_gif: bool = False,
    allow_invalid: bool = False,
) -> dict:
    audit_mod = _load_audit_module()
    audit_res = audit_mod.audit_visual_manifest(manifest_path)
    if not audit_res["ok"] and not allow_invalid:
        return {"ok": False, "audit": audit_res}

    data = json.loads(manifest_path.read_text(encoding="utf-8"))
    base_dir = manifest_path.parent
    default_root = base_dir.parent if base_dir.name == "visual" else base_dir
    html_path = out_html if out_html is not None else (default_root / "report.html")
    md_path = out_md if out_md is not None else (html_path.parent / "report-summary.md")

    runtime_notes: list[str] = []
    gif_map: dict[Path, Path] = {}
    ffmpeg_bin = probe_ffmpeg()
    has_videos = any(
        (f.get("before") or {}).get("kind") == "video" or (f.get("after") or {}).get("kind") == "live_override_video"
        for f in (data.get("findings") or [])
    )

    if export_gif and has_videos:
        if not ffmpeg_bin:
            runtime_notes.append("未检测到 ffmpeg，已自动降级保留 WebM/MP4 原视频或帧序列（未生成 GIF）")
        else:
            for f in data.get("findings") or []:
                for key, kind_val in (("before", "video"), ("after", "live_override_video")):
                    blk = f.get(key) or {}
                    if blk.get("kind") == kind_val and blk.get("file"):
                        vp = _resolve_path(blk["file"], base_dir).resolve()
                        gif_p = _convert_video_to_gif(vp, ffmpeg_bin)
                        if gif_p is not None:
                            gif_map[vp] = gif_p
                        else:
                            runtime_notes.append(f"ffmpeg 转换 {vp.name} 失败，已降级保留原视频")

    html_path.parent.mkdir(parents=True, exist_ok=True)
    md_path.parent.mkdir(parents=True, exist_ok=True)
    html_text = render_html(
        data,
        base_dir=base_dir,
        out_html=html_path,
        mode=assets_mode,
        gif_map=gif_map,
        runtime_notes=runtime_notes,
    )
    md_text = render_markdown_summary(data, html_path=html_path, runtime_notes=runtime_notes)
    html_path.write_text(html_text, encoding="utf-8")
    md_path.write_text(md_text, encoding="utf-8")

    return {
        "ok": True,
        "html_path": str(html_path),
        "md_path": str(md_path),
        "assets_mode": assets_mode,
        "ffmpeg": "available" if ffmpeg_bin else "missing",
        "gifs_created": len(gif_map),
        "runtime_notes": runtime_notes,
        "audit": audit_res,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", help="path to visual-report.json")
    parser.add_argument("--out-html", type=Path, default=None, help="output HTML file path")
    parser.add_argument("--out-md", type=Path, default=None, help="output Markdown summary file path")
    parser.add_argument(
        "--assets",
        choices=("inline", "relative"),
        default="inline",
        help="embed media as data URIs (inline, default) or link via relative paths",
    )
    parser.add_argument("--export-gif", action="store_true", help="attempt ffmpeg video-to-GIF conversion with automatic fallback")
    parser.add_argument("--allow-invalid", action="store_true", help="render even if visual audit fails")
    parser.add_argument("--json", action="store_true", dest="as_json", help="emit JSON output")
    args = parser.parse_args(argv)

    manifest_path = Path(args.manifest)
    if not manifest_path.is_file():
        msg = f"visual manifest not found: {manifest_path}"
        if args.as_json:
            print(json.dumps({"ok": False, "error": msg}, ensure_ascii=False))
        else:
            print(f"ERROR: {msg}", file=sys.stderr)
        return 2

    res = build_report(
        manifest_path,
        out_html=args.out_html,
        out_md=args.out_md,
        assets_mode=args.assets,
        export_gif=args.export_gif,
        allow_invalid=args.allow_invalid,
    )
    if args.as_json:
        print(json.dumps(res, ensure_ascii=False, indent=2))
    elif not res["ok"]:
        print(f"FAIL: visual audit failed with {len(res['audit']['errors'])} error(s):", file=sys.stderr)
        for err in res["audit"]["errors"]:
            print(f"- {err['file']} [{err['location']}]: {err['message']}", file=sys.stderr)
    else:
        print(
            f"OK: rendered {res['html_path']} and {res['md_path']} "
            f"(assets={res['assets_mode']}, ffmpeg={res['ffmpeg']}, gifs={res['gifs_created']})"
        )
        for note in res["runtime_notes"]:
            print(f"NOTE: {note}")
    return 0 if res["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
