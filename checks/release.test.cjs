const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const root = path.join(__dirname, "..");
const read = (rel) => fs.readFileSync(path.join(root, rel), "utf8");

test("release workflow gates publishing on verify.cjs, PE check, semver tag, and SHA256SUMS", () => {
  const wf = read(".github/workflows/release.yml");
  assert.match(wf, /tags:\s*\n\s*-\s*["']v\*["']/, "release.yml 应由 v* 标签触发");
  assert.match(wf, /\^v\[0-9\]\+\\\.\[0-9\]\+\\\.\[0-9\]\+\$/, "release.yml 必须校验 vX.Y.Z 正式版本号");
  assert.match(wf, /node checks\/verify\.cjs/, "release.yml 发布前必须先运行 verify.cjs");
  assert.match(wf, /go generate \./, "release.yml 必须嵌入 Windows 图标资源");
  assert.match(wf, /-X main\.version=/, "release.yml 必须注入正式版本号");
  assert.match(wf, /go run \.\/checks\/pe BoothSelect\.exe/, "release.yml 必须校验 Windows GUI 与图标资源");
  assert.match(wf, /SHA256SUMS\.txt/, "release.yml 必须生成并发布 SHA256SUMS.txt");
  assert.doesNotMatch(wf, /ghp_|github_pat_/i, "release.yml 不得硬编码 GitHub 凭据");
});

test("updates.go asset names and checksum handling stay aligned with release workflow", () => {
  const updatesGo = read("updates.go");
  assert.match(updatesGo, /releaseAssetName\s*=\s*"BoothSelect\.exe"/, "updates.go 资产名必须与 release.yml 一致");
  assert.match(updatesGo, /releaseSumName\s*=\s*"SHA256SUMS\.txt"/, "updates.go 校验清单名必须与 release.yml 一致");
  assert.match(updatesGo, /trustedAssetHost/, "updates.go 下载资产重定向必须校验目标域名");
  assert.match(updatesGo, /actual != expected/, "updates.go 替换前必须校验 SHA256 摘要");
  assert.doesNotMatch(updatesGo, /ghp_|github_pat_/i, "updates.go 不得硬编码 GitHub 凭据");
});
