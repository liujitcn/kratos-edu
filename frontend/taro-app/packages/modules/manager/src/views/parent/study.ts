import { stamp, type Result, type Task } from './contracts'
import { join, type Page } from './page'
import { assignments, showFeedback } from './assignments'
import { practicePage } from './practice'

/** 仅在受限页面内存保留的答卷和标记。 */
export interface Attempt {
  data: Result<'StartAttempt'>
  index: number
  marked: Set<number>
  exam: boolean
  deadline: number
  expired: boolean
  submit: () => Promise<void>
}

/** 以服务器给出的剩余秒数为准，客户端时钟偏移不影响时限。 */
export function deadline(server: string, due?: string, now = Date.now()) {
  if (!due) return 0
  const remaining = Date.parse(due) - Date.parse(server)
  return now + (Number.isFinite(remaining) ? Math.max(0, remaining) : 0)
}

/** 学生模式一次只操作本人当前任务，无成人返回栈。 */
export async function studyPage(p: Page) {
  const { mode, api, t, form } = p
  if (!mode) return p.lock()
  const leave = p.submit(
    'finish',
    async () => {
      if (!(await p.host.prompt(t('endConfirm')))) return
      try {
        await api.EndStudyMode({})
      } finally {
        p.lock()
      }
    },
    'danger',
  )
  if (p.page === 'task') {
    p.line(mode.display_name, t('studentHint'), stamp(mode.expires_at), undefined, 'child')
    const list = await api.GetToday({
      student_id: p.student,
      date: '',
    })
    const items = (list.items ?? []).sort((a, b) => (a.due_at ?? '').localeCompare(b.due_at ?? ''))
    if (
      p.requested &&
      !items.some(
        (item) =>
          item.task &&
          Object.entries(item.task).some(([key, value]) =>
            Object.entries(p.requested!).some(([k, v]) => k === key && v === value),
          ),
      )
    ) {
      const target = p.requested
      p.actions(p.submit('start', () => start(p, target), 'primary'))
    }
    for (const item of items) {
      const task = item.task
      const open = () => {
        if (!task) return
        if ('exam_candidate_id' in task) return p.go('exam', { id: task.exam_candidate_id })
        if ('homework_recipient_id' in task && item.completed)
          return p.go('detail', { id: task.homework_recipient_id })
        if ('practice_session_id' in task && item.status === 4)
          return p.go('explain', { practice: task.practice_session_id })
        if (!item.completed) return start(p, task)
      }
      const pending =
        task && 'practice_session_id' in task && item.status === 4
          ? task.practice_session_id
          : undefined
      p.line(
        item.title,
        join(t('kind' + item.kind), stamp(item.due_at)),
        t(pending ? 'session4' : item.completed ? 'done' : item.kind === 3 ? 'school' : 'start'),
        task && (!item.completed || item.kind === 2 || item.kind === 3) ? open : undefined,
        'file',
      )
    }
    if (!items.length) p.empty()
    p.actions(p.link('homework', 'file'), p.link('exams', 'file'))
    p.actions(p.link('plan', 'edit'), p.link('mistakes', 'book'))
    p.actions(leave)
    return
  }
  if (['homework', 'detail', 'feedback', 'exam', 'exams'].includes(p.page)) {
    p.actions(p.link('task'), leave)
    return assignments(p)
  }
  if (p.page === 'explain') {
    if (p.query.practice || p.query.review) {
      p.actions(p.link('task'), leave)
      return practicePage(p)
    }
    showFeedback(p, p.feedback)
    p.actions(p.link('task'), leave)
    return
  }
  if (['plan', 'mistakes', 'mistake'].includes(p.page)) {
    p.actions(p.link('task'), leave)
    return practicePage(p)
  }
  const a = p.attempt
  if (!a) return p.go('task')
  if (a.deadline)
    p.blocks.push({
      kind: 'timer',
      text: t('remaining'),
      hint: String(a.deadline),
    })
  const items = a.data.items ?? []
  if (a.expired) {
    p.note(t('timeUp'))
    p.actions(p.submit('retry', a.submit, 'primary'), leave)
    return
  }
  if (p.page === 'check') {
    p.head(
      'check',
      join(t('remainingItems'), items.filter((item) => !item.response?.length).length),
    )
    for (const [index, item] of items.entries()) {
      p.line(
        join(item.seq, item.stem),
        item.response?.join(' / '),
        t(a.marked.has(item.seq) ? 'marked' : item.response?.length ? 'answered' : 'unanswered'),
        () => {
          a.index = index
          return p.go('quiz')
        },
      )
    }
    p.actions(
      p.link('quiz'),
      p.submit(
        'submit',
        async () => {
          if (await p.host.prompt(t('submitConfirm'))) await a.submit()
        },
        'primary',
      ),
    )
    p.actions(leave)
    return
  }
  const item = items[a.index]
  if (!item) {
    p.empty()
    p.actions(leave)
    return
  }
  const key = 'q' + item.seq
  p.head('quiz', [a.index + 1, items.length].join(' / '))
  p.line(item.stem, item.material, t('question' + item.kind))
  const choices: [string, string][] =
    item.kind === 3
      ? [
          ['true', t('verdict1')],
          ['false', t('verdict2')],
        ]
      : (item.options ?? []).map((option) => [option.id, join(option.id, option.content)])
  if (choices.length) {
    p.options(
      key,
      choices,
      item.response?.join(','),
      () => {
        delete form['saved' + key]
        delete form['result' + key]
        return p.draw()
      },
      item.kind === 2,
    )
  } else {
    p.field(key, item.response?.[0], item.kind === 4 ? 'text' : 'textarea', 'response')
    if (item.kind === 4) p.note(t('blanks'))
  }
  const save = async (region: number) => {
    const response = choices.length ? p.values(key) : form[key] ? [form[key]] : []
    if (a.deadline && Date.now() >= a.deadline) {
      a.expired = true
      await p.draw()
      return a.submit()
    }
    const saved = await api.SaveResponse({
      id: a.data.attempt_id,
      seq: item.seq,
      response,
      revision: a.data.revision,
    })
    a.data.revision = saved.revision
    item.response = response
    if (!a.exam && saved.result && region === 0)
      form['result' + key] = join(t('verdict' + saved.result.verdict), saved.result.explanation)
    if (region === 2) return p.go('check')
    a.index += region
    form['saved' + key] = '1'
    await p.draw()
  }
  if (!a.exam && form['result' + key]) p.note(form['result' + key])
  if (form['saved' + key]) p.note(t('saved'))
  p.actions(
    p.button(a.marked.has(item.seq) ? 'unmark' : 'mark', () => {
      if (a.marked.has(item.seq)) a.marked.delete(item.seq)
      else a.marked.add(item.seq)
      return p.draw()
    }),
    p.submit('save', () => save(0)),
  )
  p.actions(
    a.index > 0 && p.submit('prev', () => save(-1)),
    a.index + 1 < items.length && p.submit('next', () => save(1), 'primary'),
    p.submit('check', () => save(2), 'primary'),
  )
  p.actions(leave)
}

/** 开始或恢复最后一次服务器确认的进度。 */
export async function start(p: Page, task: Task) {
  if (!p.mode) return p.handoff(task)
  const data = await p.api.StartAttempt({
    task,
    request_id: p.key('start' + JSON.stringify(task)),
  })
  if (data.pending_review) {
    p.requested = undefined
    return p.go('explain', { review: data.attempt_id })
  }
  const exam = 'exam_candidate_id' in task
  p.attempt = {
    data,
    index: Math.max(
      0,
      (data.items ?? []).findIndex((item) => !item.response?.length),
    ),
    marked: new Set(),
    exam,
    deadline: deadline(data.server_time, data.deadline_at),
    expired: false,
    submit: async () => {
      const result = await p.api.SubmitAttempt({
        id: data.attempt_id,
        revision: data.revision,
        request_id: p.key('submit' + data.attempt_id),
      })
      p.feedback = result.feedback
      p.attempt = undefined
      p.requested = undefined
      if ('review_plan_id' in task && result.feedback?.status === 2)
        return p.go('explain', { review: data.attempt_id })
      if ('practice_session_id' in task && result.feedback?.status === 2)
        return p.go('explain', { practice: task.practice_session_id })
      if (exam) {
        try {
          await p.api.EndStudyMode({})
        } finally {
          p.lock()
        }
        return
      }
      await p.go('explain')
    },
  }
  await p.go('quiz')
}
