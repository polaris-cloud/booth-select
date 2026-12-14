const { PNG } = require("pngjs");
const { readFileSync, writeFileSync } = require("node:fs");
const path = require("node:path");
const scenes = ["welcome", "prints", "viewer"];

function compare(reference, shot) {
  const expected = PNG.sync.read(reference);
  const actual = PNG.sync.read(shot);
  const { width, height } = expected;
  const sizeChanged = width !== actual.width || height !== actual.height;
  const diff = new PNG({ width, height });
  let changed = 0;
  // Chrome screenshots are opaque. Ignore minor per-channel rasterization noise.
  for (let i = 0; i < expected.data.length; i += 4) {
    let different = sizeChanged;
    for (let c = 0; c < 3; c++) {
      if (Math.abs(actual.data[i + c] - expected.data[i + c]) > 24)
        different = true;
    }
    if (different) changed++;
    const gray = expected.data[i + 1] >> 2;
    diff.data[i] = different ? 255 : gray;
    diff.data[i + 1] = different ? 40 : gray;
    diff.data[i + 2] = different ? 100 : gray;
    diff.data[i + 3] = 255;
  }
  const limit = Math.floor(width * height * 0.002);
  return {
    passed: !sizeChanged && changed <= limit,
    reason: sizeChanged
      ? "尺寸不同，整图标红"
      : changed + " 个差异像素，上限 " + limit,
    diff: PNG.sync.write(diff),
  };
}

function checkScene(dir, scene, shot) {
  if (!scenes.includes(scene)) throw new Error("未知视觉场景");
  // Only candidates in the disposable run directory. No test writes to baselines.
  writeFileSync(path.join(dir, scene + ".png"), shot, { flag: "wx" });
  const base = path.join(
    __dirname,
    "baselines",
    process.platform,
    scene + ".png",
  );
  try {
    const reference = readFileSync(base);
    return { ...compare(reference, shot), reference };
  } catch (e) {
    return {
      passed: false,
      reason:
        process.platform +
        "/" +
        scene +
        " 无法读取或比对，请检查参考图及实测图 (" +
        (e.code || e.name) +
        ")",
    };
  }
}
module.exports = { scenes, compare, checkScene };
