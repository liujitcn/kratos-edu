import type { Block } from './page'

const colors = ['#039e8c', '#4375d1', '#ba7428', '#875ac0', '#c25477']

/** 渲染同一组环形图及文字图例，零值只保留在明细中。 */
export function ringBlocks(
  label: string,
  rows: {
    name: string
    value?: number
    hint?: string
    badge: string
    run?: Block['run']
  }[],
  summary: string,
): Block[] {
  const total = rows.reduce((sum, row) => sum + (row.value ?? 0), 0)
  const details: Block[] = rows.map((row, index) => ({
    kind: 'line',
    text: row.name,
    hint: row.hint,
    badge: row.badge,
    tone: 'edu-ring-key-' + (index % colors.length),
    run: row.run,
  }))
  if (!total) return details
  const segments = ringSegments(
    rows.map((row) => row.value ?? 0),
    total,
    colors,
  )
  /** 数字与环共用主题色快照，暗色下保留可读对比度。 */
  function source(color: string) {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="120" viewBox="0 0 320 120"><g transform="translate(160 60) rotate(-90)" fill="none" stroke-width="14">${segments}</g><text x="160" y="67" text-anchor="middle" font-family="sans-serif" font-size="19" fill="${color}">${summary.replace('<', '&lt;')}</text></svg>`
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
  }
  return [
    {
      kind: 'image',
      tone: 'ring',
      text: source('#192d43'),
      darkSrc: source('#e5f4ff'),
      alt: label + ' · ' + details.map(({ text, badge }) => text + ' ' + badge).join(' · '),
    },
    ...details,
  ]
}

/** 绘制指标完成部分，无样本时留空，数值由宿主渲染为可读文本。 */
export function metricRing(count: number, total: number) {
  if (!total) return ''
  const segments = ringSegments([count, total - count], total, [colors[0], '#8594a855'])
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="120" viewBox="0 0 120 120"><g transform="translate(60 60) rotate(-90)" fill="none" stroke-width="10">${segments}</g></svg>`
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
}

/** 按各段占比计算环形路径，零值不占用图形空间。 */
function ringSegments(values: number[], total: number, palette: string[]) {
  const circumference = 2 * Math.PI * 43
  let offset = 0
  return values
    .map((value, index) => {
      if (value <= 0) return ''
      const length = (value * circumference) / total
      const segment = `<circle r="43" stroke="${palette[index % palette.length]}" stroke-dasharray="${length} ${Math.max(0, circumference - length)}" stroke-dashoffset="${-offset}"/>`
      offset += length
      return segment
    })
    .join('')
}
