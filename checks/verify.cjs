// Run from a clean checkout or worktree. Only the compiled fixture can be launched.
const { spawnSync } = require("node:child_process");
const { mkdtempSync, rmSync } = require("node:fs");
const path = require("node:path");
const os = require("node:os");

const args = process.argv.slice(2);
if (args.some((arg) => arg !== "--headed")) {
  console.error("Usage: node checks/verify.cjs [--headed]");
  process.exit(2);
}
const root = path.join(__dirname, "..");
const temp = mkdtempSync(path.join(os.tmpdir(), "booth-verify-"));
const binary = path.join(temp, "browser.test.exe");
function run(command, ...args) {
  console.log("\n>", command, ...args);
  const env = { ...process.env };
  delete env.BOOTHSELECT_GITHUB_TOKEN;
  delete env.BOOTH_PREVIEW;
  const result = spawnSync(command, args, { cwd: root, stdio: "inherit", env });
  if (result.error) throw result.error;
  if (result.status !== 0)
    throw new Error(command + " failed. See docs/verification.md");
}
try {
  require.resolve("playwright-core");
  run("go", "vet", "./...");
  run("go", "test", "-v", "-count=1", "./...");
  run("go", "test", "-c", "-o", binary);
  run(process.execPath, "checks/browser.cjs", binary, ...args);
} catch (error) {
  console.error(
    error.code === "MODULE_NOT_FOUND"
      ? "Run npm ci --prefix checks --ignore-scripts first."
      : error.message,
  );
  process.exitCode = 1;
} finally {
  rmSync(temp, { recursive: true, force: true });
}
