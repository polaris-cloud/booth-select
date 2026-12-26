// Run from a clean checkout or worktree. Only the compiled fixture can be launched.
const { spawnSync } = require("node:child_process");
const { mkdtempSync, rmSync, statSync } = require("node:fs");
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
const winBinary = path.join(temp, "BoothSelect-win.exe");
function runWithEnv(extraEnv, command, ...args) {
  const prefix = Object.entries(extraEnv)
    .map(([k, v]) => `${k}=${v}`)
    .join(" ");
  console.log("\n>", prefix ? `${prefix} ${command}` : command, ...args);
  const env = { ...process.env, ...extraEnv };
  delete env.BOOTHSELECT_GITHUB_TOKEN;
  delete env.BOOTH_PREVIEW;
  const result = spawnSync(command, args, { cwd: root, stdio: "inherit", env });
  if (result.error) throw result.error;
  if (result.status !== 0)
    throw new Error(command + " failed. See docs/verification.md");
}
const run = (command, ...args) => runWithEnv({}, command, ...args);
try {
  require.resolve("playwright-core");
  const dir = require("./report.cjs").runDirectory();
  const metrics = path.join(dir, "performance.json");
  console.log("Performance report:", metrics);
  run(process.execPath, "--test", "checks/visual.test.cjs");
  run(process.execPath, "--test", "checks/frontend.test.cjs");
  run(process.execPath, "--test", "checks/release.test.cjs");
  run("go", "vet", "./...");
  runWithEnv({ GOOS: "windows", GOARCH: "amd64" }, "go", "vet", "./...");
  runWithEnv(
    { GOOS: "windows", GOARCH: "amd64" },
    "go",
    "build",
    "-trimpath",
    "-ldflags=-s -w -H=windowsgui",
    "-o",
    winBinary,
    ".",
  );
  run("go", "test", "-v", "-count=1", "./...");
  run("go", "test", "-c", "-o", binary);
  try {
    run(
      binary,
      "-test.run=^TestPerformanceRegression$",
      "-test.v",
      "-performance-report=" + metrics,
    );
    if (!statSync(metrics).size)
      throw new Error("Missing performance evidence");
  } catch (error) {
    // Still collect browser evidence for a slow run.
    console.error(error.message);
    process.exitCode = 1;
  }
  process.env.BOOTH_REPORT_DIR = dir;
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
