import fs from "node:fs";
import path from "node:path";
import { inspectSessionSheet, isSsotRepo, resolveSheetPath } from "../../hooks/session-start.mjs";

const FRONTMATTER_RE = /^---\r?\n([\s\S]+?)\r?\n---/;

function warn(logger, message) {
  if (logger && typeof logger.warn === "function") {
    logger.warn(message);
  }
}

export function readOpenCodeInstructions(frontmatterText, skillName, logger = console) {
  const line = frontmatterText
    .split(/\r?\n/)
    .find((candidate) => candidate.startsWith("opencode-instructions:"));

  if (!line) return null;

  const value = line.slice("opencode-instructions:".length).trim();
  if (!value) {
    warn(logger, `tdle: empty opencode-instructions in ${skillName}; skipping`);
    return null;
  }
  if (value.startsWith("'") || value.startsWith('"') || /\s/.test(value)) {
    warn(logger, `tdle: unsupported opencode-instructions value in ${skillName}; use an unquoted single relative path`);
    return null;
  }
  if (path.isAbsolute(value) || value.split(/[\\/]+/).includes("..")) {
    warn(logger, `tdle: unsafe opencode-instructions path in ${skillName}; skipping`);
    return null;
  }

  return value;
}

export function discoverOpenCodeInstructions(skillsDir, logger = console) {
  if (!fs.existsSync(skillsDir)) return [];

  const entries = fs.readdirSync(skillsDir, { withFileTypes: true }).filter((entry) => entry.isDirectory());
  const instructionPaths = [];

  for (const entry of entries) {
    const skillMd = path.join(skillsDir, entry.name, "SKILL.md");
    if (!fs.existsSync(skillMd)) continue;

    const text = fs.readFileSync(skillMd, "utf8");
    const frontmatter = text.match(FRONTMATTER_RE)?.[1];
    if (!frontmatter) continue;

    const relativeInstructionPath = readOpenCodeInstructions(frontmatter, entry.name, logger);
    if (!relativeInstructionPath) continue;

    const instructionPath = path.resolve(skillsDir, entry.name, relativeInstructionPath);
    const skillDir = path.resolve(skillsDir, entry.name);
    if (!instructionPath.startsWith(`${skillDir}${path.sep}`)) {
      warn(logger, `tdle: opencode-instructions path escapes ${entry.name}; skipping`);
      continue;
    }
    if (!fs.existsSync(instructionPath)) {
      warn(logger, `tdle: opencode-instructions file not found for ${entry.name}: ${instructionPath}`);
      continue;
    }

    instructionPaths.push(instructionPath);
  }

  return instructionPaths;
}

export function configureOpenCode(config, skillsDir, logger = console, env = process.env, cwd = process.cwd()) {
  config.skills = config.skills || {};
  config.skills.paths = config.skills.paths || [];
  if (!config.skills.paths.includes(skillsDir)) {
    config.skills.paths.push(skillsDir);
  }

  const instructionPaths = [];
  const sessionContextPath = path.resolve(skillsDir, "../hooks/session-start-context.md");
  if (isSsotRepo(cwd)) {
    const sheet = inspectSessionSheet(resolveSheetPath("opencode", env));
    if (!sheet.hookOff && fs.existsSync(sessionContextPath)) {
      instructionPaths.push(sessionContextPath);
    }
  }
  instructionPaths.push(...discoverOpenCodeInstructions(skillsDir, logger));
  if (instructionPaths.length === 0) return;

  config.instructions = config.instructions || [];
  for (const instructionPath of instructionPaths) {
    if (!config.instructions.includes(instructionPath)) {
      config.instructions.push(instructionPath);
    }
  }
}
