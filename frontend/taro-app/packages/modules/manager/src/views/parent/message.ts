import source from '../../locales/zh-CN.json'
import { stamp, type Notice, type Query } from './contracts'
import { join, type Page } from './page'

// 站内信列表只含分类名称。仅翻译预置名称，保留管理员自定义分类。
const categoryKeys = new Map(
  Object.entries(source)
    .filter(([key]) => key.startsWith('module.edu.notice.category.'))
    .map(([key, name]) => [name, key]),
)

/** 收件箱和筛选项使用相同的预置分类译名。 */
function categoryName(p: Page, name: string) {
  const key = categoryKeys.get(name)
  return key ? p.host.t(key) : name
}

/** 只解析教育任务的固定消息标记及历史模板，保留其他来源和自定义文案。 */
function notificationText(p: Page, item: Notice) {
  const education = item.action_target === 'EDU_DETAIL'
  return {
    category: categoryName(p, item.category_name),
    title:
      education &&
      (item.title === '__I18N__:manager.notice.taskTitle' ||
        item.title === source['module.edu.notice.taskTitle'])
        ? p.t('notice.taskTitle')
        : item.title,
    content:
      education &&
      (item.content === '__I18N__:manager.notice.taskContent' ||
        item.content === source['module.edu.notice.taskContent'])
        ? p.t('notice.taskContent')
        : item.content,
  }
}

/** 活动范围内可跳转的教育动作，不解析外部 URL。 */
interface Target {
  page: string
  params: Query
}

/** 从当前身份可见的记录构造目标索引，撤权后旧通知不再命中。 */
async function targets(p: Page, items: Notice[]) {
  const links = new Map<string, Target>()
  const needs = (kind: string) =>
    items.some((item) => item.action_target === 'EDU_DETAIL' && item.action_params?.includes(kind))
  /** 读取当前权限范围内的分页记录，避免只能跳转至第一页。 */
  async function records<T>(
    fetch: (page: {
      page_num: number
      page_size: number
    }) => Promise<{ items: T[]; total: string | number }>,
  ) {
    const rows: T[] = []
    for (let page_num = 1; p.visible; page_num++) {
      const result = await fetch({ page_num, page_size: 100 })
      rows.push(...(result.items ?? []))
      if (!result.items?.length || rows.length >= Number(result.total ?? 0)) break
    }
    return rows
  }
  const { api, child, family } = p
  if (family?.role === 1 && needs('family_application')) {
    const list = await records((page) =>
      api.PageFamilyApplications({ family_id: family.id, ...page }),
    )
    for (const item of list)
      links.set('family_application:' + item.id, {
        page: 'familyapply',
        params: {},
      })
  }
  if (family?.role !== 1 && needs('family_application')) {
    const list = await records((page) => api.PageFamilyApplications(page))
    for (const item of list)
      links.set('family_application:' + item.id, {
        page: 'family',
        params: {},
      })
  }
  if (!child) return links
  const scope = { student_id: child.id }
  if (needs('homework_')) {
    const list = await records((page) => api.PageChildHomework({ ...scope, ...page }))
    for (const item of list) {
      const value = { page: 'detail', params: { id: item.id } }
      links.set('homework_recipient:' + item.id, value)
      links.set('homework_task:' + item.homework_id, value)
    }
  }
  if (needs('exam_')) {
    const list = await records((page) => api.PageChildExams({ ...scope, ...page }))
    for (const item of list) {
      const value = { page: 'exam', params: { id: item.id } }
      links.set('exam_candidate:' + item.id, value)
      links.set('exam_session:' + item.session_id, value)
    }
  }
  if (needs('classroom_application')) {
    const list = await records((page) => api.PageMyClassroomApplications({ purpose: 1, ...page }))
    for (const item of list)
      if (item.student_id === child.id)
        links.set('classroom_application:' + item.id, {
          page: 'links',
          params: {},
        })
  }
  links.set('student_profile:' + child.id, { page: 'report', params: {} })
  links.set('report_weekly:' + child.id, { page: 'week', params: {} })
  return links
}

/** 只解析已约定的教育目的地。 */
function target(links: Map<string, Target>, item: Notice) {
  if (item.action_target !== 'EDU_DETAIL' || !item.action_params) return
  try {
    const params = JSON.parse(item.action_params)
    return links.get(params.target_kind + ':' + params.target_id)
  } catch {
    return
  }
}

/** 游标读取本次进入前已到达的投递，按当前范围筛选。 */
async function notifications(p: Page, view: number, category_id?: number) {
  let cursor_id = 0
  const notices: Notice[] = []
  while (p.visible) {
    const result = await p.api.PageNotification({
      cursor_id,
      page_num: 1,
      page_size: 100,
      view,
      category_id,
    })
    notices.push(...(result.notifications ?? []))
    if (!result.has_more || !result.next_cursor_id || cursor_id === result.next_cursor_id) break
    cursor_id = result.next_cursor_id
  }
  const links = await targets(p, notices)
  return notices.filter((item) => item.action_target !== 'EDU_DETAIL' || target(links, item))
}

/** 同步底部及个人中心角标，失败时保留上次结果。 */
export async function refreshBadge(p: Page, current: () => boolean = () => true) {
  const list = await notifications(p, 2)
  if (p.visible && p.adult && current()) {
    p.unread = list.length
    p.host.badge(list.length)
    const item = p.blocks.find((row) => row.icon === 'message')
    if (item && p.page === 'me') {
      item.badge = list.length ? String(list.length) : '›'
      p.render()
    }
  }
  return list
}

/** 按成人权限展示收件箱、助手和设置。 */
export async function profileLinks(p: Page) {
  await refreshBadge(p)
  p.line(p.t('inbox'), '', p.unread ? String(p.unread) : '›', () => p.go('inbox'), 'message')
  if (p.adult && p.host.canAsk())
    p.line(p.host.t('system.ai.chat_title'), '', '›', () => p.host.view('AI'), 'chart')
  p.line(p.t('settings'), '', '›', () => p.go('settings'), 'settings')
}

/** 教育收件箱及详情按当前授权展示，批量已读覆盖本范围的全部分类。 */
export async function inbox(p: Page) {
  const { api, form, t } = p
  if (p.page === 'message') {
    const id = Number(p.query.id)
    const item = await api.GetNotification({ id })
    const link = target(await targets(p, [item]), item)
    if (item.action_target === 'EDU_DETAIL' && !link) return p.empty('changed')
    if (!item.read_at) await api.MarkNotificationRead({ ids: [id] })
    await refreshBadge(p)
    const text = notificationText(p, item)
    p.line(text.title, join(text.category, stamp(item.received_at)))
    p.note(text.content ?? '')
    if (link && (!item.expires_at || Date.parse(item.expires_at) > Date.now())) {
      p.actions(
        p.button(
          'open',
          async () => {
            const latest = await api.GetNotification({ id })
            const action = target(await targets(p, [latest]), latest)
            if (!action || (latest.expires_at && Date.parse(latest.expires_at) <= Date.now()))
              throw new Error(t('changed'))
            return p.go(action.page, action.params)
          },
          'primary',
        ),
      )
    }
    return
  }
  const categories = await api.ListNotificationCategories({})
  const filter = () => {
    form.offset = '1'
    return p.draw()
  }
  p.options(
    'view',
    [
      ['1', t('all')],
      ['2', t('unread')],
      ['3', t('archived')],
    ],
    '1',
    filter,
  )
  p.options(
    'category',
    [
      ['', t('categories')],
      ...(categories.categories ?? []).map<[string, string]>((c) => [
        String(c.id),
        categoryName(p, c.name),
      ]),
    ],
    '',
    filter,
  )
  const unread = await refreshBadge(p)
  const list =
    form.view === '2' && !form.category
      ? unread
      : await notifications(p, Number(form.view), p.number('category'))
  p.actions(
    p.button('refresh', () => p.draw()),
    form.view !== '3' &&
      !!unread.length &&
      p.button(
        'readAll',
        async () => {
          // 点击时从第一批游标取得快照。后续新投递不参与本次标记。
          const snapshot = await notifications(p, 2)
          const ids = snapshot
            .filter((item) => !item.read_at && !item.archived_at)
            .map((item) => item.id)
          for (let i = 0; i < ids.length; i += 100)
            await api.MarkNotificationRead({ ids: ids.slice(i, i + 100) })
          await p.draw()
        },
        'primary',
      ),
  )
  if (!list.length) p.empty()
  for (const item of list.slice((p.pageNo - 1) * 20, p.pageNo * 20)) {
    const id = item.id
    const text = notificationText(p, item)
    p.line(
      text.title,
      join(text.category, stamp(item.received_at)),
      item.read_at ? '' : t('unread'),
      () => p.go('message', { id: String(id) }),
      'message',
    )
    p.actions(
      !!(item.archived_at || item.allow_archive) &&
        p.button(item.archived_at ? 'restore' : 'archive', async () => {
          if (item.archived_at) await api.RestoreNotification({ id })
          else if (await p.host.prompt(join(text.title, t('archive'))))
            await api.ArchiveNotification({ id })
          await p.draw()
        }),
      !!item.allow_delete &&
        p.button(
          'delete',
          async () => {
            if (!(await p.host.prompt(join(text.title, t('delete'))))) return
            await api.DeleteNotification({ id })
            await p.draw()
          },
          'danger',
        ),
    )
  }
  p.pager(list.length)
}
