import { familyDate, localDate, stamp, points, type Result } from './contracts'
import { join, type Page } from './page'
import { start } from './study'

/** 按公开目录安排练习，学生设备限本人单次练习。 */
export async function practicePage(p: Page) {
  const { api, form, query, t, student: student_id } = p
  if (p.page === 'explain' && p.mode && query.review) return assessReview(p, query.review)
  if (p.page === 'print' && !p.mode) return assessPractice(p, query.id)
  if (p.page === 'explain' && p.mode && query.practice) return assessPractice(p, query.practice)
  if (p.page === 'mistake') {
    const detail = await api.GetMistake({ id: query.id })
    const item = detail.mistake
    if (!item || item.status === 3) return p.empty()
    p.line(item.stem, stamp(item.next_due_at), t('mistake' + item.status))
    if (detail.result)
      p.note(
        join(
          detail.result.answer_key?.join(' / '),
          detail.result.feedback,
          detail.result.explanation,
        ),
      )
    for (const record of detail.records ?? [])
      p.line(stamp(record.reviewed_at), stamp(record.next_due_at), t('verdict' + record.verdict))
    p.head('cause')
    p.options(
      'cause',
      ['1', '2', '3', '4', '5'].map((k) => [k, t('cause' + k)]),
      String(item.cause || ''),
    )
    p.actions(
      p.submit('save', async () => {
        await api.SetMistakeCause({
          id: item.id,
          cause: Number(p.required('cause')),
        })
        p.host.alert(t('saved'))
      }),
      item.status === 1 &&
        !!item.plan_id &&
        p.button('review', () => start(p, { review_plan_id: item.plan_id }), 'primary'),
    )
    return
  }
  if (p.page === 'practice' || p.page === 'planEdit') {
    if (p.page === 'practice') {
      p.actions(p.link('plan', 'edit'), p.link('mistakes', 'book'), p.link('week', 'chart'))
      p.field('date', '', 'date')
      p.actions(
        p.button('search', () => p.draw()),
        p.button('clear', () => {
          form.date = ''
          return p.draw()
        }),
      )
      p.head('plans')
    }
    const result = await api.PagePracticePlans({
      student_id,
      date: form.date || '',
      page_num: p.pageNo,
      page_size: 20,
    })
    for (const plan of result.items ?? []) {
      const key = 'edit' + plan.id
      p.line(
        join(t('repeat' + plan.recurrence), plan.item_count, t('questions')),
        join(plan.start_date, plan.end_date, plan.due_time),
        t('plan' + plan.status),
        undefined,
        'edit',
      )
      if (plan.insufficient_questions) p.note(t('dailyShortage'))
      for (const session of plan.sessions ?? []) {
        p.line(session.study_date, stamp(session.due_at), t('session' + session.status))
        p.actions(
          p.button(
            session.status === 4 ? 'session4' : 'print',
            () => p.go('print', { id: session.id }),
            '',
            'file',
          ),
          session.status !== 3 &&
            p.button(
              'handoff',
              () =>
                p.handoff(
                  session.status === 4
                    ? { assess: session.id }
                    : { practice_session_id: session.id },
                ),
              'primary',
            ),
        )
      }
      if (plan.status !== 1) continue
      if (!form[key]) {
        p.actions(p.button('planEdit', () => p.toggle(key)))
        continue
      }
      p.field('count' + key, String(plan.item_count), 'number', 'count')
      p.options(
        'repeat' + key,
        [
          ['1', t('repeat1')],
          ['2', t('repeat2')],
        ],
        String(plan.recurrence),
      )
      p.field('end' + key, plan.end_date, 'date', 'endDate')
      p.field('due' + key, plan.due_time, 'time', 'due')
      const update = async (stop: boolean) => {
        if (stop && !(await p.host.prompt(t('stopConfirm')))) return
        await api.UpdatePracticePlan({
          id: plan.id,
          revision: plan.revision,
          item_count: Number(form['count' + key]),
          recurrence: Number(form['repeat' + key]),
          end_date: form['end' + key],
          due_time: form['due' + key],
          stop,
        })
        p.form = {}
        await p.draw()
      }
      p.actions(
        p.submit('save', () => update(false), 'primary'),
        p.submit('stop', () => update(true), 'danger'),
      )
    }
    if (!result.items?.length) p.empty()
    p.pager(result.total)
    return
  }
  form.grade ??= p.grade
  form.subject ??= query.subject || ''
  form.points ??= query.point || ''
  const catalog = await api.GetStudyCatalog({
    grade_id: form.grade || undefined,
    subject_id: form.subject || undefined,
    textbook_id: form.book || undefined,
  })
  if (!p.grade) {
    p.head('gradeLevel')
    p.options(
      'grade',
      (catalog.grades ?? []).map((g) => [g.id, g.name]),
    )
  }
  const mistakes = p.page === 'mistakes'
  const subjects = (catalog.subjects ?? []).map<[string, string]>((s) => [s.id, s.name])
  if (mistakes) subjects.unshift(['', t('all')])
  p.head('subject')
  p.options('subject', subjects, '', () => {
    form.points = form.book = ''
    delete form.choice
    delete form.count
    form.offset = '1'
    return p.draw()
  })
  if (form.subject && catalog.textbooks?.length) {
    p.head('textbook')
    p.options(
      'book',
      [
        ['', t('all')],
        ...catalog.textbooks.map<[string, string]>((b) => [
          b.id,
          join(b.name, b.edition, b.volume),
        ]),
      ],
      '',
      () => {
        form.points = ''
        delete form.choice
        delete form.count
        return p.draw()
      },
    )
  }
  if (form.subject && catalog.points?.length) {
    p.head('points')
    const options = catalog.points.map<[string, string]>((item) => [item.id, item.name])
    if (mistakes) options.unshift(['', t('all')])
    p.options(
      'points',
      options,
      '',
      () => {
        delete form.choice
        delete form.count
        return p.draw()
      },
      !mistakes,
    )
  }
  if (mistakes) {
    p.head('review')
    const due = await api.ListDueReviews({
      student_id,
      subject_id: form.subject || undefined,
      date: '',
    })
    for (const item of due.items ?? [])
      p.line(
        item.stem,
        stamp(item.next_due_at),
        t('start'),
        () => start(p, { review_plan_id: item.plan_id }),
        'book',
      )
    if (!due.items?.length) p.empty()
    p.head('mistakes')
    p.options('cause', [
      ['', t('all')],
      ...['1', '2', '3', '4', '5'].map<[string, string]>((k) => [k, t('cause' + k)]),
    ])
    p.options('status', [
      ['', t('all')],
      ['1', t('mistake1')],
      ['2', t('mistake2')],
    ])
    const result = await api.PageMistakes({
      student_id,
      subject_id: form.subject || undefined,
      point_id: form.points || undefined,
      cause: p.number('cause'),
      status: p.number('status'),
      page_num: p.pageNo,
      page_size: 20,
    })
    for (const item of result.items ?? [])
      p.line(
        item.stem,
        join(stamp(item.opened_at), item.cause && t('cause' + item.cause)),
        t('mistake' + item.status),
        () => p.go('mistake', { id: item.id }),
        'file',
      )
    if (!result.items?.length) p.empty()
    p.pager(result.total)
    return
  }
  if (!form.subject || !form.grade) return
  const point_ids = p.values('points')
  const choices = await api.ListPracticeChoices({
    grade_id: form.grade,
    subject_id: form.subject,
    point_ids,
  })
  if (!choices.items?.length) return p.empty('shortage')
  p.head('difficulty')
  p.options(
    'choice',
    choices.items.map((c, i) => [
      String(i + 1),
      join(
        c.name,
        c.kind && t('question' + c.kind),
        c.difficulty && t('difficulty' + c.difficulty),
        c.count,
      ),
    ]),
    '1',
    () => {
      delete form.count
      return p.draw()
    },
  )
  const choice = choices.items[Number(form.choice || 1) - 1]
  if (!choice) return
  p.field('count', String(Math.min(choice.count, 5)), 'number')
  if (!p.mode) {
    p.options(
      'repeat',
      [
        ['1', t('repeat1')],
        ['2', t('repeat2')],
      ],
      '1',
    )
    const today = familyDate(p.family?.timezone) || localDate()
    p.field('startDate', today, 'date')
    if (form.repeat === '2') p.field('endDate', today, 'date')
    p.field('due', '19:00', 'time')
  }
  p.actions(
    p.submit(
      p.mode ? 'start' : 'save',
      async () => {
        const item_count = Number(p.required('count'))
        if (!Number.isInteger(item_count) || item_count < 1 || item_count > choice.count)
          throw new Error(join(t('available'), choice.count))
        const result = await api.CreatePracticePlan({
          student_id,
          subject_id: form.subject,
          point_ids,
          item_count,
          recurrence: p.mode ? 1 : Number(form.repeat),
          end_date: form.repeat === '2' ? form.endDate : '',
          due_time: p.mode ? '23:59' : form.due,
          start_date: p.mode ? localDate() : form.startDate,
          source: p.mode ? 2 : query.point ? 3 : 1,
          kind: choice.kind || undefined,
          difficulty: choice.difficulty || undefined,
          rule_id: choice.rule_id || undefined,
          request_id: p.key(),
        })
        if (p.mode && result.session_id) return start(p, { practice_session_id: result.session_id })
        p.host.alert(t('saved'))
        return p.go(p.mode ? 'task' : 'practice')
      },
      'primary',
    ),
  )
}

/** 在线练习仅补评主观题，纸质练习由成人单独请求核对页。 */
async function assessPractice(p: Page, id: string) {
  const { api, form, t } = p
  const result = await api.GetPracticeSession({ id })
  const session = result.session
  if (!session) return p.empty()
  const online = session.status === 4
  if (p.mode && !online) return p.empty('changed')
  p.line(
    p.mode?.display_name || p.child?.display_name || '',
    stamp(session.due_at),
    t('session' + session.status),
  )
  if (!p.mode && !online)
    p.actions(
      p.button('print', async () => {
        const paper = await api.PrintPractice({ id, answer_sheet: false })
        p.host.print(
          (paper.items ?? [])
            .map(
              (q) =>
                join(q.seq, q.material, q.stem) +
                '\n' +
                (q.options ?? []).map((o) => join(o.id, o.content)).join('\n'),
            )
            .join('\n\n'),
        )
      }),
      p.button('checkPaper', () => p.toggle('check')),
    )
  const answers =
    !online && form.check
      ? ((await api.PrintPractice({ id, answer_sheet: true })).answers ?? [])
      : []
  const marks: NonNullable<Result<'GetPracticeSession'>['items']> = []
  for (const item of result.items ?? []) {
    p.line(join(item.seq, item.stem), item.options?.map((o) => join(o.id, o.content)).join('\n'))
    const saved = result.results?.find((row) => row.seq === item.seq)
    if (saved)
      p.note(
        join(
          t('verdict' + saved.verdict),
          points(saved.score),
          saved.question?.response?.join(' / '),
          saved.feedback,
        ),
      )
    const answer = online ? saved : answers.find((a) => a.seq === item.seq)
    if (!answer) continue
    p.note(join(answer.answer_key?.join(' / '), answer.explanation))
    if (session.status === 3 || (online && saved?.verdict !== 4)) continue
    marks.push(item)
    markOptions(p, item)
  }
  if (session.status === 3 || (!online && !form.check)) return
  if (!p.mode)
    p.options(
      'self',
      [
        ['0', t('guardian')],
        ['1', t('self')],
      ],
      '0',
    )
  if (!online) p.field('score', '', 'digit')
  p.actions(
    p.submit(
      'save',
      async () => {
        const items = marks.filter((q) => online || form['mark' + q.seq]).map((q) => readMark(p, q))
        const saved = await api.RecordPracticeResult({
          id,
          revision: session.revision,
          self_assessed: !!p.mode || form.self === '1',
          total_score: online ? undefined : p.score('score'),
          items,
          request_id: p.key('mark' + id),
        })
        p.host.alert(t('saved'))
        if (p.mode) {
          p.feedback = (await api.GetAttemptFeedback({ id: saved.attempt_id })).feedback
          return p.go('explain')
        }
        await p.draw()
      },
      'primary',
    ),
  )
}

/** 纸质练习、主观练习和错题复习共用逐题评价选项。 */
function markOptions(p: Page, item: Result<'StartAttempt'>['items'][number]) {
  const { t } = p
  const key = 'mark' + item.seq
  p.options(
    key,
    ['1', '2', '3'].map((k) => [k, t('verdict' + k)]),
  )
  if (p.form[key] === '3') {
    p.note(join(t('maxScore'), points(item.max_score)))
    p.field('partial' + item.seq, '', 'digit', 'score')
  }
}

/** 仅部分正确允许手工填写严格介于零与满分之间的得分。 */
function readMark(p: Page, q: Result<'StartAttempt'>['items'][number]) {
  const { t } = p
  const verdict = Number(p.required('mark' + q.seq))
  const score = verdict === 3 ? p.score('partial' + q.seq) : undefined
  if (verdict === 3 && (score === undefined || score <= 0 || score >= q.max_score))
    throw new Error(join(t('partialRange'), points(q.max_score)))
  return { seq: q.seq, verdict, score, response: [] }
}

/** 补评已提交的单道主观错题，重新进入时重验原题权限和答卷状态。 */
async function assessReview(p: Page, id: string) {
  const { feedback } = await p.api.GetAttemptFeedback({ id })
  const result = feedback?.items?.[0]
  const question = result?.question
  if (feedback?.status !== 2 || result?.verdict !== 4 || !question) return p.empty('changed')
  p.line(question.stem, join(question.material, question.response?.join(' / ')))
  p.note(join(result.answer_key?.join(' / '), result.feedback, result.explanation))
  markOptions(p, question)
  p.actions(
    p.submit(
      'save',
      async () => {
        const mark = readMark(p, question)
        const saved = await p.api.SubmitAttempt({
          id,
          revision: feedback.revision,
          review_verdict: mark.verdict,
          review_score: mark.score,
          request_id: p.key('review' + id),
        })
        p.feedback = saved.feedback
        return p.go('explain')
      },
      'primary',
    ),
  )
}
