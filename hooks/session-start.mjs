#!/usr/bin/env node
// TDLE SessionStart hook (shared across Claude Code, Codex 0.141+, and OpenCode).
// Reads the current host's global ssot-models.md without modifying CLAUDE.md/AGENTS.md.
// Default when absent: session hook is ON. Set `session hook: off` to silence injection.

import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const CONTEXT_MD_PATH = path.join(__dirname, "session-start-context.md");

const RUNTIMES = new Set(["antigravity", "claude", "codex", "omp", "opencode"]);
const ROLES = [
  "feature",
  "refactoring",
  "bug-fix",
  "perf-issue",
  "hillclimb",
  "how",
  "arena",
  "swarm",
  "knowledge",
  "design",
  "review",
  "arbitration",
];
const ROLE_SET = new Set(ROLES);
const MULTI_ROLES = new Set(["review", "arena"]);
const EFFORTS = new Set(["low", "medium", "high", "xhigh", "max"]);
const ALIASES = new Set(["inherit-parent", "auto"]);
const SETTINGS = new Set(["default effort", "session hook", "review excludes"]);

const HEADER = "# ssot model configuration";
const OMP_HEADING = "## OMP agent bindings";
const KEY_LINE_RE = /^(?<key>[A-Za-z][A-Za-z0-9 _,-]{0,48})\s*:(?:\s*(?<value>.*))?$/;
const ROLE_NAME_RE = /^[a-z0-9][a-z0-9 _-]*$/;
const ENTRY_RE = /^(?<model>\S+?)(?:\s+@(?<effort>\S+))?$/;
const MODEL_ID_RE = /^[A-Za-z0-9][A-Za-z0-9._:/-]*$/;
const AGENT_ID_RE = /^[A-Za-z0-9][A-Za-z0-9._:-]*$/;
const EXCLUDE_RE = /^[A-Za-z0-9][A-Za-z0-9._-]*$/;
const UNSAFE_LINE_RE =
  /:\/\/|\$\(|-----BEGIN|\bBearer\s|\b(?:gh[pousr]_|github_pat_|glpat-|sk-proj-)[A-Za-z0-9_-]{8,}|\b(?:api[_-]?key|password|secret|token)\s*[:=]/i;

function isFile(targetPath) {
  try {
    return fs.statSync(targetPath).isFile();
  } catch {
    return false;
  }
}

function isDir(targetPath) {
  try {
    return fs.statSync(targetPath).isDirectory();
  } catch {
    return false;
  }
}

export function isSsotRepo(start = process.cwd()) {
  const startDir = path.resolve(start || process.cwd());
  let root = startDir;
  let cur = startDir;
  while (true) {
    const gitPath = path.join(cur, ".git");
    if (isFile(gitPath) || isDir(gitPath)) {
      root = cur;
      break;
    }
    const parent = path.dirname(cur);
    if (parent === cur) break;
    cur = parent;
  }
  return (
    isDir(path.join(root, "docs", "contracts")) ||
    isDir(path.join(root, "docs", "user-story")) ||
    isDir(path.join(root, "docs", "architecture")) ||
    isFile(path.join(root, "docs", "MISSION.md")) ||
    isFile(path.join(root, ".ssot-lint.json")) ||
    isFile(path.join(root, "docs", ".ssot.json"))
  );
}

function isAntigravityEnv(env = process.env) {
  if (
    env.ANTIGRAVITY_AGENT ||
    env.ANTIGRAVITY_CONVERSATION_ID ||
    env.ANTIGRAVITY_APP_DATA_DIR ||
    env.ANTIGRAVITY_LS_ADDRESS ||
    env.AGY_PLUGIN_ROOT ||
    env.AGY_REQUIRE_AUTHENTICATED_UI_BOOTSTRAP
  ) {
    return true;
  }
  for (const key of ["PLUGIN_DATA", "PLUGIN_ROOT"]) {
    const v = String(env[key] || "").replace(/\\/g, "/").toLowerCase();
    if (v.includes("/.gemini/antigravity") || v.includes("/.gemini/config/plugins")) {
      return true;
    }
  }
  return false;
}

export function detectHostRuntime({ env = process.env, argv = process.argv } = {}) {
  const arg = argv.find((item) => item.startsWith("--runtime="));
  const explicit = (arg ? arg.slice("--runtime=".length) : env.SSOT_RUNTIME || "").trim().toLowerCase();
  if (explicit && explicit !== "auto") {
    if (!RUNTIMES.has(explicit)) {
      throw new Error(`session-start.mjs: unknown runtime '${explicit}'`);
    }
    return explicit;
  }
  if (isAntigravityEnv(env)) return "antigravity";
  if (env.PLUGIN_ROOT || env.CODEX_THREAD_ID || env.CODEX_SANDBOX || env.CODEX_CI) return "codex";
  if (env.CLAUDE_PROJECT_DIR || env.CLAUDECODE || env.CLAUDE_CODE_ENTRYPOINT || env.CLAUDE_PLUGIN_ROOT) return "claude";
  if (env.OPENCODE || env.OPENCODE_CLIENT) return "opencode";
  if (env.OMP_AGENT_DIR || env.OMP_SESSION_ID) return "omp";
  return "claude";
}

export function resolveSheetPath(runtime, env = process.env, home = env.HOME || os.homedir()) {
  if (runtime === "antigravity") {
    return path.join(env.ANTIGRAVITY_CONFIG_DIR || env.GEMINI_CONFIG_DIR || path.join(home, ".gemini", "config"), "ssot-models.md");
  }
  if (runtime === "claude") {
    return path.join(env.CLAUDE_CONFIG_DIR || path.join(home, ".claude"), "ssot-models.md");
  }
  if (runtime === "codex") {
    return path.join(env.CODEX_HOME || path.join(home, ".codex"), "ssot-models.md");
  }
  if (runtime === "omp") {
    return path.join(env.OMP_AGENT_DIR || path.join(home, ".omp", "agent"), "ssot-models.md");
  }
  if (runtime === "opencode") {
    return path.join(env.XDG_CONFIG_HOME || path.join(home, ".config"), "opencode", "ssot-models.md");
  }
  throw new Error(`session-start.mjs: unsupported runtime '${runtime}'`);
}

function decodeBuffer(buf) {
  let text;
  if (buf.length >= 2 && buf[0] === 0xff && buf[1] === 0xfe) {
    text = buf.subarray(2).toString("utf16le");
  } else {
    text = new TextDecoder("utf-8", { fatal: true }).decode(buf);
  }
  text = text.replace(/^\uFEFF/, "").replace(/\r\n?/g, "\n");
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i);
    if ((code < 32 && code !== 10 && code !== 9) || code === 127) {
      throw new Error("control characters not allowed");
    }
  }
  return text;
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function parseEntry(rawEntry) {
  const m = ENTRY_RE.exec(rawEntry.trim());
  if (!m) throw new Error("invalid model entry");
  const { model, effort } = m.groups;
  if (model === "inherit") throw new Error("bare inherit not allowed");
  if (!ALIASES.has(model)) {
    if (UNSAFE_LINE_RE.test(model) || !MODEL_ID_RE.test(model)) {
      throw new Error("invalid model id");
    }
  }
  if (effort !== undefined && !EFFORTS.has(effort)) {
    throw new Error("invalid effort");
  }
  return { model, effort: effort || null };
}

function validateOmpTable(lines) {
  const tableLines = [];
  for (const line of lines) {
    if (UNSAFE_LINE_RE.test(line)) throw new Error("unsafe OMP table");
    if (line.startsWith("|")) {
      if (!line.endsWith("|")) throw new Error("malformed OMP table row");
      tableLines.push(line);
    } else if (line.includes("|")) {
      throw new Error("malformed OMP line");
    }
  }
  if (tableLines.length < 3) throw new Error("empty OMP table");
  const header = tableLines[0].slice(1, -1).split("|").map((c) => c.trim().toLowerCase());
  const sep = tableLines[1].slice(1, -1).split("|").map((c) => c.trim());
  if ((header.length !== 2 && header.length !== 3) || header[0] !== "model and effort" || header[1] !== "agent") {
    throw new Error("bad OMP header");
  }
  if (sep.length !== header.length || sep.some((c) => !/^:?-+:?$/.test(c))) {
    throw new Error("bad OMP separator");
  }
  const seenSpecs = new Set();
  for (const row of tableLines.slice(2)) {
    const cells = row.slice(1, -1).split("|").map((c) => c.trim());
    if (cells.length !== header.length || !cells[0] || !cells[1]) throw new Error("empty OMP cell");
    const spec = parseEntry(cells[0]);
    if (ALIASES.has(spec.model)) throw new Error("alias in OMP table");
    const key = spec.effort ? `${spec.model} @${spec.effort}` : spec.model;
    if (seenSpecs.has(key)) throw new Error("duplicate OMP spec");
    seenSpecs.add(key);
    if (cells[1] !== "task" && !/^task\s*\(.*\)$/.test(cells[1]) && !AGENT_ID_RE.test(cells[1])) {
      throw new Error("bad OMP agent");
    }
  }
}

export function inspectSessionSheet(sheetPath) {
  let stat;
  try {
    stat = fs.lstatSync(sheetPath);
  } catch {
    return { present: false, valid: true, hookOff: false, summaryLines: [] };
  }
  if (!stat.isFile() || stat.isSymbolicLink()) {
    return { present: true, valid: false, hookOff: false, summaryLines: [] };
  }

  let decoded;
  try {
    decoded = decodeBuffer(fs.readFileSync(sheetPath));
  } catch {
    return { present: true, valid: false, hookOff: false, summaryLines: [] };
  }

  const lines = decoded.split("\n").map((l) => l.trim()).filter(Boolean);
  const explicitHookOff = lines.some((l) => /^session\s+hook\s*:\s*off$/i.test(l));

  try {
    if (lines.length < 2 || lines[0] !== HEADER) throw new Error("bad header");
    const mainLines = [];
    const ompLines = [];
    let inOmp = false;
    for (const line of lines.slice(1)) {
      if (line === OMP_HEADING) {
        if (inOmp) throw new Error("duplicate OMP section");
        inOmp = true;
        continue;
      }
      if (line.startsWith("#")) throw new Error("unexpected heading");
      (inOmp ? ompLines : mainLines).push(line);
    }

    let seenDirective = false;
    const seenSettings = new Set();
    let defaultEffort = "session";
    let sessionHook = "on";
    let excludes = [];
    const rawRoles = new Map();

    for (const line of mainLines) {
      if (UNSAFE_LINE_RE.test(line)) throw new Error("unsafe line");
      const m = KEY_LINE_RE.exec(line);
      if (!m) {
        if (!seenDirective && !line.startsWith("|") && !line.includes(";") && !line.startsWith("`")) {
          continue;
        }
        throw new Error("unexpected prose");
      }
      seenDirective = true;
      const rawKey = m.groups.key.trim();
      const rawVal = (m.groups.value || "").trim();
      if (!rawVal) throw new Error("empty value");
      const normKey = rawKey.toLowerCase().split(/\s+/).join(" ");

      if (SETTINGS.has(normKey)) {
        if (seenSettings.has(normKey)) throw new Error("duplicate setting");
        seenSettings.add(normKey);
        if (normKey === "default effort") {
          if (rawVal !== "session" && !EFFORTS.has(rawVal)) throw new Error("bad default effort");
          defaultEffort = rawVal;
        } else if (normKey === "session hook") {
          if (rawVal !== "on" && rawVal !== "off") throw new Error("bad session hook");
          sessionHook = rawVal;
        } else if (normKey === "review excludes") {
          const items = rawVal.split(",").map((s) => s.trim());
          if (items.length === 0 || items.some((s) => !s || !EXCLUDE_RE.test(s))) throw new Error("bad excludes");
          const lower = new Set(items.map((s) => s.toLowerCase()));
          if (lower.size !== items.length) throw new Error("duplicate exclude");
          excludes = items;
        }
        continue;
      }

      const roleNames = rawKey.split(",").map((s) => s.trim().toLowerCase().split(/\s+/).join(" "));
      if (roleNames.some((r) => !r || !ROLE_NAME_RE.test(r))) throw new Error("bad role");
      const parts = rawVal.split(",").map((s) => s.trim());
      if (parts.some((p) => !p)) throw new Error("empty entry");
      const entries = parts.map(parseEntry);

      for (const role of roleNames) {
        if (!ROLE_SET.has(role)) continue;
        if (rawRoles.has(role)) throw new Error("duplicate role");
        if (entries.length > 1 && !MULTI_ROLES.has(role)) throw new Error("single role");
        const seenReal = new Set();
        for (const entry of entries) {
          if (!ALIASES.has(entry.model)) {
            const sig = `${entry.model}@${entry.effort || ""}`;
            if (seenReal.has(sig)) throw new Error("duplicate panel model");
            seenReal.add(sig);
          }
        }
        rawRoles.set(role, entries);
      }
    }

    if (!seenDirective) throw new Error("no directives");
    if (inOmp) validateOmpTable(ompLines);

    for (const entry of rawRoles.get("review") || []) {
      if (ALIASES.has(entry.model)) continue;
      for (const item of excludes) {
        const re = new RegExp(`(?:^|[/:-])${escapeRegExp(item)}(?=$|[/:-])`, "i");
        if (re.test(entry.model)) throw new Error("excluded review model");
      }
    }

    const summaryLines = [];
    for (const role of ROLES) {
      const entries = rawRoles.get(role);
      if (!entries) continue;
      const formatted = entries
        .map((e) => (e.effort ? `${e.model} @${e.effort}` : e.model))
        .join(", ");
      summaryLines.push(`${role}: ${formatted}`);
    }
    if (defaultEffort !== "session" || summaryLines.length > 0) {
      summaryLines.push(`default effort: ${defaultEffort}`);
    }
    if (excludes.length > 0) {
      summaryLines.push(`review excludes: ${excludes.join(", ")}`);
    }

    return { present: true, valid: true, hookOff: sessionHook === "off", summaryLines };
  } catch {
    return { present: true, valid: false, hookOff: explicitHookOff, summaryLines: [] };
  }
}

export function renderSessionStartOutput({
  env = process.env,
  argv = process.argv,
  cwd = env.CLAUDE_PROJECT_DIR || process.cwd(),
  contextPath = CONTEXT_MD_PATH,
} = {}) {
  if (!isSsotRepo(cwd)) return "";
  const runtime = detectHostRuntime({ env, argv });
  const sheetPath = resolveSheetPath(runtime, env);
  const inspected = inspectSessionSheet(sheetPath);
  if (inspected.hookOff) return "";

  const base = fs.readFileSync(contextPath, "utf8").trimEnd();
  if (!inspected.present) return `${base}\n`;
  if (!inspected.valid) {
    return `${base}\n\n注意：当前宿主的 \`ssot-models.md\` 校验未通过，未加载角色模型覆盖；涉及角色模型切换前请先运行 \`truth-mode\` 修复。\n`;
  }
  if (inspected.summaryLines.length === 0) return `${base}\n`;

  return (
    `${base}\n\n` +
    "当前宿主已保存的 `ssot-models.md` 角色模型绑定如下（面板角色每个条目派发一个独立子代理，`inherit-parent` 与 `auto` 继承当前会话模型）：\n" +
    `${inspected.summaryLines.join("\n")}\n`
  );
}

function prefetchSsotctl(env = process.env) {
  if (env.SSOTCTL_BIN || env.SSOTCTL_NO_PREFETCH) return;
  try {
    const child = spawn(process.execPath, [path.join(__dirname, "..", "bin", "ssotctl.mjs"), "--prefetch"], {
      detached: true,
      stdio: "ignore",
      env,
    });
    child.on("error", () => {});
    child.unref();
  } catch {
    // Best effort: the launcher downloads on first real call anyway.
  }
}

function isExecutedDirectly() {
  if (!process.argv[1]) return false;
  try {
    return fs.realpathSync(process.argv[1]) === fs.realpathSync(fileURLToPath(import.meta.url));
  } catch {
    return path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
  }
}

if (isExecutedDirectly()) {
  try {
    const out = renderSessionStartOutput();
    if (out) {
      prefetchSsotctl();
      process.stdout.write(out);
    }
  } catch (err) {
    process.stderr.write(`${err?.message || err}\n`);
    process.exit(2);
  }
}
