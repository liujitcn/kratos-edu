/** 复用 core 菜单的结构，身份动态菜单只保留已授权入口。 */
interface Menu {
  id: number
  parentId?: number
  name: string
  path: string
  viewKey: string
  title: string
  access: 'PUBLIC' | 'GUEST_ONLY' | 'AUTHENTICATED'
  inTabBar: boolean
}

/** 在系统菜单基础上追加业务页，沿用底座自绘图标。 */
export function menus(
  base: readonly Menu[],
  linked: boolean,
  restricted: boolean,
  t: (key: string) => string,
): Menu[] {
  // 底座把子菜单归属到根 Tab，详情与受限页仅走模块的静态视图注册。
  const all = base.filter(
    (item) => !['APP_REPORT', 'APP_ANALYTIC', 'EDU_DETAIL', 'EDU_STUDY'].includes(item.viewKey),
  )
  const home = all.find((item) => item.viewKey === 'HOME')
  if (restricted || !home) return []
  const result: Menu[] = []
  for (const menu of all) {
    if (menu !== home) {
      result.push(menu)
      continue
    }
    result.push({
      ...menu,
      title: t('module.edu.' + (linked ? 'todayTab' : 'familyTab')),
    })
    if (linked)
      result.push({
        id: 99020000,
        parentId: home.parentId,
        name: 'AppEducationWork',
        path: 'app/education/work',
        viewKey: 'APP_REPORT',
        title: t('module.edu.' + 'workTab'),
        access: 'AUTHENTICATED',
        inTabBar: true,
      })
    if (linked)
      result.push({
        id: 99030000,
        parentId: home.parentId,
        name: 'AppEducationLearn',
        path: 'app/education/learn',
        viewKey: 'APP_ANALYTIC',
        title: t('module.edu.' + 'practiceTab'),
        access: 'AUTHENTICATED',
        inTabBar: true,
      })
  }
  return result
}

/** 移动端快捷入口的线稿。 */
const paths: Record<string, string> = {
  home: 'M3 11 12 3l9 8M5 10v10h14V10M10 20v-5h4v5',
  child: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM4 21c0-4 3-6 8-6s8 2 8 6',
  class: 'M9 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM2 21c0-4 3-6 7-6s7 2 7 6M16 5q6 3 0 6m1 4q5 1 5 6',
  scan: 'M3 9V4h5m8 0h5v5M3 15v5h5m8 0h5v-5M4 12h16',
  camera: 'M3 7h4l2-3h6l2 3h4v13H3ZM16 13a4 4 0 1 0-8 0a4 4 0 0 0 8 0',
  book: 'M12 6Q7 3 3 5v14q4-2 9 1 5-3 9-1V5q-4-2-9 1v14',
  edit: 'M5 15 16 4l4 4L9 19l-6 2zM14 6l4 4M14 20h7',
  chart: 'M5 19V9M11 19V4M17 19v-7M3 20h18',
  clock: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 6v6l4 2',
  screen: 'M3 4h18v13H3zM12 17v4M8 21h8',
  file: 'M5 3h9l5 5v13H5zM14 3v5h5M9 12h6M9 16h6',
  check: 'M5 4h14v16H5zM8 12l3 3 5-6',
  qr: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h3v3h4v4h-7z',
  add: 'M12 4v16M4 12h16',
  message: 'M4 5h16v12H8l-4 4z',
  settings: 'M4 6h16M4 12h16M4 18h16M9 4v4M15 10v4M8 16v4',
}

/** 生成跨端可显示的矢量图标。 */
export function icon(name?: string, dark = false) {
  if (!name || !paths[name]) return ''
  const color =
    (
      {
        edit: '#238fd5',
        file: '#238fd5',
        book: '#df881b',
        clock: '#df881b',
        check: '#65af32',
        chart: '#8974ed',
        screen: '#8974ed',
      } as Record<string, string>
    )[name] || (dark ? '#28f0d4' : '#039e8c')
  return (
    'data:image/svg+xml;charset=utf-8,' +
    encodeURIComponent(
      `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8"><path d="${paths[name]}"/></svg>`,
    )
  )
}
