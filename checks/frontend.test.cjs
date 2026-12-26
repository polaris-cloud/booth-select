const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const root = path.join(__dirname, "..");
const read = (rel) => fs.readFileSync(path.join(root, rel), "utf8");

function lineOf(source, index) {
  return source.slice(0, index).split("\n").length;
}

test("web scripts parse cleanly", () => {
  for (const rel of ["web/app.js", "web/settings.js"]) {
    const src = read(rel);
    assert.doesNotThrow(
      () => new vm.Script(src, { filename: rel }),
      `${rel} 存在语法错误`,
    );
  }
});

test("every $('id') reference in web/*.js exists in web/index.html", () => {
  const html = read("web/index.html");
  const ids = new Set();
  for (const m of html.matchAll(/\bid="([^"]+)"/g)) ids.add(m[1]);
  // Dynamic element ids created at runtime by web/settings.js.
  for (const dynamic of ["autoCheck", "checkStatus"]) ids.add(dynamic);

  const missing = [];
  for (const rel of ["web/app.js", "web/settings.js"]) {
    const src = read(rel);
    for (const m of src.matchAll(/\$\(\s*["']([^"']+)["']\s*\)/g)) {
      const id = m[1];
      if (!ids.has(id)) {
        missing.push(
          `${rel}:${lineOf(src, m.index)} 引用了未在 web/index.html 定义的 #${id}`,
        );
      }
    }
  }
  assert.deepEqual(missing, []);
});

test("every api('op') call in web/*.js is handled by main.go", () => {
  const mainGo = read("main.go");
  const ops = new Set();
  for (const m of mainGo.matchAll(/case\s+([^:\n]+):/g)) {
    for (const lit of m[1].matchAll(/"([a-z0-9-]+)"/g)) ops.add(lit[1]);
  }
  for (const m of mainGo.matchAll(/op\s*==\s*"([a-z0-9-]+)"/g)) ops.add(m[1]);

  const unknown = [];
  for (const rel of ["web/app.js", "web/settings.js"]) {
    const src = read(rel);
    for (const m of src.matchAll(/\bapi\(\s*["']([a-z0-9-]+)["']/g)) {
      const op = m[1];
      if (!ops.has(op)) {
        unknown.push(
          `${rel}:${lineOf(src, m.index)} 调用了 main.go 未处理的接口 /api/${op}`,
        );
      }
    }
  }
  assert.deepEqual(unknown, []);
});

test("web/app.js provides every shared symbol used by web/settings.js", () => {
  const appSrc = read("web/app.js");
  const required = [
    ["const $", /\bconst\s+\$\s*=/],
    ["const viewer", /\bconst\s+viewer\s*=\s*\$\("viewer"\)/],
    ["const panel", /\bpanel\s*=\s*\$\("panel"\)/],
    ["const busy", /\bbusy\s*=\s*\$\("busy"\)/],
    ["let album", /\blet\s+album\b/],
    ["function api", /\bfunction\s+api\s*\(/],
    ["function el", /\bfunction\s+el\s*\(/],
    ["function message", /\bfunction\s+message\s*\(/],
    ["function toast", /\bfunction\s+toast\s*\(/],
    ["function wait", /\bfunction\s+wait\s*\(/],
    ["function flushed", /\bfunction\s+flushed\s*\(/],
    ["function showView", /\bfunction\s+showView\s*\(/],
    ["function load", /\bfunction\s+load\s*\(/],
    ["function openAlbum", /\bfunction\s+openAlbum\s*\(/],
  ];
  const missing = required
    .filter(([, re]) => !re.test(appSrc))
    .map(([label]) => `web/app.js 缺少供 web/settings.js 使用的 ${label}`);
  assert.deepEqual(missing, []);
});

function createNode(tag, text = "", cls = "") {
  const node = {
    tag,
    textContent: text == null ? "" : String(text),
    className: cls || "",
    hidden: false,
    value: "",
    dataset: {},
    attrs: {},
    children: [],
    classList: {
      set: new Set(),
      add(c) {
        this.set.add(c);
      },
      remove(c) {
        this.set.delete(c);
      },
      toggle(c, force) {
        if (force) this.set.add(c);
        else this.set.delete(c);
      },
    },
    setAttribute(k, v) {
      this.attrs[k] = String(v);
    },
    append(...items) {
      this.children.push(...items);
    },
    replaceChildren(...items) {
      this.children = [...items];
    },
    click() {
      this.onclick?.();
    },
  };
  return node;
}

function loadSettingsSandbox() {
  const byId = new Map();
  const make = (id, tag = "div") => {
    const n = createNode(tag);
    byId.set(id, n);
    return n;
  };
  for (const id of [
    "welcome",
    "events",
    "work",
    "quickSetup",
    "introText",
    "settings",
    "switch",
    "backToWork",
    "eventsMeta",
    "eventSortHint",
    "eventItems",
    "eventsBlank",
    "eventSearch",
    "refreshEvents",
    "pickEvent",
    "changeRoot",
  ]) {
    make(id);
  }
  const sortGroup = make("eventSort");
  for (const key of ["created", "latest", "name"]) {
    const b = createNode("button");
    b.dataset.sort = key;
    sortGroup.append(b);
  }

  let currentView = "";
  const apiCalls = [];
  const dialogs = [];
  const toasts = [];
  const storage = new Map();
  const sandbox = {
    $: (id) => {
      if (!byId.has(id)) make(id);
      return byId.get(id);
    },
    el: createNode,
    viewer: { open: false },
    panel: { open: false, close() { this.open = false; } },
    busy: { open: false, close() { this.open = false; } },
    document: { body: createNode("body") },
    sessionStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
    },
    album: null,
    scrollTo() {},
    wait() {},
    toast(text) {
      toasts.push(text);
    },
    message(title, content, buttons) {
      dialogs.push({ title, content, buttons });
    },
    load() {},
    openAlbum() {},
    showView(view) {
      currentView = view;
      byId.get("welcome").hidden = view !== "welcome";
      byId.get("events").hidden = view !== "events";
      byId.get("work").hidden = view !== "work";
    },
    flushed: async () => true,
    api: async (op, body) => {
      apiCalls.push({ op, body });
      if (op === "settings")
        return { Root: "", Output: "", AutoCheck: false, Version: "v-test" };
      if (op === "current") return null;
      return [];
    },
  };
  const src = read("web/settings.js");
  vm.runInNewContext(src, sandbox, { filename: "web/settings.js" });
  return { sandbox, byId, getView: () => currentView, apiCalls, dialogs, toasts, storage };
}

test("event list sorting, filtering, and empty-state rendering", async () => {
  const { sandbox, byId } = loadSettingsSandbox();
  await new Promise((r) => setImmediate(r));

  const sample = [
    {
      Key: "k1",
      Name: "2026-12-20 年会",
      Created: "2026-12-20 10:00:00",
      CreatedAt: 1000,
      Latest: "2026-12-20 18:00:00",
      LatestAt: 5000,
      Count: 12,
      Prints: 4,
      Originals: 8,
    },
    {
      Key: "k2",
      Name: "2026-12-25 婚礼",
      Created: "2026-12-25 09:00:00",
      CreatedAt: 3000,
      Latest: "2026-12-26 11:00:00",
      LatestAt: 9000,
      Count: 5,
      Prints: 2,
      Originals: 3,
    },
    {
      Key: "k3",
      Name: "2026-12-26 待拍",
      Created: "2026-12-26 08:00:00",
      CreatedAt: 4000,
      Latest: "",
      LatestAt: 0,
      Count: 0,
      Prints: 0,
      Originals: 0,
    },
  ];

  vm.runInNewContext(
    `preferences = { Root: "D:\\\\相片" }; allEvents = ${JSON.stringify(sample)}; renderEvents();`,
    sandbox,
  );
  const renderedNames = () =>
    byId.get("eventItems").children.map((btn) => btn.children[0].children[0].textContent);

  // Default: createdAt descending (newest folder first, including empty folder).
  assert.deepEqual(renderedNames(), [
    "2026-12-26 待拍",
    "2026-12-25 婚礼",
    "2026-12-20 年会",
  ]);
  assert.equal(byId.get("eventSortHint").textContent, "按创建时间从新到旧");
  assert.equal(byId.get("backToWork").hidden, true);
  // First item is empty event: shows "暂无照片".
  assert.equal(
    byId.get("eventItems").children[0].children[1].children[0].textContent,
    "暂无照片",
  );

  // Switch to latest photo sort: empty event stays after events with photos.
  const sortButtons = byId.get("eventSort").children;
  sortButtons[1].click();
  assert.deepEqual(renderedNames(), [
    "2026-12-25 婚礼",
    "2026-12-20 年会",
    "2026-12-26 待拍",
  ]);
  assert.equal(byId.get("eventSortHint").textContent, "按最近照片从新到旧");

  // Click latest again -> flips to ascending, empty event still stays last.
  sortButtons[1].click();
  assert.deepEqual(renderedNames(), [
    "2026-12-20 年会",
    "2026-12-25 婚礼",
    "2026-12-26 待拍",
  ]);
  assert.equal(byId.get("eventSortHint").textContent, "按最近照片从旧到新");

  // Switch to name sort -> defaults ascending, second click flips descending.
  sortButtons[2].click();
  assert.deepEqual(renderedNames(), [
    "2026-12-20 年会",
    "2026-12-25 婚礼",
    "2026-12-26 待拍",
  ]);
  sortButtons[2].click();
  assert.deepEqual(renderedNames(), [
    "2026-12-26 待拍",
    "2026-12-25 婚礼",
    "2026-12-20 年会",
  ]);

  // Search filter + no-match message.
  byId.get("eventSearch").value = "婚礼";
  byId.get("eventSearch").oninput();
  assert.deepEqual(renderedNames(), ["2026-12-25 婚礼"]);
  assert.equal(byId.get("eventsBlank").hidden, true);

  byId.get("eventSearch").value = "不存在";
  byId.get("eventSearch").oninput();
  assert.deepEqual(renderedNames(), []);
  assert.equal(byId.get("eventsBlank").hidden, false);
  assert.equal(byId.get("eventsBlank").textContent, "没有匹配的活动名称。");
});

test("update prompt allows skipping a version, installing in-app, and avoids interrupting open modals", async () => {
  const { sandbox, dialogs, toasts, storage } = loadSettingsSandbox();
  await new Promise((r) => setImmediate(r));

  const newer = {
    Current: "v0.2.0",
    Latest: "v0.3.0",
    Available: true,
    CanApply: true,
    Message: "发现新版本 v0.3.0",
  };
  let updateTriggered = 0;
  sandbox.api = async (op) => {
    if (op === "updates") return newer;
    if (op === "update") {
      updateTriggered++;
      return { Latest: "v0.3.0" };
    }
    return null;
  };

  // If a modal is already open, fall back to a non-blocking toast.
  sandbox.panel.open = true;
  await sandbox.checkUpdates();
  assert.equal(dialogs.length, 0);
  assert.equal(toasts.length, 1);

  // When idle on Windows (CanApply=true), offer both "暂不更新" and "立即更新并重启".
  sandbox.panel.open = false;
  await sandbox.checkUpdates();
  assert.equal(dialogs.length, 1);
  assert.equal(dialogs[0].title, "发现新版本");
  const skipBtn = dialogs[0].buttons.find(([label]) => label === "暂不更新");
  const applyBtn = dialogs[0].buttons.find(([label]) => label === "立即更新并重启");
  assert.ok(skipBtn, "更新提醒弹窗缺少「暂不更新」按钮");
  assert.ok(applyBtn, "Windows 更新提醒弹窗缺少「立即更新并重启」按钮");
  skipBtn[1]();
  assert.equal(storage.get("skippedUpdate"), "v0.3.0");

  // Once skipped in this session, checking again does not re-open the modal.
  await sandbox.checkUpdates();
  assert.equal(dialogs.length, 1);

  // Clicking "立即更新并重启" invokes /api/update and displays restart notice.
  await applyBtn[1]();
  assert.equal(updateTriggered, 1);
  assert.match(
    sandbox.document.body.children[0].textContent,
    /已更新至 v0\.3\.0/,
  );
});
