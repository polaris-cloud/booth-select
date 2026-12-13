const { chromium } = require("playwright-core"),
  assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { createInterface } = require("node:readline");
const { once } = require("node:events");
const path = require("node:path");
const child = spawn(
  path.resolve("./browser.test.exe"),
  ["-test.run=^TestBrowserFixture$", "-test.v"],
  {
    env: { ...process.env, BOOTH_PREVIEW: "1" },
    stdio: ["ignore", "pipe", "inherit"],
  },
);
const exited = once(child, "exit");
async function fixtureURL() {
  for await (const line of createInterface({ input: child.stdout })) {
    if (line.startsWith("http://127.0.0.1:")) return line;
  }
  throw new Error("示例活动服务未启动");
}
async function run() {
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    const page = await browser.newPage({
      viewport: { width: 1240, height: 800 },
    });
    page.setDefaultTimeout(15000);
    page.on("pageerror", (e) => console.error(e.message));
    page.on("console", (e) => {
      if (e.type() === "error") console.log(e.text());
    });
    const click = async (selector) => page.locator(selector).click();

    const text = async (str) =>
      page.getByText(str, { exact: true }).first().click();
    await page.goto(await fixtureURL());
    await page.locator("#welcome").waitFor();

    await click("#quickSetup");
    await click(".preference:nth-child(1) .pick");
    await page.locator(".savedPath").waitFor();
    await click(".preference:nth-child(2) .pick");
    await page.locator(".savedPath").nth(1).waitFor();
    await text("完成");
    await page.reload();
    await page.locator("#p0 img").waitFor();
    await page.waitForFunction(() =>
      [...document.querySelectorAll(".photo img")].every(
        (i) => i.naturalWidth > 0,
      ),
    );
    await click("#p0 .photo");
    await page.waitForFunction(
      () => !document.querySelector("#toggle").disabled,
    );
    let allow;
    const delayed = new Promise((resolve) => (allow = resolve));
    await page.route("**/1?full", async (route) => {
      await delayed;
      await route.continue();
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
    await page.setViewportSize({ width: 1240, height: 800 });
    await click("#review");
    await page.getByText(/交付 7 张/).waitFor();

    await page.locator(".outputPath").waitFor();
    assert.match(
      await page.locator(".outputPath").innerText(),
      /示例 活动-交付$/,
    );
    await text("仅本次改选");
    await page.locator("#heading").getByText("确认导出").waitFor();
    await text("确认并导出");
    await page.getByText("交付文件已生成").waitFor();
    await text("完成");
    await click("#review");
    await page.locator(".outputPath").waitFor();
    assert.match(
      await page.locator(".outputPath").innerText(),
      /示例 活动-交付$/,
    );
    await text("确认并导出");
    await page.getByText("交付文件已生成").waitFor();
    await text("完成");
    await click("#review");
    await page.locator(".outputPath").waitFor();
    assert.match(
      await page.locator(".outputPath").innerText(),
      /示例 活动-交付-2$/,
    );
    await text("返回选片");
    await click("#switch");
    await page.locator(".eventChoice").nth(1).waitFor();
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
    console.log(
      "PASS saved folders, automatic entry, temporary destination, naming conflicts, multiple events and manual export",
    );
    console.log(
      "PASS grid, keyboard, multi, shift, undo, persistence, narrow layout, export 7 photos",
    );
    await click("#exit");
    await page.locator("#actions button.primary").click();
    assert.equal((await exited)[0], 0);
  } finally {
    await browser.close();
  }
}
run()
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  })
  .finally(() => child.kill());
