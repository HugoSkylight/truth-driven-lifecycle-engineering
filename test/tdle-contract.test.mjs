import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import { parse as parseYaml } from "yaml";

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SKILLS_DIR = path.join(REPO_ROOT, "skills");

const EXPECTED_SKILLS = [
  "clarity",
  "code-review",
  "engineering-playbooks",
  "engineering-principles",
  "implement",
  "retro",
  "ship-workflow",
  "to-architecture",
  "to-contract",
  "to-design",
  "to-outcome",
  "to-plan",
  "to-story",
  "truth-mode",
  "unslop",
  "ux-acceptance",
];

const EXPECTED_PYTHON_TEST_FILES = [
  "skills/ship-workflow/scripts/issue_desc_edit_test.py",
  "skills/truth-mode/tests/test_layout.py",
  "skills/ux-acceptance/tests/test_audit_ux_records.py",
].sort();

const ALLOWED_PYTHON_FILES = [
  "skills/ship-workflow/scripts/issue-desc-edit.py",
  "skills/ship-workflow/scripts/issue_desc_edit_test.py",
  "skills/truth-mode/tests/test_layout.py",
  "skills/ux-acceptance/scripts/audit-ux-records.py",
  "skills/ux-acceptance/scripts/render-ux-report.py",
  "skills/ux-acceptance/tests/test_audit_ux_records.py",
].sort();

const ALLOWED_PYTHON_SCRIPTS = new Set([
  "ship-workflow/scripts/issue-desc-edit.py",
  "ux-acceptance/scripts/audit-ux-records.py",
  "ux-acceptance/scripts/render-ux-report.py",
]);

const SKIP_DIRS = new Set([".git", "node_modules", "__pycache__"]);

function relativePosix(root, file) {
  return path.relative(root, file).split(path.sep).join("/");
}

function walkFiles(dir) {
  const results = [];
  const ignoredDistDir = path.join(REPO_ROOT, "cli", "dist");
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (full === ignoredDistDir) continue;
    if (entry.isDirectory()) {
      results.push(...walkFiles(full));
    } else if (entry.isFile() || (entry.isSymbolicLink() && fs.statSync(full, { throwIfNoEntry: false })?.isFile())) {
      results.push(full);
    }
  }
  return results;
}

const FRONTMATTER_RE = /^---\r?\n([\s\S]+?)\r?\n---/;
const FENCE_RE = /^(`{3,}|~{3,}).*?^\1[ \t]*$/gms;
const MD_LINK_RE = /\[[^\]]+\]\(([^)]+)\)/g;

function stripBom(s) {
  return s.length > 0 && s.charCodeAt(0) === 0xfeff ? s.slice(1) : s;
}

function findHeadingCollisions(text) {
  const lines = stripBom(text).replace(/\r\n/g, "\n").split("\n");
  const seen = new Map();
  let fence = null;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const fenceMatch = line.match(/^ {0,3}(`{3,}|~{3,})(.*)$/);
    if (fenceMatch) {
      const marker = fenceMatch[1];
      const rest = fenceMatch[2];
      const char = marker[0];
      const length = marker.length;
      if (fence === null) {
        fence = { char, length };
      } else if (fence.char === char && length >= fence.length && rest.trim() === "") {
        fence = null;
      }
      continue;
    }
    if (fence !== null) continue;
    // Only H1-H3: H4+ headings are structural sublabels in reference files and excluded intentionally.
    const headingMatch = line.match(/^(#{1,3})\s+(.+?)\s*$/);
    if (!headingMatch) continue;
    const heading = headingMatch[2].trim();
    if (!seen.has(heading)) seen.set(heading, []);
    seen.get(heading).push(i + 1);
  }
  const collisions = [];
  for (const [heading, linenos] of seen) {
    if (linenos.length > 1) collisions.push({ heading, lines: linenos });
  }
  return collisions;
}

function walkMarkdownFiles(dir) {
  const results = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...walkMarkdownFiles(full));
    } else if (entry.isFile() && entry.name.endsWith(".md")) {
      results.push(full);
    }
  }
  return results;
}

function walkPythonTestDirs(dir) {
  const results = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...walkPythonTestDirs(full));
    } else if (entry.isFile() && (/^test_.*\.py$/.test(entry.name) || /_test\.py$/.test(entry.name))) {
      results.push({ dir: path.dirname(full), file: entry.name });
    }
  }
  return results;
}

test("TDLE ships the exact closed set of 16 skills with valid YAML frontmatter and aligned manifest versions", () => {
  const actual = fs
    .readdirSync(SKILLS_DIR, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort();

  assert.deepEqual(actual, EXPECTED_SKILLS);

  for (const dirname of actual) {
    const skillMdPath = path.join(SKILLS_DIR, dirname, "SKILL.md");
    assert.ok(fs.existsSync(skillMdPath), `missing SKILL.md for ${dirname}`);
    const text = fs.readFileSync(skillMdPath, "utf8");
    const match = text.match(FRONTMATTER_RE);
    assert.ok(match, `${dirname}/SKILL.md missing YAML frontmatter`);
    const parsed = parseYaml(match[1]);
    assert.equal(parsed.name, dirname, `${dirname}/SKILL.md name must match directory name`);
    assert.equal(typeof parsed.description, "string");
    assert.ok(parsed.description.trim().length > 0, `${dirname}/SKILL.md description must be non-empty`);
  }

  const rootPkg = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, "package.json"), "utf8"));
  const claudePlugin = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, ".claude-plugin/plugin.json"), "utf8"));
  const claudeMarket = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, ".claude-plugin/marketplace.json"), "utf8"));
  const codexPlugin = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, ".codex-plugin/plugin.json"), "utf8"));

  assert.match(rootPkg.version, /^\d+\.\d+\.\d+$/);
  assert.equal(claudePlugin.version, rootPkg.version);
  assert.equal(codexPlugin.version, rootPkg.version);
  assert.equal(claudeMarket.plugins[0].version, rootPkg.version);

  assert.equal(rootPkg.license, "MIT");
  assert.equal(claudePlugin.license, "MIT");
  assert.equal(codexPlugin.license, "MIT");
  assert.ok(fs.existsSync(path.join(REPO_ROOT, "LICENSE")), "LICENSE must exist");
  assert.ok(fs.existsSync(path.join(REPO_ROOT, "NOTICE.md")), "NOTICE.md must exist");
  assert.match(fs.readFileSync(path.join(REPO_ROOT, "LICENSE"), "utf8"), /MIT License/);
  assert.match(fs.readFileSync(path.join(REPO_ROOT, "NOTICE.md"), "utf8"), /Lauren Tan/);
});

test("implementation and bug-fix guidance require one regression test per verified problem", () => {
  const implement = fs.readFileSync(path.join(SKILLS_DIR, "implement/SKILL.md"), "utf8");
  const bugFix = fs.readFileSync(path.join(SKILLS_DIR, "engineering-playbooks/playbooks/bug-fix.md"), "utf8");
  assert.match(implement, /逐问题回归闭环/);
  assert.match(implement, /每个条目都必须绑定至少一个可区分的自动化用例/);
  assert.match(bugFix, /每个问题都要保留原失败信号/);
  assert.match(bugFix, /对应的正常或恢复路径/);
});

test("implement preflight detects repo lint/quality thresholds and forwards them in delegation briefs", () => {
  const implement = fs.readFileSync(path.join(SKILLS_DIR, "implement/SKILL.md"), "utf8");
  const coder = fs.readFileSync(
    path.join(SKILLS_DIR, "implement/references/personas/contract-coder.md"),
    "utf8",
  );
  assert.match(implement, /仓库 Lint 与代码质量预检/);
  assert.match(implement, /数值阈值/);
  assert.match(implement, /随 brief 透传|规则、数值阈值、配置路径指针与受影响验证命令/);
  assert.match(coder, /仓库 Lint 与代码质量规则摘要/);
  assert.match(coder, /主动满足 brief 透传的 lint 规则与代码质量数值阈值/);
});

test("implement decouples code-review and unslop and hands off next-step choice to user or external orchestrator", () => {
  const implement = fs.readFileSync(path.join(SKILLS_DIR, "implement/SKILL.md"), "utf8");
  const validation = fs.readFileSync(path.join(SKILLS_DIR, "implement/references/validation.md"), "utf8");
  assert.match(implement, /不内嵌 `unslop` 与 `code-review`/);
  assert.match(implement, /交由用户按需选择/);
  assert.match(implement, /外层编排/);
  assert.match(implement, /本地默认不重复跑全量变异/);
  assert.match(validation, /本地开发与首次推分支前默认不重复运行全量变异/);
  assert.doesNotMatch(implement, /按风险分级评审/);
  assert.doesNotMatch(implement, /Multica/i);
});

test("scenario derivation and code-review enforce production reachability, fault budget, and blast-radius bounds", () => {
  const designMethod = fs.readFileSync(
    path.join(SKILLS_DIR, "truth-mode/references/design-method.md"),
    "utf8",
  );
  const toContract = fs.readFileSync(path.join(SKILLS_DIR, "to-contract/SKILL.md"), "utf8");
  const codeReview = fs.readFileSync(path.join(SKILLS_DIR, "code-review/SKILL.md"), "utf8");
  const rubric = fs.readFileSync(
    path.join(SKILLS_DIR, "code-review/references/review-rubric.md"),
    "utf8",
  );
  assert.match(designMethod, /### 场景推导与爆炸半径边界/);
  assert.match(designMethod, /真实入口可达/);
  assert.match(designMethod, /单故障预算/);
  assert.match(designMethod, /爆炸半径对等/);
  assert.match(toContract, /账本场景准入（防假想合成膨胀）/);
  assert.match(codeReview, /生产可达性门槛（反合成复现陷阱）/);
  assert.match(rubric, /白盒合成注入反例/);
});

test("independent review enforces blind isolation without implementer explanation narrative", () => {
  const codeReview = fs.readFileSync(path.join(SKILLS_DIR, "code-review/SKILL.md"), "utf8");
  const capabilities = fs.readFileSync(
    path.join(SKILLS_DIR, "truth-mode/references/capabilities.md"),
    "utf8",
  );
  const council = fs.readFileSync(path.join(SKILLS_DIR, "truth-mode/workflows/council.md"), "utf8");
  assert.match(codeReview, /评审盲隔（禁止透传实现解释）/);
  assert.match(codeReview, /严禁附带作者或主控对实现思路的解释/);
  assert.match(capabilities, /评审盲隔/);
  assert.match(council, /不替实现者转述实现思路辩护或完成自述/);
});

test("verification loop rules cover diff-fingerprint cache, circuit breaker with hard PR gate, and tail-truncated failure logs", () => {
  const ciGuardrails = fs.readFileSync(
    path.join(SKILLS_DIR, "implement/references/ci-guardrails.md"),
    "utf8",
  );
  const validation = fs.readFileSync(path.join(SKILLS_DIR, "implement/references/validation.md"), "utf8");
  const implement = fs.readFileSync(path.join(SKILLS_DIR, "implement/SKILL.md"), "utf8");
  assert.match(ciGuardrails, /本地自主验证 Hook 工程模式（可选，消费仓自建）/);
  assert.match(ciGuardrails, /Diff 指纹缓存/);
  assert.match(ciGuardrails, /超过上限（默认 \*\*3 次\*\*）即熔断/);
  assert.match(ciGuardrails, /不受熔断放行豁免，检查未过一律硬拒绝/);
  assert.match(ciGuardrails, /4000 字符/);
  assert.match(validation, /验证回路止损、指纹复用与失败截尾/);
  assert.match(validation, /4000 字符/);
  assert.match(implement, /失败输出截尾（约 4000 字符）/);
  assert.match(implement, /连续失败超 3 次熔断停步/);
  assert.match(implement, /diff 指纹复用/);
});

test("harness and CI gate configs are protected from unauthorized self-modification across skills", () => {
  const interactionGates = fs.readFileSync(
    path.join(SKILLS_DIR, "ship-workflow/references/interaction-gates.md"),
    "utf8",
  );
  const shipWorkflow = fs.readFileSync(path.join(SKILLS_DIR, "ship-workflow/SKILL.md"), "utf8");
  const contractCoder = fs.readFileSync(
    path.join(SKILLS_DIR, "implement/references/personas/contract-coder.md"),
    "utf8",
  );
  const worker = fs.readFileSync(path.join(SKILLS_DIR, "truth-mode/worker.md"), "utf8");
  const codeReview = fs.readFileSync(path.join(SKILLS_DIR, "code-review/SKILL.md"), "utf8");
  const ciGuardrails = fs.readFileSync(
    path.join(SKILLS_DIR, "implement/references/ci-guardrails.md"),
    "utf8",
  );
  assert.match(interactionGates, /修改项目指令、Harness 配置与门禁\/CI 定义/);
  assert.match(interactionGates, /\.claude\/\*\*/);
  assert.match(shipWorkflow, /指令与 Harness\/CI 门禁配置修改/);
  assert.match(contractCoder, /严禁通过改宽门禁配置凑绿/);
  assert.match(worker, /Harness 配置与 CI\/门禁定义/);
  assert.match(codeReview, /放宽、跳过或绕过检查以换取通过的改动，一律定级为 `blocker`/);
  assert.match(ciGuardrails, /保护 Harness 与门禁自身配置（Permission 护栏）/);
});

test("TDLE OpenCode plugin entry exports only factory functions, registers skills path, and honors SSOT repo and session hook toggle", async () => {
  const tdlePkg = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, "package.json"), "utf8"));
  assert.equal(tdlePkg.type, "module");
  assert.equal(tdlePkg.main, ".opencode/plugins/tdle.js");

  const entryPath = path.join(REPO_ROOT, tdlePkg.main);
  const mod = await import(pathToFileURL(entryPath).href);
  const { configureOpenCode } = await import(
    pathToFileURL(path.join(REPO_ROOT, ".opencode/lib/instructions.mjs")).href
  );
  const sessionContextPath = path.join(REPO_ROOT, "hooks/session-start-context.md");
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "tdle-opencode-"));
  const prevXdg = process.env.XDG_CONFIG_HOME;
  try {
    const ssotDir = path.join(tmpDir, "ssot-repo");
    const nonSsotDir = path.join(tmpDir, "non-ssot-repo");
    fs.mkdirSync(path.join(ssotDir, ".git"), { recursive: true });
    fs.mkdirSync(path.join(ssotDir, "docs"), { recursive: true });
    fs.writeFileSync(path.join(ssotDir, "docs/MISSION.md"), "# Mission\n", "utf8");
    fs.mkdirSync(path.join(nonSsotDir, ".git"), { recursive: true });

    const xdgDir = path.join(tmpDir, "xdg");
    process.env.XDG_CONFIG_HOME = xdgDir;
    for (const [name, value] of Object.entries(mod)) {
      assert.equal(typeof value, "function", `OpenCode export "${name}" must be a plugin factory function`);
      const ssotHooks = await value({ client: null, directory: path.join(ssotDir, "apps"), worktree: ssotDir });
      assert.equal(typeof ssotHooks, "object");
      assert.ok(ssotHooks !== null && !Array.isArray(ssotHooks));
      const ssotCfg = {};
      await ssotHooks.config(ssotCfg);
      assert.ok(ssotCfg.skills.paths.includes(SKILLS_DIR));
      assert.ok(ssotCfg.instructions?.includes(sessionContextPath), "OpenCode subdirectory of SSOT repo must inject context");

      const plainHooks = await value({ client: null, directory: nonSsotDir, worktree: "/" });
      const plainCfg = {};
      await plainHooks.config(plainCfg);
      assert.ok(plainCfg.skills.paths.includes(SKILLS_DIR));
      assert.ok(!plainCfg.instructions?.includes(sessionContextPath), "OpenCode non-SSOT repo must not inject context");

      const noGitSsotDir = path.join(tmpDir, "no-git-ssot");
      fs.mkdirSync(path.join(noGitSsotDir, "docs"), { recursive: true });
      fs.writeFileSync(path.join(noGitSsotDir, "docs/MISSION.md"), "# Mission\n", "utf8");
      const noGitCfg = {};
      await (await value({ client: null, directory: noGitSsotDir, worktree: "/" })).config(noGitCfg);
      assert.ok(noGitCfg.instructions?.includes(sessionContextPath), "OpenCode non-git SSOT directory must inject context even though worktree is /");
    }

    const env = { XDG_CONFIG_HOME: xdgDir };
    const ssotConfig = {};
    configureOpenCode(ssotConfig, SKILLS_DIR, console, env, ssotDir);
    assert.ok(ssotConfig.instructions?.includes(sessionContextPath), "missing sheet defaults session hook to on in SSOT repo");

    const nonSsotConfig = {};
    configureOpenCode(nonSsotConfig, SKILLS_DIR, console, env, nonSsotDir);
    assert.ok(!nonSsotConfig.instructions?.includes(sessionContextPath), "non-SSOT repo must suppress context injection");

    const sheetDir = path.join(xdgDir, "opencode");
    fs.mkdirSync(sheetDir, { recursive: true });
    fs.writeFileSync(path.join(sheetDir, "ssot-models.md"), "# ssot model configuration\n\nsession hook: off\n", "utf8");
    const offConfig = {};
    configureOpenCode(offConfig, SKILLS_DIR, console, env, ssotDir);
    assert.ok(!offConfig.instructions?.includes(sessionContextPath), "session hook: off must suppress context injection");
  } finally {
    if (prevXdg === undefined) delete process.env.XDG_CONFIG_HOME;
    else process.env.XDG_CONFIG_HOME = prevXdg;
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("TDLE ships plugin-native SessionStart hooks gated on SSOT repos with sanitized model-sheet loading", () => {
  const hooksJsonPath = path.join(REPO_ROOT, "hooks/hooks.json");
  const sessionScriptPath = path.join(REPO_ROOT, "hooks/session-start.mjs");
  assert.ok(fs.existsSync(hooksJsonPath), "hooks/hooks.json must exist");
  assert.ok(fs.existsSync(sessionScriptPath), "hooks/session-start.mjs must exist");

  const hooksJson = JSON.parse(fs.readFileSync(hooksJsonPath, "utf8"));
  const sessionEntries = hooksJson?.hooks?.SessionStart;
  assert.ok(Array.isArray(sessionEntries) && sessionEntries.length === 1);
  assert.equal(sessionEntries[0].matcher, "startup|resume|clear|compact");
  assert.equal(sessionEntries[0].hooks[0].command, 'node "${CLAUDE_PLUGIN_ROOT}/hooks/session-start.mjs"');

  const strippedKeys = [
    "SSOT_RUNTIME",
    "PLUGIN_ROOT",
    "PLUGIN_DATA",
    "ANTIGRAVITY_AGENT",
    "ANTIGRAVITY_CONVERSATION_ID",
    "ANTIGRAVITY_APP_DATA_DIR",
    "ANTIGRAVITY_LS_ADDRESS",
    "ANTIGRAVITY_CONFIG_DIR",
    "GEMINI_CONFIG_DIR",
    "AGY_PLUGIN_ROOT",
    "AGY_REQUIRE_AUTHENTICATED_UI_BOOTSTRAP",
    "CODEX_THREAD_ID",
    "CODEX_SANDBOX",
    "CODEX_CI",
    "CLAUDE_PROJECT_DIR",
    "CLAUDECODE",
    "CLAUDE_CODE_ENTRYPOINT",
    "CLAUDE_PLUGIN_ROOT",
    "OPENCODE",
    "OPENCODE_CLIENT",
    "OMP_AGENT_DIR",
    "OMP_SESSION_ID",
  ];
  const cleanEnv = {
    ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !strippedKeys.includes(k))),
    SSOTCTL_NO_PREFETCH: "1",
  };

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "tdle-hook-"));
  try {
    const claudeDir = path.join(tmpDir, "claude");
    const codexDir = path.join(tmpDir, "codex");
    const ssotRepo = path.join(tmpDir, "ssot-repo");
    const nestedDir = path.join(ssotRepo, "packages/nested");
    const nonSsotRepo = path.join(tmpDir, "non-ssot-repo");
    fs.mkdirSync(claudeDir, { recursive: true });
    fs.mkdirSync(codexDir, { recursive: true });
    fs.mkdirSync(path.join(ssotRepo, ".git"), { recursive: true });
    fs.mkdirSync(path.join(ssotRepo, "docs"), { recursive: true });
    fs.writeFileSync(path.join(ssotRepo, "docs/MISSION.md"), "# Mission\n", "utf8");
    fs.mkdirSync(nestedDir, { recursive: true });
    fs.mkdirSync(path.join(nonSsotRepo, ".git"), { recursive: true });

    const resDefault = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, CLAUDE_PROJECT_DIR: ssotRepo, CLAUDE_CONFIG_DIR: claudeDir },
      encoding: "utf8",
    });
    assert.equal(resDefault.status, 0, resDefault.stderr);
    assert.match(resDefault.stdout, /truth-mode/);
    assert.doesNotMatch(resDefault.stdout, /<EXTREMELY_IMPORTANT>/);

    const resNested = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, CLAUDE_PROJECT_DIR: nestedDir, CLAUDE_CONFIG_DIR: claudeDir },
      encoding: "utf8",
    });
    assert.equal(resNested.status, 0, resNested.stderr);
    assert.match(resNested.stdout, /truth-mode/);
    assert.doesNotMatch(resNested.stdout, /<EXTREMELY_IMPORTANT>/);

    const resNonSsot = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, CLAUDE_PROJECT_DIR: nonSsotRepo, CLAUDE_CONFIG_DIR: claudeDir },
      encoding: "utf8",
    });
    assert.equal(resNonSsot.status, 0, resNonSsot.stderr);
    assert.equal(resNonSsot.stdout, "");

    fs.writeFileSync(
      path.join(codexDir, "ssot-models.md"),
      "# ssot model configuration\n\nPer-role model overrides UNCHECKED_PROSE_MARKER.\n\ndesign: gpt-5.4 @high\nreview: gpt-5.4 @xhigh, claude-opus @high\n\ndefault effort: medium\nreview excludes: mini, flash\nsession hook: on\n",
      "utf8",
    );
    const codexPluginRoot = path.join(tmpDir, "tdle-plugin");
    const resCodex = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, PLUGIN_ROOT: codexPluginRoot, CLAUDE_PLUGIN_ROOT: codexPluginRoot, CLAUDE_PROJECT_DIR: ssotRepo, CODEX_HOME: codexDir },
      encoding: "utf8",
    });
    assert.equal(resCodex.status, 0, resCodex.stderr);
    assert.match(resCodex.stdout, /design: gpt-5\.4 @high/);
    assert.match(resCodex.stdout, /review: gpt-5\.4 @xhigh, claude-opus @high/);
    assert.match(resCodex.stdout, /default effort: medium/);
    assert.match(resCodex.stdout, /review excludes: mini, flash/);
    assert.doesNotMatch(resCodex.stdout, /UNCHECKED_PROSE_MARKER/);

    const resCodexNonSsot = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, PLUGIN_ROOT: codexPluginRoot, CLAUDE_PLUGIN_ROOT: codexPluginRoot, CLAUDE_PROJECT_DIR: nonSsotRepo, CODEX_HOME: codexDir },
      encoding: "utf8",
    });
    assert.equal(resCodexNonSsot.status, 0, resCodexNonSsot.stderr);
    assert.equal(resCodexNonSsot.stdout, "");

    fs.writeFileSync(path.join(codexDir, "ssot-models.md"), "# ssot model configuration\n\nsession hook: off\n", "utf8");
    const resOff = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, PLUGIN_ROOT: codexPluginRoot, CLAUDE_PROJECT_DIR: ssotRepo, CODEX_HOME: codexDir },
      encoding: "utf8",
    });
    assert.equal(resOff.status, 0, resOff.stderr);
    assert.equal(resOff.stdout, "");

    const agyDir = path.join(tmpDir, "agy-config");
    fs.mkdirSync(agyDir, { recursive: true });
    fs.writeFileSync(
      path.join(agyDir, "ssot-models.md"),
      "# ssot model configuration\n\ndesign: gemini-2.5-pro @high\nsession hook: on\n",
      "utf8",
    );
    const resAgy = spawnSync(process.execPath, [sessionScriptPath], {
      env: {
        ...cleanEnv,
        PLUGIN_ROOT: path.join(tmpDir, ".gemini/config/plugins/tdle"),
        CLAUDECODE: "1",
        CLAUDE_PROJECT_DIR: ssotRepo,
        ANTIGRAVITY_CONFIG_DIR: agyDir,
      },
      encoding: "utf8",
    });
    assert.equal(resAgy.status, 0, resAgy.stderr);
    assert.match(resAgy.stdout, /design: gemini-2\.5-pro @high/);

    fs.writeFileSync(path.join(claudeDir, "ssot-models.md"), "BROKEN_SECRET_PAYLOAD", "utf8");
    const resBad = spawnSync(process.execPath, [sessionScriptPath], {
      env: { ...cleanEnv, CLAUDE_PROJECT_DIR: ssotRepo, CLAUDE_CONFIG_DIR: claudeDir },
      encoding: "utf8",
    });
    assert.equal(resBad.status, 0, resBad.stderr);
    assert.match(resBad.stdout, /校验未通过/);
    assert.doesNotMatch(resBad.stdout, /BROKEN_SECRET_PAYLOAD/);
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("every relative Markdown link across TDLE skills resolves inside the repository", () => {
  const broken = [];
  const escaped = [];

  const mdTargets = [
    ...walkMarkdownFiles(SKILLS_DIR),
    path.join(REPO_ROOT, "README.md"),
    path.join(REPO_ROOT, "README.zh-CN.md"),
    path.join(REPO_ROOT, "NOTICE.md"),
    path.join(REPO_ROOT, "tools/ssot-lint/README.md"),
  ];

  for (const mdFile of mdTargets) {
    const stripped = fs.readFileSync(mdFile, "utf8").replace(FENCE_RE, "");
    for (const match of stripped.matchAll(MD_LINK_RE)) {
      const rawTarget = match[1].trim().split(/\s+/)[0];
      if (/^(https?:|mailto:|#)/.test(rawTarget)) continue;
      const relPart = rawTarget.split("#")[0];
      if (!relPart) continue;
      const resolved = path.resolve(path.dirname(mdFile), relPart);
      if (!resolved.startsWith(`${REPO_ROOT}${path.sep}`)) {
        escaped.push(`${relativePosix(REPO_ROOT, mdFile)} -> ${rawTarget}`);
      } else if (!fs.existsSync(resolved)) {
        broken.push(`${relativePosix(REPO_ROOT, mdFile)} -> ${rawTarget}`);
      }
    }
  }

  assert.deepEqual(escaped, [], `Markdown links escaped repository root:\n${escaped.join("\n")}`);
  assert.deepEqual(broken, [], `Broken Markdown links in skills:\n${broken.join("\n")}`);
});

test("TDLE contains zero monorepo-specific or product-specific path leaks", () => {
  const forbidden = [
    /(?<!opencode\/)\bplugins\/tdle\b/,
    /docs\/code-as-docs\/contracts/,
    /\bstatus::(?:blocked|doing|in-progress)\b/,
    /tools[./]scripts[./]harness/,
    /\.agents\/skills\b/,
    /\bstrip-comments\b/,
    /\.githooks\b/,
    /\bapps\/(?:agent|tower)\b/,
    /\brelease\/client-/,
  ];

  const INSTALL_TARGET_OWNERS = /^(?:README(?:\.[A-Za-z-]+)?\.md|cli\/internal\/skillinstall\/|cli\/internal\/cli\/init(?:_test)?\.go$)/;

  const hits = [];
  for (const file of walkFiles(REPO_ROOT)) {
    const rel = relativePosix(REPO_ROOT, file);
    if (rel === "test/tdle-contract.test.mjs" || rel === "package-lock.json") continue;
    const text = fs.readFileSync(file, "utf8");
    for (const re of forbidden) {
      if (re.source === "\\.agents\\/skills\\b" && INSTALL_TARGET_OWNERS.test(rel)) continue;
      const match = rel.match(re) ?? text.match(re);
      if (match) {
        hits.push(`${rel}: matched ${re} (${match[0]})`);
      }
    }
  }
  assert.deepEqual(hits, [], `Repository-specific leaks found:\n${hits.join("\n")}`);
});

test("TDLE Python-free migration is structurally locked and the three retained test files pass", () => {
  const allFiles = walkFiles(REPO_ROOT);

  const pythonFiles = allFiles
    .filter((file) => file.endsWith(".py"))
    .map((file) => relativePosix(REPO_ROOT, file))
    .filter((rel) => !rel.startsWith("tools/ssot-lint/"))
    .sort();
  assert.deepEqual(pythonFiles.filter((rel) => rel.startsWith("lib/")), [], "legacy Python source files under lib/");
  assert.deepEqual(pythonFiles, ALLOWED_PYTHON_FILES, "unexpected Python file outside the retained scripts/tests");

  const skillScript = /(?:<tdle-skills>|(?<![\w.-])skills)\/([\w.-]+\/scripts\/(?:[\w.-]+\/)*[\w.-]+\.py)(?![\w/-]|\.\w)/gi;
  const forbidden = [
    /\bpython(?:3(?:\.\d+)?)?\s+(?:-(?:[WX]\s+\S+|[^\s"'`]+)\s+)*-m\s+harness(?:\.[a-z_][\w]*)*(?![\w-])/i,
    /PYTHONPATH=<tdle-skills>/,
    /lib\/harness/,
    /<tdle-skills>\/\.\.\/lib/,
  ];
  const legacyHits = [];
  for (const file of allFiles) {
    const rel = relativePosix(REPO_ROOT, file);
    if (rel === "test/tdle-contract.test.mjs" || rel === "package-lock.json") continue;
    const text = fs.readFileSync(file, "utf8");
    if (
      /^(?:hooks|\.opencode|bin|\.claude-plugin|\.codex-plugin|\.agents)\//.test(rel)
      || (rel.startsWith("skills/") && rel.endsWith(".md"))
      || /\.(?:ya?ml|json|mjs)$/.test(rel)
      || rel === "README.md"
      || rel.endsWith("/INSTALL.md")
    ) {
      for (const match of text.matchAll(skillScript)) {
        if (!ALLOWED_PYTHON_SCRIPTS.has(match[1])) legacyHits.push(`${rel}: retired Python script ${match[0]}`);
      }
    }
    for (const re of forbidden) {
      const match = text.match(re);
      if (match) legacyHits.push(`${rel}: matched ${re} (${match[0]})`);
    }
  }
  assert.deepEqual(legacyHits, [], "legacy Python references remain");

  const pythonBin = process.platform === "win32" ? "python" : "python3";
  const probe = spawnSync(pythonBin, ["--version"], { encoding: "utf8" });
  if (probe.status !== 0) {
    assert.fail(`${pythonBin} is required to run the retained TDLE Python test files: ${probe.error?.message || probe.stderr}`);
  }

  const skillTests = walkPythonTestDirs(SKILLS_DIR);
  const actualTestFiles = skillTests.map(({ dir, file }) => relativePosix(REPO_ROOT, path.join(dir, file))).sort();
  assert.deepEqual(actualTestFiles, EXPECTED_PYTHON_TEST_FILES);
  for (const { dir, file } of skillTests) {
    const res = spawnSync(
      pythonBin,
      ["-B", "-m", "unittest", "discover", "-s", dir, "-p", file],
      { cwd: REPO_ROOT, encoding: "utf8" },
    );
    assert.equal(res.status, 0, `TDLE skill test ${relativePosix(REPO_ROOT, path.join(dir, file))} failed:\n${res.stdout}\n${res.stderr}`);
    assert.match(res.stderr, /Ran [1-9]\d* test/, `${file} must execute >0 tests`);
  }
});

const RETIRED_SKILL_OR_SCRIPT_RE =
  /\b(?:to-domain|gitlab-workflow|simplify-code|technical-writing|wayfinder|brainstorm|ssot-mode|setup-ssot)\b|verify-[a-z-]+\.py|\[`?ssot`?\]\(\.\.\/truth-mode\/SKILL\.md\)|(?:<ssotctl>|ssotctl)\s+(?:verify|graph|scope|plan|readiness|scan)\b/;

function findRetiredSkillTokens(text) {
  const hits = [];
  for (const m of text.matchAll(new RegExp(RETIRED_SKILL_OR_SCRIPT_RE.source, "g"))) {
    hits.push(m[0]);
  }
  return [...new Set(hits)];
}

test("TDLE skills enforce openai.yaml completeness, zero duplicate H1-H3 headings, and zero retired skill/script tokens", () => {
  // Positive/negative self-proof for the mechanical detectors so the gate cannot pass vacuously.
  assert.deepEqual(findRetiredSkillTokens("run ssot-lint contract and ssotctl setup check via [`truth-mode`](../truth-mode/SKILL.md)"), []);
  assert.ok(findRetiredSkillTokens("see ssot-mode/tests and verify-story.py and [`ssot`](../truth-mode/SKILL.md) and ssotctl verify contract").length >= 4);
  assert.equal(findHeadingCollisions("# A\n## One\n## Two\n").length, 0);
  assert.equal(findHeadingCollisions("# A\n## Dup\n## Dup\n").length, 1);

  const missingOpenAI = [];
  const invalidOpenAI = [];
  for (const skill of EXPECTED_SKILLS) {
    const oaiPath = path.join(SKILLS_DIR, skill, "agents", "openai.yaml");
    if (!fs.existsSync(oaiPath)) {
      missingOpenAI.push(skill);
      continue;
    }
    const parsed = parseYaml(fs.readFileSync(oaiPath, "utf8"));
    const iface = parsed?.interface;
    if (
      !iface
      || typeof iface.display_name !== "string" || !iface.display_name.trim()
      || typeof iface.short_description !== "string" || !iface.short_description.trim()
      || typeof iface.default_prompt !== "string" || !iface.default_prompt.trim()
    ) {
      invalidOpenAI.push(skill);
    }
  }
  assert.deepEqual(missingOpenAI, [], `TDLE skills missing agents/openai.yaml: ${missingOpenAI.join(", ")}`);
  assert.deepEqual(invalidOpenAI, [], `TDLE skills with invalid agents/openai.yaml: ${invalidOpenAI.join(", ")}`);

  const dupHeadings = [];
  for (const mdFile of walkMarkdownFiles(SKILLS_DIR)) {
    const collisions = findHeadingCollisions(fs.readFileSync(mdFile, "utf8"));
    for (const c of collisions) {
      dupHeadings.push(`${relativePosix(REPO_ROOT, mdFile)}: "${c.heading}" @ lines ${c.lines.join(",")}`);
    }
  }
  assert.deepEqual(dupHeadings, [], `Duplicate H1-H3 headings in skills:\n${dupHeadings.join("\n")}`);

  const staleHits = [];
  for (const sub of ["skills", "hooks"]) {
    for (const file of walkFiles(path.join(REPO_ROOT, sub))) {
      const rel = relativePosix(REPO_ROOT, file);
      if (!/\.(?:md|mjs|ya?ml|py)$/.test(rel)) continue;
      const found = findRetiredSkillTokens(fs.readFileSync(file, "utf8"));
      if (found.length > 0) {
        staleHits.push(`${rel}: ${found.join(", ")}`);
      }
    }
  }
  assert.deepEqual(staleHits, [], `Retired skill/script tokens remain:\n${staleHits.join("\n")}`);
});

test("standalone tools/ssot-lint module has zero Go dependency on ssotctl", () => {
  const ssotLintDir = path.join(REPO_ROOT, "tools/ssot-lint");
  assert.ok(fs.existsSync(path.join(ssotLintDir, "go.mod")), "tools/ssot-lint/go.mod must exist");
  assert.ok(fs.existsSync(path.join(ssotLintDir, "spec/VERIFICATION-SPEC.md")), "tools/ssot-lint/spec/VERIFICATION-SPEC.md must exist");
  const coupled = [];
  for (const file of walkFiles(ssotLintDir)) {
    const rel = relativePosix(REPO_ROOT, file);
    if (rel.startsWith("tools/ssot-lint/dist/")) continue;
    if (!/\.(?:go|mod)$/.test(rel)) continue;
    const text = fs.readFileSync(file, "utf8");
    if (text.includes("truth-driven-lifecycle-engineering/cli") || /\breplace\s+[^\n]*=>\s*\.\./.test(text)) {
      coupled.push(rel);
    }
  }
  assert.deepEqual(coupled, [], `tools/ssot-lint must not import ssotctl:\n${coupled.join("\n")}`);
});

test("public zero-compile scripts/install.sh verifies SHA256SUMS (accepts valid release, rejects tampered binary)", {
  skip: process.platform === "win32",
}, async () => {
  const installerPath = path.join(REPO_ROOT, "scripts", "install.sh");
  assert.ok(fs.existsSync(installerPath), "scripts/install.sh must exist");
  assert.ok(fs.existsSync(path.join(REPO_ROOT, "scripts", "install.ps1")), "scripts/install.ps1 must exist");

  const goos = process.platform === "darwin" ? "darwin" : "linux";
  const goarch = process.arch === "arm64" ? "arm64" : "amd64";
  const ctlAsset = `ssotctl-${goos}-${goarch}`;
  const lintAsset = `ssot-lint-${goos}-${goarch}`;

  const ctlBin = Buffer.from("#!/bin/sh\necho ssotctl-prebuilt-1.0.4\n", "utf8");
  const lintBin = Buffer.from("#!/bin/sh\necho ssot-lint-prebuilt-1.0.4\n", "utf8");
  const ctlSha = crypto.createHash("sha256").update(ctlBin).digest("hex");
  const lintSha = crypto.createHash("sha256").update(lintBin).digest("hex");
  const sums = `${ctlSha}  ${ctlAsset}\n${lintSha}  ${lintAsset}\n`;

  let corruptCtl = false;
  const server = http.createServer((req, res) => {
    if (req.url === "/releases/latest/download/SHA256SUMS") {
      res.writeHead(200);
      res.end(sums);
      return;
    }
    if (req.url === `/releases/latest/download/${ctlAsset}`) {
      res.writeHead(200);
      res.end(corruptCtl ? Buffer.from("tampered-payload", "utf8") : ctlBin);
      return;
    }
    if (req.url === `/releases/latest/download/${lintAsset}`) {
      res.writeHead(200);
      res.end(lintBin);
      return;
    }
    res.writeHead(404);
    res.end("not found");
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address();
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "tdle-public-install-"));

  function runInstallerAsync(args, env) {
    return new Promise((resolve, reject) => {
      const child = spawn("sh", [installerPath, ...args], {
        env,
        stdio: ["ignore", "pipe", "pipe"],
      });
      let stdout = "";
      let stderr = "";
      child.stdout.on("data", (d) => {
        stdout += d.toString("utf8");
      });
      child.stderr.on("data", (d) => {
        stderr += d.toString("utf8");
      });
      child.on("error", reject);
      child.on("close", (status) => resolve({ status, stdout, stderr }));
    });
  }

  const testEnv = {
    ...process.env,
    TDLE_RELEASE_BASE_URL: `http://127.0.0.1:${port}/releases`,
    NO_PROXY: "127.0.0.1,localhost",
    no_proxy: "127.0.0.1,localhost",
  };

  try {
    // 1. Positive proof: installs both ssotctl and ssot-lint with verified SHA256.
    const okDir = path.join(tmpDir, "ok-bin");
    const okRes = await runInstallerAsync(["--with-lint", "--bin-dir", okDir], testEnv);
    assert.equal(okRes.status, 0, okRes.stderr);
    const runCtl = spawnSync(path.join(okDir, "ssotctl"), [], { encoding: "utf8" });
    assert.equal(runCtl.stdout.trim(), "ssotctl-prebuilt-1.0.4");
    const runLint = spawnSync(path.join(okDir, "ssot-lint"), [], { encoding: "utf8" });
    assert.equal(runLint.stdout.trim(), "ssot-lint-prebuilt-1.0.4");

    // 2. Negative proof: tampered binary fails closed with non-zero exit and leaves target empty.
    corruptCtl = true;
    const badDir = path.join(tmpDir, "bad-bin");
    const badRes = await runInstallerAsync(["--bin-dir", badDir], testEnv);
    assert.notEqual(badRes.status, 0, "tampered binary must fail checksum verification");
    assert.match(badRes.stderr, /checksum mismatch/i);
    assert.equal(fs.existsSync(path.join(badDir, "ssotctl")), false, "tampered binary must never be installed");
  } finally {
    await new Promise((resolve) => {
      server.closeAllConnections?.();
      server.close(resolve);
    });
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("L2 UX accepted prototypes are formalized under docs/design/ with bidirectional UI/UX == US/UJ cross-validation", () => {
  const uxTemplatePath = path.join(SKILLS_DIR, "to-design/templates/UX-PROTOTYPE.template.md");
  assert.ok(fs.existsSync(uxTemplatePath), "UX-PROTOTYPE.template.md must exist");
  const uxTemplate = fs.readFileSync(uxTemplatePath, "utf8");
  assert.match(uxTemplate, /docs\/design\/UX-NN/);
  assert.match(uxTemplate, /`UX-NN`/);
  assert.match(uxTemplate, /`UJ-NN`/);
  assert.match(uxTemplate, /US-NNNN\/AC-XX/);
  assert.match(uxTemplate, /DESIGN\.md/);
  assert.match(uxTemplate, /正向覆盖（US\/UJ → UI\/UX）/);
  assert.match(uxTemplate, /反向核对（UI\/UX → US\/UJ/);
  assert.match(uxTemplate, /non-ui:/);

  const toDesign = fs.readFileSync(path.join(SKILLS_DIR, "to-design/SKILL.md"), "utf8");
  assert.match(toDesign, /docs\/design\/UX-NN/);
  assert.match(toDesign, /docs\/design\/DESIGN\.md/);
  assert.match(toDesign, /可渲染静态 HTML 原型/);
  assert.match(toDesign, /定稿视觉设计图资产/);
  assert.match(toDesign, /并行探索收敛、定稿分槽落盘/);
  assert.match(toDesign, /来自 UX 语境/);
  assert.match(toDesign, /而非从单条 `US\/AC` 机械派生/);
  assert.match(toDesign, /UI\/UX == US\/UJ/);
  assert.match(toDesign, /正向覆盖/);
  assert.match(toDesign, /反向核对/);
  assert.match(toDesign, /non-ui:/);

  const whitepaper = fs.readFileSync(
    path.join(SKILLS_DIR, "truth-mode/references/governance-whitepaper.md"),
    "utf8",
  );
  const stableId = fs.readFileSync(
    path.join(SKILLS_DIR, "truth-mode/references/stable-id-contract.md"),
    "utf8",
  );
  const impactAudit = fs.readFileSync(
    path.join(SKILLS_DIR, "truth-mode/references/impact-audit.md"),
    "utf8",
  );
  assert.match(whitepaper, /L2 UX Prototype/);
  assert.match(whitepaper, /docs\/design\//);
  assert.match(whitepaper, /UI\/UX == US\/UJ/);
  assert.match(stableId, /UX Prototype（L2）/);
  assert.match(stableId, /docs\/design\/UX-NN/);
  assert.match(impactAudit, /docs\/design\/\*\*/);
  assert.match(impactAudit, /UI\/UX ↔ US\/UJ/);

  const prototype = fs.readFileSync(
    path.join(SKILLS_DIR, "engineering-playbooks/playbooks/prototype.md"),
    "utf8",
  );
  assert.match(prototype, /探索期草稿不直接提交/);
  assert.match(prototype, /docs\/design\/UX-NN/);
  assert.match(prototype, /to-design/);
});
