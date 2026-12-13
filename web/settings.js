"use strict";

let preferences = {},
  appVersion = "",
  checkStatus = "",
  checkID = 0;

function control(label, action, cls = "") {
  const b = el("button", label, cls);
  b.onclick = action;
  return b;
}

function updateIntro() {
  const configured = !!preferences.Root;
  $("quickSetup").textContent = configured
    ? "重新查找当天活动"
    : "设置自动查找当天活动";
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

function settingsPanel() {
  const block = el("div", null, "preferences");
  block.append(
    settingRow(
      "活动根目录",
      "选择存放各场活动的上一级文件夹。",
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
    el("small", "仅向 GitHub 查询正式版本，不会下载或安装。"),
    status,
  );
  const links = el("div", null, "versionLine");
  links.append(el("small", "BoothSelect " + appVersion));
  if (preferences.AutoCheck) {
    const link = el("a", "查看发布页 ↗");
    link.href = "https://github.com/polaris-cloud/booth-select/releases";
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    links.append(link);
  }
  section.append(links);
  block.append(section);
  const buttons = [["完成"]];
  if (preferences.Root)
    buttons.push(["查找当天活动", () => findToday(!album), "primary"]);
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
    checkStatus = result.Message;
    $("settings").classList.toggle("update", result.Available);
    if (result.Available) toast(result.Message + " · 在本机设置中查看");
  } catch {
    if (id !== checkID) return;
    checkStatus = "暂时无法检查版本";
  }
  if ($("checkStatus")) $("checkStatus").textContent = checkStatus;
}

async function findToday(automatic) {
  if (!(await flushed())) return;
  wait("正在查找当天活动…");
  try {
    const events = await api("today");
    busy.close();
    if (events.length === 1 && automatic) {
      await openAlbum("event", false, events[0].Key);
      return;
    }
    if (!events.length && !album) {
      $("introText").textContent =
        "未找到今天更新的照片，可手动选择活动文件夹。";
      return;
    }
    const list = el("div", null, "eventList");
    list.append(
      el(
        "small",
        events.length
          ? "按本机照片修改时间排列，打开后显示整场活动。"
          : "未找到今天更新的照片。",
      ),
    );
    for (const event of events) {
      const b = control(
        "",
        () => {
          panel.close();
          openAlbum("event", false, event.Key);
        },
        "eventChoice",
      );
      b.append(
        el("strong", event.Name),
        el(
          "small",
          event.Latest.slice(0, 5) + " · 今日 " + event.Count + " 张",
        ),
      );
      list.append(b);
    }
    message("当天活动", list, [
      ["返回"],
      ["重新查找", () => findToday(false)],
      ["手动选择", () => openAlbum("open")],
    ]);
  } catch (err) {
    busy.close();
    message("无法查找当天活动", err.message, [
      ["返回"],
      ["本机设置", settingsPanel],
      ["手动选择", () => openAlbum("open"), "primary"],
    ]);
  }
}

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
  preferences.Root ? findToday(true) : $("settings").click();
$("switch").onclick = () =>
  preferences.Root ? findToday(false) : openAlbum("open");

async function start() {
  wait("正在打开 BoothSelect…");
  try {
    await refreshPreferences();
    if (preferences.AutoCheck) checkUpdates();
    const current = await api("current");
    busy.close();
    load(current);
    if (!current && preferences.Root) await findToday(true);
  } catch (err) {
    busy.close();
    $("welcome").hidden = false;
    message("未能连接本机服务", err.message);
  }
}
start();
