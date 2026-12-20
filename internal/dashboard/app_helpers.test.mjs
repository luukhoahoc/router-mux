// Unit checks for the pure helpers in static/app.js. Run with: node --test internal/dashboard/app_helpers.test.mjs
// The test file sits outside static/ so go:embed never ships it.
import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const ui = require("./static/app.js");

const NOW = Date.parse("2026-12-21T10:00:00Z");

test("zero stays zero, missing stays unknown", () => {
  assert.equal(ui.int(0), "0");
  assert.equal(ui.int(null), ui.NA);
  assert.equal(ui.usd(0), "$0.0000");
  assert.equal(ui.usd(undefined), ui.NA);
});

test("rows without usage_known read every newer field as unknown", () => {
  const legacy = {};
  assert.equal(ui.usageOf(legacy), ui.NA);
  assert.equal(ui.effortOf(legacy).text, ui.NA);
  assert.equal(ui.fastOf(legacy), ui.NA);
  const nulled = { usage_known: null, fast_requested: null, effort_requested: null, effort_sent: null };
  assert.equal(ui.fastOf(nulled), ui.NA);
  assert.equal(ui.effortOf(nulled).text, ui.NA);
});

test("effort shows the clamp and never claims a level it did not send", () => {
  const clamped = { usage_known: true, effort_requested: "xhigh", effort_sent: "high", effort_clamped: true };
  assert.deepEqual(ui.effortOf(clamped), { text: "xhigh → high", clamped: true });
  const sentOnly = { usage_known: true, effort_requested: null, effort_sent: "medium", effort_source: "config" };
  assert.deepEqual(ui.effortOf(sentOnly), { text: "medium (config)", clamped: false });
});

test("fast is applied only when upstream echoes priority", () => {
  const sent = { usage_known: true, fast_requested: true, fast_sent: true, fast_confirmed: false };
  assert.equal(ui.fastOf(sent), "đã gửi, upstream chưa xác nhận");
  const echoed = { usage_known: true, fast_requested: true, fast_sent: true, fast_confirmed: true };
  assert.equal(ui.fastOf(echoed), "upstream xác nhận priority");
  assert.equal(ui.fastOf({ usage_known: true, fast_requested: false }), "không yêu cầu");
});

test("reset text covers missing, past and future times", () => {
  assert.equal(ui.resetText(undefined, NOW), "chưa rõ lúc reset");
  assert.match(ui.resetText("2026-12-21T09:00:00Z", NOW), /^đã tới lúc reset/);
  assert.match(ui.resetText("2026-12-21T12:00:00Z", NOW), /^reset sau 2 giờ 0 phút/);
});

test("attention counts bad statuses and windows at 80 percent or more", () => {
  const providers = [
    { status: "expired", windows: [] },
    { status: "ok", windows: [{ used_percent: 79.9 }] },
    { status: "ok", windows: [{ used_percent: 80 }] },
    { status: "no_quota_api", windows: [] },
  ];
  assert.equal(providers.filter(ui.needsAttention).length, 2);
  const s = ui.summary({ quota: { providers }, usage: { requests: 3, requests_with_usage: 1, cost_usd: null } });
  assert.equal(s.attention, 2);
  assert.equal(ui.usd(s.cost), ui.NA);
});

test("bar tone: unknown is muted, not ok", () => {
  assert.equal(ui.barTone(null), "muted");
  assert.equal(ui.barTone(85), "warn");
  assert.equal(ui.barTone(96), "bad");
  assert.equal(ui.barTone(10), "ok");
});

test("unknown status keeps its raw label", () => {
  assert.equal(ui.statusInfo("weird").label, "weird");
});
