import assert from "node:assert/strict";
import test from "node:test";
import { reportTimeline, trendWithGaps } from "../src/views/report/components/reportTimeline.ts";

test("短周期保持自然日，缺样本不跨线，有样本的零分正常显示", () => {
  const days = reportTimeline("2026-12-21", "2026-12-27");
  const initial = days.bucket("2026-12-21");
  const zero = days.bucket("2026-12-23");
  assert.equal(days.bucket("2026-12-20"), undefined);
  assert.equal(days.bucket("2026-12-28"), undefined);
  assert.deepEqual(
    trendWithGaps(
      new Map([
        [zero, 0],
        [initial, 40]
      ]),
      days.interval
    ),
    [
      [initial, 40],
      [Date.parse("2026-12-22"), null],
      [zero, 0]
    ]
  );
});

test("长周期与服务端按 UTC 周一对齐，选期之前的任务仍被排除", () => {
  const dates = reportTimeline("2026-12-23", "2027-01-03");
  const first = Date.parse("2026-12-21");
  assert.equal(dates.first, first);
  assert.equal(dates.bucket("2026-12-21", true), first);
  assert.equal(dates.bucket("2026-12-21"), undefined);
  assert.equal(dates.bucket("2026-12-23"), first);
  assert.equal(dates.bucket("2027-01-03"), Date.parse("2026-12-28"));
});
