import { points, localDate, stamp, type Result } from './contracts'
import { join, type Page } from './page'
import { accuracyTrend, submissionTrend, trendBlock, weekBucket } from './trend'
import { metricRing, ringBlocks } from './ring'

/** 老师的班级和单生报告共用同一套趋势和学科范围。 */
type SchoolReport = Result<'GetClassReport'> | Result<'GetLearnerReport'>

/** 查阅当前班级或指定学生的学情。 */
export async function learning(p: Page) {
  const { api, form, t, room } = p
  if (!room) return
  const start = new Date()
  start.setDate(start.getDate() - 41)
  p.field('startDate', p.query.start_date || localDate(start), 'date')
  p.field('endDate', p.query.end_date || localDate(), 'date')
  p.actions(p.button('refresh', () => p.show(), 'primary'))
  const range = { start_date: form.startDate, end_date: form.endDate }
  const ids = new Set(room.subject_ids ?? [])
  if (room.is_head_teacher) {
    const detail = await api.GetClassroomInfo({ id: room.id })
    for (const teacher of detail.teachers ?? []) {
      for (const id of teacher.subject_ids ?? []) ids.add(id)
    }
  }
  if (!room.is_head_teacher && !ids.size) return p.empty('noSubject')
  const preferred = form.analysisSubject ?? p.query.subject ?? ''
  const subject_id =
    (ids.has(preferred) ? preferred : room.is_head_teacher ? '' : p.subject || [...ids][0]) ||
    undefined
  form.analysisSubject = subject_id ?? ''
  /** 下钻只切换本页查询范围，保留原来的任教选择和日期。 */
  function selectSubject(id: string) {
    form.analysisSubject = id
    delete form.reportMeasure
    return p.draw()
  }
  const subjects = [...ids].map<[string, string]>((id) => [
    id,
    p.subjects.find((item) => item.id === id)?.name ?? id,
  ])
  if (room.is_head_teacher || subjects.length > 1) {
    p.options(
      'analysisSubject',
      room.is_head_teacher ? [['', t('all')], ...subjects] : subjects,
      '',
      () => selectSubject(form.analysisSubject),
    )
  } else p.note(subjects[0][1])
  if (subject_id && !room.subject_ids?.includes(subject_id)) p.note(t('readOnly'))
  const learner_id = form.reportLearner || p.query.id
  const individual = p.page === 'individual'
  const data = individual
    ? await api.GetLearnerReport({ id: learner_id, subject_id, ...range })
    : await api.GetClassReport({ id: room.id, subject_id, ...range })
  if (individual)
    await learnerHeading(
      p,
      room,
      data.learners?.find((row) => row.roster_id === learner_id),
    )
  if (p.page === 'analysis' && room.is_head_teacher && !subject_id) {
    p.head('aiWeekly')
    p.note(t('aiWeeklyHint'))
    const summary = p.blocks[p.blocks.length - 1]
    p.actions(
      p.button('generateWeekly', async () => {
        // 周报由服务端确定近七个自然日，不附带名单或当前报表的筛选条件。
        const result = await api.GetClassReport({
          id: room.id,
          ai_weekly: true,
          start_date: '',
          end_date: '',
        })
        if (!result.narrative) return p.host.alert(t('failed'))
        summary.text = t('aiWeeklyHint') + '\n\n' + result.narrative
      }),
    )
  }
  metrics(p, data)
  schoolTrend(p, data, subject_id, subjects, selectSubject)
  const workload = data.workload
  const m = (value: number) =>
    value > 0 && value < 0.005 ? '<0.01' : String(Number(value.toFixed(2)))
  p.head('workload', workload && workload.start_date + ' – ' + workload.end_date)
  if (workload?.subjects?.length) {
    p.note(t('workloadBasis'))
    const total = workload.subjects.reduce((sum, row) => sum + (row.daily_minutes ?? 0), 0)
    if (total > 0) p.line(t('workload'), '', join(m(total), t('minutesPerDay')))
    p.blocks.push(
      ...ringBlocks(
        t('workload'),
        workload.subjects.map((row) => ({
          name: p.subjects.find((entry) => entry.id === row.subject_id)?.name ?? row.subject_id,
          value: row.daily_minutes,
          hint: (row.estimated_count ?? 0) + ' / ' + row.task_count,
          badge: row.daily_minutes == null ? '—' : join(m(row.daily_minutes), t('minutesPerDay')),
          run:
            !subject_id && ids.has(row.subject_id)
              ? () => selectSubject(row.subject_id)
              : undefined,
        })),
        m(total),
      ),
    )
  } else p.empty()
  const total = (data.tasks ?? []).reduce((sum, item) => sum + (item.assigned_count ?? 0), 0)
  const submitted = (data.tasks ?? []).reduce((sum, item) => sum + (item.submitted_count ?? 0), 0)
  if (total)
    p.blocks.push({
      kind: 'meter',
      text: t('completion'),
      hint: String((submitted * 100) / total),
      badge: rate(Math.round((submitted * 10000) / total)),
    })
  for (const item of data.tasks ?? []) {
    p.line(
      item.title,
      join(stamp(item.due_at), t('attempt3'), item.graded_count ?? 0),
      [item.submitted_count ?? 0, item.assigned_count ?? 0].join(' / '),
    )
  }
  for (const error of data.high_frequency ?? [])
    p.line(
      error.stem,
      t('frequent'),
      [error.incorrect_count ?? 0, error.sample_count ?? 0].join(' / '),
    )
  const distribution = (data.distribution ?? []).map((row) => ({
    name: row.name,
    value: row.count ?? 0,
  }))
  const graded = distribution.reduce((sum, row) => sum + row.value, 0)
  p.head('distribution', graded ? join(t('attempt3'), graded) : '')
  if (graded) {
    p.blocks.push(
      ...ringBlocks(
        t('distribution'),
        distribution.map((row) => ({
          ...row,
          badge: join(row.value, rate(Math.round((row.value * 10000) / graded))),
        })),
        String(graded),
      ),
    )
  } else p.empty()
  const attention = (data.learners ?? []).filter((row) => row.declines?.length)
  p.head('attention', String(attention.length))
  p.note(t('attentionBasis'))
  if (!attention.length) p.empty()
  for (const row of attention) {
    for (const decline of row.declines ?? []) {
      p.line(
        row.display_name,
        join(
          p.subjects.find((entry) => entry.id === decline.subject_id)?.name,
          decline.scores.map(points).join(' → '),
        ),
        t('scoreDecline'),
        p.page === 'analysis'
          ? () =>
              p.go('individual', {
                id: row.roster_id,
                subject: decline.subject_id,
                ...range,
              })
          : undefined,
        'child',
      )
    }
  }
  if (p.page === 'analysis') {
    p.head('individual')
    for (const item of data.learners ?? [])
      p.line(
        join(item.roster_no, item.display_name),
        join(t('missing'), item.missing_count ?? 0),
        rate(item.metrics?.rate_bp),
        () =>
          p.go('individual', {
            id: item.roster_id,
            subject: subject_id || '',
            ...range,
          }),
        'child',
      )
  }
}

/** 未有作业的新生仍显示姓名，名单只在切换学生时分页加载。 */
async function learnerHeading(
  p: Page,
  room: NonNullable<Page['room']>,
  learner?: SchoolReport['learners'][number],
) {
  p.line(
    learner ? join(learner.roster_no, learner.display_name) : p.t('individual'),
    room.name,
    p.form.pickLearner ? '⌃' : '⌄',
    () => p.toggle('pickLearner'),
    'child',
  )
  if (!p.form.pickLearner) return
  p.field('learnerSearch', '', 'text', 'search')
  p.actions(
    p.button('search', () => {
      p.form.offset = '1'
      return p.draw()
    }),
  )
  const result = await p.api.PageRoster({
    id: room.id,
    display_name: p.form.learnerSearch,
    roster_no: '',
    status: 1,
    page_num: p.pageNo,
    page_size: 20,
  })
  if (!result.items?.length) p.empty()
  for (const row of result.items ?? []) {
    p.line(
      join(row.roster_no, row.display_name),
      '',
      '›',
      () => {
        p.form.reportLearner = row.id
        delete p.form.pickLearner
        delete p.form.learnerSearch
        delete p.form.offset
        return p.draw()
      },
      'child',
    )
  }
  p.pager(result.total ?? 0)
}

/** 在同一报告中切换百分制成绩、按题量加权的正确率和按应交人数加权的提交率。 */
function schoolTrend(
  p: Page,
  data: SchoolReport,
  subject: string | undefined,
  subjects: [string, string][],
  selectSubject: (id: string) => Promise<void>,
) {
  const { t, form } = p
  const until = form.endDate
  const step = Date.parse(until) - Date.parse(form.startDate) >= 7 * 86_400_000 ? 7 : 1
  const since = step === 7 ? weekBucket(form.startDate) : form.startDate
  const timeline = { since, until, step }
  p.options(
    'reportMeasure',
    [
      ['score', t('examTrend')],
      ['accuracy', t('trend')],
      ['completion', t('completion')],
    ],
    subject ? 'accuracy' : 'score',
  )
  const measure = form.reportMeasure
  if (measure !== 'score') {
    const label = measure === 'completion' ? 'completion' : 'trend'
    const values =
      measure === 'completion'
        ? submissionTrend(data.tasks, until, form.startDate, step).points
        : accuracyTrend(data.trends)
    p.head(label)
    const chart = trendBlock(t(label), values, timeline)
    if (chart) p.blocks.push(chart)
    else p.empty()
    return
  }
  p.head('examTrend')
  const latest: { name: string; score: number }[] = []
  for (const [id, name] of subjects) {
    if (subject && subject !== id) continue
    const scores = (data.trends ?? []).flatMap((row) => {
      const score = row.metrics?.total_score
      return row.subject_id === id && row.date >= since && row.date <= until && score != null
        ? [{ date: row.date, value: score / 100 }]
        : []
    })
    const chart = trendBlock(subject ? t('examTrend') : name, scores, {
      ...timeline,
      suffix: '',
    })
    if (!chart) continue
    const recent = scores.reduce((a, b) => (a.date > b.date ? a : b))
    latest.push({ name, score: recent.value })
    if (!subject) p.line(name, '', recent.value + ' ›', () => selectSubject(id))
    p.blocks.push(chart)
  }
  if (!latest.length) p.empty()
  if (p.page !== 'individual' || latest.length < 2) return
  const high = Math.max(...latest.map((entry) => entry.score))
  const low = Math.min(...latest.map((entry) => entry.score))
  p.line(t('subjectGap'), '', String(Number((high - low).toFixed(2))))
  if (high > low) {
    p.line(
      t('strongSubjects'),
      latest
        .filter((entry) => entry.score === high)
        .map((entry) => entry.name)
        .join(' / '),
    )
    p.line(
      t('weakSubjects'),
      latest
        .filter((entry) => entry.score === low)
        .map((entry) => entry.name)
        .join(' / '),
    )
  }
}

/** 区分指标缺失和实际零分。 */
function rate(bp?: number) {
  return bp === undefined ? '—' : Number((bp / 100).toFixed(2)) + '%'
}

/** 按首答、订正和新题三类样本展示学情，总分单独保留。 */
function metrics(p: Page, data: SchoolReport) {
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
  if (data.points?.length) p.head('mastery')
  for (const item of data.points ?? []) {
    p.blocks.push({
      kind: 'meter',
      text: join(item.name, item.sample_count ?? 0),
      hint: String((item.rate_bp ?? 0) / 100),
      badge: rate(item.rate_bp),
    })
  }
  if (data.narrative) {
    p.head('advice')
    p.note(data.narrative)
  }
}
