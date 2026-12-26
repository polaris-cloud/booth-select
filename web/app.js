"use strict";
const $ = (id) => document.getElementById(id);
const paths = {
  settings:
    "M3 7h5m4 0h9M3 17h9m4 0h5 M8 7a2 2 0 1 0 4 0 2 2 0 1 0-4 0 M12 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0",
  folder: "M3 19V5h7l2 3h9v11z M3 11h18",
  power: "M12 2v10 M6 5a9 9 0 1 0 12 0",
  keyboard:
    "M2 5h20v14H2z M6 9h.3m3.6 0h.3m3.6 0h.3m3.6 0h.3 M6 12h.3m3.6 0h.3m3.6 0h.3m3.6 0h.3 M9 15h6",
  shield: "M12 2 4 5v6q0 7 8 11 8-4 8-11V5z M8 12l3 3 5-6",
  export: "M12 15V3m-5 5 5-5 5 5 M4 13v7h16v-7",
  reload: "M20 11a8 8 0 1 0-2 7 M20 4v7h-7",
  multi: "M4 4h16v16H4z M8 12l3 3 5-6",
  undo: "M9 4 3 10l6 6 M3 10h12q6 0 6 6v3",
  close: "M6 6l12 12M18 6 6 18",
  left: "m15 5-7 7 7 7",
  right: "m9 5 7 7-7 7",
  grid: "M4 4h6v6H4z M14 4h6v6h-6z M4 14h6v6H4z M14 14h6v6h-6z",
};
for (const node of document.querySelectorAll("[data-icon]")) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg"),
    path = document.createElementNS(ns, "path");
  for (const [k, v] of Object.entries({
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    "stroke-width": "1.8",
    "stroke-linecap": "round",
    "stroke-linejoin": "round",
    "aria-hidden": "true",
  }))
    svg.setAttribute(k, v);
  path.setAttribute("d", paths[node.dataset.icon]);
  svg.append(path);
  node.prepend(svg);
}

const folders = ["Prints", "Originals"];
const viewer = $("viewer"),
  panel = $("panel"),
  busy = $("busy");
const secret = location.hash.slice(1) || sessionStorage.getItem("session");
history.replaceState(null, "", location.pathname);
if (secret) sessionStorage.setItem("session", secret);
let album,
  photos = [],
  dir,
  filter,
  visible = [],
  sequence = [],
  current;
let visited = new Set(),
  multi = false,
  selected = new Set(),
  anchor,
  undo = [];
let dirty = false,
  saving = null,
  saveError = "",
  timer;

async function api(action, body = {}) {
  const res = await fetch("/api/" + action, {
    method: "POST",
    headers: { "X-Booth": secret || "", "Content-Type": "application/json" },
    body: JSON.stringify({ ID: album?.ID, Revision: album?.Revision, ...body }),
  });
  if (!res.ok) throw new Error((await res.text()).trim());
  return res.json();
}

function el(tag, text, cls) {
  const node = document.createElement(tag);
  if (text != null) node.textContent = text;
  if (cls) node.className = cls;
  return node;
}

function message(title, content, buttons = [["知道了"]]) {
  $("heading").textContent = title;
  $("content").replaceChildren(content);
  $("actions").replaceChildren();
  for (const [text, action, cls] of buttons) {
    const b = el("button", text, cls);
    b.onclick = () => {
      panel.close();
      action?.();
    };
    $("actions").append(b);
  }
  if (!panel.open) panel.showModal();
}

function toast(text) {
  clearTimeout(timer);
  $("toast").textContent = text;
  $("toast").hidden = false;
  timer = setTimeout(() => ($("toast").hidden = true), 2600);
}

function wait(text) {
  $("task").textContent = text;
  $("progress").hidden = true;
  $("detail").textContent = "";
  busy.showModal();
}
busy.oncancel = (e) => e.preventDefault();

function saveLabel() {
  $("saved").textContent = saveError
    ? "保存失败 · 重试"
    : saving || dirty
      ? "保存中…"
      : "已保存";
  $("saved").disabled = !saveError;
  $("saved").title = saveError;
}

async function drain() {
  while (dirty) {
    dirty = false;
    const Excluded = photos.filter((p) => p.Excluded).map((p) => p.id);
    try {
      album.Revision = await api("save", { Excluded });
      album.Changes = null;
    } catch (err) {
      dirty = true;
      saveError = err.message;
      break;
    }
  }
}

function persist() {
  dirty = true;
  if (!saving) {
    saveError = "";
    saving = drain().finally(() => {
      saving = null;
      saveLabel();
    });
    saveLabel();
  }
  return saving;
}

async function flushed() {
  if (saving) await saving;
  if (dirty) {
    message("尚未保存", saveError, [["返回"], ["重试", persist, "primary"]]);
    return false;
  }
  return true;
}
$("saved").onclick = () => persist().then(flushed);
window.onbeforeunload = (e) => {
  if (dirty || saving) {
    e.preventDefault();
    e.returnValue = "";
  }
};

function showView(view) {
  $("welcome").hidden = view !== "welcome";
  $("events").hidden = view !== "events";
  $("work").hidden = view !== "work";
}

function resetSelection() {
  selected.clear();
  anchor = null;
  multi = false;
}
function load(next, initial = false) {
  album = next;
  undo = [];
  filter = "all";
  resetSelection();
  if (!album) {
    showView(preferences.Root ? "events" : "welcome");
    return;
  }
  showView("work");
  photos = album.Photos.map((p, id) => ({
    ...p,
    id,
    dir: p.Path.split("/")[0],
    name: p.Path.slice(p.Path.indexOf("/") + 1),
  }));
  dir =
    folders.find((d) => photos.some((p) => p.dir === d)) ||
    folders.find((d) => !album.Missing?.includes(d));
  visited = new Set([dir]);
  $("name").textContent = album.Name;
  for (const d of folders) {
    const tab = $(d.toLowerCase());
    tab.disabled = !!album.Missing?.includes(d);
    tab.querySelector("span").textContent = photos.filter(
      (p) => p.dir === d,
    ).length;
  }
  render();
  scrollTo(0, 0);
  const notices = [];
  if (album.Missing?.length)
    notices.push(
      "未找到 " + album.Missing.join("、") + "，将只处理现有文件夹。",
    );
  if (album.Changes?.length)
    notices.push(
      "以下文件发生变化。新增和替换文件默认保留，请重新核对。",
      ...album.Changes,
    );
  if (!photos.length) notices.push("没有找到 JPG、JPEG 或 PNG 图片。");
  const bad = photos.filter((p) => p.Problem);
  if (bad.length)
    notices.push(
      "无法读取的照片需重试或手动排除。",
      ...bad.map((p) => p.Path + " · " + p.Problem),
    );
  if (notices.length) {
    panel.oncancel = (e) => e.preventDefault();
    const confirm = () => {
      panel.oncancel = null;
      persist();
    };
    message("请核对活动目录", notices.join("\n"), [
      [
        "另选活动",
        () => {
          panel.oncancel = null;
          openAlbum("open", true);
        },
      ],
      ["确认并继续", confirm, "primary"],
    ]);
  } else if (initial) persist();
}

async function openAlbum(op, replacing = false, eventKey) {
  if (!(await flushed())) return;
  wait(op === "open" ? "请选择活动文件夹…" : "正在读取活动清单…");
  try {
    const next = await api(op, { Event: eventKey });
    busy.close();
    if (next || op === "current") load(next, op !== "current");
    else if (replacing) load(album);
  } catch (err) {
    busy.close();
    message("未能打开活动", err.message, [
      [
        "返回",
        () => {
          if (replacing) load(album);
          else if (!album) showView(preferences.Root ? "events" : "welcome");
        },
      ],
    ]);
  }
}

function entries(d) {
  return photos.filter((p) => p.dir === d);
}
function list() {
  return entries(dir).filter(
    (p) => filter === "all" || (filter === "out") === p.Excluded,
  );
}

function updateTools() {
  const all = entries(dir);
  const out = all.filter((p) => p.Excluded).length;
  for (const d of folders)
    $(d.toLowerCase()).setAttribute("aria-pressed", d === dir);
  for (const b of $("filters").children) {
    b.setAttribute("aria-pressed", filter === b.dataset.filter);
    b.querySelector("span").textContent = {
      all: all.length,
      out,
      keep: all.length - out,
    }[b.dataset.filter];
  }
  $("sort").textContent = album.ByTime[dir] ? "拍摄时间 ↑" : "文件名 ↑";
  $("multi").setAttribute("aria-pressed", multi);
  $("batch").hidden = !multi;
  $("count").textContent = "已选 " + selected.size + " 张";
  $("exclude").disabled = $("restore").disabled = !selected.size;
  $("undo").disabled = !undo.length;
  $("review").disabled = !photos.length;
}

function styleCard(p) {
  const card = $("p" + p.id);
  if (!card) return;
  const chosen = selected.has(p.id);
  card.classList.toggle("out", p.Excluded);
  card.classList.toggle("selected", chosen);
  const badge = card.querySelector(".badge");
  badge.hidden = !p.Excluded && !chosen;
  badge.textContent = chosen ? "✓ 已选" : "× 已排除";
  const action = card.querySelector(".caption button");
  action.hidden = multi;
  action.textContent = p.Excluded ? "恢复" : "排除";
  action.className = p.Excluded ? "recover" : "";
  action.setAttribute("aria-label", action.textContent + " " + p.name);
}

function cardFor(p) {
  const card = el("article", null, "card");
  card.id = "p" + p.id;
  const button = el("button", null, "photo");
  button.setAttribute("aria-label", p.name);
  const caption = el("div", null, "caption");
  const img = el("img");
  img.alt = "";
  img.loading = "lazy";
  img.decoding = "async";
  const broken = () => {
    p.Problem = "无法预览";
    img.replaceWith(el("small", p.Problem));
  };
  img.onerror = broken;
  button.append(img, el("span", null, "badge"));
  if (p.Problem) broken();
  else img.src = "/photo/" + album.ID + "/" + p.id;
  button.onclick = (e) => {
    if (!multi) {
      show(p);
      return;
    }
    const i = visible.indexOf(p);
    if (e.shiftKey && anchor != null) {
      for (const item of visible.slice(
        Math.min(anchor, i),
        Math.max(anchor, i) + 1,
      )) {
        selected.add(item.id);
        styleCard(item);
      }
    } else if (selected.has(p.id)) selected.delete(p.id);
    else selected.add(p.id);
    anchor = i;
    styleCard(p);
    updateTools();
  };
  const action = el("button");
  action.onclick = () => decide([p], !p.Excluded);
  const name = el("span", p.name);
  name.title = p.name;
  caption.append(name, action);
  card.append(button, caption);
  return card;
}

function render() {
  visible = list();
  $("grid").replaceChildren(...visible.map(cardFor));
  for (const p of visible) styleCard(p);
  $("blank").hidden = visible.length > 0;
  $("blank").textContent =
    filter === "out"
      ? "还没有排除照片"
      : filter === "keep"
        ? "没有保留的照片"
        : "这个文件夹没有可浏览的图片";
  updateTools();
}

function refresh(changed) {
  if (filter !== "all") render();
  else {
    for (const p of changed) styleCard(p);
    updateTools();
  }
  if (viewer.open) toggleLabel();
  persist();
}

function decide(items, value) {
  const change = items.filter((p) => p.Excluded !== value);
  if (!change.length) {
    toast("所选照片已经是该状态");
    return;
  }
  undo.push(change.map((p) => [p, p.Excluded]));
  for (const p of change) p.Excluded = value;
  if (multi) {
    resetSelection();
    render();
  }
  refresh(change);
}
function revert() {
  const last = undo.pop();
  if (!last) return;
  for (const [p, v] of last) p.Excluded = v;
  if (multi) {
    resetSelection();
    render();
  }
  refresh(last.map(([p]) => p));
  if (!viewer.open) toast("已撤销上一次操作");
}

function toggleLabel() {
  const p = sequence[current];
  $("toggle").className = p.Excluded ? "primary" : "red";
  $("toggle").textContent = p.Excluded ? "已排除 · 恢复" : "排除这张照片";
}
function display() {
  const p = sequence[current];
  $("filename").textContent = p.name;
  $("position").textContent = current + 1 + " / " + sequence.length;
  $("prev").disabled = current === 0;
  $("next").disabled = current === sequence.length - 1;
  const next = new Image();
  next.id = "large";
  next.alt = "";
  $("large").replaceWith(next);
  $("toggle").disabled = true;
  $("broken").textContent = "载入中…";
  $("broken").hidden = false;
  next.onload = next.onerror = (event) => {
    if (next !== $("large")) return;
    const failed = event.type === "error";
    next.hidden = failed;
    $("broken").hidden = !failed;
    $("broken").textContent = "图片无法显示，请重新扫描或手动排除";
    $("toggle").disabled = false;
  };
  next.src = "/photo/" + album.ID + "/" + p.id + "?full";
  toggleLabel();
}
function show(p) {
  sequence = visible.slice();
  current = sequence.indexOf(p);
  display();
  viewer.showModal();
}
$("close").onclick = () => viewer.close();
$("prev").onclick = () => {
  if (current > 0) {
    current--;
    display();
  }
};
$("next").onclick = () => {
  if (current < sequence.length - 1) {
    current++;
    display();
  }
};
$("toggle").onclick = () => {
  const p = sequence[current];
  decide([p], !p.Excluded);
};
document.onkeydown = (e) => {
  if (panel.open || busy.open || !album) return;
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "z") {
    e.preventDefault();
    revert();
    return;
  }
  if (!viewer.open) return;
  if (e.key === "ArrowLeft") $("prev").click();
  if (e.key === "ArrowRight") $("next").click();
  if (e.code === "Space") {
    e.preventDefault();
    if (!e.repeat) $("toggle").click();
  }
};

function summary() {
  const block = el("div");
  block.append(el("p", "默认保留包括未逐张查看的图片，请核对两个目录。"));
  for (const d of folders) {
    const all = entries(d),
      kept = all.filter((p) => !p.Excluded);
    const row = el("div", null, "row");
    const extra = album.Missing?.includes(d)
      ? " · 缺失"
      : !visited.has(d)
        ? " · 未打开"
        : "";
    row.append(
      el("strong", d + extra),
      el(
        "span",
        "保留 " +
          kept.length +
          "  /  排除 " +
          (all.length - kept.length) +
          "  /  不可读 " +
          all.filter((p) => p.Problem).length,
      ),
    );
    block.append(row);
  }
  const keep = photos.filter((p) => !p.Excluded);
  const total = keep.reduce((n, p) => n + p.Size, 0);
  block.append(
    el(
      "p",
      "交付 " +
        keep.length +
        " 张 · " +
        (total < 1048576
          ? Math.ceil(total / 1024) + " KB"
          : (total / 1048576).toFixed(1) + " MB"),
    ),
  );
  if (!keep.length)
    block.append(el("p", "没有保留的照片，请返回恢复。", "red"));
  for (const p of keep.filter((p) => p.Problem))
    block.append(el("p", "待复核 · " + p.Path, "red"));
  return block;
}
async function review() {
  if (!(await flushed())) return;
  const buttons = [["返回选片"]];
  const block = summary();
  if (photos.some((p) => !p.Excluded)) {
    if (preferences.Output) {
      wait("正在检查默认交付位置…");
      try {
        const target = await api("default");
        if (target) {
          block.append(
            el("small", "将新建交付文件夹"),
            el("p", target, "outputPath"),
          );
          buttons.push(
            ["仅本次改选", chooseDestination],
            ["确认并导出", () => deliver(target), "primary"],
          );
          message("核对交付清单", block, buttons);
          return;
        }
      } catch (err) {
        block.append(el("p", err.message, "red"));
      } finally {
        busy.close();
      }
    }
    buttons.push(["选择保存位置", chooseDestination, "primary"]);
  }
  message("核对交付清单", block, buttons);
}
async function chooseDestination() {
  wait("请选择保存交付文件夹的位置…");
  try {
    const target = await api("destination");
    busy.close();
    if (!target) {
      review();
      return;
    }
    const block = summary();
    block.append(el("small", "将新建文件夹，原图保持不变"), el("p", target));
    message("确认导出", block, [
      ["返回", review],
      ["确认并导出", () => deliver(target), "primary"],
    ]);
  } catch (e) {
    busy.close();
    message("无法使用这个位置", e.message, [
      ["返回"],
      ["另选位置", chooseDestination, "primary"],
    ]);
  }
}

async function deliver(confirmed) {
  wait("正在核对源文件…");
  const ticker = setInterval(async () => {
    try {
      const p = await api("progress");
      if (!busy.open || !p.Total) return;
      $("progress").hidden = false;
      $("progress").max = p.Total;
      $("progress").value = p.Done;
      $("task").textContent = p.Phase + " · " + p.Done + " / " + p.Total;
      $("detail").textContent = p.File;
    } catch {}
  }, 400);
  try {
    const target = await api("export", { Target: confirmed });
    busy.close();
    message(
      "交付文件已生成",
      "已核对 " +
        photos.filter((p) => !p.Excluded).length +
        " 张照片。\n\n" +
        target,
      [["完成", null, "primary"]],
    );
  } catch (err) {
    busy.close();
    message("导出未完成", err.message, [
      ["返回选片"],
      ["重新扫描", () => openAlbum("reload")],
      ["重试", () => deliver(confirmed), "primary"],
    ]);
  } finally {
    clearInterval(ticker);
  }
}

for (const d of folders)
  $(d.toLowerCase()).onclick = () => {
    dir = d;
    filter = "all";
    visited.add(d);
    resetSelection();
    render();
    scrollTo(0, 0);
  };
for (const b of $("filters").children)
  b.onclick = () => {
    filter = b.dataset.filter;
    resetSelection();
    render();
    scrollTo(0, 0);
  };
$("size").oninput = (e) =>
  $("grid").style.setProperty("--tile", e.target.value + "px");
$("multi").onclick = () => {
  if (multi) resetSelection();
  else multi = true;
  render();
};
$("cancel").onclick = () => {
  resetSelection();
  render();
};
$("exclude").onclick = () =>
  decide(
    [...selected].map((id) => photos[id]),
    true,
  );
$("restore").onclick = () =>
  decide(
    [...selected].map((id) => photos[id]),
    false,
  );
$("undo").onclick = revert;
$("review").onclick = review;
$("open").onclick = () => openAlbum("open");
$("reload").onclick = () => openAlbum("reload");
$("help").onclick = () =>
  message(
    "操作与快捷键",
    "点击照片打开大图，点击排除或恢复按钮更改交付清单。\n\n← / →　上一张 / 下一张\n空格　　排除或恢复当前大图\nEsc　　 关闭大图\nShift　　多选模式下连续选择\nCtrl + Z　撤销上一步\n\n选片记录只保存在本机。",
  );
$("exit").onclick = async () => {
  if (!(await flushed())) return;
  message("退出 BoothSelect？", "本机服务将停止。下次使用时请重新启动程序。", [
    ["取消"],
    [
      "退出",
      async () => {
        try {
          await api("exit");
          document.body.replaceChildren(el("h2", "已退出，可以关闭此页面。"));
        } catch (err) {
          message("未能退出", err.message);
        }
      },
      "primary",
    ],
  ]);
};
