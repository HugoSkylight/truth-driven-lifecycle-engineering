from __future__ import annotations

import re
import unittest
from pathlib import Path

SKILL_DIR = Path(__file__).resolve().parents[1]
SKILLS_DIR = SKILL_DIR.parent
PLUGIN_ROOT = SKILLS_DIR.parent
PRINCIPLES_SKILL_DIR = SKILLS_DIR / "engineering-principles"
PLAYBOOKS_SKILL_DIR = SKILLS_DIR / "engineering-playbooks"

EXPECTED_PLAYBOOKS = {
    "bug-fix",
    "perf-issue",
    "hillclimb",
    "runtime-forensics",
    "trace-forensics",
    "prototype",
    "visual-parity",
    "babysit",
    "chain-audit",
    "session-pickup",
    "pause-safely",
    "authoring-a-skill",
    "eval",
}

EXPECTED_WORKFLOWS = {
    "swarm",
    "arena",
    "council",
    "interrogate",
    "no-comments",
    "benchmark-checklist",
    "show-me-your-work",
    "bugbot-triage",
}

EXPECTED_PRINCIPLES = {
    "laziness-protocol",
    "foundational-thinking",
    "redesign-from-first-principles",
    "attack-the-premise",
    "subtract-before-you-add",
    "minimize-reader-load",
    "outcome-oriented-execution",
    "experience-first",
    "exhaust-the-design-space",
    "build-the-lever",
    "model-the-domain",
    "boundary-discipline",
    "type-system-discipline",
    "make-operations-idempotent",
    "migrate-callers-then-delete-legacy-apis",
    "separate-before-serializing-shared-state",
    "pull-complexity-down",
    "fail-closed-by-default",
    "bound-every-resource",
    "expand-and-contract",
    "prove-it-works",
    "fix-root-causes",
    "sequence-verifiable-units",
    "test-behavior-not-implementation",
    "make-tests-deterministic",
    "explain-the-number",
    "make-failures-diagnosable",
    "design-for-rollback",
    "guard-the-context-window",
    "never-block-on-the-human",
    "encode-lessons-in-structure",
}

FORBIDDEN_RUNTIME_TOKENS = (
    ".agents/pstack",
    ".agents/tstack",
    ".agents/playbooks",
    ".agents/ssot.json",
    "pstack-models.md",
    "pstack:poteto-agent",
    "pstack:comment-sicko",
    "check-playbooks.mjs",
    "check-plan.mjs",
    "resume.mjs",
    "worktree-audit.mjs",
    "~/.claude/orchestrate",
    "https://github.com/<owner>/<repo>/pull/",
)

OVERLAY_PATCH_DIRECTIVE = re.compile(r'^\s*-\s*\*\*(Replace|After|Before|In)\*\*\s+"', re.MULTILINE)
MD_LINK = re.compile(r"\[[^\]]+\]\(([^)]+)\)")
FENCE_BLOCK = re.compile(r"^(`{3,}|~{3,}).*?^\1[ \t]*$", re.MULTILINE | re.DOTALL)


def strip_fences(text: str) -> str:
    return FENCE_BLOCK.sub("", text)


def check_relative_links(md_path: Path) -> list[str]:
    text = strip_fences(md_path.read_text(encoding="utf-8"))
    broken: list[str] = []
    for raw_target in MD_LINK.findall(text):
        target = raw_target.strip().split()[0]
        if target.startswith(("http://", "https://", "mailto:", "#")):
            continue
        rel_part = target.split("#", 1)[0]
        if not rel_part:
            continue
        resolved = (md_path.parent / rel_part).resolve()
        if not resolved.exists():
            broken.append(f"{md_path.relative_to(PLUGIN_ROOT)} -> {raw_target}")
    return broken


class LayoutTests(unittest.TestCase):
    def test_retired_vendor_and_overlay_paths_absent(self):
        for retired in (".agents/pstack", ".agents/tstack", ".agents/playbooks", ".agents/ssot.json"):
            self.assertFalse((PLUGIN_ROOT / retired).exists(), f"retired path still exists: {retired}")

    def test_standalone_playbooks_complete_and_not_overlay_patches(self):
        playbooks_dir = PLAYBOOKS_SKILL_DIR / "playbooks"
        self.assertTrue(playbooks_dir.is_dir())
        actual = {p.stem for p in playbooks_dir.glob("*.md")}
        self.assertEqual(actual, EXPECTED_PLAYBOOKS)
        router_text = (PLAYBOOKS_SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
        for stem in sorted(EXPECTED_PLAYBOOKS):
            path = playbooks_dir / f"{stem}.md"
            body = path.read_text(encoding="utf-8")
            self.assertFalse(
                body.startswith("---\n"),
                f"{path.name} must be standalone Markdown without YAML frontmatter",
            )
            self.assertIsNone(
                OVERLAY_PATCH_DIRECTIVE.search(body),
                f"{path.name} still contains fragile overlay patch directives",
            )
            self.assertIn(
                f"playbooks/{stem}.md",
                router_text,
                f"engineering-playbooks/SKILL.md does not route 1-hop to playbooks/{stem}.md",
            )

    def test_workflow_cards_complete_and_not_registered_as_duplicate_skills(self):
        workflows_dir = SKILL_DIR / "workflows"
        self.assertTrue(workflows_dir.is_dir())
        actual = {p.stem for p in workflows_dir.glob("*.md")}
        self.assertEqual(actual, EXPECTED_WORKFLOWS)
        for stem in sorted(EXPECTED_WORKFLOWS):
            path = workflows_dir / f"{stem}.md"
            body = path.read_text(encoding="utf-8")
            self.assertFalse(
                body.startswith("---\n"),
                f"{path.name} must not carry skill YAML frontmatter",
            )
            self.assertTrue(body.lstrip().startswith("# "), f"{path.name} missing H1 title")

    def test_principles_leaf_tree_complete_and_linked_single_hop(self):
        leaf_dir = PRINCIPLES_SKILL_DIR / "principles"
        self.assertTrue(leaf_dir.is_dir())
        actual = {p.stem for p in leaf_dir.glob("*.md")}
        self.assertEqual(actual, EXPECTED_PRINCIPLES)
        ep_index = (PRINCIPLES_SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
        card = (SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
        for slug in sorted(EXPECTED_PRINCIPLES):
            self.assertFalse(slug.startswith("principle-"))
            leaf = leaf_dir / f"{slug}.md"
            body = leaf.read_text(encoding="utf-8")
            self.assertFalse(
                body.startswith("---\n"),
                f"principles/{slug}.md must not carry skill YAML frontmatter",
            )
            self.assertIn(f"principles/{slug}.md", ep_index)
            self.assertIn(f"`{slug}`", card, f"truth-mode card must inline principle {slug}")

    def test_card_fits_the_entry_budget(self):
        text = (SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
        cjk = len(re.findall(r"[\u3000-\u9fff\uff00-\uffef]", text))
        estimated_tokens = cjk * 0.9 + (len(text) - cjk) / 3.6
        self.assertLessEqual(estimated_tokens, 2000, f"truth-mode card grew to ~{estimated_tokens:.0f} tokens")

    def test_no_legacy_runtime_tokens_in_mode_or_principles_docs(self):
        docs = [
            *SKILL_DIR.glob("SKILL.md"),
            SKILL_DIR / "worker.md",
            *(SKILL_DIR / "workflows").glob("*.md"),
            *(SKILL_DIR / "references").glob("*.md"),
            PLAYBOOKS_SKILL_DIR / "SKILL.md",
            *(PLAYBOOKS_SKILL_DIR / "playbooks").glob("*.md"),
            PRINCIPLES_SKILL_DIR / "SKILL.md",
            *(PRINCIPLES_SKILL_DIR / "principles").glob("*.md"),
        ]
        self.assertGreaterEqual(len(docs), 45)
        for doc in docs:
            text = doc.read_text(encoding="utf-8")
            for token in FORBIDDEN_RUNTIME_TOKENS:
                self.assertNotIn(token, text, f"{doc.relative_to(PLUGIN_ROOT)} still mentions {token!r}")

    def test_all_relative_links_resolve_in_truth_mode_and_principles(self):
        broken: list[str] = []
        for root in (SKILL_DIR, PRINCIPLES_SKILL_DIR):
            for md_path in sorted(root.rglob("*.md")):
                broken.extend(check_relative_links(md_path))
        self.assertEqual(broken, [])

    def test_all_tdle_skills_relative_links_resolve(self):
        broken: list[str] = []
        for md_path in sorted(SKILLS_DIR.rglob("*.md")):
            broken.extend(check_relative_links(md_path))
        self.assertEqual(broken, [])

    def test_chain_audit_parallel_branch_triggers(self):
        audit = (PLAYBOOKS_SKILL_DIR / "playbooks" / "chain-audit.md").read_text(encoding="utf-8")
        triggers = audit.split("## 触发条件与定位", 1)[1].split("**执行形态**", 1)[0]
        with self.subTest("two branches sharing a module"):
            self.assertIn("同一主题下，至少两条并行分支共改同一共享模块即触发。", triggers)
            self.assertNotRegex(triggers, r"合入顺序敏感|重复计数|diff 膨胀")
        with self.subTest("disjoint changes without another trigger"):
            self.assertIn("写面互斥且未命中其他条件时，不触发。", triggers)

    def test_chain_audit_and_multi_agent_handoff_governance_contract(self):
        chain_audit = (PLAYBOOKS_SKILL_DIR / "playbooks" / "chain-audit.md").read_text(encoding="utf-8")
        truth_mode = (SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
        swarm = (SKILL_DIR / "workflows" / "swarm.md").read_text(encoding="utf-8")
        pause_safely = (PLAYBOOKS_SKILL_DIR / "playbooks" / "pause-safely.md").read_text(encoding="utf-8")
        session_pickup = (PLAYBOOKS_SKILL_DIR / "playbooks" / "session-pickup.md").read_text(encoding="utf-8")

        self.assertIn("playbooks/chain-audit.md", truth_mode)
        for marker in (
            "跨 MR 接缝契约漂移",
            "跨 MR 性能与资源级联放大",
            "跨服务退役与旧路径闭环",
            "并行分支拓扑与写面互斥",
            "去重并集 diff",
            "多代理 Swarm 集成 Owner 制",
            "长会话上下文退化与交接治理",
            "LIVE_UNVERIFIED",
            "docker volume prune -f",
        ):
            self.assertIn(marker, chain_audit)

        self.assertIn("集成 Owner 制", swarm)
        self.assertIn("跨切片死代码与未用导出横扫", swarm)
        self.assertIn("stall", swarm)

        for marker in ("长会话上下文退化信号", "docker volume prune -f", "原生 Issue 进度评论或已接受 SSOT"):
            self.assertIn(marker, pause_safely)
        self.assertIn("原生 Issue 进度评论或已接受 SSOT", session_pickup)

        for text in (chain_audit, truth_mode, swarm, pause_safely, session_pickup):
            self.assertNotRegex(text, re.compile(r"![0-9]{4}|#[0-9]{4}"))


if __name__ == "__main__":
    unittest.main()
