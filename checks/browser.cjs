const { chromium } = require("playwright-core"),
  assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { createInterface } = require("node:readline");
const { once } = require("node:events");
const path = require("node:path");
const headed = process.argv.includes("--headed");
const report = require("./report.cjs").createReport(
  headed,
  process.env.BOOTH_REPORT_DIR,
);
const { BOOTHSELECT_GITHUB_TOKEN: ignored, ...fixtureEnv } = process.env;
const child = spawn(
  path.resolve(process.argv[2] || "./browser.test.exe"),
  ["-test.run=^TestBrowserFixture$", "-test.v"],
  {
    env: { ...fixtureEnv, BOOTH_PREVIEW: "1" },
    stdio: ["ignore", "pipe", "inherit"],
  },
);
const exited = once(child, "exit");
exited.catch(() => {}); // A spawn failure is reported by fixtureURL below.
async function fixtureURL() {
  if (!child.pid) await exited;
  for await (const line of createInterface({ input: child.stdout })) {
    if (line.startsWith("http://127.0.0.1:")) return line;
  }
  throw new Error("示例活动服务未启动");
}
async function run() {
  const executablePath = process.env.BOOTH_CHROME || undefined;
  const browser = await chromium.launch({
    ...(executablePath ? { executablePath } : { channel: "chrome" }),
    headless: !headed,
    slowMo: headed ? 350 : 0,
  });
  report.setBrowser(browser.version());
  let page;
  try {
    page = await browser.newPage({
      viewport: { width: 1240, height: 800 },
      deviceScaleFactor: 1,
      serviceWorkers: "block",
    });
    page.setDefaultTimeout(15000);
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.name));
    page.on("console", (e) => {
      if (e.type() === "error") errors.push("console.error");
    });
    const click = async (selector) => page.locator(selector).click();

    const text = async (str) =>
      page.getByText(str, { exact: true }).first().click();
    const url = await fixtureURL();
    const origin = new URL(url).origin;
    await page.context().route("**/*", (route) => {
      if (new URL(route.request().url()).origin === origin)
        return route.continue();
      errors.push("网页尝试访问本机服务之外的资源");
      return route.abort();
    });
    await page.goto(url);
    await page.locator("#welcome").waitFor();
    await page.locator("#welcome img").evaluate((img) => img.decode());
    await report.capture(page, "首页与手动入口", "welcome");

    await click("#quickSetup");
    await click(".preference:nth-child(1) .pick");
    await page.locator(".savedPath").waitFor();
    await click(".preference:nth-child(2) .pick");
    await page.locator(".savedPath").nth(1).waitFor();
    await report.capture(page, "保存活动根目录和默认交付位置");
    await text("完成");
    await page.locator(".eventChoice").nth(2).waitFor();
    await report.capture(page, "主页面列出全部日期活动与空活动目录");
    await page.reload();
    await page.locator(".eventChoice").nth(2).waitFor();
    await click('#eventSort button[data-sort="latest"]');
    await click('#eventSort button[data-sort="name"]');
    await page.locator("#eventSearch").fill("示例");
    assert.equal(await page.locator(".eventChoice").count(), 1);
    await page.locator("#eventSearch").fill("");
    assert.equal(await page.locator(".eventChoice").count(), 3);
    await text("示例 活动");
    await page.locator("#p0 img").waitFor();
    await page.waitForFunction(() =>
      [...document.querySelectorAll(".photo img")].every(
        (i) => i.naturalWidth > 0,
      ),
    );
    assert.equal(await page.locator(".card").count(), 3);
    await page.getByText("已保存", { exact: true }).waitFor();
    await report.capture(page, "从活动列表打开示例活动 · 3 张拼版", "prints");
    await click("#p0 .photo");
    await page.waitForFunction(
      () => !document.querySelector("#toggle").disabled,
    );
    await page.locator("#large").evaluate((img) => img.decode());
    await report.capture(page, "大图浏览", "viewer");
    let allow;
    const delayed = new Promise((resolve) => (allow = resolve));
    await page.route("**/1?full", async (route) => {
      await delayed;
      await route.fallback();
    });
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("Space");
    assert.equal(await page.locator(".out").count(), 0);
    allow();
    await page.keyboard.press("ArrowLeft");
    await page.waitForFunction(
      () => !document.querySelector("#toggle").disabled,
    );
    await page.keyboard.press("Space");
    await page.keyboard.press("Escape");
    assert.equal(await page.locator(".out").count(), 1);

    await click("#originals");
    await click("#multi");
    await click("#p4 .photo");
    await page.locator("#p5 .photo").click({ modifiers: ["Shift"] });
    await click("#exclude");
    assert.equal(await page.locator(".out").count(), 2);
    await report.capture(page, "Shift 批量排除 2 张原片");
    await click("#undo");
    assert.equal(await page.locator(".out").count(), 0);
    await click("#p4 .caption button");
    await click("#p5 .caption button");
    await click("#p5 .caption button");
    await page.waitForFunction(
      () => document.querySelector("#saved").textContent === "已保存",
    );
    await page.reload();
    await page.locator("#p0.out").waitFor();
    await click("#originals");
    await page.locator("#p4.out").waitFor();
    await page.setViewportSize({ width: 390, height: 844 });

    assert(await page.evaluate(() => document.body.scrollWidth <= innerWidth));
    await report.capture(page, "刷新续选 · 390 像素宽视口");
    await page.setViewportSize({ width: 1240, height: 800 });
    await click("#review");
    await page.getByText(/交付 7 张/).waitFor();
    await report.capture(page, "核对 7 张交付清单");

    await page.locator(".outputPath").waitFor();
    assert.ok(
      /示例 活动-交付$/.test(await page.locator(".outputPath").innerText()),
      "交付目录名称或序号不正确",
    );
    await text("仅本次改选");
    await page.locator("#heading").getByText("确认导出").waitFor();
    await text("确认并导出");
    await page.getByText("交付文件已生成").waitFor();
    await text("完成");
    await click("#review");
    await page.locator(".outputPath").waitFor();
    assert.ok(
      /示例 活动-交付$/.test(await page.locator(".outputPath").innerText()),
      "交付目录名称或序号不正确",
    );
    await text("确认并导出");
    await page.getByText("交付文件已生成").waitFor();
    await text("完成");
    await click("#review");
    await page.locator(".outputPath").waitFor();
    assert.ok(
      /示例 活动-交付-2$/.test(await page.locator(".outputPath").innerText()),
      "交付目录名称或序号不正确",
    );
    await text("返回选片");
    await click("#switch");
    await page.locator(".eventChoice").nth(3).waitFor();
    await report.capture(page, "切换活动 · 全部活动列表");
    await text("第二场");
    await page.locator("#name").getByText("第二场").waitFor();
    assert.equal(await page.locator(".out").count(), 0);
    await click("#settings");
    await page.locator(".preference:nth-child(2) .link").click();
    await page.locator(".emptyPath").waitFor();
    await text("完成");
    await click("#review");
    await text("选择保存位置");
    await text("确认并导出");
    await page.getByText("交付文件已生成").waitFor();
    await text("完成");
    await click("#exit");
    await page.locator("#actions button.primary").click();
    const timeout = new Promise((_, reject) =>
      setTimeout(() => reject(new Error("测试服务未退出")), 15000).unref(),
    );
    assert.equal((await Promise.race([exited, timeout]))[0], 0);
    await page.getByText("已退出，可以关闭此页面。", { exact: true }).waitFor();
    assert.deepEqual(errors, [], "浏览器发生脚本或控制台错误");
    report.assertVisuals();
    console.log(
      "PASS saved folders, automatic entry, temporary destination, naming conflicts, multiple events and manual export",
    );
    console.log(
      "PASS grid, keyboard, multi, shift, undo, persistence, narrow layout, export 7 photos",
    );
  } catch (err) {
    if (page && !page.isClosed())
      await report.capture(page, "失败现场", "failure").catch(() => {});
    throw err;
  } finally {
    await browser.close();
  }
}
run()
  .then(() => report.finish(true))
  .catch((e) => {
    report.finish(false);
    console.error(
      String(e.stack || e).replace(
        /http:\/\/127\.0\.0\.1:\d+[^\s]*/g,
        "[本机地址]",
      ),
    );
    process.exitCode = 1;
  })
  .finally(() => child.kill());
