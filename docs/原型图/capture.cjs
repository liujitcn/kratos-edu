// 独立的文档截图命令。浏览原型无需安装 Playwright。
const { mkdir } = require('node:fs/promises')
const { join } = require('node:path')
const { pathToFileURL } = require('node:url')
const { chromium } = require('playwright-core')

const firstFamily = '?family=none#m/family'
const joinedFamily = '?family=member#m/family'
const familyTask = ['m/today', 'start', 'handoff:m/task']
const schoolTask = ['m/school', 'school:0', 'handoff:m/task']
const deskTask = ['exam/candidates', 'school:0', 'handoff:study/task']
// 受限页面需要经过成人交接，业务弹窗沿真实按钮路径打开。
const mobileDark = ['m/settings', 'baseThemeMenu', 'baseChooseTheme:深色']
const memberScenes = {
  profile: ['m/me', 'm/profile'],
  settings: ['m/me', 'm/settings'],
  password: ['m/settings', 'm/password'],
  'settings-dark': mobileDark,
  'message-archived': ['m/messages', 'baseArchive:system', 'baseArchiveOK:system', 'baseView:已归档'],
}
const scenes = {
  admin: {
    'notification-panel': ['report/desk', 'baseNotifications'],
    'message-inbox': ['report/desk', 'baseNotifications', 'baseAllMail'],
    'message-detail': ['message/inbox', 'baseOpen:room0-family'],
    'user-menu': ['report/desk', 'baseUserMenu'],
    profile: ['report/desk', 'baseUserMenu', 'profile'],
    'profile-edit': ['profile', 'baseEdit'],
    'profile-security': ['profile', 'baseTab:security'],
    'profile-password': ['profile', 'baseTab:password'],
    'profile-session': ['profile', 'baseTab:session'],
    'profile-log': ['profile', 'baseTab:login-log'],
    'theme-settings': ['report/desk', 'baseAppearance'],
    'classroom-create': ['classroom/list', 'new'],
    'classroom-head': ['classroom/list', 'setHead:0'],
    'report-weekly': ['report/class', 'weekly'],
    'report-readonly': ['report/class', 'reportScope:英语'],
    'report-subject': ['report/class', { 班级: '五年级（2）班' }],
    'report-science': ['report/class', { 班级: '六年级（1）班', 学科: '科学' }],
    'classroom-roster-import': ['classroom/roster/import', 'import'],
    'question-import': ['question/import', 'import'],
    'classroom-confirm': ['classroom/applications', 'approve:0'],
    'classroom-projection': ['classroom/invite', 'project'],
    'homework-publish': ['homework/edit', 'publish'],
    'answer-release': ['answer/result', 'release'],
    'answer-suggestion': ['answer/grading', 'suggest'],
    'question-review-item': ['question/import', 'review:4'],
    'report-desk-dark': ['report/desk', 'baseAppearance', 'baseToggle:dark', 'close'],
    'exam-device': [...deskTask, 'study/quiz', 'answer:1'],
  },
  parent: {
    scan: ['m/family', 'm/scan'],
    ...memberScenes,
    messages: ['m/today', 'm/messages'],
    message: ['m/messages', 'baseOpen:homework'],
    'family-first': [firstFamily],
    'family-create': [firstFamily, 'familyNew'],
    'family-created': [firstFamily, 'familyNew', { familyName: '清风小家' }, 'familySave'],
    'family-scan': [firstFamily, 'm/scan'],
    'family-preview': [firstFamily, 'm/scan', 'm/apply'],
    'family-pending': [firstFamily, 'm/scan', 'm/apply', 'apply'],
    'family-member': [joinedFamily],
    'family-leave': [joinedFamily, 'm/members', 'leaveFamily'],
    'family-dissolve': ['m/members', 'dissolve'],
    'family-conflict': ['m/scan', 'familyCode'],
    apply: ['m/scan', 'm/apply'],
    photo: ['m/photo', 'addPhoto'],
    'family-only': ['m/today', 'switchChild', 'child:1'],
    application: ['m/me', 'm/links', 'm/scan', 'm/apply', 'apply'],
    'today-dark': [...mobileDark, 'mBack', 'm/today'],
    task: familyTask,
    quiz: [...familyTask, 'm/quiz'],
    'practice-feedback': [...familyTask, 'm/quiz', 'answer:1'],
    check: [...familyTask, 'm/quiz', 'answer:1', 'jump:1', 'answer:2', 'flag', 'm/check'],
    explain: [...familyTask, 'm/explain'],
    'ai-explain': [...familyTask, 'm/explain', 'explainItem'],
    lock: [...familyTask, 'm/quiz', 'm/check', 'finish'],
  },
  teacher: {
    'class-head': ['m/class', 'setHead:0'],
    'class-vacant': ['m/class', 'setHead:0', { headTeacher: '' }, 'headSave:0'],
    'analysis-weekly': ['m/analysis', 'weekly'],
    'analysis-readonly': ['m/analysis', 'reportScope:英语'],
    'analysis-subject': ['m/analysis', { 班级: '五年级（2）班' }],
    'analysis-science': ['m/analysis', { 班级: '六年级（1）班', 学科: '科学' }],
    scan: ['m/class', 'm/scan'],
    ...memberScenes,
    messages: ['m/teacher', 'm/messages'],
    message: ['m/messages', 'baseOpen:room0-family'],
    'desk-dark': [...mobileDark, 'mBack', 'm/teacher'],
    'new-class': ['m/class', 'createClass'],
    'new-student': ['m/roster', 'studentNew'],
    paper: ['m/collect', 'paper:0'],
    confirm: ['m/queue', 'approve:0'],
    release: ['m/collect', 'release'],
    'ai-suggest': ['m/grade', 'suggest'],
    task: schoolTask,
    exam: [...schoolTask, 'm/quiz', 'answer:1'],
    lock: [...schoolTask, 'm/quiz', 'm/check', 'finish'],
  },
}

async function captureRole(browser, role) {
  const admin = role === 'admin'
  const root = join(__dirname, admin ? 'admin' : 'mobile')
  const base = pathToFileURL(join(root, admin ? 'index.html' : role + '.html')).href
  const output = join(root, 'screens')
  await mkdir(output, { recursive: true })
  const page = await browser.newPage({ locale: 'zh-CN', deviceScaleFactor: 1 })
  page.setDefaultTimeout(5000)
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  page.on('requestfailed', (r) => errors.push(r.url()))
  await page.goto(base)
  const routes = await page.evaluate(() => (admin ? Object.keys(pages) : Object.keys(views).map((v) => 'm/' + v)))
  const shots = Object.fromEntries(
    routes.map((r) => [admin ? r.replaceAll('/', '-') : r === 'm/teacher' ? 'desk' : r.slice(2), [r]]),
  )
  Object.assign(shots, scenes[role])
  const width = admin ? 1440 : 390,
    height = admin ? 960 : 910
  for (const [name, [start, ...actions]] of Object.entries(shots)) {
    const file = (admin ? '' : role + '-') + name + '.png'
    try {
      await page.setViewportSize({ width, height })
      await page.goto('about:blank')
      const url = new URL(start.startsWith('?') ? start : '#' + start, base)
      await page.goto(url.href)
      await page.waitForFunction((id) => route === id, url.hash.slice(1))
      for (const action of actions) {
        if (typeof action === 'object') {
          for (const [field, value] of Object.entries(action)) {
            if (field === 'headTeacher') await page.locator(`[name="headTeacher"][value="${value}"]`).check()
            else if (['班级', '学科'].includes(field))
              await page.locator(`select[data-field="${field}"]`).selectOption({ label: value })
            else await page.locator(`[name="${field}"]`).fill(value)
          }
          continue
        }
        await page.locator(`[data-act="${action}"]:visible`).last().click()
        await page.waitForFunction(() => location.hash.slice(1) === route)
      }
      await page.waitForSelector('#toast.show', { state: 'detached' })
      // 同时核对底座页面的实际内容，避免把重定向、空白页或越权入口写入图册。
      await page.evaluate((scene) => {
        if (
          scene === 'message' &&
          (!document.querySelector('.mailDetail [data-act^="baseVisit:"]') || !inbox.read.get(inbox.current))
        )
          throw new Error('消息详情未打开或已读未回写')
        if (scene === 'message-archived' && !document.querySelector('[data-act="baseRestore:system"]'))
          throw new Error('已归档列表缺少恢复操作')
        if (scene === 'message-detail' && !document.querySelector('.drawer .mailDetail'))
          throw new Error('缺少消息抽屉')
        if (scene === 'settings-dark' && (!state.dark || !document.querySelector('.settingGroup')))
          throw new Error('未切换设置页深色外观')
        if (state.locked && document.querySelector('#app .dock,#app .tools,#app [data-act^="base"]'))
          throw new Error('学生模式包含成人入口')
      }, name)
      if (['report/class', 'm/analysis'].includes(start)) {
        await page.locator('main').evaluate((main, scene) => {
          const content = main.innerText
          const list = main.querySelector('select[data-field="学科"]')
          if (scene.endsWith('-subject') || scene.endsWith('-science')) {
            if (/综合周报|作业负担|各科均分|学科差距|最高科|跨科/.test(content) || main.querySelector('.subjects'))
              throw new Error('任课老师出现跨科数据')
            if (scene.endsWith('-subject') && (list || !content.includes('数学')))
              throw new Error('单科应固定为数学')
            if (
              scene.endsWith('-science') &&
              (list?.value !== '科学' || list.options.length !== 2 || !content.includes('串联电路'))
            )
              throw new Error('多科授权或科学样例错误')
          } else if (scene.endsWith('-readonly')) {
            if (!content.includes('英语学情只读') || content.includes('布置再练'))
              throw new Error('非任教学科只读提示或操作错误')
          } else if (
            !content.includes('各科均分趋势') ||
            !content.includes('作业负担') ||
            !content.includes('重点关注')
          )
            throw new Error('班主任综合学情不完整')
        }, name)
      }
      await page.evaluate(async () => {
        await document.fonts.ready
        await Promise.all([...document.images].map((img) => img.decode()))
      })
      if (!(await page.locator('dialog[open]').count())) {
        const extra = await page.locator('main').evaluate((el) => el.scrollHeight - el.clientHeight)
        if (extra > 0) await page.setViewportSize({ width, height: height + extra })
        await page.evaluate(() => {
          document.querySelector('main').scrollTop = 0
        })
      }
      // 检查移动页的标题和左侧操作都在微信系统胶囊之外。
      if (!admin) {
        await page.locator('.navBar').evaluate((nav) => {
          const left = nav.querySelector('.mpCapsule').getBoundingClientRect().left
          const title = nav.querySelector('b')
          if (
            title.scrollWidth > title.clientWidth ||
            [...nav.querySelectorAll('b, button')].some((el) => el.getBoundingClientRect().right > left)
          )
            throw new Error('标题被截断或导航栏占用了微信胶囊区域')
          if (nav.querySelector('[data-act]:not([data-act="mBack"]):not([data-act="leave"]), #timer'))
            throw new Error('仅允许返回或结束学习出现在小程序导航栏内')
        })
      }
      await page.mouse.move(width / 2, 1)
      if (errors.length) throw new Error(errors.join('\n'))
      await page.screenshot({ path: join(output, file), animations: 'disabled' })
      if (name === 'application') {
        await page.locator('[data-act="mBack"]').click()
        await page.waitForFunction(() => route === 'm/me')
      }
    } catch (error) {
      throw new Error(file + ' 截图失败', { cause: error })
    }
  }
  await page.close()
  console.log(`${role} 已截取 ${routes.length} 个常规页面，共 ${Object.keys(shots).length} 张原型图。`)
}

// 可只更新指定端的图册，避免移动端调整时重写管理端截图。
async function capture() {
  const selected = process.argv.slice(2)
  const roles = selected.length ? selected : Object.keys(scenes)
  for (const role of roles) {
    if (!Object.hasOwn(scenes, role)) throw new Error('未知原型入口 ' + role)
  }
  const browser = await chromium.launch({ channel: 'chrome', headless: true })
  try {
    for (const role of roles) await captureRole(browser, role)
  } finally {
    await browser.close()
  }
}
capture().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
