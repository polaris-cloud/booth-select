"use strict";

let preferences = {},
  appVersion = "",
  checkStatus = "",
  updateInfo = null,
  checkID = 0,
  allEvents = [],
  eventSortKey = "created",
  eventSortDesc = true;

function control(label, action, cls = "") {
  const b = el("button", label, cls);
  b.onclick = action;
  return b;
}

function updateIntro() {
  const configured = !!preferences.Root;
  $("quickSetup").textContent = configured ? "查看活动列表" : "设置活动根目录";
  $("introText").textContent = configured
    ? "也可以直接选择一场活动的文件夹。"
    : "选择 dslrBooth 活动文件夹，浏览拼版和原片。";
}

function settingRow(label, description, op, value) {
  const row = el("section", null, "preference");
  const controls = el("div", null, "pickLine");
  controls.append(el("strong", label));
  if (value)
    controls.append(
      control("清除", () => changeSetting(op, { Clear: true }), "link"),
    );
  controls.append(
    control(value ? "更改" : "选择", () => changeSetting(op), "pick"),
  );
  row.append(
    controls,
    el("small", description),
    el("p", value || "未设置", value ? "savedPath" : "emptyPath"),
  );
  return row;
}

function releaseLink(label = "查看发布页 ↗") {
  const link = el("a", label);
  link.href = "https://github.com/polaris-cloud/booth-select/releases";
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  return link;
}

async function installUpdate() {
  if (!(await flushed())) return;
  panel.close();
  wait("正在下载并校验新版本…");
  try {
    const res = await api("update");
    busy.close();
    document.body.replaceChildren(
      el("h2", "已更新至 " + res.Latest + "，正在重新打开 BoothSelect…"),
    );
  } catch (err) {
    busy.close();
    message("更新未完成", err.message + "\n\n现有版本未受影响，可继续使用。", [
      ["暂不更新"],
      ["重试", installUpdate, "primary"],
    ]);
  }
}

function promptUpdate(result) {
  if (!result.Available || !result.Latest) return;
  if (sessionStorage.getItem("skippedUpdate") === result.Latest) return;
  if (panel.open || busy.open || viewer.open) {
    toast(result.Message + " · 在本机设置中查看");
    return;
  }
  const body = el("div", null, "updateNotice");
  const links = el("div", null, "versionLine");
  links.append(releaseLink("查看更新说明 ↗"));
  body.append(
    el("p", "当前版本 " + result.Current + "，已有正式版本 " + result.Latest + "。"),
    el(
      "small",
      result.CanApply
        ? "点击「立即更新并重启」将校验 SHA256 后自动替换并重启；不想现在更新可点「暂不更新」直接继续选片。"
        : "可先点「暂不更新」继续选片，稍后前往发布页手动下载替换。",
    ),
    links,
  );
  const buttons = [
    [
      "暂不更新",
      () => {
        sessionStorage.setItem("skippedUpdate", result.Latest);
      },
    ],
  ];
  if (result.CanApply) buttons.push(["立即更新并重启", installUpdate, "primary"]);
  else buttons.push(["本机设置", settingsPanel, "primary"]);
  message("发现新版本", body, buttons);
}

function finishSettings() {
  if (!preferences.Root) {
    if (!album) showView("welcome");
    else if (!$("events").hidden) showView("work");
    return;
  }
  if (!album || !$("events").hidden) showEvents();
}

function settingsPanel() {
  const block = el("div", null, "preferences");
  block.append(
    settingRow(
      "活动根目录",
      "选择存放各场活动的上一级文件夹，首页将自动列出其中的全部活动。",
      "root",
      preferences.Root,
    ),
    settingRow(
      "默认交付位置",
      "确认导出前仍可临时改选其他位置。",
      "output",
      preferences.Output,
    ),
  );
  const section = el("section", null, "preference");
  const line = el("div", null, "pickLine");
  const toggle = control(
    preferences.AutoCheck ? "已开启" : "已关闭",
    () => changeSetting("toggle-updates", { Enabled: !preferences.AutoCheck }),
    "pick",
  );
  toggle.id = "autoCheck";
  toggle.setAttribute("role", "switch");
  toggle.setAttribute("aria-label", "启动时检查新版本");
  toggle.setAttribute("aria-checked", preferences.AutoCheck);
  line.append(el("strong", "启动时检查新版本"), toggle);
  const status = el("small", checkStatus);
  status.id = "checkStatus";
  section.append(
    line,
    el("small", "启动时查询 GitHub 正式版本，有新版时会提醒更新或跳过。"),
    status,
  );
  const links = el("div", null, "versionLine");
  links.append(el("small", "BoothSelect " + appVersion));
  if (preferences.AutoCheck) {
    if (updateInfo?.CanApply) {
      links.append(control("立即更新并重启", installUpdate, "primary"));
    }
    links.append(releaseLink("查看发布页 ↗"));
  }
  section.append(links);
  block.append(section);
  const buttons = [["完成", finishSettings]];
  if (preferences.Root)
    buttons.push(["查看活动列表", () => showEvents(), "primary"]);
  message("本机设置", block, buttons);
}

async function refreshPreferences() {
  const cfg = await api("settings");
  preferences = cfg;
  appVersion = cfg.Version;
  updateIntro();
}

async function changeSetting(op, body = {}) {
  panel.close();
  wait(
    op === "toggle-updates" || body.Clear
      ? "保存本机设置…"
      : "请在系统窗口中选择文件夹…",
  );
  try {
    preferences = await api(op, body);
    updateIntro();
    busy.close();
    if (op === "toggle-updates") {
      checkStatus = "";
      updateInfo = null;
      $("settings").classList.remove("update");
      checkID++;
      if (preferences.AutoCheck) checkUpdates();
    }
    settingsPanel();
  } catch (e) {
    busy.close();
    message("未能更改设置", e.message, [
      ["返回设置", settingsPanel, "primary"],
    ]);
  }
}

async function checkUpdates() {
  const id = ++checkID;
  checkStatus = "正在检查版本…";
  try {
    const result = await api("updates");
    if (id !== checkID) return;
    updateInfo = result;
    checkStatus = result.Message;
    $("settings").classList.toggle("update", result.Available);
    if (result.Available) promptUpdate(result);
  } catch {
    if (id !== checkID) return;
    updateInfo = null;
    checkStatus = "暂时无法检查版本";
  }
  if ($("checkStatus")) $("checkStatus").textContent = checkStatus;
}

const sortLabels = {
  created: ["创建时间", "按创建时间从新到旧", "按创建时间从旧到新"],
  latest: ["最近照片", "按最近照片从新到旧", "按最近照片从旧到新"],
  name: ["名称", "按名称倒序", "按名称正序"],
};

function shortStamp(stamp) {
  return stamp ? stamp.slice(0, 16) : "";
}

function compareEvents(a, b) {
  const dir = eventSortDesc ? -1 : 1;
  if (eventSortKey === "created") {
    if (a.CreatedAt !== b.CreatedAt) return (a.CreatedAt - b.CreatedAt) * dir;
    if (a.LatestAt !== b.LatestAt) return b.LatestAt - a.LatestAt;
    return a.Name.localeCompare(b.Name, "zh-CN", { numeric: true });
  }
  if (eventSortKey === "latest") {
    const aHas = a.LatestAt > 0,
      bHas = b.LatestAt > 0;
    if (aHas !== bHas) return aHas ? -1 : 1;
    if (a.LatestAt !== b.LatestAt) return (a.LatestAt - b.LatestAt) * dir;
    if (a.CreatedAt !== b.CreatedAt) return b.CreatedAt - a.CreatedAt;
    return a.Name.localeCompare(b.Name, "zh-CN", { numeric: true });
  }
  return a.Name.localeCompare(b.Name, "zh-CN", { numeric: true }) * dir;
}

function renderEvents() {
  const query = $("eventSearch").value.trim().toLowerCase();
  const filtered = allEvents
    .filter((e) => !query || e.Name.toLowerCase().includes(query))
    .sort(compareEvents);
  $("backToWork").hidden = !album;
  $("eventsMeta").textContent =
    preferences.Root + " · 共 " + allEvents.length + " 场活动";
  for (const b of $("eventSort").children) {
    const key = b.dataset.sort;
    const active = key === eventSortKey;
    b.setAttribute("aria-pressed", active);
    b.textContent =
      sortLabels[key][0] + (active ? (eventSortDesc ? " ↓" : " ↑") : "");
  }
  $("eventSortHint").textContent =
    sortLabels[eventSortKey][eventSortDesc ? 1 : 2];
  const container = $("eventItems");
  container.replaceChildren();
  for (const event of filtered) {
    const b = control(
      "",
      () => openAlbum("event", false, event.Key),
      "eventChoice",
    );
    const main = el("div", null, "eventMain");
    const times = ["创建 " + shortStamp(event.Created)];
    if (event.Latest) times.push("最近照片 " + shortStamp(event.Latest));
    main.append(el("strong", event.Name), el("small", times.join(" · ")));
    const meta = el("div", null, "eventMeta");
    meta.append(
      el(
        "span",
        event.Count ? "共 " + event.Count + " 张" : "暂无照片",
        event.Count ? "eventCount" : "eventCount empty",
      ),
    );
    if (event.Count)
      meta.append(
        el(
          "small",
          "拼版 " + event.Prints + " · 原片 " + event.Originals,
        ),
      );
    b.append(main, meta);
    container.append(b);
  }
  $("eventsBlank").hidden = filtered.length > 0;
  if (!filtered.length) {
    $("eventsBlank").textContent = allEvents.length
      ? "没有匹配的活动名称。"
      : "该目录下没有找到包含 Prints 或 Originals 的活动文件夹。";
  }
}

async function showEvents() {
  if (!(await flushed())) return;
  if (!preferences.Root) {
    settingsPanel();
    return;
  }
  wait("正在扫描活动列表…");
  try {
    allEvents = await api("events");
    busy.close();
    showView("events");
    renderEvents();
    scrollTo(0, 0);
  } catch (err) {
    busy.close();
    if (!album) showView("welcome");
    message("无法读取活动列表", err.message, [
      ["返回"],
      ["本机设置", settingsPanel],
      ["手动选择", () => openAlbum("open"), "primary"],
    ]);
  }
}

for (const b of $("eventSort").children)
  b.onclick = () => {
    const key = b.dataset.sort;
    if (eventSortKey === key) eventSortDesc = !eventSortDesc;
    else {
      eventSortKey = key;
      eventSortDesc = key !== "name";
    }
    renderEvents();
  };
$("eventSearch").oninput = renderEvents;
$("refreshEvents").onclick = () => showEvents();
$("pickEvent").onclick = () => openAlbum("open");
$("changeRoot").onclick = () => $("settings").click();
$("backToWork").onclick = () => {
  if (album) showView("work");
};

$("settings").onclick = async () => {
  if (!(await flushed())) return;
  try {
    await refreshPreferences();
    settingsPanel();
  } catch (e) {
    message("无法读取设置", e.message);
  }
};
$("quickSetup").onclick = () =>
  preferences.Root ? showEvents() : $("settings").click();
$("switch").onclick = () =>
  preferences.Root ? showEvents() : openAlbum("open");

async function start() {
  wait("正在打开 BoothSelect…");
  try {
    await refreshPreferences();
    if (preferences.AutoCheck) checkUpdates();
    const current = await api("current");
    busy.close();
    if (current) load(current);
    else if (preferences.Root) await showEvents();
    else showView("welcome");
  } catch (err) {
    busy.close();
    showView("welcome");
    message("未能连接本机服务", err.message);
  }
}
start();
