const path = require("node:path");
const { mkdirSync, mkdtempSync, writeFileSync } = require("node:fs");
const { spawnSync } = require("node:child_process");
const { scenes, checkScene } = require("./visual.cjs");
const escape = (s) =>
  String(s)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");

function runDirectory() {
  const base = path.join(__dirname, "results");
  mkdirSync(base, { recursive: true });
  return mkdtempSync(path.join(base, "run-"));
}

function createReport(headed, dir = runDirectory()) {
  if (
    path.dirname(dir) !== path.join(__dirname, "results") ||
    !/^run-[a-zA-Z0-9]+$/.test(path.basename(dir))
  )
    throw new Error("报告只能保存在本次检查目录");
  const file = path.join(dir, "report.html");
  const checked = new Set(),
    failed = [];
  const image = (caption, bytes) =>
    `<img alt="${escape(caption)}" src="data:image/png;base64,${bytes.toString("base64")}">`;
  console.log("UI report:", file);
  const git = (...args) => spawnSync("git", args, { encoding: "utf8" });
  const sha = git("rev-parse", "--short", "HEAD").stdout?.trim() || "unknown";
  const dirty = git("status", "--porcelain").stdout?.trim()
    ? " + local edits"
    : "";
  const info = [
    sha + dirty,
    process.platform,
    process.arch,
    headed ? "可见窗口" : "无头模式",
    new Date().toISOString(),
  ];
  const frames = [];
  function save(status) {
    writeFileSync(
      file,
      `<!doctype html><html lang="zh-CN"><meta charset="utf-8">
 <meta name="viewport" content="width=device-width,initial-scale=1">
 <title>BoothSelect · UI 测试</title><style>
 body{font:16px/1.6 system-ui,sans-serif;background:#161819;color:#fafafa;margin:3vw auto;padding:0 4vw;max-width:1120px}
 h1{font-size:26px}b{color:#d2fa73}article{padding:16px 0;border-top:1px solid #494b4d}
 img{display:block;max-width:100%;height:auto;margin:12px auto;border:1px solid #434647;border-radius:10px}
 small{color:#c1c5c7}</style><h1>BoothSelect · ${escape(status)}</h1>
 <small>${info.map(escape).join(" · ")}</small>
 <p>以下为虚构活动的 Chrome 测试。目录选择由脚本替代，路径已遮挡。截图供人工复核，不代表现场验收。</p>
 ${frames.join("")}</html>`,
    );
  }
  save("正在运行");
  return {
    setBrowser(version) {
      info.push("Chrome " + version);
    },
    async capture(page, title, scene) {
      const failure = scene === "failure";
      if (scene && !failure)
        await page.evaluate(async () => {
          await document.fonts.ready;
        });
      const mask = failure
        ? ["#panel", "#busy", "#toast"]
        : [".savedPath", ".outputPath"];
      const shot = await page.screenshot({
        animations: "disabled",
        mask: mask.map((sel) => page.locator(sel + ":visible")),
        maskColor: "#474c4d",
        timeout: 5000,
      });
      let extra = "";
      if (scene && !failure) {
        checked.add(scene);
        const result = checkScene(dir, scene, shot);
        const status =
          (result.passed ? "PASS " : "FAIL ") + scene + " · " + result.reason;
        console.log(status);
        extra = "<p>" + escape(status) + "</p>";
        if (!result.passed) {
          failed.push(scene);
          if (result.reference)
            extra +=
              "参考图" +
              image("参考图", result.reference) +
              "差异图（红色标出变化）" +
              image("差异图", result.diff);
        }
      }
      frames.push(
        `<article><b>${frames.length + 1} · ${escape(title)}</b>${image(title, shot)}${extra}</article>`,
      );
      console.log("UI:", title);
    },
    assertVisuals() {
      const missing = scenes.filter((s) => !checked.has(s));
      if (failed.length || missing.length)
        throw new Error(
          "视觉对比失败或未执行：" +
            failed.concat(missing).join(", ") +
            "。请查看 " +
            file,
        );
    },
    finish(passed) {
      save(passed ? "浏览器流程通过" : "浏览器流程失败，请查看测试日志");
    },
  };
}
module.exports = { createReport, runDirectory };
