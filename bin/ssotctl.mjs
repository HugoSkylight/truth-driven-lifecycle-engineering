#!/usr/bin/env node
import crypto from "node:crypto";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const DEFAULT_HOST = "github.com";
export const DEFAULT_REPO = "HugoSkylight/truth-driven-lifecycle-engineering";
export const DEFAULT_BASE_URL = `https://${DEFAULT_HOST}/${DEFAULT_REPO}/releases/download`;
export const DEFAULT_GITHUB_API_URL = `https://api.github.com/repos/${DEFAULT_REPO}`;

const USER_AGENT = "tdle-ssotctl-launcher";
const GITHUB_API_VERSION = "2022-11-28";

const PLATFORM_ASSETS = {
  "darwin:arm64": "ssotctl-darwin-arm64",
  "darwin:x64": "ssotctl-darwin-amd64",
  "linux:x64": "ssotctl-linux-amd64",
  "linux:arm64": "ssotctl-linux-arm64",
  "win32:x64": "ssotctl-windows-amd64.exe",
  "win32:arm64": "ssotctl-windows-arm64.exe",
};

const SHA256_HEX_RE = /^[0-9a-fA-F]{64}$/;
const REDIRECT_STATUSES = new Set([301, 302, 303, 307, 308]);

export function resolveAssetName(platform = process.platform, arch = process.arch) {
  return PLATFORM_ASSETS[`${platform}:${arch}`] || null;
}

export function resolvePluginVersion(scriptPath = fileURLToPath(import.meta.url)) {
  const pluginRoot = path.resolve(path.dirname(scriptPath), "..");
  const candidates = [
    path.join(pluginRoot, ".codex-plugin", "plugin.json"),
    path.join(pluginRoot, ".claude-plugin", "plugin.json"),
    path.join(pluginRoot, "package.json"),
  ];
  for (const manifestPath of candidates) {
    if (!fs.existsSync(manifestPath)) continue;
    const raw = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
    if (typeof raw.version === "string" && raw.version.trim()) {
      return raw.version.trim();
    }
  }
  throw new Error(`unable to resolve plugin version from ${candidates[0]}`);
}

export function resolveCacheDir(version, env = process.env, platform = process.platform) {
  if (env.SSOTCTL_CACHE_DIR && env.SSOTCTL_CACHE_DIR.trim()) {
    return path.join(env.SSOTCTL_CACHE_DIR.trim(), version);
  }
  if (platform === "win32") {
    const localAppData = env.LOCALAPPDATA || path.join(os.homedir(), "AppData", "Local");
    return path.join(localAppData, "ssotctl", version);
  }
  const home = env.HOME || os.homedir();
  return path.join(home, ".cache", "ssotctl", version);
}

export function parseSha256Sums(text) {
  const map = new Map();
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const m = /^([0-9a-fA-F]{64})\s+\*?(.+)$/.exec(line);
    if (!m) continue;
    const hash = m[1].toLowerCase();
    const filename = m[2].trim().replace(/^\.\//, "");
    if (filename) map.set(filename, hash);
  }
  return map;
}

export function resolveAuthToken(baseUrl, env = process.env) {
  if (env.SSOTCTL_TOKEN && env.SSOTCTL_TOKEN.trim()) {
    return env.SSOTCTL_TOKEN.trim();
  }
  if (env.GH_TOKEN && env.GH_TOKEN.trim()) {
    return env.GH_TOKEN.trim();
  }
  if (env.GITHUB_TOKEN && env.GITHUB_TOKEN.trim()) {
    return env.GITHUB_TOKEN.trim();
  }

  let host = DEFAULT_HOST;
  let hostname = DEFAULT_HOST;
  try {
    const parsed = new URL(baseUrl);
    if (parsed.protocol !== "https:") return "";
    if (parsed.hostname === "127.0.0.1" || parsed.hostname === "localhost" || parsed.hostname === "::1") {
      return "";
    }
    host = parsed.host;
    hostname = parsed.hostname;
  } catch {
    return "";
  }

  if (hostname === "github.com" || hostname === "api.github.com") {
    const gh = spawnSync("gh", ["auth", "token"], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
      env,
    });
    if (!gh.error && gh.status === 0 && gh.stdout && gh.stdout.trim()) {
      return gh.stdout.trim();
    }
  }

  const credHost = hostname === "api.github.com" ? "github.com" : host;
  const res = spawnSync("git", ["credential", "fill"], {
    input: `url=https://${credHost}\n\n`,
    encoding: "utf8",
    stdio: ["pipe", "pipe", "pipe"],
    env: { ...env, GIT_TERMINAL_PROMPT: "0" },
  });
  if (res.error || res.status !== 0 || !res.stdout) return "";
  const match = res.stdout.match(/^password=(.+)$/m);
  return match ? match[1].trim() : "";
}

export function formatManualCurlCommand({
  binaryUrl,
  cacheDir,
  cachePath,
  version,
  assetName,
  useGhCli = false,
  repo = DEFAULT_REPO,
  platform = process.platform,
}) {
  if (useGhCli && version && assetName) {
    if (platform === "win32") {
      return `mkdir "${cacheDir}" 2>nul & gh release download "v${version}" -R "${repo}" -p "${assetName}" -D "${cacheDir}"`;
    }
    return `mkdir -p "${cacheDir}" && gh release download "v${version}" -R "${repo}" -p "${assetName}" -D "${cacheDir}" && chmod +x "${cachePath}"`;
  }
  if (platform === "win32") {
    return `mkdir "${cacheDir}" 2>nul & curl -fsSL "${binaryUrl}" -o "${cachePath}"`;
  }
  return `mkdir -p "${cacheDir}" && curl -fsSL "${binaryUrl}" -o "${cachePath}" && chmod +x "${cachePath}"`;
}

function failLine(reason, manualCmd) {
  const singleLineReason = String(reason).replace(/\s+/g, " ").trim();
  return `ssotctl: ${singleLineReason} — manual download: ${manualCmd}\n`;
}

export function normalizeProxyUrl(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  const spaceHostPort = /^([^\s:/]+)\s+(\d{2,5})$/.exec(trimmed);
  if (spaceHostPort) {
    return `http://${spaceHostPort[1]}:${spaceHostPort[2]}`;
  }
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(trimmed)) {
    return trimmed;
  }
  return `http://${trimmed}`;
}

export function resolveProxyUrl(targetUrl, env = process.env) {
  const rawProxy =
    env.SSOTCTL_PROXY ||
    env.TDLE_PROXY ||
    env.HTTPS_PROXY ||
    env.https_proxy ||
    env.HTTP_PROXY ||
    env.http_proxy ||
    env.ALL_PROXY ||
    env.all_proxy ||
    "";
  const proxyUrl = normalizeProxyUrl(rawProxy);
  if (!proxyUrl) return "";

  let hostname = "";
  try {
    hostname = new URL(targetUrl).hostname.toLowerCase();
  } catch {
    return "";
  }
  if (!hostname || hostname === "127.0.0.1" || hostname === "localhost" || hostname === "::1" || hostname === "[::1]") {
    return "";
  }

  const noProxy = String(env.NO_PROXY || env.no_proxy || "").trim();
  if (noProxy) {
    for (const entry of noProxy.split(",")) {
      const rule = entry.trim().toLowerCase();
      if (!rule) continue;
      if (rule === "*") return "";
      const bare = rule.replace(/^\./, "").replace(/:\d+$/, "");
      if (hostname === bare || hostname.endsWith(`.${bare}`)) {
        return "";
      }
    }
  }
  return proxyUrl;
}

function fetchBufferViaCurl(url, headers, proxyUrl) {
  const tmpFile = path.join(
    os.tmpdir(),
    `.ssotctl-fetch-${process.pid}-${crypto.randomBytes(6).toString("hex")}.tmp`,
  );
  try {
    const args = ["-sSL", "--max-time", "60", "--proxy", proxyUrl, "-A", USER_AGENT];
    for (const [k, v] of Object.entries(headers || {})) {
      if (v !== undefined && v !== null && String(v) !== "") {
        args.push("-H", `${k}: ${v}`);
      }
    }
    args.push("-o", tmpFile, "-w", "%{http_code}", url);
    const res = spawnSync("curl", args, {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
    });
    if (res.error) {
      return null;
    }
    const status = Number.parseInt(String(res.stdout || "").trim(), 10) || 0;
    if (res.status !== 0 || status < 200 || status >= 300) {
      const err = new Error(
        status > 0
          ? `HTTP ${status} fetching ${url}`
          : `curl proxy fetch failed (${res.status}) fetching ${url}: ${String(res.stderr || "").trim()}`,
      );
      if (status > 0) err.status = status;
      throw err;
    }
    return fs.existsSync(tmpFile) ? fs.readFileSync(tmpFile) : Buffer.alloc(0);
  } finally {
    fs.rmSync(tmpFile, { force: true });
  }
}

async function fetchBuffer(url, headers, env = process.env) {
  const proxyUrl = resolveProxyUrl(url, env);
  if (proxyUrl) {
    const viaCurl = fetchBufferViaCurl(url, headers, proxyUrl);
    if (viaCurl !== null) {
      return viaCurl;
    }
  }
  const res = await fetch(url, {
    headers: { "User-Agent": USER_AGENT, ...headers },
    signal: AbortSignal.timeout(60_000),
  });
  if (!res.ok) {
    const err = new Error(`HTTP ${res.status} fetching ${url}`);
    err.status = res.status;
    throw err;
  }
  return Buffer.from(await res.arrayBuffer());
}

async function fetchGitHubReleaseAsset(assetUrl, token, env = process.env) {
  const headers = {
    Accept: "application/octet-stream",
    "X-GitHub-Api-Version": GITHUB_API_VERSION,
    "User-Agent": USER_AGENT,
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
  };
  const proxyUrl = resolveProxyUrl(assetUrl, env);
  if (proxyUrl) {
    // curl follows 302 redirects without forwarding Authorization headers to cross-origin CDN hosts by default.
    const viaCurl = fetchBufferViaCurl(assetUrl, headers, proxyUrl);
    if (viaCurl !== null) {
      return viaCurl;
    }
  }
  const res = await fetch(assetUrl, {
    headers,
    redirect: "manual",
    signal: AbortSignal.timeout(60_000),
  });
  if (REDIRECT_STATUSES.has(res.status)) {
    const location = res.headers.get("location");
    if (!location) {
      throw new Error(`HTTP ${res.status} redirect without Location for ${assetUrl}`);
    }
    const targetUrl = new URL(location, assetUrl).toString();
    // Do not forward GitHub Authorization header to signed CDN/object-storage URLs.
    return fetchBuffer(targetUrl, {}, env);
  }
  if (!res.ok) {
    const err = new Error(`HTTP ${res.status} fetching ${assetUrl}`);
    err.status = res.status;
    throw err;
  }
  return Buffer.from(await res.arrayBuffer());
}

async function fetchReleaseArtifactsFromGitHubApi({ apiBaseUrl, version, assetName, token, env = process.env }) {
  const tag = `v${version}`;
  const releaseUrl = `${apiBaseUrl.replace(/\/+$/, "")}/releases/tags/${encodeURIComponent(tag)}`;
  const headers = {
    Accept: "application/vnd.github+json",
    "X-GitHub-Api-Version": GITHUB_API_VERSION,
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
  };

  const releaseBuf = await fetchBuffer(releaseUrl, headers, env);
  let release;
  try {
    release = JSON.parse(releaseBuf.toString("utf8"));
  } catch (err) {
    throw new Error(`invalid GitHub release metadata JSON from ${releaseUrl}: ${err.message}`);
  }
  const assets = Array.isArray(release?.assets) ? release.assets : [];
  const sumsAsset = assets.find((a) => a?.name === "SHA256SUMS" && typeof a?.url === "string");
  if (!sumsAsset) {
    throw new Error(`release ${tag} missing SHA256SUMS asset`);
  }
  const binAsset = assets.find((a) => a?.name === assetName && typeof a?.url === "string");
  if (!binAsset) {
    throw new Error(`release ${tag} missing asset ${assetName}`);
  }

  const sumsBuf = await fetchGitHubReleaseAsset(sumsAsset.url, token, env);
  const binBuf = await fetchGitHubReleaseAsset(binAsset.url, token, env);
  return { sumsBuf, binBuf };
}

export async function ensureBinary({
  version,
  assetName,
  baseUrl,
  apiBaseUrl = DEFAULT_GITHUB_API_URL,
  cacheDir,
  cachePath,
  env = process.env,
  platform = process.platform,
}) {
  if (fs.existsSync(cachePath) && fs.statSync(cachePath).isFile()) {
    return cachePath;
  }

  const hasCustomBase = Boolean(env.SSOTCTL_BASE_URL && env.SSOTCTL_BASE_URL.trim());
  const customApiUrl = env.SSOTCTL_GITHUB_API_URL && env.SSOTCTL_GITHUB_API_URL.trim();
  const trimmedBase = baseUrl.replace(/\/+$/, "");
  const tag = `v${version}`;
  const binaryUrl = `${trimmedBase}/${encodeURIComponent(tag)}/${encodeURIComponent(assetName)}`;
  const sumsUrl = `${trimmedBase}/${encodeURIComponent(tag)}/SHA256SUMS`;

  let sumsBuf;
  let binBuf;

  if (!hasCustomBase && customApiUrl) {
    const token = resolveAuthToken(customApiUrl, env);
    ({ sumsBuf, binBuf } = await fetchReleaseArtifactsFromGitHubApi({
      apiBaseUrl: customApiUrl,
      version,
      assetName,
      token,
      env,
    }));
  } else if (hasCustomBase) {
    const token = resolveAuthToken(trimmedBase, env);
    const headers = token ? { Authorization: `Bearer ${token}` } : {};
    sumsBuf = await fetchBuffer(sumsUrl, headers, env);
    binBuf = await fetchBuffer(binaryUrl, headers, env);
  } else {
    // Default public GitHub Releases CDN first: zero auth required, zero API rate limit,
    // and immune to expired or org-scoped tokens in the user's shell environment.
    try {
      sumsBuf = await fetchBuffer(sumsUrl, {}, env);
      binBuf = await fetchBuffer(binaryUrl, {}, env);
    } catch (publicErr) {
      const status = publicErr?.status;
      const token = (status === 401 || status === 403 || status === 404)
        ? resolveAuthToken(DEFAULT_GITHUB_API_URL, env)
        : "";
      if (token) {
        ({ sumsBuf, binBuf } = await fetchReleaseArtifactsFromGitHubApi({
          apiBaseUrl,
          version,
          assetName,
          token,
          env,
        }));
      } else {
        throw publicErr;
      }
    }
  }

  const sums = parseSha256Sums(sumsBuf.toString("utf8"));
  const expectedHash = sums.get(assetName);
  if (!expectedHash || !SHA256_HEX_RE.test(expectedHash)) {
    throw new Error(`SHA256SUMS missing valid entry for ${assetName}`);
  }

  const actualHash = crypto.createHash("sha256").update(binBuf).digest("hex");
  const expectedBytes = Buffer.from(expectedHash, "hex");
  const actualBytes = Buffer.from(actualHash, "hex");
  if (expectedBytes.length !== actualBytes.length || !crypto.timingSafeEqual(expectedBytes, actualBytes)) {
    throw new Error(`checksum mismatch for ${assetName} (expected ${expectedHash}, got ${actualHash})`);
  }

  fs.mkdirSync(cacheDir, { recursive: true });
  const tmpPath = path.join(
    cacheDir,
    `.${assetName}.${process.pid}.${crypto.randomBytes(6).toString("hex")}.tmp`,
  );
  let renamed = false;
  try {
    fs.writeFileSync(tmpPath, binBuf);
    if (platform !== "win32") {
      fs.chmodSync(tmpPath, 0o755);
    }
    try {
      fs.renameSync(tmpPath, cachePath);
      renamed = true;
    } catch (renameErr) {
      if (fs.existsSync(cachePath) && fs.statSync(cachePath).isFile()) {
        return cachePath;
      }
      throw renameErr;
    }
  } finally {
    if (!renamed) {
      fs.rmSync(tmpPath, { force: true });
    }
  }
  return cachePath;
}

export async function prefetch({ env = process.env, platform = process.platform, arch = process.arch } = {}) {
  const version = resolvePluginVersion();
  const assetName = resolveAssetName(platform, arch);
  if (!assetName) return 2;
  const baseUrl = ((env.SSOTCTL_BASE_URL && env.SSOTCTL_BASE_URL.trim()) || DEFAULT_BASE_URL).replace(/\/+$/, "");
  const cacheDir = resolveCacheDir(version, env, platform);
  await ensureBinary({ version, assetName, baseUrl, cacheDir, cachePath: path.join(cacheDir, assetName), env, platform });
  return 0;
}

export async function runLauncher({
  argv = process.argv.slice(2),
  env = process.env,
  platform = process.platform,
  arch = process.arch,
  stderr = process.stderr,
} = {}) {
  if (argv[0] === "--prefetch") {
    try {
      return await prefetch({ env, platform, arch });
    } catch (err) {
      stderr.write(`ssotctl: prefetch failed: ${String(err?.message || err).replace(/\s+/g, " ")}\n`);
      return 2;
    }
  }
  const overrideBin = env.SSOTCTL_BIN && env.SSOTCTL_BIN.trim();
  if (overrideBin) {
    const res = spawnSync(overrideBin, argv, { stdio: "inherit", env });
    if (res.error) {
      stderr.write(`ssotctl: failed to run SSOTCTL_BIN (${overrideBin}): ${res.error.message}\n`);
      return 2;
    }
    return res.status ?? 2;
  }

  const hasCustomBase = Boolean(env.SSOTCTL_BASE_URL && env.SSOTCTL_BASE_URL.trim());
  const baseUrl = (env.SSOTCTL_BASE_URL && env.SSOTCTL_BASE_URL.trim()) || DEFAULT_BASE_URL;
  const trimmedBase = baseUrl.replace(/\/+$/, "");

  let version;
  try {
    version = resolvePluginVersion();
  } catch (err) {
    const fallbackUrl = `${trimmedBase}/v<version>/ssotctl-<os>-<arch>`;
    stderr.write(
      failLine(err.message || err, `curl -fsSL "${fallbackUrl}" -o ssotctl && chmod +x ssotctl`),
    );
    return 2;
  }

  const assetName = resolveAssetName(platform, arch);
  const cacheDir = resolveCacheDir(version, env, platform);
  if (!assetName) {
    const fallbackName = `ssotctl-${platform}-${arch}`;
    const fallbackUrl = `${trimmedBase}/v${encodeURIComponent(version)}/${fallbackName}`;
    stderr.write(
      failLine(
        `unsupported platform ${platform}/${arch}`,
        formatManualCurlCommand({
          binaryUrl: fallbackUrl,
          cacheDir,
          cachePath: path.join(cacheDir, fallbackName),
          version,
          assetName: fallbackName,
          useGhCli: !hasCustomBase,
          platform,
        }),
      ),
    );
    return 2;
  }

  const cachePath = path.join(cacheDir, assetName);
  const binaryUrl = `${trimmedBase}/v${encodeURIComponent(version)}/${encodeURIComponent(assetName)}`;
  const manualCmd = formatManualCurlCommand({
    binaryUrl,
    cacheDir,
    cachePath,
    version,
    assetName,
    useGhCli: !hasCustomBase,
    platform,
  });

  try {
    await ensureBinary({ version, assetName, baseUrl: trimmedBase, cacheDir, cachePath, env, platform });
  } catch (err) {
    stderr.write(failLine(err.message || err, manualCmd));
    return 2;
  }

  const res = spawnSync(cachePath, argv, { stdio: "inherit", env });
  if (res.error) {
    stderr.write(failLine(`failed to execute ${cachePath}: ${res.error.message}`, manualCmd));
    return 2;
  }
  return res.status ?? 2;
}

const isMain = process.argv[1] && fs.realpathSync(process.argv[1]) === fs.realpathSync(fileURLToPath(import.meta.url));
if (isMain) {
  runLauncher()
    .then((code) => process.exit(code))
    .catch((err) => {
      process.stderr.write(`ssotctl: ${String(err?.message || err).replace(/\s+/g, " ")}\n`);
      process.exit(2);
    });
}
