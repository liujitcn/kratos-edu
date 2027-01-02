/** 绑定本端生成的 Proto 服务方法。 */
export interface Services {}

/** 将 ts-proto 的联合分支还原为网关的 JSON 字段。 */
type Branch<T> = T extends { $case: string } ? Omit<T, '$case'> : never

/** 任务来源、申请人和学习者在 JSON 中不带 oneof 容器。 */
type Wire<T> = T extends { target: infer U }
  ? Branch<U>
  : T extends { learner: infer U }
    ? Branch<U> & Wire<Omit<T, 'learner'>>
    : T extends { applicant: infer U }
      ? Branch<U> & Wire<Omit<T, 'applicant'>>
      : T extends { result: infer U; is_teacher: boolean }
        ? Partial<{
            [K in NonNullable<U> extends { $case: infer P extends string } ? P : never]: Extract<
              U,
              { $case: K }
            >[K & keyof Extract<U, { $case: K }>]
          }> & { is_teacher: boolean }
        : T extends object
          ? { [K in keyof T]: Wire<T[K]> }
          : T

/** 依据宿主生成的服务推导请求和响应。 */
export type HttpService<S> = {
  [K in keyof S]: S[K] extends (body: infer T) => Promise<infer U>
    ? (body: Wire<T>) => Promise<Wire<U>>
    : never
}

/** 对应接口的响应。 */
export type Result<K extends keyof Services> = Awaited<ReturnType<Services[K]>>

/** 服务端使用字符串表示 int64，避免大编号被 JS 舍入。 */
export type Task = NonNullable<Parameters<Services['StartAttempt']>[0]['task']>

/** 页面查询条件。 */
export type Query = Record<string, string>

/** 模块与宿主间的设备能力。 */
export interface Device {
  api: Services
  t: (key: string) => string
  /** 当前平台、站点设置和菜单授权均支持助手。 */
  canAsk: () => boolean
  authenticated: () => boolean
  prompt: (message: string) => Promise<boolean>
  alert: (message: string) => void
  view: (key: string, query?: Query) => void
  reset: (key: string) => void
  menus: (linked: boolean, restricted: boolean) => void
  lock: () => void
  choose: (count: number) => Promise<string[]>
  upload: (path: string, task: string) => Promise<string>
  preview: (images: string[], index: number) => void
  scan: () => Promise<string>
  qr: (token: string) => string
  print: (text: string) => void
  badge: (count: number) => void
}

/** 生成仅用于请求幂等性校验的客户端标识。 */
export function requestId() {
  return Date.now().toString(36) + '-' + Math.random().toString(36).slice(2)
}

/** 根据设备时区生成本地日期，避免 UTC 转换跨日。 */
export function localDate(date = new Date()) {
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
}

/** 按家庭时区计算日历日期，缺少时区数据的小程序交给服务端决定今日。 */
export function familyDate(timezone?: string, now = new Date()) {
  if (!timezone) return ''
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).formatToParts(now)
    return ['year', 'month', 'day']
      .map((type) => parts.find((part) => part.type === type)?.value)
      .join('-')
  } catch {
    return ''
  }
}

/** 格式化截止时间，保留服务器给定的日期和分钟。 */
export function stamp(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(+date) ? value : localDate(date) + ' ' + date.toTimeString().slice(0, 5)
}

/** 底座 system 未公开类型导出，仅使用已发布通知接口的可见字段。 */
export interface Notice {
  id: number
  title: string
  category_name: string
  content?: string
  received_at: string
  expires_at?: string
  read_at?: string
  archived_at?: string
  allow_archive?: boolean
  allow_delete?: boolean
  action_target?: string
  action_params?: string
}

/** 站内信需要的底座接口子集。 */
export interface InboxService {
  PageNotification(request: {
    cursor_id: number
    page_num: number
    page_size: number
    view: number
    category_id?: number
  }): Promise<{
    notifications: Notice[]
    next_cursor_id: number
    has_more: boolean
  }>
  ListNotificationCategories(
    request: object,
  ): Promise<{ categories: { id: number; name: string }[] }>
  GetNotification(request: { id: number }): Promise<Notice>
  MarkNotificationRead(request: { ids: number[] }): Promise<void>
  ArchiveNotification(request: { id: number }): Promise<void>
  RestoreNotification(request: { id: number }): Promise<void>
  DeleteNotification(request: { id: number }): Promise<void>
}

/** 百分之一分转为界面分值；总分未录入时保留空值。 */
export function points(value?: number) {
  return value === undefined ? '' : String(value / 100)
}
