import { points, familyDate, localDate, stamp, type Result } from './contracts'
import { join, type Page } from './page'
import { scan } from './family'
import { accuracyTrend, trendBlock } from './trend'
import { metricRing } from './ring'

/** 本周或选中的本地日期所在周，从周一开始。 */
function week(date: string) {
  const start = new Date(date + 'T12:00:00')
  start.setDate(start.getDate() - ((start.getDay() + 6) % 7))
  return Array.from({ length: 7 }, (_, i) => {
    const day = new Date(start)
    day.setDate(day.getDate() + i)
    return localDate(day)
  })
}

/** 日期导航与学情分析复用同一学生或教学范围。 */
export async function learning(p: Page) {
  const { api, student: student_id, form, t, child } = p
  const familyDay = familyDate(p.family?.timezone)
  const today = familyDay || localDate()
  if (p.page === 'today') {
    const days = week(form.day || today)
    p.blocks.push({
      kind: 'controls',
      text: '',
      tone: 'days',
      controls: days.map((day, i) => ({
        label: t('day' + i),
        value: String(Number(day.slice(-2))),
        tone: day === (form.day || today) ? 'active' : '',
        run: () => {
          form.day = day
          return p.draw()
        },
      })),
    })
    const list = await api.GetToday({ student_id, date: form.day || familyDay })
    const tasks = (list.items ?? []).sort((a, b) => (a.due_at ?? '').localeCompare(b.due_at ?? ''))
    const submission = tasks.find(
      (item) => item.kind === 2 && !item.completed && [3, 4, 5].includes(item.status),
    )?.task
    p.actions(
      !child?.classrooms?.length
        ? p.button('scanClass', () => scan(p), '', 'scan')
        : submission && 'homework_recipient_id' in submission
          ? p.link('photo', 'camera', { id: submission.homework_recipient_id })
          : p.link('homework', 'file'),
      p.link('plan', 'edit'),
      p.link('mistakes', 'book'),
      p.link('report', 'chart'),
    )
    p.head(
      'task',
      join(t('done'), tasks.filter((item) => item.completed).length + ' / ' + tasks.length),
    )
    for (const item of tasks) {
      const task = item.task
      const kind = ['', 'session', 'receipt', 'candidate', 'mistake'][item.kind]
      const action = () => {
        if (!task) return
        if ('homework_recipient_id' in task)
          return p.go('detail', { id: task.homework_recipient_id })
        if ('exam_candidate_id' in task) return p.go('exam', { id: task.exam_candidate_id })
        if ('practice_session_id' in task && item.status === 4)
          return p.go('print', { id: task.practice_session_id })
        if (item.completed) return p.go('report')
        return p.handoff(task)
      }
      p.line(
        item.title,
        join(
          child?.classrooms?.find((c) => c.classroom_id === item.classroom_id)?.classroom_name,
          t('kind' + item.kind),
          stamp(item.due_at),
        ),
        item.completed ? t('done') : item.status ? t(kind + item.status) : t('start'),
        action,
        ['', 'edit', 'file', 'check', 'book'][item.kind],
      )
    }
    if (!tasks.length) p.empty('noTasks')
    return
  }
  const weekly = p.page === 'week'
  const start = new Date(today + 'T12:00:00')
  start.setDate(start.getDate() - 6)
  if (weekly) p.field('weekStart', week(today)[0], 'date')
  else {
    p.field('startDate', p.query.start_date || localDate(start), 'date')
    p.field('endDate', p.query.end_date || today, 'date')
    const catalog = await api.GetStudyCatalog({ grade_id: p.grade })
    p.subjects = catalog.subjects ?? []
    p.options('subject', [
      ['', t('all')],
      ...(catalog.subjects ?? []).map<[string, string]>((item) => [item.id, item.name]),
    ])
  }
  p.actions(
    p.button('refresh', () => p.draw(), 'primary'),
    p.link(weekly ? 'report' : 'week'),
  )
  const range = { start_date: form.startDate, end_date: form.endDate }
  const days = weekly ? week(form.weekStart) : undefined
  const data = days
    ? await api.GetWeeklyReport({ student_id, week_start: days[0] })
    : await api.GetChildReport({
        student_id,
        subject_id: form.subject || undefined,
        ...range,
      })
  metrics(
    p,
    data,
    days ? { since: days[0], until: days[6] } : { since: range.start_date, until: range.end_date },
  )
  p.actions(p.link('practice', 'edit'))
}

/** 区分指标缺失和实际零分。 */
function rate(bp?: number) {
  return bp === undefined ? '—' : Number((bp / 100).toFixed(2)) + '%'
}

/** 按首答、订正和新题三类样本展示学情，总分单独保留。 */
function metrics(
  p: Page,
  data: Result<'GetChildReport'>,
  timeline?: { since: string; until: string },
) {
  const { t } = p
  const m = data.metrics
  const measures = [
    ['accuracy', 'firstRateBasis', m?.correct_count, m?.sample_count, m?.rate_bp],
    [
      'correctionRate',
      'correctionRateBasis',
      m?.correction_completed_count,
      m?.correction_assigned_count,
      m?.correction_rate_bp,
    ],
    [
      'similarRate',
      'similarRateBasis',
      m?.similar_correct_count,
      m?.similar_count,
      m?.similar_rate_bp,
    ],
  ] as const
  p.head('reportOverview')
  p.blocks.push({
    kind: 'metrics',
    text: '',
    reportMetrics: measures.map(([label, basis, count = 0, total = 0, bp]) => ({
      label: t(label),
      value: rate(total ? bp : undefined),
      count: total ? count + ' / ' + total : '',
      basis: total ? t(basis) : t('noSamples'),
      chart: metricRing(count, total),
    })),
  })
  p.line(
    t('reportActivity'),
    join(
      t('correction'),
      m?.correction_count ?? 0,
      t('similar'),
      m?.similar_count ?? 0,
      t('self'),
      m?.self_count ?? 0,
    ),
    m?.total_score !== undefined ? join(t('score'), points(m.total_score)) : '',
  )
  if (timeline) {
    p.head('trend')
    const trend = trendBlock(t('trend'), accuracyTrend(data.trends), timeline)
    if (trend) p.blocks.push(trend)
    else p.empty()
  }
  if (data.points?.length) p.head('mastery')
  for (const item of data.points ?? []) {
    p.blocks.push({
      kind: 'meter',
      text: join(item.name, item.sample_count ?? 0),
      hint: String((item.rate_bp ?? 0) / 100),
      badge: rate(item.rate_bp),
    })
    p.actions(
      p.button('similar', () =>
        p.go('plan', {
          point: item.point_id,
          subject: item.subject_id || p.form.subject || '',
        }),
      ),
    )
  }
  if (data.narrative) {
    p.head('advice')
    p.note(data.narrative)
  }
}
