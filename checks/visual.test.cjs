const test = require("node:test");
const assert = require("node:assert/strict");
const { PNG } = require("pngjs");
const { compare } = require("./visual.cjs");
test("pixel threshold, mismatch evidence and image size", () => {
  const frame = new PNG({ width: 50, height: 10 });
  frame.data.fill(255);
  const ref = PNG.sync.write(frame);
  const check = () => compare(ref, PNG.sync.write(frame));
  assert.ok(check().passed);
  frame.data[0] -= 24;
  frame.data[4] -= 25;
  assert.ok(check().passed);
  frame.data[0]--;
  const failure = check();
  assert.equal(failure.passed, false);
  assert.deepEqual(
    [...PNG.sync.read(failure.diff).data.subarray(0, 4)],
    [255, 40, 100, 255],
  );
  assert.equal(
    compare(ref, PNG.sync.write(new PNG({ width: 49, height: 10 }))).passed,
    false,
  );
});
