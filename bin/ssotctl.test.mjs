import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
  DEFAULT_REPO,
  ensureBinary,
  formatManualCurlCommand,
  normalizeProxyUrl,
  parseSha256Sums,
  resolveAssetName,
  resolveCacheDir,
  resolvePluginVersion,
  resolveProxyUrl,
  runLauncher,
} from "./ssotctl.mjs";

const LAUNCHER_PATH = path.join(path.dirname(fileURLToPath(import.meta.url)), "ssotctl.mjs");

function sha256Hex(buf) {
  return crypto.createHash("sha256").update(buf).digest("hex");
}

function makeStubScript() {
  return Buffer.from(
    [
      "#!/bin/sh",
      'printf "STUB_ARGS:%s\\n" "$*"',
      'exit "${SSOTCTL_TEST_EXIT:-0}"',
      "",
    ].join("\n"),
    "utf8",
  );
}

async function startFixtureServer(handler) {
  const requests = [];
  const server = http.createServer((req, res) => {
    requests.push({ method: req.method, url: req.url, headers: req.headers });
    handler(req, res);
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address();
  return {
    origin: `http://127.0.0.1:${port}`,
    baseUrl: `http://127.0.0.1:${port}/releases/download`,
    requests,
    close: () =>
      new Promise((resolve) => {
        server.closeAllConnections?.();
        server.close(resolve);
      }),
  };
}

function runLauncherProcess(args, extraEnv, launcherPath = LAUNCHER_PATH) {
  return spawnLauncherAsync(args, extraEnv, launcherPath);
}

function spawnLauncherAsync(args, extraEnv, launcherPath = LAUNCHER_PATH) {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [launcherPath, ...args], {
      env: {
        PATH: process.env.PATH,
        HOME: process.env.HOME,
        ...extraEnv,
      },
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
    child.on("close", (code) => resolve({ status: code, stdout, stderr }));
  });
}

test("helper unit behavior: asset names, SHA256SUMS parsing, cache paths, plugin version", () => {
  assert.equal(resolveAssetName("darwin", "arm64"), "ssotctl-darwin-arm64");
  assert.equal(resolveAssetName("darwin", "x64"), "ssotctl-darwin-amd64");
  assert.equal(resolveAssetName("linux", "x64"), "ssotctl-linux-amd64");
  assert.equal(resolveAssetName("linux", "arm64"), "ssotctl-linux-arm64");
  assert.equal(resolveAssetName("win32", "x64"), "ssotctl-windows-amd64.exe");
  assert.equal(resolveAssetName("win32", "arm64"), "ssotctl-windows-arm64.exe");
  assert.equal(resolveAssetName("freebsd", "riscv64"), null);

  assert.equal(normalizeProxyUrl("10.46.35.24:10080"), "http://10.46.35.24:10080");
  assert.equal(normalizeProxyUrl("10.46.35.24 10080"), "http://10.46.35.24:10080");
  assert.equal(normalizeProxyUrl("socks5://10.46.35.24:10080"), "socks5://10.46.35.24:10080");
  assert.equal(
    resolveProxyUrl("https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/download/v1.0.4/SHA256SUMS", {
      SSOTCTL_PROXY: "10.46.35.24:10080",
    }),
    "http://10.46.35.24:10080",
  );
  assert.equal(
    resolveProxyUrl("http://127.0.0.1:8080/releases/download/v1.0.4/SHA256SUMS", {
      HTTPS_PROXY: "http://10.46.35.24:10080",
    }),
    "",
  );
  assert.equal(
    resolveProxyUrl("https://github.com/test", {
      HTTPS_PROXY: "http://10.46.35.24:10080",
      NO_PROXY: "github.com,example.com",
    }),
    "",
  );

  const version = resolvePluginVersion(LAUNCHER_PATH);
  assert.match(version, /^\d+\.\d+\.\d+$/);

  const sums = parseSha256Sums(
    [
      "# comment",
      `${"a".repeat(64)}  ssotctl-darwin-arm64`,
      `${"B".repeat(64)} *./ssotctl-linux-amd64`,
      "invalid-line",
    ].join("\n"),
  );
  assert.equal(sums.get("ssotctl-darwin-arm64"), "a".repeat(64));
  assert.equal(sums.get("ssotctl-linux-amd64"), "b".repeat(64));
  assert.equal(sums.size, 2);

  assert.equal(
    resolveCacheDir("1.2.3", { HOME: "/tmp/home" }, "linux"),
    path.join("/tmp/home", ".cache", "ssotctl", "1.2.3"),
  );
  assert.equal(
    resolveCacheDir("1.2.3", { LOCALAPPDATA: "C:\\Users\\u\\AppData\\Local" }, "win32"),
    path.join("C:\\Users\\u\\AppData\\Local", "ssotctl", "1.2.3"),
  );
  assert.match(
    formatManualCurlCommand({
      binaryUrl: "https://example.test/bin",
      cacheDir: "/tmp/c",
      cachePath: "/tmp/c/bin",
      platform: "linux",
    }),
    /curl -fsSL/,
  );
  assert.match(
    formatManualCurlCommand({
      binaryUrl: "https://example.test/bin",
      cacheDir: "/tmp/c",
      cachePath: "/tmp/c/bin",
      version: "1.0.0",
      assetName: "ssotctl-linux-amd64",
      useGhCli: true,
      platform: "linux",
    }),
    new RegExp(`gh release download "v1\\.0\\.0" -R "${DEFAULT_REPO.replace("/", "\\/")}"`),
  );
});

test("fresh download with valid SHA256 runs binary, sends Bearer token, propagates exit codes, then hits cache without network", {
  skip: process.platform === "win32",
}, async () => {
  const version = resolvePluginVersion(LAUNCHER_PATH);
  const asset = resolveAssetName();
  assert.ok(asset, `expected supported test host platform ${process.platform}/${process.arch}`);

  const stub = makeStubScript();
  const digest = sha256Hex(stub);
  const sumsText = `${digest}  ${asset}\n`;
  const expectedPrefix = `/releases/download/v${version}/`;

  const srv = await startFixtureServer((req, res) => {
    if (req.url === `${expectedPrefix}SHA256SUMS`) {
      res.writeHead(200, { "Content-Type": "text/plain" });
      res.end(sumsText);
      return;
    }
    if (req.url === `${expectedPrefix}${asset}`) {
      res.writeHead(200, { "Content-Type": "application/octet-stream" });
      res.end(stub);
      return;
    }
    res.writeHead(404);
    res.end("not found");
  });

  const tmpCache = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-ok-"));
  try {
    const res0 = await runLauncherProcess(["verify", "outcome", "--json"], {
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: tmpCache,
      SSOTCTL_TOKEN: "fixture-auth-val",
      SSOTCTL_TEST_EXIT: "0",
    });
    assert.equal(res0.status, 0, res0.stderr);
    assert.equal(res0.stdout.trim(), "STUB_ARGS:verify outcome --json");
    assert.equal(res0.stderr, "");
    assert.equal(srv.requests.length, 2);
    for (const r of srv.requests) {
      assert.equal(r.headers.authorization, "Bearer fixture-auth-val");
    }

    const cachedPath = path.join(tmpCache, version, asset);
    assert.ok(fs.existsSync(cachedPath), "expected cached binary to exist");
    assert.deepEqual(fs.readdirSync(path.join(tmpCache, version)), [asset]);

    const res1 = await runLauncherProcess(["verify", "outcome"], {
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: tmpCache,
      SSOTCTL_TOKEN: "fixture-auth-val",
      SSOTCTL_TEST_EXIT: "1",
    });
    assert.equal(res1.status, 1);
    assert.equal(res1.stdout.trim(), "STUB_ARGS:verify outcome");
    assert.equal(srv.requests.length, 2, "cache hit must not make network requests");
  } finally {
    await srv.close();
    fs.rmSync(tmpCache, { recursive: true, force: true });
  }
});

test("GitHub Releases API private-repo flow fetches metadata, follows asset 302 without forwarding Authorization, verifies SHA256, and executes", {
  skip: process.platform === "win32",
}, async () => {
  const version = resolvePluginVersion(LAUNCHER_PATH);
  const asset = resolveAssetName();
  const stub = makeStubScript();
  const sumsText = `${sha256Hex(stub)}  ${asset}\n`;

  let srv;
  srv = await startFixtureServer((req, res) => {
    if (req.url === `/releases/tags/v${version}`) {
      assert.equal(req.headers.authorization, "Bearer gh-private-token");
      assert.equal(req.headers.accept, "application/vnd.github+json");
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          tag_name: `v${version}`,
          assets: [
            { name: "SHA256SUMS", url: `${srv.origin}/releases/assets/101` },
            { name: asset, url: `${srv.origin}/releases/assets/102` },
          ],
        }),
      );
      return;
    }
    if (req.url === "/releases/assets/101") {
      assert.equal(req.headers.authorization, "Bearer gh-private-token");
      assert.equal(req.headers.accept, "application/octet-stream");
      res.writeHead(302, { Location: `${srv.origin}/cdn/SHA256SUMS?sig=1` });
      res.end();
      return;
    }
    if (req.url === "/releases/assets/102") {
      assert.equal(req.headers.authorization, "Bearer gh-private-token");
      assert.equal(req.headers.accept, "application/octet-stream");
      res.writeHead(302, { Location: `${srv.origin}/cdn/${asset}?sig=2` });
      res.end();
      return;
    }
    if (req.url === "/cdn/SHA256SUMS?sig=1") {
      res.writeHead(200, { "Content-Type": "text/plain" });
      res.end(sumsText);
      return;
    }
    if (req.url === `/cdn/${asset}?sig=2`) {
      res.writeHead(200, { "Content-Type": "application/octet-stream" });
      res.end(stub);
      return;
    }
    res.writeHead(404);
    res.end("not found");
  });

  const tmpCache = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-ghapi-"));
  try {
    const res = await runLauncherProcess(["version"], {
      SSOTCTL_GITHUB_API_URL: srv.origin,
      SSOTCTL_CACHE_DIR: tmpCache,
      GH_TOKEN: "gh-private-token",
      SSOTCTL_TEST_EXIT: "0",
    });
    assert.equal(res.status, 0, res.stderr);
    assert.equal(res.stdout.trim(), "STUB_ARGS:version");
    assert.equal(res.stderr, "");

    const cdnRequests = srv.requests.filter((r) => r.url.startsWith("/cdn/"));
    assert.equal(cdnRequests.length, 2, "expected 2 redirected CDN asset downloads");
    for (const r of cdnRequests) {
      assert.equal(r.headers.authorization, undefined, "redirected CDN request must not carry Authorization header");
    }
  } finally {
    await srv.close();
    fs.rmSync(tmpCache, { recursive: true, force: true });
  }
});

test("checksum mismatch exits 2, prints one stderr line with manual curl, and leaves cache clean", {
  skip: process.platform === "win32",
}, async () => {
  const version = resolvePluginVersion(LAUNCHER_PATH);
  const asset = resolveAssetName();
  const stub = makeStubScript();
  const wrongSums = `${"0".repeat(64)}  ${asset}\n`;
  const expectedPrefix = `/releases/download/v${version}/`;

  const srv = await startFixtureServer((req, res) => {
    if (req.url === `${expectedPrefix}SHA256SUMS`) {
      res.writeHead(200);
      res.end(wrongSums);
      return;
    }
    if (req.url === `${expectedPrefix}${asset}`) {
      res.writeHead(200);
      res.end(stub);
      return;
    }
    res.writeHead(404);
    res.end();
  });

  const tmpCache = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-badsha-"));
  try {
    const res = await runLauncherProcess(["version"], {
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: tmpCache,
    });
    assert.equal(res.status, 2);
    assert.equal(res.stdout, "");
    const lines = res.stderr.trim().split(/\r?\n/);
    assert.equal(lines.length, 1, `expected single stderr line, got:\n${res.stderr}`);
    assert.match(lines[0], /checksum mismatch/i);
    assert.match(lines[0], /curl -fsSL/);
    assert.deepEqual(fs.readdirSync(tmpCache), [], "checksum mismatch must leave nothing in cache");
  } finally {
    await srv.close();
    fs.rmSync(tmpCache, { recursive: true, force: true });
  }
});

test("HTTP 404 exits 2 with single-line stderr containing manual curl command", async () => {
  const srv = await startFixtureServer((_req, res) => {
    res.writeHead(404);
    res.end("not found");
  });

  const tmpCache = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-404-"));
  try {
    const res = await runLauncherProcess(["version"], {
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: tmpCache,
    });
    assert.equal(res.status, 2);
    assert.equal(res.stdout, "");
    const lines = res.stderr.trim().split(/\r?\n/);
    assert.equal(lines.length, 1, `expected single stderr line, got:\n${res.stderr}`);
    assert.match(lines[0], /HTTP 404/);
    assert.match(lines[0], /curl -fsSL/);
    assert.deepEqual(fs.readdirSync(tmpCache), []);
  } finally {
    await srv.close();
    fs.rmSync(tmpCache, { recursive: true, force: true });
  }
});

test("--prefetch caches the verified binary without running it", {
  skip: process.platform === "win32",
}, async () => {
  const version = resolvePluginVersion(LAUNCHER_PATH);
  const asset = resolveAssetName();
  const stub = makeStubScript();
  const prefix = `/releases/download/v${version}/`;
  const srv = await startFixtureServer((req, res) => {
    if (req.url === `${prefix}SHA256SUMS`) {
      res.writeHead(200);
      res.end(`${sha256Hex(stub)}  ${asset}\n`);
      return;
    }
    if (req.url === `${prefix}${asset}`) {
      res.writeHead(200);
      res.end(stub);
      return;
    }
    res.writeHead(404);
    res.end();
  });

  const tmpCache = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-prefetch-"));
  try {
    const res = await runLauncherProcess(["--prefetch"], {
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: tmpCache,
      SSOTCTL_TOKEN: "t",
    });
    assert.equal(res.status, 0, res.stderr);
    assert.equal(res.stdout, "", "prefetch must not execute the binary");
    assert.deepEqual(fs.readdirSync(path.join(tmpCache, version)), [asset]);
  } finally {
    await srv.close();
    fs.rmSync(tmpCache, { recursive: true, force: true });
  }
});

test("SSOTCTL_BIN override runs local binary directly without network calls", {
  skip: process.platform === "win32",
}, async () => {
  const srv = await startFixtureServer((_req, res) => {
    res.writeHead(500);
    res.end("must not be called");
  });

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-override-"));
  const localBin = path.join(tmpDir, "local-ssotctl");
  fs.writeFileSync(localBin, makeStubScript());
  fs.chmodSync(localBin, 0o755);

  try {
    const res = await runLauncherProcess(["verify", "outcome", "--repo", "/tmp/demo"], {
      SSOTCTL_BIN: localBin,
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: path.join(tmpDir, "cache"),
      SSOTCTL_TEST_EXIT: "1",
    });
    assert.equal(res.status, 1);
    assert.equal(res.stdout.trim(), "STUB_ARGS:verify outcome --repo /tmp/demo");
    assert.equal(srv.requests.length, 0);
  } finally {
    await srv.close();
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("launcher invoked through a symlinked path still runs", {
  skip: process.platform === "win32",
}, async () => {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-symlink-"));
  const linkDir = path.join(tmpDir, "linked-bin");
  fs.symlinkSync(path.dirname(LAUNCHER_PATH), linkDir);
  const localBin = path.join(tmpDir, "local-ssotctl");
  fs.writeFileSync(localBin, makeStubScript());
  fs.chmodSync(localBin, 0o755);

  try {
    const res = await runLauncherProcess(
      ["verify", "outcome"],
      { SSOTCTL_BIN: localBin, SSOTCTL_TEST_EXIT: "1" },
      path.join(linkDir, path.basename(LAUNCHER_PATH)),
    );
    assert.equal(res.status, 1);
    assert.equal(res.stdout.trim(), "STUB_ARGS:verify outcome");
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("concurrent first runs do not corrupt cache or leave temp files", {
  skip: process.platform === "win32",
}, async () => {
  const version = resolvePluginVersion(LAUNCHER_PATH);
  const asset = resolveAssetName();
  const stub = makeStubScript();
  const sumsText = `${sha256Hex(stub)}  ${asset}\n`;
  const expectedPrefix = `/releases/download/v${version}/`;

  const srv = await startFixtureServer((req, res) => {
    setTimeout(() => {
      if (req.url === `${expectedPrefix}SHA256SUMS`) {
        res.writeHead(200);
        res.end(sumsText);
      } else if (req.url === `${expectedPrefix}${asset}`) {
        res.writeHead(200);
        res.end(stub);
      } else {
        res.writeHead(404);
        res.end();
      }
    }, 25);
  });

  const tmpCache = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-launcher-race-"));
  try {
    const env = {
      SSOTCTL_BASE_URL: srv.baseUrl,
      SSOTCTL_CACHE_DIR: tmpCache,
      SSOTCTL_TEST_EXIT: "0",
    };
    const results = await Promise.all([
      spawnLauncherAsync(["version"], env),
      spawnLauncherAsync(["version"], env),
      spawnLauncherAsync(["version"], env),
    ]);
    for (const r of results) {
      assert.equal(r.status, 0, r.stderr);
      assert.equal(r.stdout.trim(), "STUB_ARGS:version");
    }
    const entries = fs.readdirSync(path.join(tmpCache, version));
    assert.deepEqual(entries, [asset], `unexpected leftover files: ${entries.join(", ")}`);
  } finally {
    await srv.close();
    fs.rmSync(tmpCache, { recursive: true, force: true });
  }
});

test("unsupported platform exits 2 with single-line stderr containing manual download command", async () => {
  let errOut = "";
  const code = await runLauncher({
    argv: ["version"],
    env: { SSOTCTL_CACHE_DIR: "/tmp/unused-cache" },
    platform: "plan9",
    arch: "mips",
    stderr: {
      write(chunk) {
        errOut += chunk;
      },
    },
  });
  assert.equal(code, 2);
  const lines = errOut.trim().split(/\r?\n/);
  assert.equal(lines.length, 1);
  assert.match(lines[0], /unsupported platform plan9\/mips/);
  assert.match(lines[0], /gh release download/);
});

test("default public release mode downloads unauthenticated first (immune to bad GH_TOKEN) and falls back to GitHub API on 404 when token exists", {
  skip: process.platform === "win32",
}, async () => {
  const version = resolvePluginVersion(LAUNCHER_PATH);
  const asset = resolveAssetName();
  const stub = makeStubScript();
  const sumsText = `${sha256Hex(stub)}  ${asset}\n`;
  const prefix = `/releases/download/v${version}/`;

  let publicEnabled = true;
  let srv;
  srv = await startFixtureServer((req, res) => {
    if (publicEnabled && req.url === `${prefix}SHA256SUMS`) {
      assert.equal(req.headers.authorization, undefined, "public CDN download must not attach shell GH_TOKEN");
      res.writeHead(200);
      res.end(sumsText);
      return;
    }
    if (publicEnabled && req.url === `${prefix}${asset}`) {
      assert.equal(req.headers.authorization, undefined);
      res.writeHead(200);
      res.end(stub);
      return;
    }
    if (req.url === `/api/releases/tags/v${version}`) {
      if (req.headers.authorization !== "Bearer valid-private-fallback") {
        res.writeHead(401);
        res.end("bad credentials");
        return;
      }
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          tag_name: `v${version}`,
          assets: [
            { name: "SHA256SUMS", url: `${srv.origin}/api/assets/1` },
            { name: asset, url: `${srv.origin}/api/assets/2` },
          ],
        }),
      );
      return;
    }
    if (req.url === "/api/assets/1") {
      res.writeHead(200);
      res.end(sumsText);
      return;
    }
    if (req.url === "/api/assets/2") {
      res.writeHead(200);
      res.end(stub);
      return;
    }
    res.writeHead(404);
    res.end("not found");
  });

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "ssotctl-public-first-"));
  try {
    // 1. Public release succeeds even when GH_TOKEN is expired/invalid.
    const cacheDir1 = path.join(tmpDir, "c1");
    const out1 = await ensureBinary({
      version,
      assetName: asset,
      baseUrl: srv.baseUrl,
      apiBaseUrl: `${srv.origin}/api`,
      cacheDir: cacheDir1,
      cachePath: path.join(cacheDir1, asset),
      env: { GH_TOKEN: "expired-bad-token" },
    });
    assert.ok(fs.existsSync(out1));

    // 2. Private fork (public URL 404) seamlessly falls back to authenticated GitHub API.
    publicEnabled = false;
    const cacheDir2 = path.join(tmpDir, "c2");
    const out2 = await ensureBinary({
      version,
      assetName: asset,
      baseUrl: srv.baseUrl,
      apiBaseUrl: `${srv.origin}/api`,
      cacheDir: cacheDir2,
      cachePath: path.join(cacheDir2, asset),
      env: { GH_TOKEN: "valid-private-fallback" },
    });
    assert.ok(fs.existsSync(out2));
  } finally {
    await srv.close();
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});
