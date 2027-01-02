import { stamp } from './contracts'
import { join, type Page } from './page'
import { profileLinks } from './message'

/** 家庭、孩子和成员管理仅在当前授权范围内展示。 */
export async function familyPage(p: Page) {
  const { api, form, family, pending, t } = p
  if (p.page === 'me') {
    p.actions(
      p.link('family', 'home'),
      !!family && p.link('children', 'child'),
      !!p.child && p.link('links', 'class'),
    )
    if (p.child) {
      p.actions(
        p.button('scanClass', () => scan(p), '', 'scan'),
        p.link('report', 'chart'),
        p.link('exams', 'file'),
      )
      p.actions(p.button('handoff', () => p.handoff(), 'primary'))
    }
    return profileLinks(p)
  }
  if (!family) {
    p.title = t('family')
    if (pending) {
      p.line(
        pending.family_name,
        join(pending.owner_name, stamp(pending.expires_at)),
        t('apply1'),
        undefined,
        'home',
      )
      p.note(t('pendingHint'))
      p.actions(
        p.button(
          'withdraw',
          async () => {
            if (!(await p.host.prompt(t('withdrawConfirm')))) return
            await api.WithdrawFamilyApplication({
              id: pending.id,
              application_version: pending.application_version,
            })
            p.home()
          },
          'danger',
        ),
      )
      return
    }
    p.line(t('createOrJoin'), t('familyHint'), ' ', undefined, 'home')
    if (form.create) {
      p.field('familyName')
      p.field('timezone', 'Asia/Shanghai')
      p.actions(
        p.button('cancel', () => p.toggle('create')),
        p.submit(
          'createFamily',
          async () => {
            try {
              await api.CreateFamily({
                name: p.required('familyName'),
                timezone: p.required('timezone'),
                request_id: p.key(),
              })
              p.home()
            } catch (error) {
              const current = await api.GetCurrentFamily({})
              if (current.family || current.pending_application) return p.home()
              throw error
            }
          },
          'primary',
        ),
      )
    } else {
      p.actions(p.button('createFamily', () => p.toggle('create'), 'primary', 'home'))
      p.actions(p.button('scanJoin', () => scan(p, true), '', 'scan'))
    }
    return
  }
  const { id, role, children = [], name, timezone, revision } = family
  const owner = role === 1
  const list = children.map<[string, string]>((child) => [
    child.id,
    join(child.display_name, child.grade_name),
  ])
  if (p.page === 'links' && p.child) return myLinks(p)
  if (p.page === 'children') {
    const childId = p.query.id
    if (!childId && !p.query.create) {
      for (const child of children)
        p.line(
          child.display_name,
          join(child.grade_name, child.classrooms?.map((item) => item.classroom_name).join(' / ')),
          child.id === p.student ? t('current') : '',
          () => p.go('children', { id: child.id }),
          'child',
        )
      if (!children.length) p.empty('noChildren')
      p.actions(owner && p.button('addChild', () => p.go('children', { create: '1' }), '', 'add'))
      return
    }
    if (!owner && !childId) return p.home()
    const info = childId ? await api.GetChild({ id: childId }) : undefined
    const child = info?.child
    const catalog = await api.GetStudyCatalog({ grade_id: child?.grade_id })
    if (owner) {
      p.field('childName', child?.display_name)
      p.head('gradeLevel')
      p.options(
        'grade',
        (catalog.grades ?? []).map((g) => [g.id, g.name]),
        child?.grade_id,
      )
      p.actions(
        p.submit(
          'save',
          async () => {
            const values = {
              display_name: p.required('childName'),
              grade_id: p.required('grade'),
            }
            if (child)
              await api.UpdateChild({
                ...values,
                id: child.id,
                revision: child.revision,
              })
            else await api.CreateChild({ ...values, family_id: id })
            p.home()
          },
          'primary',
        ),
        !!child &&
          p.button(
            'archive',
            async () => {
              if (child && (await p.host.prompt(join(child.display_name, t('archiveConfirm'))))) {
                await api.ArchiveChild({
                  id: child.id,
                  revision: child.revision,
                })
                p.home()
              }
            },
            'danger',
          ),
      )
    } else if (child) p.line(child.display_name, child.grade_name)
    if (!child) return
    p.head('preference')
    p.options(
      'subject',
      (catalog.subjects ?? []).map((s) => [s.id, s.name]),
      '',
      () => {
        delete form.textbook
        delete form.goal
        delete form.reminder
        return p.draw()
      },
    )
    if (!form.subject) return
    const preference = info?.preferences?.find((item) => item.subject_id === form.subject)
    const books = await api.GetStudyCatalog({
      grade_id: child.grade_id,
      subject_id: form.subject,
    })
    p.head('textbook')
    p.options(
      'textbook',
      (books.textbooks ?? []).map((book) => [book.id, join(book.name, book.edition, book.volume)]),
      preference?.textbook_id,
    )
    p.field('goal', String(preference?.daily_goal || 5), 'number')
    p.field('reminder', preference?.reminder_time || '19:00', 'time')
    p.actions(
      p.submit(
        'savePreference',
        async () => {
          await api.SetStudyPreference({
            id: child.id,
            subject_id: form.subject,
            textbook_id: form.textbook || undefined,
            daily_goal: p.number('goal'),
            reminder_time: form.reminder || undefined,
            revision: preference?.revision,
          })
          p.host.alert(t('saved'))
          await p.draw()
        },
        'primary',
      ),
    )
    return
  }
  if (owner && p.page === 'familyqr') return invite(p, list)
  if (owner && p.page === 'familyapply') {
    const result = await api.PageFamilyApplications({
      family_id: id,
      status: 1,
      page_num: p.pageNo,
      page_size: 20,
    })
    for (const item of result.items ?? []) {
      p.line(
        item.applicant_name,
        join(
          list
            .filter(([studentID]) => item.student_ids?.includes(studentID))
            .map((pair) => pair[1])
            .join(' / '),
          stamp(item.expires_at),
        ),
        t('apply1'),
      )
      const review = async (approve: boolean) => {
        if (!(await p.host.prompt(join(item.applicant_name, t(approve ? 'approve' : 'reject')))))
          return
        await api.ReviewFamilyApplication({
          id: item.id,
          application_version: item.application_version,
          approve,
          reason: form['reason' + item.id] || '',
          request_id: p.key(item.id + approve),
        })
        await p.draw()
      }
      p.field('reason' + item.id, '', 'text', 'reason')
      p.actions(
        p.submit('reject', () => review(false), 'danger'),
        p.submit('approve', () => review(true), 'primary'),
      )
    }
    if (!result.items?.length) p.empty()
    p.pager(result.total)
    return
  }
  const result = await api.GetFamily({ id })
  if (p.page === 'members' && owner) {
    for (const item of result.members ?? []) {
      p.line(item.nickname, stamp(item.joined_at), t(item.role === 1 ? 'owner' : 'guardian'))
      if (item.role === 1) continue
      const key = 'member' + item.member_id
      p.options(key, list, item.student_ids?.join(','), undefined, true)
      p.actions(
        p.submit(
          'saveAccess',
          async () => {
            if (!(await p.host.prompt(t('accessHint')))) return
            await api.SetGuardianChildren({
              id,
              member_id: item.member_id,
              student_ids: p.values(key),
            })
            p.host.alert(t('saved'))
            await p.draw()
          },
          'primary',
        ),
        p.button(
          'remove',
          async () => {
            if (!(await p.host.prompt(join(item.nickname, t('removeConfirm'))))) return
            await api.RemoveFamilyMember({ id, member_id: item.member_id })
            await p.draw()
          },
          'danger',
        ),
      )
    }
    return
  }
  p.title = t('family')
  p.line(
    name,
    join(family.owner_name, timezone),
    t(owner ? 'owner' : 'guardian'),
    undefined,
    'home',
  )
  if (owner && form.edit) {
    p.field('familyName', name)
    p.field('timezone', timezone)
    p.actions(
      p.submit(
        'save',
        async () => {
          await api.UpdateFamily({
            id,
            revision,
            name: p.required('familyName'),
            timezone: p.required('timezone'),
          })
          await p.show()
        },
        'primary',
      ),
    )
  }
  p.head('children', String(children.length))
  for (const child of children)
    p.line(
      child.display_name,
      child.grade_name,
      '›',
      () => p.go('children', { id: child.id }),
      'child',
    )
  if (!children.length) p.empty(owner ? 'addHint' : 'noChildren')
  if (owner) {
    p.actions(
      p.button('addChild', () => p.go('children', { create: '1' }), 'primary'),
      p.button('editFamily', () => p.toggle('edit')),
    )
    p.head('members', String(result.members?.length ?? 0))
    p.actions(
      p.link('members', 'class'),
      !!children.length && p.link('familyqr', 'qr'),
      p.link('familyapply', 'check'),
    )
    if (result.pending_count) p.note(join(t('apply1'), result.pending_count))
  }
  if (p.child)
    p.actions(
      p.link('links'),
      p.button('scanClass', () => scan(p), '', 'scan'),
    )
  if (owner && form.dissolve)
    return dissolve(p, name, () => api.DissolveFamily({ id, revision, name }))
  p.actions(
    owner
      ? p.button('dissolve', () => p.toggle('dissolve'), 'danger')
      : p.button(
          'leave',
          async () => {
            if (!(await p.host.prompt(t('leaveConfirm')))) return
            await api.LeaveFamily({ id })
            p.home()
          },
          'danger',
        ),
  )
}

/** 解散前核对完整名称并二次确认。 */
export function dissolve(p: Page, name: string, submit: () => Promise<unknown>) {
  p.note(join(p.t('dissolveHint'), name))
  p.field('confirmName')
  p.actions(
    p.button('cancel', () => p.toggle('dissolve')),
    p.submit(
      'dissolve',
      async () => {
        if (p.required('confirmName') !== name) throw new Error(p.t('nameMismatch'))
        if (!(await p.host.prompt(p.t('dissolveHint')))) return
        await submit()
        p.home()
      },
      'danger',
    ),
  )
}

/** 按邀请用途仅调用实时相机，预览阶段不消耗二维码。 */
export async function scan(p: Page, family = false) {
  const { api, t } = p
  const token = await p.host.scan()
  if (!token) return
  if (family) {
    const info = await api.PreviewFamilyInvite({ token })
    if (
      !(await p.host.prompt(
        join(
          info.family_name,
          info.owner_name,
          t('children'),
          info.student_count,
          stamp(info.expires_at),
          t('confirmApply'),
        ),
      ))
    )
      return
    await api.ApplyFamily({ token, request_id: p.key(token) })
    p.home()
    return
  }
  const info = await api.PreviewClassroomInvite({ token })
  if (info.purpose !== 1) throw new Error(t('wrongInvite'))
  const summary = join(
    info.classroom_name,
    info.issuer_name,
    info.subject_names?.join(' / '),
    stamp(info.expires_at),
  )
  p.form.claim = p.student
  delete p.form.rosterName
  delete p.form.rosterNo
  scanClaim(p, token, summary)
}

/** 提交前核对当前选择的孩子及班内编号，凭据仅在本页内存中持有。 */
function scanClaim(p: Page, token: string, summary: string) {
  const { form, t } = p
  const kids = p.family?.children ?? []
  const selected = kids.find((item) => item.id === form.claim)
  p.blocks = []
  p.line(t('scanClass'), summary)
  p.options(
    'claim',
    kids.map((c) => [c.id, join(c.display_name, c.grade_name)]),
    p.student,
    () => {
      delete form.rosterName
      delete form.rosterNo
      scanClaim(p, token, summary)
    },
  )
  p.field('rosterName', selected?.display_name)
  p.field('rosterNo')
  p.actions(
    p.button('cancel', () => p.draw()),
    p.submit(
      'apply',
      async () => {
        if (!(await p.host.prompt(join(summary, selected?.display_name, t('confirmApply'))))) return
        await p.api.ApplyClassroom({
          token,
          child: {
            student_id: p.required('claim'),
            claimed_name: p.required('rosterName'),
            claimed_no: form.rosterNo || undefined,
          },
          request_id: p.key(token),
        })
        p.host.alert(t('saved'))
        await p.draw()
      },
      'primary',
    ),
  )
}

/** 展示当前申请人的结果和有效授权，不向家长显示花名册。 */
export async function myLinks(p: Page) {
  const { api, t } = p
  p.actions(p.button('scanClass', () => scan(p), 'primary', 'scan'))
  const links = await api.ListChildClassrooms({ student_id: p.student })
  for (const item of links.items ?? []) {
    p.line(
      item.classroom_name,
      join(item.display_name, item.roster_no, item.teacher_name),
      t('apply2'),
    )
    p.actions(
      p.button(
        'unlink',
        async () => {
          if (!(await p.host.prompt(join(item.classroom_name, t('unlinkConfirm'))))) return
          await api.UnlinkClassroom({ id: item.id, reason: '' })
          await p.show()
        },
        'danger',
      ),
    )
  }
  p.head('applications')
  const list = await api.PageMyClassroomApplications({
    purpose: 1,
    page_num: p.pageNo,
    page_size: 20,
  })
  const filtered = (list.items ?? []).filter((item) => item.student_id === p.student)
  for (const item of filtered) {
    p.line(
      item.classroom_name,
      join(item.claimed_name, item.claimed_no, stamp(item.applied_at), item.reason),
      t('apply' + item.status),
    )
    if (item.status === 1)
      p.actions(
        p.button(
          'withdraw',
          async () => {
            if (!(await p.host.prompt(t('withdrawConfirm')))) return
            await api.WithdrawClassroomApplication({
              id: item.id,
              application_version: item.application_version,
            })
            await p.draw()
          },
          'danger',
        ),
      )
  }
  if (!filtered.length) p.empty()
  p.pager(list.total)
}

/** 生成、按范围更新或停止班级及家庭邀请。 */
export async function invite(p: Page, options: [string, string][]) {
  const { t, api, form } = p
  const id = p.family!.id
  const create = async () => {
    const ids = p.values('share')
    if (!ids.length) throw new Error(t('selectFirst'))
    const data = await api.GetFamilyInviteQr({
      id,
      student_ids: ids,
      refresh: true,
    })
    p.invite = { ...data, end: Date.now() + data.valid_seconds * 1000 }
    await p.draw()
  }
  const stop = async () => {
    const current = p.invite
    if (!current) return
    await api.StopFamilyInvite({
      id,
      invite_id: current.invite_id,
      version_no: current.version_no,
    })
    p.invite = undefined
  }
  p.head('share')
  p.options(
    'share',
    options,
    '',
    async () => {
      const active = !!p.invite
      await stop()
      if (active && form.share) return create()
      await p.draw()
    },
    true,
  )
  if (p.invite && p.invite.end > Date.now()) {
    p.blocks.push(
      { kind: 'image', text: p.host.qr(p.invite.token), tone: 'qr' },
      { kind: 'timer', text: t('valid'), hint: String(p.invite.end) },
    )
    p.note(t('inviteHint'))
    p.actions(
      p.submit('refresh', create),
      p.button(
        'stop',
        async () => {
          await stop()
          await p.draw()
        },
        'danger',
      ),
    )
  } else p.actions(p.submit('showQr', create, 'primary', 'qr'))
}
