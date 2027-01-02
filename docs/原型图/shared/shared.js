// 所有交互仅在当前原型窗口生效。刷新恢复示例数据。
const app = document.querySelector('#app'),
  modal = document.querySelector('#modal'),
  toast = document.querySelector('#toast')
const icons = {
  sparkle: 'M10 4l2.4 7.6L20 14l-7.6 2.4L10 24l-2.4-7.6L0 14l7.6-2.4z M19 1v6 M16 4h6',
  home: 'M3 10 12 3l9 7v11H3z M9 21v-8h6v8',
  desk: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
  users:
    'M15 20v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2M8.5 3a3.5 3.5 0 1 0 .01 0M16 3a3.5 3.5 0 0 1 0 7M17 13q5 1 5 7',
  person: 'M12 3a4 4 0 1 0 .01 0 M4 21a8 7 0 0 1 16 0',
  building: 'M3 21V8l9-5 9 5v13H3M10 21v-6h4v6M7 11h1m4 0h.01m4 0h1',
  book: 'M12 6q-5-3-10-1v14q6-2 10 1 4-3 10-1V5q-5-2-10 1v14',
  file: 'M14 2H5v20h14V7z M14 2v6h5M8 12h8M8 16h5',
  list: 'M8 5h12M8 12h12M8 19h12M3 5h.5M3 12h.5M3 19h.5',
  exam: 'M8 4H4v18h16V4h-4M8 2h8v5H8zM8 14l3 3 5-6',
  edit: 'M14 5l5 5M3 21l5-1 14-14-5-5L3 15z',
  chart: 'M3 3v18h19M7 16v-5m6 5V5m6 11V8',
  trend: 'M2 17l7-7 4 4 9-10M15 4h7v7',
  bell: 'M3 18h18l-2-4v-4a7 7 0 0 0-14 0v4zM10 21q2 2 4 0M12 1v2',
  search: 'M10 3a7 7 0 1 0 .01 0M15 15l6 6',
  scan: 'M3 8V3h5m8 0h5v5M3 16v5h5m8 0h5v-5M2 12h20M8 7h8m-8 10h8',
  qr: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h3v3h4m0-3h.01M14 21h3m4 0h.01',
  camera: 'M3 7h4l2-3h6l2 3h4v13H3zM12 9a4 4 0 1 0 .01 0',
  phone: 'M7 2h10q2 0 2 2v16q0 2-2 2H7q-2 0-2-2V4q0-2 2-2zM11 18h2',
  monitor: 'M2 4h20v13H2zM12 17v4m-5 0h10',
  fold: 'M3 5h18M3 19h18M11 10h10m-10 4h10M7 9l-3 3 3 3',
  full: 'M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6',
  moon: 'M20 15A9 9 0 0 1 9 3a9.5 9.5 0 1 0 11 12z',
  sun: 'M12 7a5 5 0 1 0 .01 0M12 1v2m0 18v2M1 12h2m18 0h2M4 4l2 2m12 12 2 2M4 20l2-2M18 6l2-2',
  down: 'M6 9l6 6 6-6',
  next: 'M9 5l7 7-7 7',
  back: 'M15 5l-7 7 7 7',
  close: 'M5 5l14 14M5 19 19 5',
  plus: 'M12 4v16M4 12h16',
  check: 'M4 12l5 5L20 6',
  ok: 'M12 2a10 10 0 1 0 .01 0M7 12l3 3 7-7',
  clock: 'M12 2a10 10 0 1 0 .01 0M12 6v6l4 2',
  cal: 'M3 5h18v16H3zM8 3v5m8-5v5M3 10h18M8 15h2m4 0h2',
  reload: 'M20 4v6h-6M20 10a8 8 0 1 0-1 7',
  send: 'M2 10 22 2l-8 20-3-9zM11 13 22 2',
  export: 'M12 2v14m-5-5 5 5 5-5M3 16v5h18v-5',
  upload: 'M12 16V2m-5 5 5-5 5 5M3 16v5h18v-5',
  print: 'M6 8V2h12v6M6 18H2V8h20v10h-4M6 14h12v8H6zM17 11h1',
  lock: 'M5 10h14v11H5zM8 10V6a4 4 0 1 1 8 0v4M12 15v2',
  cap: 'M1 9l11-5 11 5-11 5zM5 11v6q7 5 14 0v-6M22 10v7',
  mark: 'M5 3h14v19l-7-5-7 5z',
  filter: 'M3 4h18l-7 9v6l-4 2v-8z',
  flag: 'M4 22V3q4-2 8 0t8 0v11q-4 2-8 0t-8 0',
  swap: 'M3 8h18l-5-5M21 16H3l5 5',
  target: 'M12 2a10 10 0 1 0 .01 0M12 7a5 5 0 1 0 .01 0M12 12h.01',
  link: 'M9 8l3-3a5 5 0 1 1 7 7l-3 3M8 9l-3 3a5 5 0 0 0 7 7l3-3M8 16l8-8',
  star: 'M12 2l3 7 7 1-5 5 1 7-6-4-6 4 1-7-5-5 7-1z',
  cloud: 'M7 19a5 5 0 0 1-1-10A7 7 0 0 1 20 11a4 4 0 0 1-1 8H7M9 13l2 2 4-4',
}
function ico(name, size = 18) {
  return `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[name]}"/></svg>`
}
const esc = (t) =>
  String(t).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;')
const btn = (text, action, cls = '', icon = '') =>
  `<button type="button" class="btn ${cls}" data-act="${action}">${icon ? ico(icon, 16) : ''}${text}</button>`
const ib = (icon, action, label) =>
  `<button type="button" class="ib" data-act="${action}" aria-label="${label}" title="${label}">${ico(icon, 19)}</button>`
const link = (text, action) => btn(text, action, 'text')
const badge = (s, tone = '') => `<span class="tag ${tone}">${s}</span>`
const tile = (icon, tone = '') => `<span class="tile ${tone}">${ico(icon, 20)}</span>`
const select = (items, key = '', v = '') =>
  `<select aria-label="${key || items[0]}" data-field="${key}">${items.map((x) => `<option ${x === v ? 'selected' : ''}>${x}</option>`).join('')}</select>`
const field = (name, input) => `<label class="field"><span>${name}</span>${input}</label>`
const input = (v = '', p = '请输入', name = '') => `<input name="${name}" value="${v}" placeholder="${p}">`
const note = (msg, tone = '') => `<div class="notice ${tone}">${ico('bell', 15)}<span>${msg}</span></div>`
const bar = (score, tone = '') => `<div class="bar ${tone}"><i style="width:${score}%"></i></div>`
const row = (title, body) => `<div class="row"><span class="muted">${title}</span><b>${body}</b></div>`
const panel = (title, body, right = '') =>
  `<section class="card">${title ? `<div class="cap"><h3>${title}</h3>${right}</div>` : ''}<div class="pad">${body}</div></section>`
const clockText = (x) => [Math.floor(x / 60), x % 60].map((t) => String(t).padStart(2, '0')).join(':')
const role = document.body.dataset.role
const admin = role === 'admin'
const parentApp = role === 'parent'
const home = admin ? 'report/desk' : parentApp ? 'm/today' : 'm/teacher'
const gradeRoute = admin ? 'answer/grading' : 'm/grade'
let route = '',
  stack = []

const state = {
  dark: false,
  fold: false,
  group: '班级管理',
  tabs: ['report/desk'],
  filters: {},
  page: 1,
  get classes() {
    return parentApp ? ['五年级（2）班', '五年级（1）班', '四年级（3）班'] : rooms.map((r) => r.name)
  },
  groupIndex: 0,
  subject: '数学',
  teacher: '陈老师',
  get names() {
    return parentApp ? this.defaultNames : room()?.names || []
  },
  defaultNames:
    '林知夏 沈子墨 顾安然 周景明 许可欣 陆星辰 王梓涵 江小满 李昊宇 许诺 夏天 张子轩 许诺 陈乐 徐一帆 韩思齐 罗嘉宁 刘雨桐 宋嘉树 周沐阳 赵明远 熊可儿 吴昕然 叶向阳 姜浩南 沈亦凡 马可 胡一鸣 方泽宇 童心'.split(
      ' ',
    ),
  kids: ['林知夏', '林小禾'],
  grades: ['五年级', '二年级'],
  kid: 0,
  kind: parentApp ? '家长' : '老师',
  // 家庭关系决定扫码用途，已有家庭的家长仍可给孩子关联多个班级。
  get scan() {
    return !parentApp ? '加入协作' : this.familyRole === 'none' ? '加入家庭' : '关联班级'
  },
  joined: {},
  collaborating: false,
  requests: [
    ['许妈妈', '许诺', '未填写', '同名待核对'],
    ['江爸爸', '江小满', '08', '待审核'],
    ['徐妈妈', '徐一帆', '15', '待审核'],
    ['林爸爸', '林知夏', '01', '已通过'],
    ['陈妈妈', '陈乐', '14', '已拒绝'],
    ['陆爸爸', '陆星辰', '06', '已撤回'],
  ],
  title: '多边形的面积 · 巩固练习',
  photos: [],
  gradeIndex: 3,
  marks: [20, 20, 20, 5, 20],
  get status() {
    return this.receipts[0]
  },
  set status(value) {
    this.receipts[0] = value
  },
  receipts: Array.from({ length: 30 }, (_, i) =>
    i === 0 || i >= 27 ? '待提交' : i <= 8 ? '待批改' : i <= 10 ? '待复核' : '已完成',
  ),
  channels: {},
  marksByStudent: {},
  results: {},
  released: [true, true, false],
  purpose: '邀请家长',
  codes: {},
  invitedChild: 0,
  locked: false,
  answers: [],
  question: 0,
  flags: [],
  exam: false,
  picked: [0, 1, 2, 3, 4],
  channel: '家庭练习',
  task: '三角形的面积',
  family: '林家小院',
  familyRole: 'owner',
  sampleFamily: true,
  get sampleChild() {
    return this.sampleFamily && this.kid < 2
  },
  get linked() {
    return this.sampleFamily && this.kid === 0
  },
  plans: [],
  weekDay: 1,
  measure: '提交率',
}
const cls = () => state.classes[state.groupIndex],
  kid = () => state.kids[state.kid]
// 收取进度按当前演示窗口计算，未关联的学生可以在线下交卷。
const waiting = () => state.receipts.filter((s) => s === '待提交').length
const submittedCount = () => state.receipts.length - waiting()
const toGrade = () => state.receipts.filter((s) => s === '待批改').length
const channelFor = (i) => state.channels[i] || ['家长拍照', '老师纸质收取', '学生在线'][i % 3]
function receive(i, channel, score) {
  if (state.receipts[i] !== '待提交') return
  state.channels[i] = channel
  state.receipts[i] = score == null ? '待批改' : '已完成'
  if (score != null) state.results[i] = score
}
const number = (i) => String(i + 1).padStart(2, '0')
const mathExamples = [
  [
    '一个三角形的底是 8 cm，高是 6 cm，它的面积是多少？',
    ['14 cm²', '24 cm²', '36 cm²', '48 cm²'],
    1,
    '三角形面积 = 底 × 高 ÷ 2。代入后得到 8 × 6 ÷ 2 = 24（cm²）。',
  ],
  [
    '一个平行四边形的底是 9 cm，高是 5 cm，它的面积是多少？',
    ['14 cm²', '22.5 cm²', '45 cm²', '90 cm²'],
    2,
    '平行四边形面积 = 底 × 高，9 × 5 = 45（cm²）。',
  ],
  [
    '一个梯形的上底为 4 m，下底为 8 m，高为 3 m，面积是多少？',
    ['18 m²', '12 m²', '24 m²', '36 m²'],
    0,
    '两底相加再乘高，最后除以 2，得到 18 m²。',
  ],
  [
    '一个三角形的面积是 36 cm²，底是 9 cm，高是多少？',
    ['3 cm', '4 cm', '6 cm', '8 cm'],
    3,
    '把三角形面积乘 2 再除以底，36 × 2 ÷ 9 = 8（cm）。',
  ],
  [
    '等底等高的三角形与平行四边形，前者面积是后者的几分之几？',
    ['四分之一', '二分之一', '三分之一', '一样大'],
    1,
    '两个完全相同的三角形可以拼成一个等底等高的平行四边形。',
  ],
]
const mathPoints = ['三角形的面积', '平行四边形的面积', '梯形的面积', '已知面积求高', '等底等高的图形']
let examples = mathExamples,
  points = mathPoints
// 未关联班级的二年级孩子使用自己的练习和报告样本。
const timeExamples = [
  [
    '钟面上，分针指向 6，时针在 8 和 9 之间，现在是几时？',
    ['8 时整', '8 时 30 分', '9 时整', '9 时 30 分'],
    1,
    '分针指向 6 表示过了 30 分。时针刚过 8，所以是 8 时 30 分。',
  ],
  [
    '1 小时等于多少分钟？',
    ['30 分钟', '45 分钟', '60 分钟', '100 分钟'],
    2,
    '分针走一圈是 60 分钟，时针正好走一大格。',
  ],
  [
    '分针从 12 走到 3，走了几分钟？',
    ['15 分钟', '3 分钟', '12 分钟', '30 分钟'],
    0,
    '每一大格是 5 分钟，走 3 大格共 15 分钟。',
  ],
  [
    '小禾 8 时 10 分开始读书，读了 20 分钟，结束时是几点？',
    ['8 时整', '8 时 20 分', '8 时 25 分', '8 时 30 分'],
    3,
    '10 分加 20 分是 30 分，结束时是 8 时 30 分。',
  ],
  [
    '从下午 2 时到下午 4 时，一共经过了多长时间？',
    ['1 小时', '2 小时', '3 小时', '4 小时'],
    1,
    '4 减 2 等于 2，共经过 2 小时。',
  ],
]
const timePoints = ['认识时间', '时与分', '读钟面', '计算结束时间', '经过的时间']
const familyExamples = () => (state.grades[state.kid] === '二年级' ? timeExamples : examples)
const familyPoints = () => (familyExamples() === timeExamples ? timePoints : points)
function triangle() {
  return `<svg class="triangle" viewBox="0 0 280 148" aria-label="底 8 厘米，高 6 厘米的三角形"><path d="M30 118 108 14 249 118Z" fill="var(--soft)" stroke="var(--p)" stroke-width="2"/><path d="M108 14V118" stroke="var(--p)" stroke-width="1.6" stroke-dasharray="4 4"/><path d="M108 107h11v11" fill="none" stroke="var(--p)"/><g fill="currentColor" font-size="13"><text x="116" y="78">6 cm</text><text x="120" y="140">8 cm</text></g></svg>`
}
function paper(showResults = false, marked = showResults) {
  const editing = ['homework/edit', 'exam/compose'].includes(route)
  const content = route === 'm/print' ? familyExamples() : examples
  const order = editing ? state.picked : content.map((_, i) => i)
  const name = route === 'm/photo' ? kid() : state.names[state.gradeIndex]
  const title =
    route === 'm/print'
      ? '家庭纸笔练习'
      : state.again && route === 'm/photo'
        ? '小数乘除法 · 易错题订正'
        : state.title
  return `<article class="sheet"><h3>${title}</h3><p>${parentApp ? (content === timeExamples ? '二年级数学' : '五年级数学') : room().grade + state.subject}　　姓名　${showResults ? name : '____________'}　</p>
${order.map((i, j) => `<div>${j + 1}．${content[i][0]}${content === mathExamples && i === 0 ? triangle() : ''}<p>${content[i][1].map((o, j) => 'ABCD'[j] + '. ' + o).join('　　 ')}</p>${showResults ? `<em>答　${!parentApp && science() ? content[i][1][i === 3 ? 1 : content[i][2]] : ['8 × 6 ÷ 2 = 24 cm²', '9 × 5 = 45 cm²', '(4 + 8) × 3 ÷ 2 = 18 m²', '36 ÷ 9 = 4 cm', '二分之一'][i]}</em>${marked ? `<strong class="${state.marks[i] === 20 ? '' : 'red'}">${state.marks[i] === 20 ? '✓' : '×'}</strong>` : ''}` : ''}</div>`).join('')}</article>`
}
let noticeTimer
function message(text) {
  toast.textContent = text
  toast.classList.add('show')
  clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => toast.classList.remove('show'), 2200)
}
function dialog(title, body, actions = '', width = 490) {
  modal.className = ''
  modal.style.setProperty('--width', width + 'px')
  modal.innerHTML = `<header><h3>${title}</h3>${ib('close', 'close', '关闭')}</header><div class="dialogBody">${body}</div>${actions ? `<footer>${actions}</footer>` : ''}`
  if (!modal.open) modal.showModal()
  modal.querySelector('.dialogBody').scrollTop = 0
}
const confirmButtons = (text, action) => btn('取消', 'close') + btn(text, action, 'primary')
function verify(title, detail, action, text = '确认') {
  dialog(title, detail, confirmButtons(text, action))
}
function done(msg) {
  modal.close()
  render(true)
  message(msg)
}
function go(id) {
  modal.close()
  if (route === id) render()
  else location.hash = id
}
function chart(values, labels, compact = false) {
  const w = compact ? 325 : 660,
    h = compact ? 140 : 202,
    base = h - 27,
    x = (i) => 36 + (i * (w - 58)) / (values.length - 1),
    y = (v) => base - ((v - 40) / 60) * (base - 22)
  const path = values.map((n, i) => (i ? 'L' : 'M') + x(i) + ' ' + y(n)).join(' ')
  return `<svg class="graph" viewBox="0 0 ${w} ${h}" role="img" aria-label="${values.join('%、')}%"><defs><linearGradient id="area" x2="0" y2="1"><stop stop-color="var(--p)" stop-opacity=".2"/><stop offset="1" stop-color="var(--p)" stop-opacity=".01"/></linearGradient></defs>
${[40, 60, 80, 100].map((v) => `<path d="M36 ${y(v)}H${w - 20}" stroke="var(--line)" stroke-dasharray="4 4"/><text x="0" y="${y(v) + 4}">${v}%</text>`).join('')}
<path d="${path} V${base}H36Z" fill="url(#area)"/><path d="${path}" stroke="var(--p)" fill="none" stroke-width="2.6"/>
${values.map((n, i) => `<circle cx="${x(i)}" cy="${y(n)}" r="3.7" fill="var(--bg)" stroke="var(--p)" stroke-width="2"><title>${labels[i]} · ${n}%</title></circle><text x="${x(i)}" y="${h - 5}" text-anchor="middle">${labels[i]}</text>${i === values.length - 1 ? `<text x="${x(i)}" y="${y(n) - 10}" style="fill:var(--p);font-weight:600" text-anchor="middle">${n}%</text>` : ''}`).join('')}</svg>`
}
