import path from "node:path";
import { fileURLToPath } from "node:url";

import { configureOpenCode } from "../lib/instructions.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

export const TdlePlugin = async (input = {}) => {
  const skillsDir = path.resolve(__dirname, "../../skills");
  const cwd = input?.directory || input?.worktree || process.cwd();

  return {
    config: async (config) => {
      configureOpenCode(config, skillsDir, console, process.env, cwd);
    },
  };
};

export default TdlePlugin;
