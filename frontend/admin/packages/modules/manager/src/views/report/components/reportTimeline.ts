const dayMs = 86_400_000;

/** 保持七天以内按天，较长报表按 UTC 周一聚合，首周可以不满七天。 */
export function reportTimeline(start: string, end: string) {
  const since = Date.parse(start);
  const until = Date.parse(end);
  const interval = until - since < 7 * dayMs ? dayMs : 7 * dayMs;
  /** 先限定原始日期，再把按截止日统计的任务归到相应时段。 */
  function bucket(date: string, grouped = false) {
    const time = Date.parse(date);
    if (!Number.isFinite(time) || time < (grouped ? first : since) || time > until) return;
    return interval === dayMs || grouped ? time : week(time);
  }
  const first = interval === dayMs ? since : week(since);
  return { first, until, interval, bucket };
}

/** 在每处无样本的间隔插入空值，避免给长日期范围逐日分配数组。 */
export function trendWithGaps(points: Map<number, number>, interval: number) {
  const data: [number, number | null][] = [];
  for (const entry of [...points].sort((a, b) => a[0] - b[0])) {
    const previous = data.at(-1)?.[0];
    if (previous !== undefined && entry[0] - previous > interval) data.push([previous + interval, null]);
    data.push(entry);
  }
  return data;
}

/** 取统计日期当周 UTC 周一的零点。 */
function week(time: number) {
  return time - ((new Date(time).getUTCDay() + 6) % 7) * dayMs;
}
