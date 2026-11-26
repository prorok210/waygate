import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const webDir = resolve(scriptDir, "..");
const specPath = resolve(webDir, "../docs/openapi.yaml");
const schemaPath = resolve(webDir, "src/api/schema.d.ts");
const cliPath = resolve(webDir, "node_modules/openapi-typescript/bin/cli.js");

function formatFirstDiff(expectedText, actualText) {
  const expectedLines = expectedText.split("\n");
  const actualLines = actualText.split("\n");
  const maxLen = Math.max(expectedLines.length, actualLines.length);

  for (let i = 0; i < maxLen; i += 1) {
    if (expectedLines[i] !== actualLines[i]) {
      const start = Math.max(0, i - 2);
      const end = Math.min(maxLen, i + 4);
      const preview = [`First difference at line ${i + 1}:`];
      for (let line = start; line < end; line += 1) {
        const exp = expectedLines[line];
        const act = actualLines[line];
        if (exp === act) {
          preview.push(`  ${line + 1} | ${act ?? ""}`);
        } else {
          if (act !== undefined) {
            preview.push(`- ${line + 1} | ${act}`);
          }
          if (exp !== undefined) {
            preview.push(`+ ${line + 1} | ${exp}`);
          }
        }
      }
      return preview.join("\n");
    }
  }
  return "Files differ in trailing whitespace or line endings.";
}

const tempDir = mkdtempSync(join(tmpdir(), "waygate-openapi-"));
const tempSchemaPath = join(tempDir, "schema.d.ts");

try {
  execFileSync(process.execPath, [cliPath, specPath, "-o", tempSchemaPath], {
    cwd: webDir,
    stdio: ["ignore", "pipe", "pipe"]
  });

  const expected = readFileSync(tempSchemaPath, "utf8").replace(/\r\n/g, "\n");
  if (!existsSync(schemaPath)) {
    console.error("ERROR: web/src/api/schema.d.ts does not exist.");
    console.error("Run `npm --prefix web run api:gen` to generate it from docs/openapi.yaml.");
    process.exitCode = 1;
  } else {
    const actual = readFileSync(schemaPath, "utf8").replace(/\r\n/g, "\n");
    if (actual !== expected) {
      console.error("ERROR: web/src/api/schema.d.ts is out of sync with docs/openapi.yaml.");
      console.error(formatFirstDiff(expected, actual));
      console.error("\nRun `npm --prefix web run api:gen` to regenerate src/api/schema.d.ts.");
      process.exitCode = 1;
    } else {
      console.log("OK: web/src/api/schema.d.ts is in sync with docs/openapi.yaml.");
    }
  }
} finally {
  rmSync(tempDir, { recursive: true, force: true });
}
