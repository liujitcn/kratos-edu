import { stamp, type Result } from './contracts'
import { dissolve, invite, myLinks, scan } from './classroom-actions'
import { join, type Page } from './page'
import { profileLinks } from './message'
import { submissionTrend, trendBlock } from './trend'

/** 班级管理按创建人、班主任、任课老师分别展示可用动作。 */
export async function classPage(p: Page) {
  const { api, form, room, t } = p
  if (p.page === 'links') return myLinks(p)
  if (p.page === 'me') {
    p.actions(
      p.link('classroom', 'class'),
      p.button('collaborate', () => scan(p), '', 'scan'),
      p.link('links', 'file'),
    )
    if (room) {
      p.actions(p.link('collect', 'edit'), p.link('analysis', 'chart'), p.link('school', 'home'))
      if (room.role === 1 || room.is_head_teacher)
        p.actions(p.link('roster'), p.link('queue'), p.link('invite'))
    }
    return profileLinks(p)
  }
  if (p.page === 'createClass') {
    const [catalog, { campuses }] = await Promise.all([
      api.GetStudyCatalog({ grade_id: form.grade || undefined }),
      api.PageClassroomInfo({
        keyword: '',
        page_num: 1,
        page_size: 1,
        include_campuses: true,
      }),
    ])
    const enabled = (campuses ?? []).filter((campus) => campus.enabled)
    p.field('className')
    p.head('campus')
    p.options(
      'campus',
      enabled.map((campus) => [campus.id, campus.name]),
      enabled.length === 1 ? enabled[0].id : '',
    )
    if (!enabled.length) p.empty('noCampus')
    p.head('gradeLevel')
    p.options(
      'grade',
      (catalog.grades ?? []).map((g) => [g.id, g.name]),
      '',
      () => {
        delete form.subjects
        return p.draw()
      },
    )
    p.head('subject')
    p.options(
      'subjects',
      (catalog.subjects ?? []).map((s) => [s.id, s.name]),
      '',
      undefined,
      true,
    )
    p.options(
      'head',
      [
        ['1', t('headMe')],
        ['0', t('noHead')],
      ],
      '0',
    )
    p.actions(
      p.submit(
        'createClass',
        async () => {
          if (!enabled.length) throw new Error(t('noCampus'))
          if (!form.campus || !p.values('subjects').length) throw new Error(t('selectFirst'))
          await api.CreateClassroomInfo({
            name: p.required('className'),
            grade_id: p.required('grade'),
            subject_ids: p.values('subjects'),
            is_head_teacher: form.head === '1',
            project_id: form.campus,
          })
          p.home()
        },
        'primary',
      ),
    )
    return
  }
  if (!room) {
    if (p.page === 'classroom')
      p.actions(
        p.link('createClass', 'add'),
        p.button('collaborate', () => scan(p), '', 'scan'),
        p.link('links', 'file'),
      )
    p.empty()
    return
  }
  const { id, name, grade_id, revision } = room
  const owner = room.role === 1
  const manage = owner || room.is_head_teacher
  if (p.page === 'desk') {
    const desk = await api.GetTeachingDesk({
      classroom_id: id,
      subject_id: p.subject || undefined,
    })
    const controls = [
      {
        ...p.button('missing', () => p.go('collect', { filter: '3' }), '', 'clock'),
        value: String(desk.missing_count ?? 0),
      },
      { ...p.link('grading', 'edit'), value: String(desk.grading_count ?? 0) },
      {
        ...p.button('correct', () => p.go('collect', { filter: '2' }), '', 'check'),
        value: String(desk.check_count ?? 0),
      },
    ]
    if (manage)
      controls.unshift({
        ...p.link('queue', 'class'),
        value: String(desk.pending_count ?? 0),
      })
    p.blocks.push({ kind: 'controls', text: '', tone: 'stats', controls })
    p.actions(
      manage && p.link('invite', 'qr'),
      manage && p.link('roster', 'class'),
      p.button('collectShort', () => p.go('collect'), '', 'file'),
      p.link('school', 'screen'),
    )
    p.line(
      t('analysis'),
      join(t('late'), desk.overdue_count ?? 0, t('receipt5'), desk.correction_count ?? 0),
      '›',
      () => p.go('analysis'),
      'chart',
    )
    const tasks = desk.tasks ?? []
    p.head('recent')
    for (const item of form.allTasks ? tasks : tasks.slice(0, 3)) {
      const exam = item.target_kind === 2
      const submitted = item.submitted_count ?? 0
      const total = item.assigned_count ?? 0
      const percent = total ? Math.round((submitted * 100) / total) : 0
      p.blocks.push({
        kind: 'meter',
        text: item.title,
        detail: join(stamp(item.due_at), submitted + ' / ' + total),
        hint: String(percent),
        badge: total ? percent + '%' : '—',
        run: () => p.go('recipients', { id: item.target_id, exam: exam ? '1' : '' }),
        action: p.link(
          'grading',
          'edit',
          exam ? { examId: item.target_id } : { homework: item.target_id },
        ),
      })
    }
    if (!tasks.length) p.empty()
    if (tasks.length > 3)
      p.actions(p.button(form.allTasks ? 'recent' : 'all', () => p.toggle('allTasks')))
    const until = new Date().toISOString().slice(0, 10)
    const { since, points } = submissionTrend(tasks, until)
    const trend = trendBlock(t('completion'), points, { since, until })
    if (trend) {
      p.head('completion')
      p.blocks.push(trend)
    }
    for (const error of desk.high_frequency ?? [])
      p.line(
        error.stem,
        t('frequent'),
        [error.incorrect_count ?? 0, error.sample_count ?? 0].join(' / '),
      )
    p.note(t('adminHint'))
    return
  }
  if (manage && p.page === 'invite')
    return invite(
      p,
      p.subjects.map((item) => [item.id, item.name]),
    )
  if (manage && p.page === 'queue') {
    form.purpose ??= owner && p.query.purpose === '2' ? '2' : '1'
    if (owner)
      p.options(
        'purpose',
        [
          ['1', t('guardian')],
          ['2', t('teacher')],
        ],
        '1',
      )
    const purpose = Number(form.purpose || 1)
    const result = await api.PageClassroomApplications({
      id,
      purpose,
      status: 1,
      page_num: p.pageNo,
      page_size: 20,
    })
    for (const item of result.items ?? []) {
      p.line(
        item.applicant_name,
        join(
          item.claimed_name,
          item.claimed_no,
          stamp(item.applied_at),
          p.subjects
            .filter((s) => item.subject_ids?.includes(s.id))
            .map((s) => s.name)
            .join(' / '),
        ),
        t('apply1'),
        undefined,
        'class',
      )
      if (form.review !== item.id) {
        p.actions(
          p.button('verify', () => {
            form.review = item.id
            form.roster = ''
            form.search = item.claimed_name || ''
            form.reason = ''
            return p.draw()
          }),
        )
        continue
      }
      if (purpose === 1) {
        p.field('search')
        p.actions(p.button('search', () => p.draw()))
        const roster = await api.PageRoster({
          id,
          display_name: form.search,
          roster_no: '',
          status: 1,
          page_num: 1,
          page_size: 100,
        })
        p.options(
          'roster',
          (roster.items ?? []).map((r) => [r.id, join(r.roster_no, r.display_name)]),
        )
        if (!roster.items?.length) p.empty('noMatch')
        p.note(t('verifyHint'))
      }
      p.field('reason')
      const review = async (approve: boolean) => {
        const roster_id = approve && purpose === 1 ? p.required('roster') : undefined
        if (!(await p.host.prompt(join(item.applicant_name, t(approve ? 'approve' : 'reject')))))
          return
        const response = await api.ReviewClassroomApplications({
          id,
          decisions: [
            {
              application_id: item.id,
              application_version: item.application_version,
              approve,
              roster_id,
              reason: form.reason,
              request_id: p.key(item.id + approve + roster_id),
            },
          ],
        })
        const first = response.items?.[0]
        p.host.alert(
          first?.error_message || (first?.status ? t('apply' + first.status) : t('failed')),
        )
        await p.show()
      }
      p.actions(
        p.submit('reject', () => review(false), 'danger'),
        p.submit('approve', () => review(true), 'primary'),
      )
    }
    if (!result.items?.length) p.empty()
    p.pager(result.total)
    return
  }
  if (manage && p.page === 'roster') return rosterPage(p, id)
  p.head(
    'classInfo',
    join(t('students'), room.student_count ?? 0, t('linked'), room.linked_count ?? 0),
  )
  if (manage) p.actions(p.link('roster', 'class'), p.link('invite', 'qr'), p.link('queue', 'check'))
  p.actions(
    p.link('createClass', 'add'),
    p.button('collaborate', () => scan(p), '', 'scan'),
    p.link('links', 'file'),
  )
  const detail = await api.GetClassroomInfo({ id })
  const teachers = detail.teachers ?? []
  p.head('teachers')
  for (const item of teachers) {
    const ids = item.subject_ids ?? []
    p.line(
      item.nickname,
      p.subjects
        .filter((s) => ids.includes(s.id))
        .map((s) => s.name)
        .join(' / '),
      join(item.role === 1 && t('owner'), item.is_head_teacher && t('headTeacher')),
    )
    if (!owner) continue
    const key = 'teach' + item.member_id
    if (form.edit === item.member_id) {
      p.options(
        key,
        p.subjects.map((s) => [s.id, s.name]),
        ids.join(','),
        undefined,
        true,
      )
      p.actions(
        p.submit(
          'save',
          async () => {
            if (!p.values(key).length) throw new Error(t('selectFirst'))
            await api.SetTeacherSubjects({
              id,
              member_id: item.member_id,
              subject_ids: p.values(key),
            })
            await p.show()
          },
          'primary',
        ),
        item.role !== 1 &&
          p.button(
            'remove',
            async () => {
              if (!(await p.host.prompt(join(item.nickname, t('removeConfirm'))))) return
              await api.RemoveTeacher({ id, member_id: item.member_id })
              await p.show()
            },
            'danger',
          ),
      )
    } else
      p.actions(
        p.button('editSubjects', () => {
          form.edit = item.member_id
          return p.draw()
        }),
      )
  }
  if (!owner) {
    p.actions(
      p.button(
        'leave',
        async () => {
          if (!(await p.host.prompt(t('leaveConfirm')))) return
          await api.LeaveClassroomInfo({ id })
          p.home()
        },
        'danger',
      ),
    )
    return
  }
  p.head('headTeacher')
  p.options(
    'head',
    [
      ['0', t('noHead')],
      ...teachers.map<[string, string]>((item) => [item.member_id, item.nickname]),
    ],
    room.head_teacher_id || '0',
  )
  p.field('className', name)
  p.actions(
    p.submit(
      'save',
      async () => {
        await api.UpdateClassroomInfo({
          id,
          name: p.required('className'),
          grade_id,
          head_teacher_id: form.head,
          revision,
        })
        await p.show()
      },
      'primary',
    ),
  )
  if (form.dissolve)
    return dissolve(p, name, () => api.DissolveClassroomInfo({ id, revision, name }))
  p.actions(p.button('dissolve', () => p.toggle('dissolve'), 'danger'))
}

/** 维护班级名册和学生对应的家校关联。 */
async function rosterPage(p: Page, id: string) {
  const { api, t, form } = p
  p.field('search')
  p.actions(
    p.button('search', () => {
      form.offset = '1'
      return p.draw()
    }),
    p.button('addStudent', () => p.toggle('add'), 'primary'),
  )
  if (form.add) {
    p.field('rosterNo')
    p.field('rosterName')
    p.actions(
      p.submit(
        'save',
        async () => {
          await api.AddRosterStudent({
            id,
            roster_no: p.required('rosterNo'),
            display_name: p.required('rosterName'),
          })
          p.form = {}
          await p.show()
        },
        'primary',
      ),
    )
  }
  const list = await api.PageRoster({
    id,
    status: 1,
    display_name: form.search,
    roster_no: '',
    page_num: p.pageNo,
    page_size: 20,
  })
  for (const item of list.items ?? []) {
    const key = 'roster' + item.id
    p.line(
      item.display_name,
      join(item.roster_no, t('guardian'), item.guardian_count ?? 0),
      t(item.linked ? 'linked' : 'offline'),
      () => p.toggle(key),
      'child',
    )
    if (!form[key]) continue
    p.field('no' + key, item.roster_no, 'text', 'rosterNo')
    p.field('name' + key, item.display_name, 'text', 'rosterName')
    p.actions(
      p.submit('save', async () => {
        if (!form['no' + key] || !form['name' + key]) throw new Error(t('required'))
        await api.UpdateRosterStudent({
          id: item.id,
          revision: item.revision,
          display_name: form['name' + key],
          roster_no: form['no' + key],
        })
        await p.draw()
      }),
      p.button(
        'transfer',
        async () => {
          if (!(await p.host.prompt(join(item.display_name, t('transferHint'))))) return
          await api.TransferOut({ id: item.id, revision: item.revision })
          await p.show()
        },
        'danger',
      ),
    )
    const links = await api.ListClassroomGuardians({ id: item.id })
    for (const guardian of links.items ?? []) {
      if (!guardian.active) continue
      p.line(guardian.nickname, stamp(guardian.granted_at))
      p.actions(
        p.button(
          'unlink',
          async () => {
            if (!(await p.host.prompt(join(guardian.nickname, t('unlinkConfirm'))))) return
            await api.RevokeClassroomGuardian({ id: guardian.id, reason: '' })
            await p.draw()
          },
          'danger',
        ),
      )
    }
  }
  if (!list.items?.length) p.empty()
  p.pager(list.total)
}
