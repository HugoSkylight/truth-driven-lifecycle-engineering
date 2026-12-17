#!/usr/bin/env python3
"""Mechanically audit ux-acceptance P-NN/record.md and visual report manifests; stdlib only."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import re
import sys

NODE_FIELDS = (
    "位置",
    "原本预期",
    "实际发生",
    "即时感受",
    "当时理解",
    "卡住时的反应",
    "证据",
)
END_FIELDS = (
    "目标达成",
    "最顺与最卡",
    "最打动与最想放弃",
    "下次还会用吗",
)

FEELING_RE = re.compile(r"^(?:清晰|困惑|烦躁|惊喜|放心|无感)\s*[:：]\s*\S")
STUCK_RE = re.compile(
    r"^(?:"
    r"(?:无|找帮助|放弃|投诉)(?:$|[（(：:；;，,。\s])"
    r"|继续试\s*[（(]\s*第\s*[1-9]\d*\s*次\s*[）)](?:$|[：:；;，,。\s])"
    r")"
)
GOAL_RE = re.compile(r"^(?:是|否)(?:$|[；;：:，,。\s])")
REUSE_RE = re.compile(r"^(?:会|看情况|不会)(?:$|[，,：:；;。\s])")

PERSONA_DIR_RE = re.compile(r"^P-(\d+)$")
FENCE_RE = re.compile(r"^\s*(`{3,}|~{3,})")
NODE_HEADING_RE = re.compile(r"^####\s+节点\s*(\d+)\s*[:：]\s*(.+?)\s*$")
END_HEADING_RE = re.compile(r"^####\s+(P-\d+)\s+结束输出\s*$")
ANY_H4_RE = re.compile(r"^####\s+")
TABLE_SEP_RE = re.compile(r"^:?-+:?$")
PLACEHOLDER_RE = re.compile(r"^<[^<>]+>$")

URL_RE = re.compile(r"https?://[^\s`'\"()（）、，；,;<>]+", re.I)
EVIDENCE_EXTS = (
    r"png|jpe?g|webp|gif|svg|bmp|avif|mp4|webm|mov|mp3|wav|"
    r"pdf|json|csv|txt|html?|xml|zip|tar|gz|log|har|md|docx?|xlsx?"
)
ABS_PATH_RE = re.compile(
    rf"(?<![A-Za-z0-9_:/])/(?:[^\s`'\"()（）、，；,;<>]+/)*[^\s`'\"()（）、，；,;<>]+\.(?:{EVIDENCE_EXTS})(?![A-Za-z0-9_-])",
    re.I,
)
REL_SLASH_PATH_RE = re.compile(
    rf"(?<![A-Za-z0-9_./:-])(?:\.{{1,2}}/)?(?:[A-Za-z0-9._-]+/)+[A-Za-z0-9][A-Za-z0-9._-]*\.(?:{EVIDENCE_EXTS})(?![A-Za-z0-9_-])",
    re.I,
)
BARE_FILE_RE = re.compile(
    rf"(?<![A-Za-z0-9_./:-])[A-Za-z0-9][A-Za-z0-9._-]*\.(?:{EVIDENCE_EXTS})(?![A-Za-z0-9_-])",
    re.I,
)

GATE_MODES = ("preview-sandbox", "staging-live")
GATE_VERDICTS = ("PASS", "FAIL", "NOT_RUN")
SEVERITIES = ("阻断目标", "明显卡顿", "体验瑕疵")
VISUAL_REQUIRED_SEVERITIES = ("阻断目标", "明显卡顿")
ROOT_CAUSE_TAGS = (
    "E1-系统代判",
    "E2-按需显现",
    "E3-代劳直达",
    "E4-全局一致",
    "E5-可感可撤",
    "E6-不打断心流",
    "E7-防误顺手",
    "E8-自解释",
    "M1-状态跳变",
    "M2-状态打架",
    "M3-屏外无感变化",
    "M4-闪烁抖动遮挡",
    "功能缺陷",
    "规则缺失",
    "诚实标识缺失",
    "其他",
)
MOTION_TAGS = ("M1-状态跳变", "M2-状态打架", "M3-屏外无感变化", "M4-闪烁抖动遮挡")
ROUTE_TARGETS = ("implement", "to-design", "to-story")
BEFORE_KINDS = ("annotated_image", "video", "filmstrip")
AFTER_KINDS = (
    "live_override_image",
    "live_override_video",
    "live_override_filmstrip",
    "html_mockup",
    "unfeasible",
)
ANNOTATION_TYPES = ("box", "arrow", "callout")
FFMPEG_STATES = ("available", "missing", "not_needed")
VIDEO_EXTS = (".webm", ".mp4", ".mov", ".gif")
FINDING_ID_RE = re.compile(r"^UX-\d{2,}$")
NODE_NUM_RE = re.compile(r"^\d+$")
UNFEASIBLE_PLACEHOLDER_RE = re.compile(r"^(?:n/?a|none|tbd|todo|misc|null|无|略|暂无|未知|待定)$", re.I)


def _strip_parentheticals(text: str) -> str:
    out: list[str] = []
    depth = 0
    for ch in text:
        if ch in "(（":
            depth += 1
        elif ch in ")）":
            depth = max(0, depth - 1)
        elif depth == 0:
            out.append(ch)
    return "".join(out)


def _split_table_row(line: str) -> list[str] | None:
    stripped = line.strip()
    if not (stripped.startswith("|") and stripped.endswith("|")):
        return None
    cells: list[str] = []
    buf: list[str] = []
    escaped = False
    for ch in stripped[1:-1]:
        if escaped:
            buf.append(ch)
            escaped = False
        elif ch == "\\":
            escaped = True
        elif ch == "|":
            cells.append("".join(buf).strip())
            buf = []
        else:
            buf.append(ch)
    if escaped:
        buf.append("\\")
    cells.append("".join(buf).strip())
    return cells


def _parse_kv_table(lines: list[str], header_keys: tuple[str, ...]) -> tuple[dict[str, str], list[str]]:
    fields: dict[str, str] = {}
    errors: list[str] = []
    for line in lines:
        cells = _split_table_row(line)
        if cells is None or len(cells) < 2:
            continue
        key = cells[0].strip()
        val = " | ".join(cells[1:]).strip()
        if not key:
            continue
        if key in header_keys and val in ("内容", "值", "说明"):
            continue
        if all(TABLE_SEP_RE.match(c) for c in cells if c):
            continue
        if key in fields:
            errors.append(f"duplicate field '{key}'")
            continue
        fields[key] = val
    return fields, errors


def _is_empty_value(val: str) -> bool:
    stripped = val.strip()
    return not stripped or bool(PLACEHOLDER_RE.match(stripped))


def _extract_evidence_paths(evidence: str) -> tuple[list[tuple[str, bool]], bool, str]:
    has_url = bool(URL_RE.search(evidence))
    cleaned = URL_RE.sub(" ", evidence)

    refs: list[tuple[int, str, bool]] = []
    covered: list[tuple[int, int]] = []

    def overlaps(start: int, end: int) -> bool:
        return any(s <= start < e or s < end <= e for s, e in covered)

    for m in ABS_PATH_RE.finditer(cleaned):
        covered.append((m.start(), m.end()))
        refs.append((m.start(), m.group(0), True))

    for m in REL_SLASH_PATH_RE.finditer(cleaned):
        if overlaps(m.start(), m.end()):
            continue
        covered.append((m.start(), m.end()))
        refs.append((m.start(), m.group(0), False))

    outer = _strip_parentheticals(cleaned)
    outer_covered: list[tuple[int, int]] = []
    for rx in (ABS_PATH_RE, REL_SLASH_PATH_RE):
        for m in rx.finditer(outer):
            outer_covered.append((m.start(), m.end()))
    for m in BARE_FILE_RE.finditer(outer):
        if any(s <= m.start() < e or s < m.end() <= e for s, e in outer_covered):
            continue
        refs.append((len(cleaned) + m.start(), m.group(0), False))

    refs.sort(key=lambda item: item[0])
    seen: set[str] = set()
    ordered: list[tuple[str, bool]] = []
    for _, raw, is_abs in refs:
        if raw not in seen:
            seen.add(raw)
            ordered.append((raw, is_abs))
    return ordered, has_url, cleaned


def _find_moved_hint(missing: Path) -> str | None:
    parent = missing.parent
    if not parent.is_dir():
        return None
    for candidate in sorted(parent.rglob(missing.name)):
        if candidate.is_file():
            return str(candidate.relative_to(parent))
    return None


def _validate_evidence(evidence: str, record_dir: Path) -> tuple[int, list[str]]:
    errors: list[str] = []
    refs, has_url, cleaned = _extract_evidence_paths(evidence)
    if not refs:
        stripped = re.sub(r"[\s`'\"()（）、，；,;：:.。-]+", "", cleaned)
        if not ((has_url or "URL" in evidence.upper()) and len(stripped) >= 6):
            errors.append("evidence must cite an existing non-empty file or URL with visible state")
        return 0, errors

    last_abs_dir: Path | None = None
    checked = 0
    for raw, is_abs in refs:
        checked += 1
        if is_abs:
            resolved = Path(raw)
            if resolved.parent.is_dir():
                last_abs_dir = resolved.parent
        else:
            candidate = record_dir / raw
            if not candidate.exists() and last_abs_dir is not None and (last_abs_dir / raw).exists():
                resolved = last_abs_dir / raw
            else:
                resolved = candidate

        if not resolved.exists():
            hint = _find_moved_hint(resolved)
            suffix = f" (found at {hint})" if hint else ""
            errors.append(f"missing evidence file: {raw}{suffix}")
        elif not resolved.is_file():
            errors.append(f"evidence path is not a file: {raw}")
        elif resolved.stat().st_size == 0:
            errors.append(f"empty evidence file (0 bytes): {raw}")
    return checked, errors


def audit_record(record_path: Path) -> dict:
    errors: list[dict[str, str]] = []
    rel_label = str(record_path)

    def add_err(location: str, message: str) -> None:
        errors.append({"file": rel_label, "location": location, "message": message})

    try:
        text = record_path.read_text(encoding="utf-8")
    except OSError as exc:
        add_err("file", f"unreadable record: {exc}")
        return {"file": rel_label, "nodes": 0, "evidence_files": 0, "ok": False, "errors": errors}

    sections: list[tuple[str, str, list[str]]] = []
    cur_kind: str | None = None
    cur_id = ""
    cur_lines: list[str] = []
    fence_marker: str | None = None

    def flush() -> None:
        if cur_kind is not None:
            sections.append((cur_kind, cur_id, cur_lines.copy()))

    for raw_line in text.splitlines():
        line = raw_line.rstrip("\r")
        fm = FENCE_RE.match(line)
        if fm:
            marker = fm.group(1)
            if fence_marker is None:
                fence_marker = marker[0] * len(marker)
            elif line.strip().startswith(fence_marker[0] * len(fence_marker)):
                fence_marker = None
            if cur_kind is not None:
                cur_lines.append(line)
            continue
        if fence_marker is not None:
            if cur_kind is not None:
                cur_lines.append(line)
            continue

        nm = NODE_HEADING_RE.match(line)
        if nm:
            flush()
            cur_kind, cur_id, cur_lines = "node", nm.group(1), []
            continue
        em = END_HEADING_RE.match(line)
        if em:
            flush()
            cur_kind, cur_id, cur_lines = "end", em.group(1), []
            continue
        if ANY_H4_RE.match(line):
            flush()
            cur_kind, cur_id, cur_lines = None, "", []
            continue
        if cur_kind is not None:
            cur_lines.append(line)
    flush()

    node_sections = [(sec_id, lines) for kind, sec_id, lines in sections if kind == "node"]
    end_sections = [(sec_id, lines) for kind, sec_id, lines in sections if kind == "end"]

    if not node_sections:
        add_err("document", "no '#### 节点 NN：...' sections found")

    seen_nodes: set[str] = set()
    evidence_count = 0
    for node_id, lines in node_sections:
        loc = f"节点 {node_id}"
        if node_id in seen_nodes:
            add_err(loc, f"duplicate node number '{node_id}'")
        seen_nodes.add(node_id)

        fields, table_errs = _parse_kv_table(lines, ("字段",))
        for msg in table_errs:
            add_err(loc, msg)

        for required in NODE_FIELDS:
            if required not in fields or _is_empty_value(fields[required]):
                add_err(loc, f"missing or empty field '{required}'")

        feeling = fields.get("即时感受", "")
        if feeling and not _is_empty_value(feeling) and not FEELING_RE.match(feeling):
            add_err(
                loc,
                f"invalid '即时感受' enum (expected 清晰/困惑/烦躁/惊喜/放心/无感 + '：' + quote): {feeling}",
            )

        stuck = fields.get("卡住时的反应", "")
        if stuck and not _is_empty_value(stuck) and not STUCK_RE.match(stuck):
            add_err(
                loc,
                f"invalid '卡住时的反应' enum (expected 无 / 继续试（第 N 次） / 找帮助 / 放弃 / 投诉): {stuck}",
            )

        evidence = fields.get("证据", "")
        if evidence and not _is_empty_value(evidence):
            checked, ev_errs = _validate_evidence(evidence, record_path.parent)
            evidence_count += checked
            for msg in ev_errs:
                add_err(loc, msg)

    if len(end_sections) == 0:
        add_err("结束输出", "missing '#### P-NN 结束输出' section")
    elif len(end_sections) > 1:
        add_err("结束输出", f"expected 1 end output section, found {len(end_sections)}")
    else:
        persona_id, lines = end_sections[0]
        loc = f"{persona_id} 结束输出"
        parent_name = record_path.parent.name
        if PERSONA_DIR_RE.match(parent_name) and parent_name != persona_id:
            add_err(loc, f"persona heading '{persona_id}' does not match directory '{parent_name}'")
        fields, table_errs = _parse_kv_table(lines, ("项",))
        for msg in table_errs:
            add_err(loc, msg)

        for required in END_FIELDS:
            if required not in fields or _is_empty_value(fields[required]):
                add_err(loc, f"missing or empty end-output item '{required}'")

        goal = fields.get("目标达成", "")
        if goal and not _is_empty_value(goal) and not GOAL_RE.match(goal):
            add_err(loc, f"invalid '目标达成' enum (expected leading 是 or 否): {goal}")

        reuse = fields.get("下次还会用吗", "")
        if reuse and not _is_empty_value(reuse) and not REUSE_RE.match(reuse):
            add_err(loc, f"invalid '下次还会用吗' enum (expected leading 会 / 看情况 / 不会): {reuse}")

    return {
        "file": rel_label,
        "persona": record_path.parent.name if PERSONA_DIR_RE.match(record_path.parent.name) else None,
        "nodes": len(node_sections),
        "node_ids": sorted(seen_nodes, key=lambda n: int(n)),
        "evidence_files": evidence_count,
        "ok": len(errors) == 0,
        "errors": errors,
    }


def _resolve_media_path(raw: str, base_dir: Path) -> Path:
    p = Path(raw)
    return p if p.is_absolute() else (base_dir / p)


def _check_nonempty_file(
    raw: object,
    base_dir: Path,
    loc: str,
    field: str,
    add_err,
    *,
    allowed_exts: tuple[str, ...] | None = None,
) -> Path | None:
    if not isinstance(raw, str) or _is_empty_value(raw):
        add_err(loc, f"missing or empty file path '{field}'")
        return None
    resolved = _resolve_media_path(raw, base_dir)
    if not resolved.exists():
        hint = _find_moved_hint(resolved)
        suffix = f" (found at {hint})" if hint else ""
        add_err(loc, f"missing {field} file: {raw}{suffix}")
        return None
    if not resolved.is_file():
        add_err(loc, f"{field} path is not a file: {raw}")
        return None
    if resolved.stat().st_size == 0:
        add_err(loc, f"empty {field} file (0 bytes): {raw}")
        return None
    if allowed_exts is not None and resolved.suffix.lower() not in allowed_exts:
        add_err(loc, f"{field} must use one of {', '.join(allowed_exts)}: {raw}")
        return None
    return resolved.resolve()


def _validate_timestamps(items: object, loc: str, field: str, add_err) -> None:
    if not isinstance(items, list) or not items:
        add_err(loc, f"missing or empty '{field}' timestamp markers for video")
        return
    for idx, item in enumerate(items, start=1):
        if not isinstance(item, dict):
            add_err(loc, f"{field}[{idx}] must be an object with 'time' and 'label'")
            continue
        if not isinstance(item.get("time"), str) or _is_empty_value(item["time"]):
            add_err(loc, f"{field}[{idx}] missing or empty 'time'")
        if not isinstance(item.get("label"), str) or _is_empty_value(item["label"]):
            add_err(loc, f"{field}[{idx}] missing or empty 'label'")


def _validate_frames(items: object, base_dir: Path, loc: str, field: str, add_err) -> int:
    if not isinstance(items, list) or len(items) < 2:
        add_err(loc, f"'{field}' filmstrip requires at least 2 frames")
        return 0
    checked = 0
    for idx, frame in enumerate(items, start=1):
        if not isinstance(frame, dict):
            add_err(loc, f"{field}[{idx}] must be an object with 'file', 'time', 'caption'")
            continue
        if _check_nonempty_file(frame.get("file"), base_dir, loc, f"{field}[{idx}].file", add_err) is not None:
            checked += 1
        if not isinstance(frame.get("time"), str) or _is_empty_value(frame["time"]):
            add_err(loc, f"{field}[{idx}] missing or empty 'time'")
        if not isinstance(frame.get("caption"), str) or _is_empty_value(frame["caption"]):
            add_err(loc, f"{field}[{idx}] missing or empty 'caption'")
    return checked


def _validate_annotations(items: object, loc: str, add_err) -> bool:
    if not isinstance(items, list) or not items:
        return False
    for idx, ann in enumerate(items, start=1):
        if not isinstance(ann, dict):
            add_err(loc, f"before.annotations[{idx}] must be an object")
            continue
        atype = ann.get("type")
        if atype not in ANNOTATION_TYPES:
            add_err(loc, f"invalid before.annotations[{idx}].type (expected {'/'.join(ANNOTATION_TYPES)}): {atype}")
        if not isinstance(ann.get("label"), str) or _is_empty_value(ann["label"]):
            add_err(loc, f"before.annotations[{idx}] missing or empty 'label'")
        coord_keys = ("x", "y", "w", "h") if atype == "box" else ("x1", "y1", "x2", "y2") if atype == "arrow" else ("x", "y")
        for ck in coord_keys:
            val = ann.get(ck)
            if not isinstance(val, (int, float)) or isinstance(val, bool) or not (0 <= val <= 100):
                add_err(loc, f"before.annotations[{idx}].{ck} must be a number in 0..100: {val}")
    return True


def audit_visual_manifest(
    manifest_path: Path,
    *,
    records_index: dict[str, set[int]] | None = None,
) -> dict:
    errors: list[dict[str, str]] = []
    label = str(manifest_path)
    base_dir = manifest_path.parent

    def add_err(location: str, message: str) -> None:
        errors.append({"file": label, "location": location, "message": message})

    if not manifest_path.exists():
        add_err("visual", f"missing visual manifest: {manifest_path}")
        return {"file": label, "findings": 0, "media_files": 0, "ok": False, "errors": errors}

    try:
        data = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        add_err("visual", f"invalid visual manifest JSON: {exc}")
        return {"file": label, "findings": 0, "media_files": 0, "ok": False, "errors": errors}

    if not isinstance(data, dict):
        add_err("visual", "visual manifest root must be a JSON object")
        return {"file": label, "findings": 0, "media_files": 0, "ok": False, "errors": errors}

    for req_str in ("scope", "deployed_version", "environment"):
        val = data.get(req_str)
        if not isinstance(val, str) or _is_empty_value(val):
            add_err("manifest", f"missing or empty top-level field '{req_str}'")

    gate_mode = data.get("gate_mode")
    if gate_mode not in GATE_MODES:
        add_err("manifest", f"invalid 'gate_mode' enum (expected {'/'.join(GATE_MODES)}): {gate_mode}")

    gate_verdict = data.get("gate_verdict")
    if gate_verdict not in GATE_VERDICTS:
        add_err("manifest", f"invalid 'gate_verdict' enum (expected {'/'.join(GATE_VERDICTS)}): {gate_verdict}")

    tooling = data.get("tooling")
    if tooling is not None:
        if not isinstance(tooling, dict):
            add_err("tooling", "'tooling' must be an object")
        else:
            ffmpeg_state = tooling.get("ffmpeg")
            if ffmpeg_state is not None and ffmpeg_state not in FFMPEG_STATES:
                add_err("tooling", f"invalid 'tooling.ffmpeg' enum (expected {'/'.join(FFMPEG_STATES)}): {ffmpeg_state}")
            if ffmpeg_state == "missing":
                note = tooling.get("degradation_note")
                if not isinstance(note, str) or _is_empty_value(note):
                    add_err("tooling", "tooling.ffmpeg is 'missing' but 'degradation_note' is empty")

    findings = data.get("findings")
    if not isinstance(findings, list):
        add_err("manifest", "'findings' must be a list")
        return {"file": label, "findings": 0, "media_files": 0, "ok": False, "errors": errors}

    seen_ids: set[str] = set()
    media_count = 0
    for idx, finding in enumerate(findings, start=1):
        if not isinstance(finding, dict):
            add_err(f"findings[{idx}]", "finding entry must be a JSON object")
            continue
        fid = finding.get("id")
        loc = fid if isinstance(fid, str) and fid else f"findings[{idx}]"
        if not isinstance(fid, str) or not FINDING_ID_RE.match(fid):
            add_err(loc, f"invalid finding id (expected UX-NN): {fid}")
        elif fid in seen_ids:
            add_err(loc, f"duplicate finding id '{fid}'")
        else:
            seen_ids.add(fid)

        if not isinstance(finding.get("title"), str) or _is_empty_value(finding["title"]):
            add_err(loc, "missing or empty 'title'")

        severity = finding.get("severity")
        if severity not in SEVERITIES:
            add_err(loc, f"invalid 'severity' enum (expected {'/'.join(SEVERITIES)}): {severity}")

        tag = finding.get("root_cause_tag")
        if tag not in ROOT_CAUSE_TAGS:
            add_err(loc, f"invalid 'root_cause_tag' enum: {tag}")

        route_target = finding.get("route_target")
        if route_target not in ROUTE_TARGETS:
            add_err(loc, f"invalid 'route_target' enum (expected {'/'.join(ROUTE_TARGETS)}): {route_target}")

        affected = finding.get("affected_personas")
        if not isinstance(affected, list) or not affected:
            add_err(loc, "missing or empty 'affected_personas'")
        else:
            for pid in affected:
                if not isinstance(pid, str) or not PERSONA_DIR_RE.match(pid):
                    add_err(loc, f"invalid persona id in 'affected_personas' (expected P-NN): {pid}")

        why = finding.get("why")
        if not isinstance(why, dict):
            add_err(loc, "missing 'why' object")
        else:
            if not isinstance(why.get("summary"), str) or _is_empty_value(why["summary"]):
                add_err(loc, "missing or empty 'why.summary'")
            refs = why.get("persona_refs")
            if not isinstance(refs, list) or not refs:
                add_err(loc, "missing or empty 'why.persona_refs'")
            else:
                for r_idx, ref in enumerate(refs, start=1):
                    if not isinstance(ref, dict):
                        add_err(loc, f"why.persona_refs[{r_idx}] must be an object")
                        continue
                    p_id = ref.get("persona")
                    n_id = str(ref.get("node", "")).strip()
                    if not isinstance(p_id, str) or not PERSONA_DIR_RE.match(p_id):
                        add_err(loc, f"why.persona_refs[{r_idx}].persona must match P-NN: {p_id}")
                    if not NODE_NUM_RE.match(n_id):
                        add_err(loc, f"why.persona_refs[{r_idx}].node must be a node number: {ref.get('node')}")
                    if (
                        records_index is not None
                        and isinstance(p_id, str)
                        and PERSONA_DIR_RE.match(p_id)
                        and NODE_NUM_RE.match(n_id)
                    ):
                        if p_id not in records_index:
                            add_err(loc, f"why.persona_refs[{r_idx}] cites unknown persona '{p_id}' not in audited records")
                        elif int(n_id) not in records_index[p_id]:
                            add_err(loc, f"why.persona_refs[{r_idx}] cites unknown node {n_id} in {p_id}/record.md")
                    for r_field in ("expected", "actual", "feeling"):
                        rv = ref.get(r_field)
                        if not isinstance(rv, str) or _is_empty_value(rv):
                            add_err(loc, f"why.persona_refs[{r_idx}] missing or empty '{r_field}'")
                    feeling = ref.get("feeling")
                    if isinstance(feeling, str) and not _is_empty_value(feeling) and not FEELING_RE.match(feeling):
                        add_err(
                            loc,
                            f"why.persona_refs[{r_idx}] invalid 'feeling' enum (expected 清晰/困惑/烦躁/惊喜/放心/无感 + '：' + quote): {feeling}",
                        )

        required_visual = severity in VISUAL_REQUIRED_SEVERITIES
        raw_before_resolved: Path | None = None

        before = finding.get("before")
        if before is None:
            if required_visual:
                add_err(loc, f"severity '{severity}' requires 'before' visual evidence")
        elif not isinstance(before, dict):
            add_err(loc, "'before' must be an object")
        else:
            bkind = before.get("kind")
            if bkind not in BEFORE_KINDS:
                add_err(loc, f"invalid 'before.kind' enum (expected {'/'.join(BEFORE_KINDS)}): {bkind}")
            elif bkind == "annotated_image":
                raw_before_resolved = _check_nonempty_file(before.get("raw_file"), base_dir, loc, "before.raw_file", add_err)
                if raw_before_resolved is not None:
                    media_count += 1
                ann_file_raw = before.get("annotated_file")
                has_ann_file = isinstance(ann_file_raw, str) and not _is_empty_value(ann_file_raw)
                has_ann_vec = _validate_annotations(before.get("annotations"), loc, add_err)
                if has_ann_file:
                    ann_resolved = _check_nonempty_file(ann_file_raw, base_dir, loc, "before.annotated_file", add_err)
                    if ann_resolved is not None:
                        media_count += 1
                        if raw_before_resolved is not None and ann_resolved == raw_before_resolved:
                            add_err(loc, "before.annotated_file must not overwrite before.raw_file (preserve raw screenshot)")
                if not has_ann_file and not has_ann_vec:
                    add_err(loc, "before.kind 'annotated_image' requires either 'annotated_file' or non-empty 'annotations'")
                if tag in MOTION_TAGS:
                    fallback = before.get("motion_fallback_reason")
                    if not isinstance(fallback, str) or _is_empty_value(fallback):
                        add_err(
                            loc,
                            f"motion tag '{tag}' should use before.kind 'video' or 'filmstrip' (or provide non-empty 'motion_fallback_reason')",
                        )
            elif bkind == "video":
                v_resolved = _check_nonempty_file(
                    before.get("file"),
                    base_dir,
                    loc,
                    "before.file",
                    add_err,
                    allowed_exts=VIDEO_EXTS,
                )
                if v_resolved is not None:
                    media_count += 1
                _validate_timestamps(before.get("timestamps"), loc, "before.timestamps", add_err)
            elif bkind == "filmstrip":
                media_count += _validate_frames(before.get("frames"), base_dir, loc, "before.frames", add_err)

        rec = finding.get("recommendation")
        if rec is None:
            if required_visual:
                add_err(loc, f"severity '{severity}' requires 'recommendation'")
        elif not isinstance(rec, dict):
            add_err(loc, "'recommendation' must be an object")
        else:
            if not isinstance(rec.get("summary"), str) or _is_empty_value(rec["summary"]):
                add_err(loc, "missing or empty 'recommendation.summary'")
            changes = rec.get("changes")
            if not isinstance(changes, list) or not changes or any(not isinstance(c, str) or _is_empty_value(c) for c in changes):
                add_err(loc, "'recommendation.changes' must be a non-empty list of concrete change items")

        after = finding.get("after")
        if after is None:
            if required_visual:
                add_err(loc, f"severity '{severity}' requires 'after' proposal (or kind='unfeasible' with reason)")
        elif not isinstance(after, dict):
            add_err(loc, "'after' must be an object")
        else:
            akind = after.get("kind")
            if akind not in AFTER_KINDS:
                add_err(loc, f"invalid 'after.kind' enum (expected {'/'.join(AFTER_KINDS)}): {akind}")
            elif akind == "unfeasible":
                reason = after.get("reason")
                if not isinstance(reason, str) or _is_empty_value(reason):
                    add_err(loc, "after.kind 'unfeasible' requires non-empty 'reason'")
                else:
                    stripped_reason = reason.strip()
                    if len(stripped_reason) < 10 or UNFEASIBLE_PLACEHOLDER_RE.match(stripped_reason):
                        add_err(loc, f"after.reason too short or placeholder (min 10 chars, concrete explanation): {reason}")
            else:
                disclaimer = after.get("disclaimer")
                if not isinstance(disclaimer, str) or "建议示意" not in disclaimer or "未实现" not in disclaimer:
                    add_err(loc, "after proposal must carry 'disclaimer' stating both '建议示意' and '未实现'")
                if akind == "live_override_image":
                    a_resolved = _check_nonempty_file(after.get("file"), base_dir, loc, "after.file", add_err)
                    if a_resolved is not None:
                        media_count += 1
                        if raw_before_resolved is not None and a_resolved == raw_before_resolved:
                            add_err(loc, "after.file must not point to the same file as before.raw_file")
                elif akind == "live_override_video":
                    a_resolved = _check_nonempty_file(
                        after.get("file"),
                        base_dir,
                        loc,
                        "after.file",
                        add_err,
                        allowed_exts=VIDEO_EXTS,
                    )
                    if a_resolved is not None:
                        media_count += 1
                    _validate_timestamps(after.get("timestamps"), loc, "after.timestamps", add_err)
                elif akind == "live_override_filmstrip":
                    media_count += _validate_frames(after.get("frames"), base_dir, loc, "after.frames", add_err)
                elif akind == "html_mockup":
                    html_file = after.get("html_file")
                    html_inline = after.get("html")
                    has_file = isinstance(html_file, str) and not _is_empty_value(html_file)
                    has_inline = isinstance(html_inline, str) and not _is_empty_value(html_inline)
                    if has_file:
                        if _check_nonempty_file(html_file, base_dir, loc, "after.html_file", add_err) is not None:
                            media_count += 1
                    if not has_file and not has_inline:
                        add_err(loc, "after.kind 'html_mockup' requires 'html_file' or non-empty inline 'html'")
                    if not isinstance(after.get("caption"), str) or _is_empty_value(after["caption"]):
                        add_err(loc, "after.kind 'html_mockup' requires non-empty 'caption'")

    return {
        "file": label,
        "findings": len(findings),
        "media_files": media_count,
        "ok": len(errors) == 0,
        "errors": errors,
    }


def audit_target(target: Path, *, visual_manifest: Path | None = None, check_visual: bool = False) -> dict:
    if not target.exists():
        raise ValueError(f"target path does not exist: {target}")

    if target.is_file() and target.suffix.lower() == ".json":
        vis = audit_visual_manifest(target)
        return {
            "ok": vis["ok"],
            "target": str(target),
            "records": [],
            "visual": vis,
            "errors": list(vis["errors"]),
        }

    records: list[dict] = []
    errors: list[dict[str, str]] = []
    records_index: dict[str, set[int]] = {}

    if target.is_file():
        res = audit_record(target)
        records.append(res)
        errors.extend(res["errors"])
        if res["persona"]:
            records_index[res["persona"]] = {int(n) for n in res["node_ids"]}
    else:
        persona_dirs = sorted(
            (p for p in target.iterdir() if p.is_dir() and PERSONA_DIR_RE.match(p.name)),
            key=lambda p: int(PERSONA_DIR_RE.match(p.name).group(1)),
        )
        if persona_dirs:
            for pdir in persona_dirs:
                rec = pdir / "record.md"
                if not rec.is_file():
                    err = {"file": str(rec), "location": pdir.name, "message": "missing record.md"}
                    records.append(
                        {
                            "file": str(rec),
                            "persona": pdir.name,
                            "nodes": 0,
                            "node_ids": [],
                            "evidence_files": 0,
                            "ok": False,
                            "errors": [err],
                        }
                    )
                    errors.append(err)
                else:
                    res = audit_record(rec)
                    records.append(res)
                    errors.extend(res["errors"])
                    records_index[pdir.name] = {int(n) for n in res["node_ids"]}
        elif (target / "record.md").is_file():
            res = audit_record(target / "record.md")
            records.append(res)
            errors.extend(res["errors"])
        else:
            errors.append({"file": str(target), "location": "target", "message": "no P-NN/record.md found"})

    visual_res: dict | None = None
    if check_visual or visual_manifest is not None:
        default_dir = target.parent if target.is_file() else target
        manifest_path = visual_manifest if visual_manifest is not None else (default_dir / "visual" / "visual-report.json")
        visual_res = audit_visual_manifest(
            manifest_path,
            records_index=records_index if records_index else None,
        )
        errors.extend(visual_res["errors"])

    ok = len(errors) == 0 and len(records) > 0 and (visual_res is None or visual_res["ok"])
    report: dict = {
        "ok": ok,
        "target": str(target),
        "records": records,
        "errors": errors,
    }
    if visual_res is not None:
        report["visual"] = visual_res
    return report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "target",
        help="path to UX acceptance directory (containing P-NN/record.md), a single record.md, or a visual-report.json",
    )
    parser.add_argument(
        "--visual",
        nargs="?",
        const="__DEFAULT__",
        default=None,
        metavar="MANIFEST",
        help="also audit visual report manifest (default: <target>/visual/visual-report.json)",
    )
    parser.add_argument("--json", action="store_true", dest="as_json", help="emit JSON audit report")
    args = parser.parse_args(argv)

    check_visual = args.visual is not None
    visual_manifest = None if args.visual in (None, "__DEFAULT__") else Path(args.visual)

    try:
        report = audit_target(Path(args.target), visual_manifest=visual_manifest, check_visual=check_visual)
    except ValueError as exc:
        if args.as_json:
            print(json.dumps({"ok": False, "errors": [{"file": args.target, "location": "target", "message": str(exc)}]}, ensure_ascii=False))
        else:
            print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    if args.as_json:
        print(json.dumps(report, ensure_ascii=False, indent=2))
    else:
        total_nodes = sum(r["nodes"] for r in report["records"])
        total_files = sum(r["evidence_files"] for r in report["records"])
        status = "PASS" if report["ok"] else "FAIL"
        visual_part = ""
        if "visual" in report:
            v = report["visual"]
            visual_part = f", {v['findings']} visual finding(s), {v['media_files']} visual media file(s)"
        print(
            f"{status}: audited {len(report['records'])} record(s), {total_nodes} node(s), "
            f"{total_files} evidence file ref(s){visual_part}, {len(report['errors'])} error(s)"
        )
        for err in report["errors"]:
            print(f"- {err['file']} [{err['location']}]: {err['message']}")
    return 0 if report["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
