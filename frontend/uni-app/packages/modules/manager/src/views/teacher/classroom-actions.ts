import { stamp } from './contracts'
import { join, type Page } from './page'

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
export async function scan(p: Page) {
  const { api, t } = p
  const token = await p.host.scan()
  if (!token) return
  const info = await api.PreviewClassroomInvite({ token })
  if (info.purpose !== 2) throw new Error(t('wrongInvite'))
  const summary = join(
    info.classroom_name,
    info.issuer_name,
    info.subject_names?.join(' / '),
    stamp(info.expires_at),
  )
  if (!(await p.host.prompt(join(summary, t('confirmApply'))))) return
  await api.ApplyClassroom({ token, teacher: {}, request_id: p.key(token) })
  return p.go('links')
}

/** 展示当前教师发起的班级协作申请。 */
export async function myLinks(p: Page) {
  const { api, t } = p
  p.actions(p.button('collaborate', () => scan(p), 'primary', 'scan'))
  p.head('applications')
  const list = await api.PageMyClassroomApplications({
    purpose: 2,
    page_num: p.pageNo,
    page_size: 20,
  })
  const filtered = list.items ?? []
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

/** 生成、按任教学科更新或停止班级邀请。 */
export async function invite(p: Page, options: [string, string][]) {
  const { t, api, form, room } = p
  if (!room) return
  const id = room.id
  const create = async () => {
    const ids = p.values('share')
    const purpose = Number(form.purpose || 1)
    if (purpose === 2 && !ids.length) throw new Error(t('selectFirst'))
    const data = await api.GetClassroomInviteQr({
      id,
      purpose,
      subject_ids: purpose === 2 ? ids : [],
      refresh: true,
    })
    p.invite = {
      ...data,
      purpose,
      end: Date.now() + data.valid_seconds * 1000,
    }
    await p.draw()
  }
  const stop = async () => {
    const current = p.invite
    if (!current) return
    const args = {
      id,
      invite_id: current.invite_id,
      version_no: current.version_no,
    }
    await api.StopClassroomInvite({ ...args, purpose: current.purpose ?? 1 })
    p.invite = undefined
  }
  if (room.role === 1)
    p.options(
      'purpose',
      [
        ['1', t('guardian')],
        ['2', t('teacher')],
      ],
      '1',
      async () => {
        await stop()
        form.share = ''
        await p.draw()
      },
    )
  if (form.purpose === '2') {
    p.head('subject')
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
  }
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
