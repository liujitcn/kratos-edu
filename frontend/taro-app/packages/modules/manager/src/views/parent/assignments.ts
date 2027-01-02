import { points, stamp, type Result } from './contracts'
import { join, type Page } from './page'
import { scan } from './family'

/** 作业和考试按当前孩子分别读写。 */
export async function assignments(p: Page) {
  const { api, form, query, student: student_id, child, t } = p
  if (!child && !p.mode) return
  const id = query.id
  if (p.page === 'feedback') {
    const info = await api.GetAttemptFeedback({ id })
    return showFeedback(p, info.feedback)
  }
  if (p.page === 'exam') {
    const result = await api.GetExamFeedback({ id })
    if (!result.exam) return p.empty()
    const item = result.exam
    p.line(
      item.title,
      join(stamp(item.starts_at), stamp(item.ends_at)),
      t('candidate' + item.status),
      undefined,
      'file',
    )
    p.note(join(t('examMode' + item.mode), stamp(item.submitted_at), result.suggestion))
    return showFeedback(p, result.feedback)
  }
  if (p.page === 'detail' || p.page === 'photo') {
    const detail = await api.GetChildHomework({ id })
    const item = detail.homework
    if (!item) return p.empty()
    p.line(
      item.title,
      join(
        p.mode?.display_name ?? child?.display_name,
        stamp(item.due_at),
        t('round'),
        item.round_no,
      ),
      t('receipt' + item.status),
      undefined,
      'file',
    )
    p.note(
      join(
        item.instructions,
        t(item.allow_late ? 'allowLate' : 'noLate'),
        item.returned_reason,
        item.correction_seqs?.length
          ? t('correctItems') + ' ' + item.correction_seqs.join(', ')
          : '',
      ),
    )
    if (p.page === 'photo') {
      const revision = [item.id, item.round_no, item.revision].join('/')
      if (p.photos.length && form.photoRevision !== revision) {
        p.photos = []
        p.host.alert(t('changed'))
      }
      form.photoRevision = revision
      if (item.can_submit) return homeworkPhotos(p, item)
      p.photos = []
    }
    if (!p.mode && item.can_submit)
      p.actions(
        p.button('photo', () => p.go('photo', { id }), 'primary', 'camera'),
        p.button('handoff', () => p.handoff({ homework_recipient_id: id })),
      )
    if (detail.items?.length) p.head('questions')
    for (const question of detail.items ?? [])
      p.line(
        join(question.seq, question.stem),
        join(question.material, question.options?.map((o) => join(o.id, o.content)).join('\n')),
      )
    if (detail.feedback) showFeedback(p, detail.feedback)
    for (const [index, attempt] of (detail.attempt_ids ?? []).entries())
      p.line(join(t('round'), detail.attempt_ids.length - index), t('feedback'), '›', () =>
        p.go('feedback', { id: attempt }),
      )
    return
  }
  const rooms = child?.classrooms ?? []
  if (!rooms.length && !p.mode) p.actions(p.button('scanClass', () => scan(p), 'primary', 'scan'))
  else if (rooms.length)
    p.options(
      'classroom',
      [['', t('all')], ...rooms.map<[string, string]>((r) => [r.classroom_id, r.classroom_name])],
      '',
      () => {
        form.offset = '1'
        return p.draw()
      },
    )
  p.field('date', '', 'date')
  p.actions(
    p.button('search', () => {
      form.offset = '1'
      return p.draw()
    }),
    p.button('clear', () => {
      p.form = {}
      return p.draw()
    }),
  )
  const filters = {
    student_id,
    date: form.date || undefined,
    classroom_id: form.classroom || undefined,
    page_num: p.pageNo,
    page_size: 20,
  }
  if (p.page === 'exams') {
    const exams = await api.PageChildExams(filters)
    for (const item of exams.items ?? [])
      p.line(
        item.title,
        join(
          t('examMode' + item.mode),
          stamp(item.starts_at),
          stamp(item.ends_at),
          item.total_score !== undefined && join(t('score'), points(item.total_score)),
        ),
        t('candidate' + item.status),
        () => p.go('exam', { id: item.id }),
        'file',
      )
    if (!exams.items?.length) p.empty()
    return p.pager(exams.total)
  }
  p.options(
    'status',
    [
      ['', t('all')],
      ...['3', '1', '4', '5', '2', '6'].map<[string, string]>((i) => [i, t('receipt' + i)]),
    ],
    '',
    () => {
      form.offset = '1'
      return p.draw()
    },
  )
  p.head('homework')
  const list = await api.PageChildHomework({
    ...filters,
    status: p.number('status'),
  })
  for (const item of list.items ?? [])
    p.line(
      item.title,
      join(
        rooms.find((r) => r.classroom_id === item.classroom_id)?.classroom_name,
        stamp(item.due_at),
        item.overdue && t('late'),
      ),
      t('receipt' + item.status),
      () => p.go('detail', { id: item.id }),
      'file',
    )
  if (!list.items?.length) p.empty()
  p.pager(list.total)
  p.actions(p.link('exams', 'file'))
}

/** 照片顺序和已上传引用只在本次作业页面中保留。 */
function homeworkPhotos(p: Page, item: NonNullable<Result<'GetChildHomework'>['homework']>) {
  const { t, host, photos, api } = p
  p.head('photo', photos.length + ' / 15')
  p.note(t('photoHint'))
  if (photos.length < 15)
    p.actions(
      p.button(
        'addPhoto',
        async () => {
          const paths = await host.choose(Math.min(9, 15 - photos.length))
          photos.push(...paths.map((src) => ({ src })))
          await p.draw()
        },
        '',
        'camera',
      ),
    )
  for (const [index, photo] of photos.entries()) {
    p.blocks.push({
      kind: 'image',
      text: photo.src,
      run: () =>
        host.preview(
          photos.map((file) => file.src),
          index,
        ),
    })
    p.note(join(index + 1, t(photo.url ? 'uploaded' : 'local')))
    const move = (delta: number) => {
      photos.splice(index, 1)
      if (delta !== 0) photos.splice(index + delta, 0, photo)
      return p.draw()
    }
    p.actions(
      index > 0 && p.button('up', () => move(-1)),
      index < photos.length - 1 && p.button('down', () => move(1)),
      p.button('delete', () => move(0), 'danger'),
    )
  }
  if (!photos.length) return
  p.actions(
    p.submit(
      'submit',
      async () => {
        if (
          !(await host.prompt(
            join(p.child?.display_name, item.title, photos.length, t('submitConfirm')),
          ))
        )
          return
        const current = (await api.GetChildHomework({ id: item.id })).homework
        if (
          !current?.can_submit ||
          current.revision !== item.revision ||
          current.round_no !== item.round_no
        ) {
          p.photos = []
          host.alert(t('changed'))
          return p.draw()
        }
        const file_urls: string[] = []
        for (const photo of photos) {
          if (!p.visible) return
          photo.url ||= await host.upload(photo.src, 'edu-homework-' + item.id)
          if (!photo.url) throw new Error(t('failed'))
          file_urls.push(photo.url)
        }
        if (!p.visible) return
        try {
          await api.SubmitHomeworkPhotos({
            id: item.id,
            revision: item.revision,
            round_no: item.round_no,
            file_urls,
            request_id: p.key('photos' + item.round_no + '-' + item.revision),
          })
        } catch (error) {
          if ((error as { statusCode?: number }).statusCode !== 409) throw error
          p.photos = []
          host.alert(t('changed'))
          return p.draw()
        }
        p.photos = []
        host.alert(t('submitted'))
        await p.draw()
      },
      'primary',
    ),
  )
}

/** 分开处理成绩和讲评可见性，未开放时不构造答案或 AI 请求。 */
export function showFeedback(p: Page, feedback: Result<'SubmitAttempt'>['feedback']) {
  const { t } = p
  if (!feedback) return p.empty('notReleased')
  p.line(
    t('feedback'),
    join(stamp(feedback.submitted_at), feedback.comment),
    feedback.score_visible && feedback.total_score !== undefined
      ? points(feedback.total_score)
      : t('attempt' + feedback.status),
  )
  if (!feedback.feedback_visible) return p.note(t('notReleased'))
  for (const item of feedback.items ?? []) {
    p.line(
      join(item.seq, item.question?.stem),
      join(
        item.question?.response?.join(' / '),
        feedback.score_visible && points(item.score),
        item.feedback,
      ),
      t('verdict' + item.verdict),
    )
    p.note(
      join(
        item.answer_key?.length ? t('answer') + ' ' + item.answer_key.join(' / ') : '',
        item.explanation,
      ),
    )
    if (p.mode && !p.attempt?.exam) {
      const key = 'explain' + item.seq
      if (p.form[key]) p.note(p.form[key])
      else
        p.actions(
          p.button('ask', async () => {
            const result = await p.api.ExplainItem({
              id: feedback.attempt_id,
              seq: item.seq,
            })
            p.form[key] = result.explanation || t('notReleased')
            await p.draw()
          }),
        )
    }
  }
}
