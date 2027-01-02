import type { Result } from './contracts'
import type { Block } from './page'

/** 横轴按自然日定位，空缺的日期不补造数值。 */
type TrendPoint = { date: string; value: number }
type Accuracy = Result<'GetClassReport'>['trends']
const dayMs = 86_400_000

/** 首次正确率按题量合并各科，零样本不进入趋势。 */
export function accuracyTrend(rows: Accuracy | undefined): TrendPoint[] {
  const days = new Map<string, { count: number; total: number }>()
  for (const { date, metrics } of rows ?? []) {
    if (!metrics?.sample_count) continue
    const entry = days.get(date) ?? { count: 0, total: 0 }
    entry.count += metrics.correct_count ?? 0
    entry.total += metrics.sample_count
    days.set(date, entry)
  }
  return Array.from(days, ([date, { count, total }]) => ({
    date,
    value: Math.round((10000 * count) / total) / 100,
  }))
}
/** 工作台和报表按实际应交人数汇总提交率，保留有应交、无提交的零值。 */
export function submissionTrend(
  tasks: Result<'GetTeachingDesk'>['tasks'],
  until: string,
  since = new Date(Date.parse(until) - 6 * dayMs).toISOString().slice(0, 10),
  step = 1,
) {
  const days = new Map<string, { count: number; total: number }>()
  for (const task of tasks ?? []) {
    const date = task.due_at?.slice(0, 10)
    if (!date || date < since || date > until || !task.assigned_count) continue
    const bucket = step === 7 ? weekBucket(date) : date
    const entry = days.get(bucket) ?? { count: 0, total: 0 }
    entry.count += task.submitted_count ?? 0
    entry.total += task.assigned_count
    days.set(bucket, entry)
  }
  return {
    since,
    points: Array.from(days, ([date, { count, total }]) => ({
      date,
      value: Math.round((10000 * count) / total) / 100,
    })),
  }
}

/** 班内报告用 UTC 周一对齐服务端的周聚合，保留首个不满一周的统计。 */
export function weekBucket(date: string) {
  const day = new Date(date + 'T00:00:00Z')
  day.setUTCDate(day.getUTCDate() - ((day.getUTCDay() + 6) % 7))
  return day.toISOString().slice(0, 10)
}

/** 用现有图片控件展示折线，按报告周期保留空档。 */
export function trendBlock(
  label: string,
  points: TrendPoint[],
  {
    since,
    until,
    step = 1,
    suffix = '%',
  }: { since?: string; until?: string; step?: number; suffix?: string } = {},
): Block | undefined {
  const from = since ? Date.parse(since) / dayMs : Number.NaN
  const through = until ? Date.parse(until) / dayMs : Number.NaN
  const series = points
    .map(({ date, value }) => ({ date, value, day: Date.parse(date) / dayMs }))
    .filter(
      ({ day, value }) =>
        Number.isFinite(day) &&
        Number.isFinite(value) &&
        value >= 0 &&
        value <= 100 &&
        (!Number.isFinite(from) || day >= from) &&
        (!Number.isFinite(through) || day <= through),
    )
    .sort((a, b) => a.day - b.day)
  if (!series.length) return undefined
  const start = Number.isFinite(from) ? from : series[0].day
  const end = Number.isFinite(through) ? through : series[series.length - 1].day
  const x = (day: number) => (start === end ? 182 : 38 + (288 * (day - start)) / (end - start))
  const y = (value: number) => 122 - value
  const marks = [0, 50, 100].map(
    (value) =>
      `<text x="31" y="${y(value) + 4}" text-anchor="end">${value}${suffix}</text><path d="M38 ${y(value)}h288" stroke="currentColor" stroke-opacity=".25" stroke-dasharray="4 4"/>`,
  )
  const intervals = Math.min(6, end - start)
  for (let i = 0; i <= intervals; i++) {
    const day = intervals ? start + Math.round(((end - start) * i) / intervals) : start
    const date = new Date(day * dayMs).toISOString().slice(5, 10).replace('-', '/')
    marks.push(`<text x="${x(day)}" y="144" text-anchor="middle">${date}</text>`)
  }
  const path = series
    .map((point, index) => {
      const previous = series[index - 1]
      return (
        (previous && point.day - previous.day === step ? 'L' : 'M') +
        x(point.day) +
        ' ' +
        y(point.value)
      )
    })
    .join(' ')
  const last = series[series.length - 1]
  /** 同一组数据输出与教育主题对应的图表色，图片内不依赖页面 CSS 变量。 */
  function source(accent: string, surface: string, muted: string) {
    const dots = series.map(
      (point) =>
        `<circle cx="${x(point.day)}" cy="${y(point.value)}" r="3" fill="${surface}" stroke="${accent}" stroke-width="2"/>`,
    )
    const final = `<text x="${x(last.day)}" y="${y(last.value) - 8}" text-anchor="middle" fill="${accent}">${last.value}${suffix}</text>`
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="348" height="154" viewBox="0 0 348 154" font-family="sans-serif" font-size="11" fill="${muted}" color="${muted}">${marks.join('')}<path d="${path}" stroke="${accent}" stroke-width="2.4" fill="none"/>${dots.join('')}${final}</svg>`
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
  }
  return {
    kind: 'image',
    tone: 'trend',
    text: source('#039e8c', '#fff', '#526c83'),
    darkSrc: source('#28f0d4', '#101924', '#9db3c6'),
    alt: label + ' · ' + series.map(({ date, value }) => date + ' ' + value + suffix).join(' · '),
  }
}
