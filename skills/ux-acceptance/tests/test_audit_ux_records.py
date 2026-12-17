from __future__ import annotations

import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "scripts/audit-ux-records.py"
RENDER_SCRIPT = Path(__file__).resolve().parents[1] / "scripts/render-ux-report.py"
TINY_PNG = (
    b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01"
    b"\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\xcf\xc0"
    b"\x00\x00\x03\x01\x01\x00\x18\xdd\x8d\xb0\x00\x00\x00\x00IEND\xaeB`\x82"
)


def make_record(
    persona: str = "P-01",
    *,
    feeling: str = "清晰：「入口很好找。」",
    stuck: str = "无",
    evidence: str = "01-home.png（可见主按钮）",
    goal: str = "是；完成目标并下载文件",
    reuse: str = "会，因为流程顺畅",
    extra_node: str = "",
    drop_field: str | None = None,
    drop_end_item: str | None = None,
    omit_end: bool = False,
) -> str:
    node_rows = [
        ("位置", "https://example.invalid/app"),
        ("原本预期", "我以为会看到明显的主入口"),
        ("实际发生", "实际上首屏按钮清晰可见"),
        ("即时感受", feeling),
        ("当时理解", "我把它理解为单工具工作台"),
        ("卡住时的反应", stuck),
        ("证据", evidence),
    ]
    end_rows = [
        ("目标达成", goal),
        ("最顺与最卡", "最顺：节点 01，入口清晰；最卡：无"),
        ("最打动与最想放弃", "最打动：响应快；最想放弃：无"),
        ("下次还会用吗", reuse),
    ]
    lines = [f"# {persona} 测试角色 走查记录", "", "#### 节点 01：进入首页", "", "| 字段 | 内容 |", "|---|---|"]
    for key, val in node_rows:
        if key == drop_field:
            continue
        lines.append(f"| {key} | {val} |")
    if extra_node:
        lines.extend(["", extra_node.strip()])
    if not omit_end:
        lines.extend(["", f"#### {persona} 结束输出", "", "| 项 | 内容 |", "|---|---|"])
        for key, val in end_rows:
            if key == drop_end_item:
                continue
            lines.append(f"| {key} | {val} |")
    return "\n".join(lines) + "\n"


class AuditUxRecordsTest(unittest.TestCase):
    def setUp(self):
        td = tempfile.TemporaryDirectory()
        self.addCleanup(td.cleanup)
        self.root = Path(td.name).resolve()

    def run_audit(self, target: Path, *, expected: int = 0, as_json: bool = True):
        cmd = [sys.executable, str(SCRIPT), str(target)]
        if as_json:
            cmd.append("--json")
        res = subprocess.run(cmd, capture_output=True, text=True, encoding="utf-8", check=False)
        self.assertEqual(res.returncode, expected, res.stdout + res.stderr)
        return json.loads(res.stdout) if as_json else res.stdout

    def write_persona(self, persona: str, text: str, files: dict[str, bytes] | None = None) -> Path:
        pdir = self.root / persona
        pdir.mkdir(parents=True, exist_ok=True)
        for rel, data in (files or {}).items():
            fpath = pdir / rel
            fpath.parent.mkdir(parents=True, exist_ok=True)
            fpath.write_bytes(data)
        rec = pdir / "record.md"
        rec.write_text(text, encoding="utf-8")
        return rec

    def test_valid_records_with_files_and_url_only_evidence_pass(self):
        self.write_persona(
            "P-01",
            make_record(
                "P-01",
                stuck="继续试（第 2 次）：重试提交",
                evidence=f"{self.root / 'P-01/01-home.png'}、02-step.png；dl/clip.mp4（可见按钮「下载 preview.pdf」）",
            ),
            files={"01-home.png": b"PNGDATA", "02-step.png": b"PNGDATA", "dl/clip.mp4": b"MP4DATA"},
        )
        self.write_persona(
            "P-02",
            make_record(
                "P-02",
                feeling="困惑：「看不清按钮状态。」",
                stuck="找帮助（点击右上角帮助链接）",
                evidence="https://example.invalid/tool（可见禁用按钮与错误文案）",
                goal="否；停在节点 01",
                reuse="看情况，因为提示不够明确",
            ),
        )
        report = self.run_audit(self.root, expected=0)
        self.assertTrue(report["ok"])
        self.assertEqual(len(report["records"]), 2)
        self.assertEqual(report["records"][0]["evidence_files"], 3)
        self.assertEqual(report["records"][1]["evidence_files"], 0)
        text_out = self.run_audit(self.root, expected=0, as_json=False)
        self.assertIn("PASS:", text_out)

    def test_catches_missing_and_empty_evidence_files_with_moved_hint(self):
        self.write_persona(
            "P-01",
            make_record(
                "P-01",
                evidence=f"{self.root / 'P-01/01-home.png'}；{self.root / 'P-01/clip.mp4'}；02-empty.png",
            ),
            files={"01-home.png": b"PNGDATA", "02-empty.png": b"", "dl/clip.mp4": b"MP4DATA"},
        )
        report = self.run_audit(self.root, expected=1)
        self.assertFalse(report["ok"])
        msgs = [e["message"] for e in report["errors"]]
        self.assertTrue(any("missing evidence file" in m and "clip.mp4" in m and "dl/clip.mp4" in m for m in msgs), msgs)
        self.assertTrue(any("empty evidence file" in m and "02-empty.png" in m for m in msgs), msgs)

    def test_rejects_invalid_enums_and_missing_fields(self):
        self.write_persona(
            "P-01",
            make_record(
                "P-01",
                feeling="放心但打折：「有瑕疵。」",
                stuck="继续试：没写次数",
                evidence="01-home.png",
                goal="部分达成：一半成功",
                reuse="也许吧",
                drop_field="当时理解",
                drop_end_item="最顺与最卡",
            ),
            files={"01-home.png": b"PNGDATA"},
        )
        report = self.run_audit(self.root, expected=1)
        msgs = "\n".join(e["message"] for e in report["errors"])
        for needle in (
            "missing or empty field '当时理解'",
            "invalid '即时感受' enum",
            "invalid '卡住时的反应' enum",
            "missing or empty end-output item '最顺与最卡'",
            "invalid '目标达成' enum",
            "invalid '下次还会用吗' enum",
        ):
            self.assertIn(needle, msgs)

    def test_rejects_missing_record_missing_end_and_bad_target(self):
        (self.root / "P-01").mkdir()
        self.write_persona("P-02", make_record("P-02", evidence="01.png", omit_end=True), files={"01.png": b"X"})
        report = self.run_audit(self.root, expected=1)
        msgs = "\n".join(e["message"] for e in report["errors"])
        self.assertIn("missing record.md", msgs)
        self.assertIn("missing '#### P-NN 结束输出'", msgs)

        empty_dir = self.root / "empty"
        empty_dir.mkdir()
        empty_report = self.run_audit(empty_dir, expected=1)
        self.assertIn("no P-NN/record.md found", empty_report["errors"][0]["message"])

        self.run_audit(self.root / "does-not-exist", expected=2)

    def _base_manifest(self, findings: list[dict], tooling: dict | None = None) -> dict:
        m = {
            "schema_version": 1,
            "scope": "测试交付 PR #1",
            "deployed_version": "abc1234",
            "environment": "http://127.0.0.1:4101",
            "gate_mode": "preview-sandbox",
            "gate_verdict": "FAIL",
            "findings": findings,
            "not_run": ["真实 AI API：本地沙箱未接通"],
        }
        if tooling is not None:
            m["tooling"] = tooling
        return m

    def test_visual_manifest_passes_with_record_crosscheck_and_optional_polish(self):
        extra = "\n".join(
            [
                "#### 节点 02：点击生成观察进度",
                "",
                "| 字段 | 内容 |",
                "|---|---|",
                "| 位置 | https://example.invalid/app |",
                "| 原本预期 | 我以为按钮旁会立即显示进度 |",
                "| 实际发生 | 实际上按钮只变灰，进度在屏外 |",
                "| 即时感受 | 烦躁：「点了没反应。」 |",
                "| 当时理解 | 我以为卡死了 |",
                "| 卡住时的反应 | 继续试（第 2 次）：再点一次 |",
                "| 证据 | 02-progress.png |",
            ]
        )
        self.write_persona(
            "P-01",
            make_record("P-01", evidence="01-home.png", extra_node=extra),
            files={"01-home.png": TINY_PNG, "02-progress.png": TINY_PNG},
        )
        vdir = self.root / "visual"
        vdir.mkdir()
        (vdir / "after-01.png").write_bytes(TINY_PNG)
        (vdir / "frame-0.png").write_bytes(TINY_PNG)
        (vdir / "frame-1.png").write_bytes(TINY_PNG)
        manifest = self._base_manifest(
            [
                {
                    "id": "UX-01",
                    "title": "导出扩展名与内容不符",
                    "severity": "阻断目标",
                    "root_cause_tag": "功能缺陷",
                    "route_target": "implement",
                    "anchor": "US-0001/AC-01",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "导出 .png 实际为 SVG XML。",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "下载真实 PNG",
                                "actual": "拿到 SVG 文本",
                                "feeling": "困惑：「文件打不开。」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "annotated_image",
                        "raw_file": "../P-01/01-home.png",
                        "annotations": [{"type": "box", "x": 10, "y": 20, "w": 30, "h": 15, "label": "裁切区域"}],
                    },
                    "recommendation": {"summary": "改为 Canvas 栅格化真实 PNG", "changes": ["导出前栅格化为 image/png"]},
                    "after": {
                        "kind": "live_override_image",
                        "file": "after-01.png",
                        "disclaimer": "建议示意，未实现",
                    },
                },
                {
                    "id": "UX-02",
                    "title": "提交后进度在屏外无感知",
                    "severity": "明显卡顿",
                    "root_cause_tag": "M3-屏外无感变化",
                    "route_target": "to-design",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "点击后按钮旁无任何反馈。",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "02",
                                "expected": "按钮旁立即反馈",
                                "actual": "按钮仅静默变灰",
                                "feeling": "烦躁：「点了没反应。」",
                            }
                        ],
                        "motion_criteria": ["1-解释因果而非装饰"],
                    },
                    "before": {
                        "kind": "filmstrip",
                        "frames": [
                            {"file": "frame-0.png", "time": "0.0s", "caption": "点击提交"},
                            {"file": "frame-1.png", "time": "0.5s", "caption": "按钮静默变灰，视口无进度"},
                        ],
                    },
                    "recommendation": {"summary": "按钮内联展示进度胶囊", "changes": ["150ms 过渡显示 spinner 与状态文案"]},
                    "after": {
                        "kind": "html_mockup",
                        "html": "<button>Generating…</button>",
                        "caption": "内联加载态示意",
                        "disclaimer": "建议示意，未实现（小样演示）",
                    },
                },
                {
                    "id": "UX-03",
                    "title": "真实模型推理画质不可在沙箱预览",
                    "severity": "明显卡顿",
                    "root_cause_tag": "E8-自解释",
                    "route_target": "implement",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "缺少线上模型画质说明。",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "清楚区分沙箱与真实画质",
                                "actual": "未说明",
                                "feeling": "困惑：「不知道线上效果。」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "annotated_image",
                        "raw_file": "../P-01/01-home.png",
                        "annotations": [{"type": "callout", "x": 50, "y": 50, "label": "缺少说明"}],
                    },
                    "recommendation": {"summary": "接通真 API 后补样张", "changes": ["预发环境补真实样张对比"]},
                    "after": {
                        "kind": "unfeasible",
                        "reason": "依赖未接通的线上真实推理模型，禁止用图像生成伪造优化后成片。",
                    },
                },
                {
                    "id": "UX-04",
                    "title": "次要术语可读性偏低",
                    "severity": "体验瑕疵",
                    "root_cause_tag": "E2-按需显现",
                    "route_target": "implement",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "页脚出现内部技术词。",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "直白中文/英文说明",
                                "actual": "出现 quantization",
                                "feeling": "困惑：「看不懂这个词。」",
                            }
                        ],
                    },
                },
            ]
        )
        (vdir / "visual-report.json").write_text(json.dumps(manifest, ensure_ascii=False), encoding="utf-8")

        res = subprocess.run(
            [sys.executable, str(SCRIPT), str(self.root), "--visual", "--json"],
            capture_output=True,
            text=True,
            encoding="utf-8",
            check=False,
        )
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        report = json.loads(res.stdout)
        self.assertTrue(report["ok"])
        self.assertEqual(report["visual"]["findings"], 4)
        self.assertGreaterEqual(report["visual"]["media_files"], 5)

    def test_visual_audit_rejects_missing_evidence_bad_enums_raw_overwrite_and_bad_refs(self):
        self.write_persona("P-01", make_record("P-01", evidence="01-home.png"), files={"01-home.png": TINY_PNG})
        vdir = self.root / "visual"
        vdir.mkdir()
        manifest = self._base_manifest(
            [
                {
                    "id": "UX-01",
                    "title": "阻断缺现状和优化示意",
                    "severity": "阻断目标",
                    "root_cause_tag": "功能缺陷",
                    "route_target": "implement",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "缺素材",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "99",
                                "expected": "正常",
                                "actual": "异常",
                                "feeling": "困惑：「坏了。」",
                            }
                        ],
                    },
                },
                {
                    "id": "UX-02",
                    "title": "覆盖原图且伪造生图且无动效降级理由",
                    "severity": "明显卡顿",
                    "root_cause_tag": "M2-状态打架",
                    "route_target": "to-design",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "状态打架",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "单态",
                                "actual": "双态并存",
                                "feeling": "烦躁：「很乱。」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "annotated_image",
                        "raw_file": "../P-01/01-home.png",
                        "annotated_file": "../P-01/01-home.png",
                    },
                    "recommendation": {"summary": "修状态机", "changes": ["先判额度再渲染"]},
                    "after": {"kind": "ai_generated_image", "file": "../P-01/01-home.png"},
                },
                {
                    "id": "UX-03",
                    "title": "占位无法示意理由与缺免责声明",
                    "severity": "明显卡顿",
                    "root_cause_tag": "E8-自解释",
                    "route_target": "implement",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "缺文案",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "清晰",
                                "actual": "模糊",
                                "feeling": "困惑：「看不懂。」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "annotated_image",
                        "raw_file": "../P-01/01-home.png",
                        "annotations": [{"type": "box", "x": 1, "y": 1, "w": 10, "h": 10, "label": "问题点"}],
                    },
                    "recommendation": {"summary": "补文案", "changes": ["按钮旁标注成本"]},
                    "after": {"kind": "unfeasible", "reason": "n/a"},
                },
                {
                    "id": "UX-04",
                    "title": "缺建议示意免责声明",
                    "severity": "明显卡顿",
                    "root_cause_tag": "E5-可感可撤",
                    "route_target": "implement",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "无反馈",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "有反馈",
                                "actual": "无变化",
                                "feeling": "困惑：「点没点上？」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "annotated_image",
                        "raw_file": "../P-01/01-home.png",
                        "annotations": [{"type": "callout", "x": 10, "y": 10, "label": "按钮"}],
                    },
                    "recommendation": {"summary": "加反馈", "changes": ["文字改为 Copied"]},
                    "after": {"kind": "html_mockup", "html": "<div>已修复</div>", "caption": "示意", "disclaimer": "已修复完成"},
                },
            ],
            tooling={"ffmpeg": "missing"},
        )
        (vdir / "visual-report.json").write_text(json.dumps(manifest, ensure_ascii=False), encoding="utf-8")

        res = subprocess.run(
            [sys.executable, str(SCRIPT), str(self.root), "--visual", "--json"],
            capture_output=True,
            text=True,
            encoding="utf-8",
            check=False,
        )
        self.assertEqual(res.returncode, 1, res.stdout + res.stderr)
        msgs = "\n".join(e["message"] for e in json.loads(res.stdout)["errors"])
        for needle in (
            "requires 'before' visual evidence",
            "requires 'after' proposal",
            "cites unknown node 99",
            "must not overwrite before.raw_file",
            "motion tag 'M2-状态打架' should use before.kind 'video' or 'filmstrip'",
            "invalid 'after.kind' enum",
            "after.reason too short or placeholder",
            "stating both '建议示意' and '未实现'",
            "tooling.ffmpeg is 'missing' but 'degradation_note' is empty",
        ):
            self.assertIn(needle, msgs)

    def test_render_visual_report_inline_relative_and_ffmpeg_degradation(self):
        vdir = self.root / "visual"
        vdir.mkdir()
        (vdir / "before.png").write_bytes(TINY_PNG)
        (vdir / "after.png").write_bytes(TINY_PNG)
        (vdir / "clip.webm").write_bytes(b"\x1a\x45\xdf\xa3WEBMFAKE")
        manifest = self._base_manifest(
            [
                {
                    "id": "UX-01",
                    "title": "静态图文问题",
                    "severity": "阻断目标",
                    "root_cause_tag": "功能缺陷",
                    "route_target": "implement",
                    "anchor": "US-0001/AC-01",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "裁切严重",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "01",
                                "expected": "完整显示",
                                "actual": "底条被裁",
                                "feeling": "困惑：「看不全。」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "annotated_image",
                        "raw_file": "before.png",
                        "annotations": [{"type": "box", "x": 10, "y": 50, "w": 40, "h": 15, "label": "裁切位置"}],
                    },
                    "recommendation": {"summary": "移到画布外", "changes": ["增加底栏外边距"]},
                    "after": {"kind": "live_override_image", "file": "after.png", "disclaimer": "建议示意，未实现"},
                },
                {
                    "id": "UX-02",
                    "title": "动效录屏降级测试",
                    "severity": "明显卡顿",
                    "root_cause_tag": "M3-屏外无感变化",
                    "route_target": "to-design",
                    "affected_personas": ["P-01"],
                    "why": {
                        "summary": "进度在屏外",
                        "persona_refs": [
                            {
                                "persona": "P-01",
                                "node": "02",
                                "expected": "按钮旁可见加载",
                                "actual": "按钮静默变灰",
                                "feeling": "烦躁：「像卡死了。」",
                            }
                        ],
                    },
                    "before": {
                        "kind": "video",
                        "file": "clip.webm",
                        "timestamps": [{"time": "0.4s", "label": "按钮静默变灰"}],
                    },
                    "recommendation": {"summary": "内联加载态", "changes": ["按钮内展示 spinner"]},
                    "after": {
                        "kind": "html_mockup",
                        "html": "<button>Loading...</button>",
                        "caption": "CSS 过渡小样",
                        "disclaimer": "建议示意，未实现",
                    },
                },
            ]
        )
        mpath = vdir / "visual-report.json"
        mpath.write_text(json.dumps(manifest, ensure_ascii=False), encoding="utf-8")

        import os

        env = {**os.environ, "UX_REPORT_DISABLE_FFMPEG": "1"}
        res = subprocess.run(
            [
                sys.executable,
                str(RENDER_SCRIPT),
                str(mpath),
                "--export-gif",
                "--json",
            ],
            capture_output=True,
            text=True,
            encoding="utf-8",
            env=env,
            check=False,
        )
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        out = json.loads(res.stdout)
        self.assertTrue(out["ok"])
        self.assertEqual(out["ffmpeg"], "missing")
        self.assertTrue(any("ffmpeg" in n for n in out["runtime_notes"]))

        html_text = Path(out["html_path"]).read_text(encoding="utf-8")
        md_text = Path(out["md_path"]).read_text(encoding="utf-8")
        self.assertIn("data:image/png;base64,", html_text)
        self.assertIn("data:video/webm;base64,", html_text)
        self.assertIn("建议示意，未实现", html_text)
        self.assertIn("未检测到 ffmpeg", html_text)
        self.assertIn("未检测到 ffmpeg", md_text)
        self.assertIn("UX-01", md_text)
        self.assertIn("UX-02", md_text)

        rel_html = self.root / "report-rel.html"
        rel_res = subprocess.run(
            [sys.executable, str(RENDER_SCRIPT), str(mpath), "--assets", "relative", "--out-html", str(rel_html)],
            capture_output=True,
            text=True,
            encoding="utf-8",
            check=False,
        )
        self.assertEqual(rel_res.returncode, 0, rel_res.stdout + rel_res.stderr)
        rel_text = rel_html.read_text(encoding="utf-8")
        self.assertIn('src="visual/before.png"', rel_text)
        self.assertIn('src="visual/after.png"', rel_text)
        self.assertNotIn("data:image/png;base64,", rel_text)


if __name__ == "__main__":
    unittest.main()
