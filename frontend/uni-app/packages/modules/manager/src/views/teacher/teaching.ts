import { points, stamp, type Result } from './contracts'
import { join, type Page } from './page'

/** 收取、批改、成绩公开和学校设备交接。 */
export async function teaching(p: Page) {
  const { t, query, form, api, room } = p
  if (!room?.subject_ids?.includes(p.subject)) return p.empty('noSubject')
  const args = {
    classroom_id: room.id,
    subject_id: p.subject,
    page_num: p.pageNo,
    page_size: 20,
  }
  const id = query.id
  if (p.page === 'grade' || p.page === 'correct') return grading(p, id)
  if (p.page === 'grading') {
    p.options(
      'status',
      [
        ['2', t('attempt2')],
        ['3', t('attempt3')],
      ],
      '2',
      () => {
        form.offset = '1'
        return p.draw()
      },
    )
    const list = await api.PageGradingQueue({
      ...args,
      status: p.number('status'),
      name: '',
      homework_id: query.homework || undefined,
      session_id: query.examId || undefined,
    })
    for (const item of list.items ?? [])
      p.line(
        join(item.name, item.title),
        join(stamp(item.submitted_at), t('round'), item.round_no),
        t('attempt' + item.status),
        () => p.go(item.purpose === 3 ? 'correct' : 'grade', { id: item.id }),
        'edit',
      )
    if (!list.items?.length) p.empty()
    return p.pager(list.total)
  }
  if (p.page === 'collect' || p.page === 'school') {
    p.options(
      'type',
      [
        ['1', t('homework')],
        ['2', t('exams')],
      ],
      '1',
      () => {
        form.offset = '1'
        return p.draw()
      },
    )
    if (p.page === 'collect') p.actions(p.link('grading', 'edit'), p.link('school', 'home'))
    const school = p.page === 'school' ? '1' : ''
    if (form.type === '2') {
      const list = await api.PageExams({
        ...args,
        mode: school ? 2 : undefined,
      })
      for (const item of list.items ?? []) {
        if (item.status === 1) continue
        p.line(
          item.title,
          join(stamp(item.starts_at), stamp(item.ends_at), t('examMode' + item.mode)),
          String(item.candidate_count ?? 0),
          () => p.go('recipients', { id: item.id, exam: '1', school }),
          'file',
        )
      }
      if (!list.items?.some((item) => item.status !== 1)) p.empty()
      p.pager(list.total)
    } else {
      const list = await api.PageHomework({ ...args, status: 2 })
      for (const item of list.items ?? []) {
        p.line(
          item.title,
          join(
            stamp(item.due_at),
            t('attempt3'),
            item.graded_count ?? 0,
            t('correction'),
            item.correction_count ?? 0,
          ),
          [item.submitted_count ?? 0, item.recipient_count ?? 0].join(' / '),
          () =>
            p.go('recipients', {
              id: item.id,
              school,
              filter: query.filter || '',
            }),
          'file',
        )
      }
      if (!list.items?.length) p.empty()
      p.pager(list.total)
    }
    return
  }
  const exam = !!query.exam
  const task = exam ? (await api.GetExam({ id })).exam : (await api.GetHomework({ id })).homework
  if (!task || task.classroom_id !== room.id || task.subject_id !== p.subject)
    return p.empty('changed')
  p.line(task.title, join(room.name, p.subjects.find((s) => s.id === task.subject_id)?.name))
  if (p.page === 'release') {
    p.options(
      'flags',
      [
        ['1', t('score')],
        ['2', t('feedback')],
        ['4', t('guardian')],
      ],
      task.release_flags?.join(','),
      undefined,
      true,
    )
    p.actions(
      p.submit(
        'save',
        async () => {
          if (!(await p.host.prompt(t('releaseHint')))) return
          const request = {
            id,
            revision: task.revision,
            release_flags: p.values('flags').map(Number),
            request_id: p.key(),
          }
          if (exam) await api.ReleaseExam(request)
          else await api.ReleaseHomework(request)
          p.host.alert(t('saved'))
          p.home()
        },
        'primary',
      ),
    )
    return
  }
  if (!query.school)
    p.actions(
      p.link('grading', 'edit', exam ? { examId: id } : { homework: id }),
      p.link('release', 'check', { id, exam: exam ? '1' : '' }),
    )
  p.field('search')
  p.actions(
    p.button('search', () => {
      form.offset = '1'
      return p.draw()
    }),
  )
  const filter = { id, page_num: p.pageNo, page_size: 20, name: form.search }
  if (exam) {
    const list = await api.PageCandidates(filter)
    for (const item of list.items ?? []) {
      p.line(
        item.name,
        join(
          item.student_no,
          item.total_score !== undefined && join(t('score'), points(item.total_score)),
        ),
        t('candidate' + item.status),
        undefined,
        'child',
      )
      if ('mode' in task && task.mode === 2 && item.can_handoff)
        p.actions(
          p.button(
            'handoff',
            () =>
              p.handoff(
                { exam_candidate_id: item.id },
                item.roster_id,
                join(item.name, task.title),
              ),
            'primary',
          ),
        )
      if ('mode' in task && task.mode === 1 && !query.school) paper(p, item, true)
      if (item.grading_attempt_id && !query.school)
        p.actions(
          p.link('grade', 'edit', {
            id: item.grading_attempt_id,
          }),
        )
    }
    if (!list.items?.length) p.empty()
    return p.pager(list.total)
  }
  p.options(
    'filter',
    [
      ['', t('all')],
      ['3', t('missing')],
      ['4', t('receipt4')],
      ['5', t('receipt5')],
      ['1', t('receipt1')],
      ['2', t('receipt2')],
    ],
    ['2', '3', '4', '5'].includes(query.filter) ? query.filter : '',
    () => {
      form.offset = '1'
      return p.draw()
    },
  )
  const list = await api.PageRecipients({
    ...filter,
    status: p.number('filter'),
  })
  const pending = (list.items ?? []).filter((r) => [3, 4, 5].includes(r.status))
  if (pending.length && !query.school) {
    const offline = pending.filter((item) => !item.linked).map((item) => item.name)
    if (offline.length) p.note(join(t('offline'), offline.join(' / ')))
    p.actions(
      p.button('remind', async () => {
        const recipient_ids = pending.map((item) => item.id)
        if (!(await p.host.prompt(join(t('remind'), recipient_ids.length)))) return
        const result = await api.RemindRecipients({
          id,
          recipient_ids,
          request_id: p.key('remind' + recipient_ids.join(',')),
        })
        p.host.alert(
          join(t('notified'), result.notify_count ?? 0, t('offline'), result.offline_count ?? 0),
        )
      }),
    )
  }
  for (const item of list.items ?? []) {
    p.line(
      item.name,
      join(
        item.student_no,
        !item.linked && t('offline'),
        item.total_score !== undefined && join(t('score'), points(item.total_score)),
      ),
      t('receipt' + item.status),
      undefined,
      'child',
    )
    if (pending.includes(item)) {
      if (query.school)
        p.actions(
          p.button(
            'handoff',
            () =>
              p.handoff(
                { homework_recipient_id: item.id },
                item.roster_id,
                join(item.name, task.title),
              ),
            'primary',
          ),
        )
      else paper(p, item, false)
    }
    if (item.attempt_id && item.attempt_id !== '0' && !query.school)
      p.actions(
        p.link(item.status === 2 ? 'correct' : 'grade', 'edit', {
          id: item.attempt_id,
        }),
      )
  }
  if (!list.items?.length) p.empty()
  p.pager(list.total)
}

/** 纸质收取与缺交分开登记，缺交不自动填零分。 */
function paper(
  p: Page,
  item: Result<'PageRecipients'>['items'][number] | Result<'PageCandidates'>['items'][number],
  exam: boolean,
) {
  const { form, t } = p
  const key = 'paper' + item.id
  p.actions(p.button('paper', () => p.toggle(key)))
  if (!form[key]) return
  p.field('total' + key, '', 'digit', 'score')
  p.field('wrong' + key, '', 'text', 'wrong')
  p.field('comment' + key, '', 'text', 'comment')
  const record = async (receipt: number) => {
    if (!(await p.host.prompt(join(item.name, t(receipt === 1 ? 'missing' : 'received'))))) return
    const item_results =
      receipt === 2
        ? sequences(form['wrong' + key]).map((seq) => ({
            seq,
            verdict: 2,
            feedback: '',
          }))
        : []
    const request_id = p.key(key + '-' + receipt + '-' + item.revision)
    const result = await p.api.RecordPaperBatch({
      items: [
        {
          task: exam ? { exam_candidate_id: item.id } : { homework_recipient_id: item.id },
          round_no: 'round_no' in item ? item.round_no : (item.used_attempts ?? 0) + 1,
          revision: item.revision,
          receipt,
          total_score: receipt === 2 ? p.score('total' + key) : undefined,
          item_results,
          comment: form['comment' + key],
          request_id,
        },
      ],
    })
    const saved = result.items?.[0]
    if (!saved?.success) throw new Error(saved?.reason || t('changed'))
    form[key] = ''
    p.host.alert(t('saved'))
    await p.draw()
  }
  p.actions(
    p.submit('missing', () => record(1)),
    p.submit('received', () => record(2), 'primary'),
  )
}

/** 批改仅使用当前服务端评分版本，建议评语与实际成绩独立。 */
async function grading(p: Page, id: string) {
  const { api, form, t } = p
  const sheet = await api.GetGradingSheet({ id })
  const item = sheet.attempt
  if (!item || item.classroom_id !== p.room?.id || item.subject_id !== p.subject)
    return p.empty('changed')
  const version = String(item.grading_version ?? 0)
  if (form.version && form.version !== version) {
    p.form = {}
    p.host.alert(t('changed'))
    return p.draw()
  }
  form.version = version
  p.line(
    item.name,
    join(item.title, t('round'), item.round_no, stamp(item.submitted_at)),
    t('attempt' + item.status),
  )
  for (const [index, photo] of (sheet.attachments ?? []).entries()) {
    p.blocks.push({
      kind: 'image',
      text: photo.url,
      run: async () => {
        const fresh = await api.GetGradingSheet({ id })
        if (!p.visible) return
        if (fresh.attachments?.[index]?.file_id !== photo.file_id) return p.draw()
        p.host.preview(
          fresh.attachments.map((image) => image.url),
          index,
        )
      },
    })
  }
  for (const history of sheet.history ?? [])
    p.note(
      join(
        history.version_no,
        stamp(history.graded_at),
        points(history.total_score),
        history.comment,
        history.change_reason,
      ),
    )
  const correction = p.page === 'correct' && item.status !== 3
  for (const entry of sheet.items ?? []) {
    const q = entry.question
    if (!q) continue
    const seq = q.seq
    p.line(
      join(seq, q.stem),
      join(
        q.material,
        q.options?.map((option) => join(option.id, option.content)).join('\n'),
        entry.response?.join(' / '),
      ),
      join(t('max'), points(q.max_score)),
    )
    p.note(join(q.answer_key?.join(' / '), q.rubric, q.explanation))
    if (correction) continue
    p.options(
      'verdict' + seq,
      ['1', '2', '3'].map((k) => [k, t('verdict' + k)]),
      entry.result?.verdict ? String(entry.result.verdict) : '',
    )
    p.field('score' + seq, points(entry.result?.score), 'digit', 'score')
    p.field('feedback' + seq, entry.result?.feedback, 'text', 'feedback')
  }
  if (correction) {
    p.field('comment', '', 'textarea')
    // 复核通过和拒绝均要求填写反馈，在确认前保留输入并提示。
    const check = async (approve: boolean) => {
      const feedback = p.required('comment')
      if (Array.from(feedback).length > 255) throw new Error(t('invalid') + ' · ' + t('comment'))
      if (!(await p.host.prompt(t(approve ? 'approve' : 'reject')))) return
      await api.CheckCorrection({
        id: item.source_id,
        revision: item.source_revision,
        round_no: item.round_no,
        approve,
        feedback,
        request_id: p.key(),
      })
      p.home()
    }
    p.actions(
      p.submit('reject', () => check(false), 'danger'),
      p.submit('approve', () => check(true), 'primary'),
    )
    return
  }
  p.field('score', points(item.total_score), 'digit')
  p.actions(
    p.button('suggest', async () => {
      const result = await api.SuggestGrading({ id })
      form.suggestion = result.comment
      form.review = result.review_seqs?.join(', ') || ''
      await p.draw()
    }),
  )
  if (form.suggestion) {
    p.note(join(form.suggestion, form.review && t('verify') + ' ' + form.review))
    p.actions(
      p.button('adopt', () => {
        form.comment = form.suggestion
      }),
    )
  }
  p.field('comment', '', 'textarea')
  if (item.status === 3) p.field('reason')
  p.actions(
    p.submit(
      item.status === 3 ? 'regrade' : 'grade',
      async () => {
        const item_results = (sheet.items ?? []).flatMap((entry) => {
          const seq = entry.question?.seq
          if (!seq || !form['verdict' + seq]) return []
          return [
            {
              seq,
              verdict: Number(form['verdict' + seq]),
              score: p.score('score' + seq),
              feedback: form['feedback' + seq],
            },
          ]
        })
        const request = {
          id,
          expected_grading_version: Number(version),
          total_score: p.score('score'),
          item_results,
          comment: form.comment,
          request_id: p.key('grade' + version),
        }
        if (!(await p.host.prompt(join(item.name, t('gradeConfirm'))))) return
        try {
          if (item.status === 3)
            await api.RegradeAttempt({
              ...request,
              change_reason: p.required('reason'),
            })
          else await api.GradeAttempt(request)
        } catch (error) {
          if ((error as { statusCode?: number }).statusCode !== 409) throw error
          p.form = {}
          p.host.alert(t('changed'))
          return p.draw()
        }
        p.host.alert(t('saved'))
        p.form = {}
        await p.draw()
      },
      'primary',
    ),
  )
  if (item.source_kind !== 2) return
  p.head('return')
  p.field('returnReason')
  p.field('wrong')
  const sendBack = async (correction: boolean) => {
    const reason = p.required('returnReason')
    const correction_seqs = correction ? sequences(p.required('wrong')) : []
    if (!(await p.host.prompt(join(item.name, t(correction ? 'correction' : 'resubmit'))))) return
    await api.ReturnHomework({
      id: item.source_id,
      revision: item.source_revision,
      correction,
      reason,
      correction_seqs,
      request_id: p.key('return'),
    })
    p.home()
  }
  p.actions(
    p.submit('resubmit', () => sendBack(false)),
    p.submit('correction', () => sendBack(true)),
  )
}

/** 支持键盘中英文逗号和空白分隔题号，服务端继续校验范围。 */
function sequences(text: string) {
  return [
    ...new Set(
      text
        .split(/[,，\s]+/)
        .filter(Boolean)
        .map(Number),
    ),
  ]
}
