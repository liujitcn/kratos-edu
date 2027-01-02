import { requestId, type Device, type Query, type Result, type Task } from './contracts'
import { classPage } from './classroom'
import { teaching } from './teaching'
import { learning } from './learning'
import { studyPage, type Attempt } from './study'
import { inbox, refreshBadge } from './message'
import { skeletonLayouts, type SkeletonBlock, type SkeletonPage } from './skeleton'

/** 回调直接使用当前卡片查询得到的版本和标识，避免操作命中切换后的对象。 */
export type Handler = () => void | Promise<unknown>

/** 表单和导航控件。 */
export interface Control {
  label: string
  value?: string
  tone?: string
  icon?: string
  /** 由各端的 KratosSubmitButton 等待完整的表单提交任务。 */
  submit?: boolean
  run: Handler
}

/** 跨端保留同一交互，组件渲染交给各端。 */
export interface Block {
  kind:
    | 'section'
    | 'line'
    | 'field'
    | 'controls'
    | 'note'
    | 'image'
    | 'empty'
    | 'timer'
    | 'meter'
    | 'metrics'
  text: string
  detail?: string
  hint?: string
  badge?: string
  tone?: string
  icon?: string
  darkSrc?: string
  alt?: string
  controls?: Control[]
  reportMetrics?: {
    label: string
    value: string
    count: string
    basis: string
    chart: string
  }[]
  action?: Control
  field?: string
  input?: 'text' | 'number' | 'digit' | 'date' | 'time' | 'textarea'
  run?: Handler
}

/** 当前班级信息。 */
export type Room = Result<'PageClassroomInfo'>['items'][number]
/** 仅保留当前班级与任教学科的编号。 */
const selected = { classroom: '', subject: '' }

/** 清除当前账号的选择。 */
export function resetSelection() {
  selected.classroom = selected.subject = ''
}

/** 组合一行非空说明。 */
export function join(...items: (string | number | undefined | false)[]) {
  return items.filter((item) => item !== undefined && item !== '' && item !== false).join(' · ')
}

/** 每个物理页面拥有独立的表单、异步状态和操作。 */
export class Page {
  title = ''
  visible = false
  busy = false
  /** 只在已确认访问范围的页面首轮内容请求期间占位。 */
  skeleton?: SkeletonPage
  error = ''
  failed = false
  page = ''
  blocks: Block[] = []
  form: Query = {}
  invite?: Result<'GetClassroomInviteQr'> & { end: number; purpose?: number }
  mode?: Result<'GetStudyMode'>
  attempt?: Attempt
  rooms: Room[] = []
  room?: Room
  subjects: { id: string; name: string }[] = []
  grade = ''
  student = ''
  adult = false
  subject = ''
  unread = 0
  end = 0
  private generation = 0
  private loadedSkeletonPage?: SkeletonPage
  private requests: Query = {}
  private scope = ''
  private timer?: ReturnType<typeof setInterval>
  private ticks = 0
  private redirect = false
  readonly api: Device['api']

  /** 使用页面实例隔离请求和选择，更新通知由 Vue/React 注入。 */
  constructor(
    readonly host: Device,
    readonly entry: string,
    readonly query: Query,
    readonly render: () => void,
  ) {
    // 切换孩子或重新进入页面后，旧请求即使晚到也不能再追加卡片和表单。
    this.api = Object.fromEntries(
      (Object.keys(host.api) as (keyof Device['api'])[]).map((name) => [
        name,
        async (data: never) => {
          const version = this.generation
          if (!this.visible) throw new Error()
          const result = await host.api[name](data)
          if (version !== this.generation) throw new Error()
          return result
        },
      ]),
    ) as Device['api']
  }

  /** 页面进入前先查询模式，学生会话不发起任何成人查询。 */
  async show() {
    this.visible = true
    this.redirect = false
    this.adult = false
    this.clearTimer()
    const version = ++this.generation
    this.busy = true
    this.skeleton = undefined
    this.error = ''
    this.failed = false
    this.blocks = []
    this.render()
    try {
      if (!this.host.authenticated()) {
        resetSelection()
        this.clearPrivate()
        this.host.menus(false, false)
        if (this.entry === 'study') return this.lock()
        this.page = 'welcome'
        this.title = this.t('app')
        this.line(this.t('welcome'), this.t('welcomeHint'), '', undefined, 'home')
        this.actions(this.button('login', () => this.host.view('LOGIN'), 'primary'))
        return
      }
      const mode = await this.api.GetStudyMode({})
      if (version !== this.generation) return
      if (mode.active) {
        if (mode.scope !== 2) return this.lock()
        this.host.menus(false, true)
        if (this.entry !== 'study') {
          this.clearPrivate()
          this.host.reset('EDU_STUDY')
          return
        }
        if (
          this.mode &&
          (this.mode.learner_id !== mode.learner_id ||
            JSON.stringify(this.mode.task_ref) !== JSON.stringify(mode.task_ref))
        )
          return this.lock()
        this.mode = mode
        this.student = mode.learner_id
        this.end = Date.now() + (mode.valid_seconds ?? 0) * 1000
        this.page ||= 'task'
      } else {
        if (this.entry === 'study') return this.lock()
        const account = await this.api.GetCurrentFamily({})
        if (version !== this.generation) return
        if (!account.is_teacher) {
          this.clearPrivate()
          this.host.badge(0)
          this.host.menus(false, false)
          this.page = 'welcome'
          this.title = this.t('app')
          this.empty('teacherRequired')
          this.actions(this.button('changeAccount', () => this.lock(), 'primary'))
          return
        }
        this.adult = true
        this.subjects = []
        this.rooms = []
        this.room = undefined
        this.subject = ''
        this.student = ''
        this.grade = ''
        const rooms: Room[] = []
        for (let page_num = 1; ; page_num++) {
          const list = await this.api.PageClassroomInfo({
            keyword: '',
            status: 1,
            page_num,
            page_size: 100,
          })
          if (version !== this.generation) return
          rooms.push(...(list.items ?? []))
          if (!list.items?.length || rooms.length >= Number(list.total ?? 0)) break
        }
        this.rooms = rooms
        this.room = this.rooms.find((item) => item.id === selected.classroom) ?? this.rooms[0]
        if (this.room) {
          selected.classroom = this.room.id
          const ids = this.room.subject_ids ?? []
          this.subject = ids.includes(selected.subject) ? selected.subject : (ids[0] ?? '')
          selected.subject = this.subject
          this.grade = this.room.grade_id
          const catalog = await this.api.GetStudyCatalog({
            grade_id: this.grade,
          })
          if (version !== this.generation) return
          this.subjects = catalog.subjects ?? []
        }
        const scope = join(this.room?.id, this.subject)
        if (this.scope && this.scope !== scope) {
          this.clearForm()
          this.host.badge(0)
          if (this.entry === 'detail' && this.query.id) return this.home()
        }
        this.scope = scope
        this.host.menus(!!this.room, false, true)
        const root = 'desk'
        this.page =
          (
            {
              home: root,
              work: 'classroom',
              learn: 'analysis',
              me: 'me',
              inbox: 'inbox',
              message: 'message',
            } as Query
          )[this.entry] ||
          this.query.page ||
          root
      }
      if (
        this.adult &&
        this.loadedSkeletonPage !== this.page &&
        ((this.page === 'desk' && this.room) || (this.page === 'inbox' && this.entry === 'inbox'))
      ) {
        this.skeleton = this.page
      }
      const drawing = this.draw()
      if (this.skeleton) this.render()
      await drawing
      if (version === this.generation) {
        if (this.skeleton) this.loadedSkeletonPage = this.skeleton
        if (this.adult && !['me', 'message', 'inbox'].includes(this.entry)) this.syncBadge()
        this.timer = setInterval(() => this.tick(), 1000)
      }
    } catch (error) {
      if (version === this.generation) this.fail(error, true)
    } finally {
      if (version === this.generation) {
        this.skeleton = undefined
        this.busy = false
        this.render()
      }
    }
  }

  /** 工作台管理人员多一张待审核统计，按真实布局占位。 */
  get skeletonBlocks(): SkeletonBlock[] | undefined {
    if (!this.skeleton) return undefined
    const blocks = skeletonLayouts[this.skeleton]
    return this.skeleton === 'desk' && (this.room?.role === 1 || this.room?.is_head_teacher)
      ? blocks.map((block) => (block.kind === 'stats' ? { ...block, cells: 4 } : block))
      : blocks
  }

  /** 离开前停止计时和撤权后的旧请求。 */
  hide() {
    this.visible = false
    this.generation++
    this.skeleton = undefined
    this.clearTimer()
    this.blocks = []
    this.render()
  }

  /** 清理设备上不应跨学习范围保留的数据。 */
  clearPrivate() {
    this.clearForm()
    this.end = 0
    this.mode = undefined
    this.room = undefined
    this.rooms = []
    this.subjects = []
    this.scope = this.student = this.grade = this.subject = ''
    this.adult = false
    this.unread = 0
  }

  /** 切换对象时清理旧表单与上传缓存，保留刚重新获取的身份。 */
  private clearForm() {
    this.blocks = []
    this.form = {}
    this.requests = {}
    this.invite = undefined
    this.attempt = undefined
  }

  /** 停止定时刷新。 */
  private clearTimer() {
    if (this.timer !== undefined) clearInterval(this.timer)
    this.timer = undefined
  }

  /** 后台摘要刷新失败时保留原角标，下一次前台对账重试。 */
  private syncBadge() {
    const version = this.generation
    void refreshBadge(this, () => version === this.generation).catch(() => {
      if (!this.host.authenticated() && version === this.generation) {
        this.clearPrivate()
        this.render()
      }
    })
  }

  /** 到时交卷，未成功保留同一请求号手动重试。 */
  private tick() {
    if (!this.visible || this.redirect) return
    const now = Date.now()
    if (this.mode && this.end <= now) return this.lock()
    if (this.busy) return
    if (this.attempt?.deadline && this.attempt.deadline <= now && !this.attempt.expired) {
      const attempt = this.attempt
      attempt.expired = true
      void this.run(async () => {
        await this.draw()
        await attempt.submit()
      })
      return
    }
    for (const item of this.blocks) {
      if (item.kind !== 'timer') continue
      const seconds = Math.max(0, Math.ceil((Number(item.hint) - now) / 1000))
      item.badge = Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0')
      if (!seconds && this.invite) {
        this.invite = undefined
        void this.run(() => this.draw())
      }
      this.render()
    }
    if (++this.ticks % 30 !== 0) return
    if (this.adult) this.syncBadge()
    if (this.mode) {
      const version = this.generation
      void this.api.GetStudyMode({}).then(
        (result) => {
          if (!this.visible || version !== this.generation) return
          if (
            !result.active ||
            result.scope !== 2 ||
            this.student !== result.learner_id ||
            JSON.stringify(this.mode?.task_ref) !== JSON.stringify(result.task_ref)
          )
            this.lock()
        },
        (error) => {
          if (
            this.visible &&
            version === this.generation &&
            (!this.host.authenticated() || error?.statusCode === 403)
          )
            this.lock()
        },
      )
    }
  }

  /** 刷新范围控件与页面内容，保留同一对象下的筛选条件。 */
  async draw(): Promise<void> {
    this.blocks = []
    this.title = this.t(this.page)
    if (this.mode) return studyPage(this)
    if (this.entry === 'message') return inbox(this)
    if (
      this.room &&
      [
        'desk',
        'classroom',
        'analysis',
        'collect',
        'school',
        'roster',
        'queue',
        'me',
        'inbox',
      ].includes(this.page)
    ) {
      const room = this.room
      this.line(
        room.name,
        join(
          room.grade_name,
          this.t(room.role === 1 ? 'owner' : 'teacher'),
          room.is_head_teacher && this.t('headTeacher'),
        ),
        this.rooms.length > 1 ? '⌄' : '',
        this.rooms.length > 1 ? () => this.toggle('rooms') : undefined,
        'class',
      )
      if (this.form.rooms)
        this.options(
          'classroom',
          this.rooms.map((item) => [item.id, item.name]),
          room.id,
          () => {
            selected.classroom = this.form.classroom
            this.form.rooms = ''
            selected.subject = ''
            return this.show()
          },
        )
      const choices = this.subjects.filter(
        (item) => this.page !== 'analysis' && room.subject_ids?.includes(item.id),
      )
      if (choices.length === 1) this.note(choices[0].name)
      else if (choices.length)
        this.options(
          'subject',
          choices.map((item) => [item.id, item.name]),
          this.subject,
          () => {
            selected.subject = this.form.subject
            return this.show()
          },
        )
    }
    if (this.entry === 'inbox') return inbox(this)
    if (
      [
        'collect',
        'recipients',
        'grade',
        'correct',
        'school',
        'paper',
        'grading',
        'release',
      ].includes(this.page) &&
      this.room
    )
      return teaching(this)
    if (['analysis', 'individual'].includes(this.page) && this.room) return learning(this)
    return classPage(this)
  }

  /** 串行处理按钮事件，防止连点重复提交。 */
  async run(action?: Handler) {
    if (this.busy || !this.visible || !action || this.redirect) return
    this.busy = true
    this.error = ''
    this.render()
    const version = this.generation
    try {
      await action()
    } catch (error) {
      if (version === this.generation) this.fail(error, false)
    } finally {
      if (version === this.generation) {
        this.busy = false
        this.render()
      }
    }
  }

  /** 请求失败保留可重试内容，访问被撤销则清理并重新授权。 */
  private fail(error: unknown, initial: boolean) {
    const failure = error as {
      message?: string
      statusCode?: number
      data?: { message?: string }
    }
    if (failure?.statusCode === 401 || failure?.statusCode === 403) {
      if (this.mode) return this.lock()
      this.clearPrivate()
      this.host.badge(0)
    }
    this.error = failure?.data?.message || failure?.message || this.t('failed')
    this.failed = initial || !this.blocks.length
    if (this.failed) this.blocks = []
    else this.host.alert(this.error)
  }

  /** 通过稳定视图定位页面，受限模式永远留在当前物理页面。 */
  go(page: string, args: Query = {}): void | Promise<void> {
    if (this.mode) {
      if (!['task', 'quiz', 'check'].includes(page)) return
      this.page = page
      this.form = {}
      for (const key of Object.keys(this.query)) delete this.query[key]
      Object.assign(this.query, args)
      return this.draw()
    }
    const tab = (
      {
        desk: 'HOME',
        classroom: 'APP_REPORT',
        analysis: 'APP_ANALYTIC',
        inbox: 'MESSAGE_INBOX',
        me: 'PROFILE_HOME',
        message: 'MESSAGE_DETAIL',
        settings: 'SETTINGS',
      } as Query
    )[page]
    this.host.view(tab || 'EDU_DETAIL', { page, ...args })
  }

  /** 保存后清除历史栈，重新加载本端首页。 */
  home() {
    this.redirect = true
    this.host.reset('HOME')
  }

  /** 提交前核对学习对象并撤下当前成人界面。 */
  async handoff(task_ref: Task, roster_id: string, name: string) {
    if (!(await this.host.prompt(join(name, this.t('handoffHint'))))) return
    await this.api.OpenStudyMode({ roster_id, task_ref })
    resetSelection()
    this.clearPrivate()
    this.redirect = true
    this.host.menus(false, true)
    this.host.reset('EDU_STUDY')
  }

  /** 会话失效后强制回到成人验证。 */
  lock() {
    this.generation++
    this.redirect = true
    this.clearPrivate()
    this.clearTimer()
    resetSelection()
    this.render()
    this.host.lock()
  }

  /** 使用模块语言键。 */
  t = (key: string) => this.host.t('module.edu.' + key)

  /** 同一操作在网络失败时复用幂等请求号。 */
  key(action = this.page) {
    return (this.requests[action] ||= requestId())
  }

  /** 校验必填输入。 */
  required(key: string) {
    if (!this.form[key]?.trim()) throw new Error(this.t('required') + ' · ' + this.t(key))
    return this.form[key]
  }

  /** 可选数字保留 0 和缺失的区别。 */
  number(key: string) {
    if (!this.form[key]) return undefined
    const value = Number(this.form[key])
    if (!Number.isInteger(value) || value < 0) throw new Error(this.t('invalid'))
    return value
  }

  /** 表单保留两位小数，接口按百分之一分传递。 */
  score(key: string) {
    const input = this.form[key]
    if (!input) return undefined
    if (!/^\d+(\.\d{1,2})?$/.test(input)) throw new Error(this.t('invalidScore'))
    const value = Math.round(Number(input) * 100)
    if (!Number.isSafeInteger(value) || value > 2147483647) throw new Error(this.t('invalidScore'))
    return value
  }

  /** 获取多选值。 */
  values(key: string) {
    return this.form[key]?.split(',').filter(Boolean) ?? []
  }

  /** 反转一个展开状态。 */
  toggle(key: string) {
    this.form[key] = this.form[key] ? '' : '1'
    return this.draw()
  }

  /** 为业务表单提供可编辑字段。 */
  field(key: string, initial = '', input: Block['input'] = 'text', title = key) {
    this.form[key] ??= initial
    this.blocks.push({ kind: 'field', field: key, text: this.t(title), input })
  }

  /** 组装带状态的内容卡片。 */
  line(text: string, hint = '', badge = '', run?: Handler, icon?: string, action?: Control) {
    this.blocks.push({ kind: 'line', text, hint, badge, run, icon, action })
  }

  /** 组装段标题及右侧摘要。 */
  head(key: string, hint = '') {
    this.blocks.push({ kind: 'section', text: this.t(key), hint })
  }

  /** 空状态。 */
  empty(key = 'empty') {
    this.blocks.push({ kind: 'empty', text: this.t(key) })
  }

  /** 在内容区展示说明。 */
  note(text: string) {
    if (text) this.blocks.push({ kind: 'note', text })
  }

  /** 返回可独立使用的操作。 */
  button(key: string, run: Handler, tone = '', icon = ''): Control {
    return { label: this.t(key), run, tone, icon }
  }

  /** 显式区分提交与打开表单，同名操作可以使用不同的按钮。 */
  submit(key: string, run: Handler, tone = '', icon = ''): Control {
    return { ...this.button(key, run, tone, icon), submit: true }
  }

  /** 组装跳转操作。 */
  link(page: string, icon = '', args: Query = {}): Control {
    return this.button(page, () => this.go(page, args), '', icon)
  }

  /** 将同组操作置于一行。 */
  actions(...items: (Control | false | undefined)[]) {
    const controls = items.filter(Boolean) as Control[]
    if (controls.length) {
      const tone =
        controls.length > 1 && controls.every((item) => item.icon && !item.tone) ? 'quick' : ''
      this.blocks.push({ kind: 'controls', text: '', controls, tone })
    }
  }

  /** 单选或多选列表，重新执行读操作以同步依赖选项。 */
  options(key: string, items: [string, string][], initial = '', onChange?: Handler, multi = false) {
    this.form[key] ??= initial
    const selected = this.values(key)
    const controls = items.map(([value, label]) => ({
      label,
      value,
      tone: (multi ? selected.includes(value) : this.form[key] === value) ? 'active' : '',
      run: () => {
        this.form[key] = !multi
          ? value
          : (selected.includes(value)
              ? selected.filter((v) => v !== value)
              : [...selected, value]
            ).join(',')
        return onChange ? onChange() : this.draw()
      },
    }))
    if (controls.length) this.blocks.push({ kind: 'controls', text: '', controls, tone: 'chips' })
  }

  /** 按页浏览长列表。 */
  pager(total: string | number) {
    const page = this.pageNo
    const move = (delta: number) => {
      this.form.offset = String(page + delta)
      return this.draw()
    }
    this.actions(
      page > 1 && this.button('prev', () => move(-1)),
      page * 20 < Number(total) && this.button('next', () => move(1)),
    )
  }

  /** 通用页码。 */
  get pageNo() {
    return Number(this.form.offset || 1)
  }
}
