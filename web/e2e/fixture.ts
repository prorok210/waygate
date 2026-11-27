import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { test as base, expect, type ConsoleMessage, type Page } from "@playwright/test";

export interface WaygateInstance {
  adminBaseUrl: string;
  subBaseUrl: string;
  adminPort: number;
  subPort: number;
  adminUsername: string;
  adminPassword: string;
  stop: () => Promise<void>;
}

export interface StartWaygatedOptions {
  withExamplePlugin?: boolean;
}

const ADMIN_USERNAME = "admin";
const ADMIN_PASSWORD = "waygate-e2e-admin-pass-1";
const HEALTH_TIMEOUT_MS = 12_000;

function getFreePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.unref();
    srv.on("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const address = srv.address();
      if (!address || typeof address === "string") {
        srv.close(() => reject(new Error("Failed to resolve ephemeral port")));
        return;
      }
      const { port } = address;
      srv.close((closeErr) => {
        if (closeErr) {
          reject(closeErr);
          return;
        }
        resolve(port);
      });
    });
  });
}

async function allocateTwoPorts(): Promise<{ adminPort: number; subPort: number }> {
  const adminPort = await getFreePort();
  let subPort = await getFreePort();
  while (subPort === adminPort) {
    subPort = await getFreePort();
  }
  return { adminPort, subPort };
}

function runWaygatedCli(binPath: string, args: string[], stdinInput?: string): void {
  const res = spawnSync(binPath, args, {
    input: stdinInput,
    encoding: "utf8"
  });
  if (res.status !== 0) {
    throw new Error(
      `waygated ${args.join(" ")} failed (status=${String(res.status)}):\nstdout: ${res.stdout}\nstderr: ${res.stderr}`
    );
  }
}

async function waitForHealth(
  adminBaseUrl: string,
  proc: ChildProcess,
  logs: string[]
): Promise<void> {
  const deadline = Date.now() + HEALTH_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (proc.exitCode !== null) {
      throw new Error(
        `waygated exited prematurely with code ${String(proc.exitCode)}:\n${logs.join("")}`
      );
    }
    try {
      const resp = await fetch(`${adminBaseUrl}/api/v1/health`);
      if (resp.status === 200) {
        return;
      }
    } catch {
      // Server still starting up.
    }
    await new Promise((r) => setTimeout(r, 75));
  }
  throw new Error(`Timed out waiting for ${adminBaseUrl}/api/v1/health:\n${logs.join("")}`);
}

async function stopProcess(proc: ChildProcess): Promise<void> {
  if (proc.exitCode !== null) {
    return;
  }
  await new Promise<void>((resolve) => {
    const timer = setTimeout(() => {
      if (proc.exitCode === null) {
        proc.kill("SIGKILL");
      }
      resolve();
    }, 5_000);
    proc.once("exit", () => {
      clearTimeout(timer);
      resolve();
    });
    proc.kill("SIGTERM");
  });
}

export async function startWaygatedInstance(
  opts: StartWaygatedOptions = {}
): Promise<WaygateInstance> {
  const binPath = path.resolve(import.meta.dirname, "../../bin/waygated");
  if (!fs.existsSync(binPath)) {
    throw new Error(`Missing built binary at ${binPath}. Run 'make build' first.`);
  }

  const rawTmp = fs.mkdtempSync(path.join(os.tmpdir(), "waygate-e2e-"));
  const rootDir = fs.realpathSync(rawTmp);
  fs.chmodSync(rootDir, 0o700);

  let proc: ChildProcess | null = null;
  try {
    const dataDir = path.join(rootDir, "data");
    const pkiDir = path.join(rootDir, "pki");
    fs.mkdirSync(dataDir, { mode: 0o700 });
    fs.chmodSync(dataDir, 0o700);
    fs.mkdirSync(pkiDir, { mode: 0o700 });
    fs.chmodSync(pkiDir, 0o700);

    let providersDir = "";
    if (opts.withExamplePlugin) {
      providersDir = path.join(rootDir, "providers.d");
      fs.mkdirSync(providersDir, { mode: 0o700 });
      fs.chmodSync(providersDir, 0o700);

      const repoRoot = path.resolve(import.meta.dirname, "../..");
      const pluginBinPath = path.join(providersDir, "example-vm");
      const buildRes = spawnSync(
        "go",
        ["build", "-o", pluginBinPath, "./cmd/waygate-provider-example"],
        {
          cwd: repoRoot,
          encoding: "utf8"
        }
      );
      if (buildRes.status !== 0) {
        throw new Error(
          `Failed to build waygate-provider-example (status=${String(buildRes.status)}):\nstdout: ${buildRes.stdout}\nstderr: ${buildRes.stderr}`
        );
      }
      fs.chmodSync(pluginBinPath, 0o755);
    }

    const { adminPort, subPort } = await allocateTwoPorts();
    const configPath = path.join(rootDir, "waygated.json");
    const configPayload = {
      data_dir: dataDir,
      db_path: path.join(dataDir, "waygate.db"),
      master_key_path: path.join(dataDir, "master.key"),
      pki_dir: pkiDir,
      ...(providersDir ? { providers_dir: providersDir } : {}),
      admin_listen: `127.0.0.1:${adminPort}`,
      sub_listen: `127.0.0.1:${subPort}`,
      sub_base_url: "https://sub.example.com",
      sub_prefix: "sub",
      profile_title: "Waygate",
      profile_update_hours: 12,
      secure_cookies: "never"
    };
    fs.writeFileSync(configPath, `${JSON.stringify(configPayload, null, 2)}\n`, {
      mode: 0o600
    });
    fs.chmodSync(configPath, 0o600);

    runWaygatedCli(binPath, ["pki", "init", "--config", configPath]);
    runWaygatedCli(
      binPath,
      [
        "admin",
        "init",
        "--config",
        configPath,
        "--username",
        ADMIN_USERNAME,
        "--password-stdin"
      ],
      `${ADMIN_PASSWORD}\n`
    );

    const logs: string[] = [];
    const child = spawn(binPath, ["serve", "--config", configPath], {
      stdio: ["ignore", "pipe", "pipe"]
    });
    proc = child;
    child.stdout.on("data", (chunk: Buffer) => {
      logs.push(chunk.toString("utf8"));
      if (logs.length > 200) {
        logs.shift();
      }
    });
    child.stderr.on("data", (chunk: Buffer) => {
      logs.push(chunk.toString("utf8"));
      if (logs.length > 200) {
        logs.shift();
      }
    });

    const adminBaseUrl = `http://127.0.0.1:${adminPort}`;
    const subBaseUrl = `http://127.0.0.1:${subPort}`;
    await waitForHealth(adminBaseUrl, child, logs);

    return {
      adminBaseUrl,
      subBaseUrl,
      adminPort,
      subPort,
      adminUsername: ADMIN_USERNAME,
      adminPassword: ADMIN_PASSWORD,
      stop: async () => {
        try {
          await stopProcess(child);
        } finally {
          fs.rmSync(rootDir, { recursive: true, force: true });
        }
      }
    };
  } catch (err) {
    if (proc) {
      await stopProcess(proc);
    }
    fs.rmSync(rootDir, { recursive: true, force: true });
    throw err;
  }
}

export async function loginAsAdmin(page: Page, waygate: WaygateInstance): Promise<void> {
  await page.goto(waygate.adminBaseUrl);
  await page.locator("#wg-login-username").fill(waygate.adminUsername);
  await page.locator("#wg-login-password").fill(waygate.adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
}

interface E2EFixtures {
  waygate: WaygateInstance;
  guardBrowserErrors: void;
}

function isExpectedBrowserProbeConsoleError(msg: ConsoleMessage): boolean {
  const text = msg.text();
  const url = msg.location().url;
  if (text.includes("401 (Unauthorized)") && url.endsWith("/api/v1/auth/me")) {
    return true;
  }
  if (text.includes("404 (Not Found)") && url.endsWith("/favicon.ico")) {
    return true;
  }
  return false;
}

export const test = base.extend<E2EFixtures>({
  waygate: async ({}, use) => {
    const instance = await startWaygatedInstance();
    try {
      await use(instance);
    } finally {
      await instance.stop();
    }
  },
  guardBrowserErrors: [
    async ({ page }, use) => {
      const consoleErrors: string[] = [];
      const pageErrors: string[] = [];
      const onConsole = (msg: ConsoleMessage) => {
        if (msg.type() === "error" && !isExpectedBrowserProbeConsoleError(msg)) {
          consoleErrors.push(`${msg.text()} (${msg.location().url || "unknown"})`);
        }
      };
      const onPageError = (err: Error) => {
        pageErrors.push(err.message);
      };
      page.on("console", onConsole);
      page.on("pageerror", onPageError);
      try {
        await use();
      } finally {
        page.off("console", onConsole);
        page.off("pageerror", onPageError);
        expect(consoleErrors, `Unexpected console.error: ${consoleErrors.join("; ")}`).toEqual(
          []
        );
        expect(pageErrors, `Unexpected pageerror: ${pageErrors.join("; ")}`).toEqual([]);
      }
    },
    { auto: true }
  ]
});

export { expect };
