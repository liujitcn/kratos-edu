const parentTabs = [
  ['today', '今日', 'home'],
  ['homework', '作业', 'file'],
  ['practice', '练习', 'edit'],
  ['messages', '消息', 'message'],
  ['me', '我的', 'person'],
]
const teacherTabs = [
  ['teacher', '工作台', 'desk'],
  ['class', '班级', 'users'],
  ['analysis', '学情', 'chart'],
  ['messages', '消息', 'message'],
  ['me', '我的', 'person'],
]
function activeTabs() {
  if (parentApp) return state.kids.length ? parentTabs : [['family', '家庭', 'home'], ...parentTabs.slice(-2)]
  return teacherTabs.filter(([id]) => teacherAllowed('m/' + id))
}
const views = {
  ...(parentApp
    ? {
        today: '今日学习',
        homework: '我的作业',
        practice: '家庭练习',
        report: '学习报告',
        family: '我的家庭',
        detail: '作业详情',
        photo: '拍照代交',
        feedback: '订正与反馈',
        exams: '考试日历',
        links: '我的班级与申请',
        children: '孩子档案',
        members: '家庭成员',
        familyqr: '邀请家长',
        familyapply: '家庭申请',
        plan: '安排练习',
        print: '纸笔练习',
        mistakes: '错题与复习',
        week: '每周报告',
      }
    : {
        teacher: '教学工作台',
        class: '我的班级',
        collect: '收取与批改',
        analysis: '班级学情',
        invite: '邀请与投屏',
        queue: '家校申请',
        roster: '学生花名册',
        grade: '作业批改',
        correct: '订正复核',
        individual: '单生学情',
        school: '学校设备',
      }),
  scan: '扫一扫',
  apply: parentApp ? '关联班级' : '加入协作',
  me: '我的',
  messages: '消息',
  message: '消息详情',
  profile: '个人信息',
  settings: '设置',
  password: '重置密码',
}
const studyTitles = {
  task: '今日任务',
  quiz: '在线答题',
  check: '交卷核对',
  explain: '讲评与复习',
  lock: '成人验证',
}
const block = (title, more = '') => `<div class="block between"><h3>${title}</h3>${more}</div>`
const shortcut = (arr) =>
  `<div class="shortcuts card">${arr.map(([icon, t, to, tone]) => `<button data-act="${to}">${tile(icon, tone)}${t}</button>`).join('')}</div>`
function taskCard(icon, title, from, when, status, action, tone = '') {
  return `<button class="taskCard card" data-act="${action}">${tile(icon, tone)}<div><b>${title}</b><small>${from}</small><small>${ico('clock', 13)} ${when}</small></div>${statusTag(status)}</button>`
}
const switches = (items, v, action) =>
  `<div class="segment stretch">${items.map((t) => btn(t, action + ':' + t, t === v ? 'on' : '')).join('')}</div>`
const childHeader = () =>
  `<button class="child" data-act="switchChild"><span class="initial">${kid().slice(-1)}</span><div><h3>${kid()} ${ico('down', 14)}</h3><small>${!state.linked ? state.grades[state.kid] + ' · 家庭自主学习' : state.family + ' · ' + state.classes[0]}</small></div></button>`
const guardianNav = () => `<div class="between">${childHeader()}${btn('给孩子做题', 'start', 'soft', 'cap')}</div>`
// 按微信小程序的系统胶囊预留右侧空间，页面操作和倒计时不占用胶囊区。
function mobile() {
  const view = route.slice(2),
    restricted = isStudy(route)
  const tabs = activeTabs()
  const root = tabs.some((t) => t[0] === view)
  const title = restricted
    ? studyTitles[view]
    : view === 'apply' || (parentApp && view === 'scan')
      ? state.scan
      : memberTitle(view) || views[view]
  const left =
    root || view === 'lock' ? '' : restricted ? btn('结束', 'leave', 'text') : ib('back', 'mBack', '返回')
  const timer =
    (view === 'quiz' || view === 'check') && state.end
      ? `<div class="studyTime">${ico('clock', 15)}剩余时间 <b id="timer" role="timer"></b></div>`
      : ''
  const messages = restricted ? [] : notifications()
  const unread = unreadCount(messages)
  const dock = root
    ? `<nav class="dock">${tabs
        .map(([id, t, g]) => {
          const notify = id === 'messages' && unread > 0
          return `<button data-act="m/${id}" class="${view === id ? 'chosen' : ''}" ${notify ? `aria-label="${t}，${unread} 条未读消息"` : ''}>${notify ? `<span class="inboxBell">${ico(g, 22)}<i>${unread}</i></span>` : ico(g, 22)}${memberTitle(id) || t}</button>`
        })
        .join('')}</nav>`
    : ''
  const tools = restricted
    ? ''
    : `<div class="previewTools"><span><img width="23" src="../assets/logo.svg" alt="">　Kratos Edu　·　${state.kind}端</span>${ib(state.dark ? 'sun' : 'moon', 'theme', '切换明暗主题')}</div>`
  return `<div class="stage">${tools}<section class="mobile">
 <header class="navBar"><div>${left}</div><b>${title}</b><span class="mpCapsule" aria-hidden="true"><i></i><i></i></span></header>
 ${timer}<main>${mobilePage(view, messages, unread)}</main>
 ${dock}</section></div>`
}
function today() {
  const complete = state.status !== '待提交',
    other = !state.linked
  const count = !state.sampleChild ? 0 : other ? 1 : complete ? 2 : 1,
    total = (!state.sampleChild ? 0 : other ? 2 : 4) + state.plans.filter((p) => p.k === state.kid).length
  return `<section class="card summary">${guardianNav()}<div class="between days">${[28, 29, 30, 31, 1, 2, 3].map((n, i) => `<button data-act="day:${i}" class="${i === state.weekDay ? 'chosen' : ''}"><small>${'一二三四五六日'[i]}</small><b>${n}</b></button>`).join('')}</div></section>
 ${shortcut([other ? ['scan', '关联班级', 'm/scan'] : ['camera', complete ? '查看作业' : '拍照代交', complete ? 'm/detail' : 'm/photo', ''], ['edit', '安排练习', 'm/plan', 'blue'], ['book', '错题复习', 'm/mistakes', 'orange'], ['chart', '学习报告', 'm/report', 'violet']])}
 ${block(state.weekDay === 1 ? '今日任务' : '学习任务', `<small>${state.weekDay === 1 ? `已完成 ${count} / ${total}` : '按截止时间排序'}</small>`)}
 ${
   state.weekDay !== 1
     ? note('这一天暂无待办，可以安排一次家庭练习。') + primary('安排练习', 'm/plan')
     : !total
       ? note('今天还没有任务，可以安排家庭练习或扫码关联班级。')
       : `
 ${!other ? taskCard('file', state.title, state.classes[0] + ' · 陈老师', '今天 18:00 截止', state.status, 'm/detail', 'blue') : ''}
 ${state.plans
   .filter((p) => p.k === state.kid)
   .map((p) => taskCard('edit', p.t, state.family, p.desc, '待练习', 'start'))
   .join('')}
 ${!state.sampleChild ? '' : taskCard('edit', other ? '认识时间' : '三角形的面积 · 专项训练', '家庭练习 · 5 题', '今天 19:30 截止', '待练习', 'start')}
 ${!other ? taskCard('book', '小数乘除法 · 错题复习', '错题本 · 3 题', '今天 20:30 截止', '待复习', 'm/mistakes', 'orange') : ''}
 ${!state.sampleChild ? '' : taskCard('ok', '语文 · 词语积累', '家庭练习 · 10 题', '今天 07:45 完成', '已完成', 'm/report', 'green')}`
 }`
}
function phoneStats() {
  const subjects = familyPoints()
  return (
    panel(
      '近七日正确率',
      chart(state.kid ? [64, 70, 68, 74, 76, 85, 88] : [68, 72, 80, 74, 82, 86, 90], dates, true),
      badge('近 7 天'),
    ) +
    panel(
      '知识点掌握情况',
      subjects
        .slice(0, 3)
        .map(
          (p, i) =>
            `<div class="skill"><div class="between"><b>${p}</b>${[72, 84, 96][i]}%</div>${bar([72, 84, 96][i], i ? '' : 'orange')}</div>`,
        )
        .join(''),
    )
  )
}
function mobilePage(v, messages, unread) {
  if (memberRoutes.includes(route)) return mobileMember(v, messages, unread)
  const other = !state.linked
  const guardian = parentApp
  const owner = state.familyRole === 'owner'
  if (!guardian && !room() && !['scan', 'apply'].includes(v))
    return panel(
      '还没有班级',
      primary('新建班级', 'createClass') +
        btn('扫码加入协作', 'm/scan', 'wide', 'scan') +
        (state.collaborating ? link('撤回协作申请', 'withdraw:teacher') : ''),
    )
  const head = guardian || !room() ? '' : teacherHeader()
  const details =
    row('学习者', kid()) +
    row('来源', state.classes[0] + ' · 陈老师') +
    row('截止时间', '12 月 29 日 18:00') +
    row('当前轮次', v === 'feedback' ? '第 2 轮' : '第 1 轮')
  const names = state.names
  const created = !guardian && room()?.fresh
  if (created && ['teacher', 'collect', 'analysis', 'correct', 'school', 'grade', 'individual'].includes(v))
    return (
      head +
      panel(
        cls(),
        note(names.length ? '班级还没有发布教学任务。' : '请先在学生花名册中添加学生。') +
          primary('学生花名册', 'm/roster'),
      )
    )
  if (guardian && !state.sampleChild && v === 'mistakes')
    return note('还没有错题。') + primary('安排练习', 'm/plan')
  if (guardian && !state.sampleChild && ['report', 'week'].includes(v))
    return childHeader() + note('还没有学习记录，完成练习后再查看报告。') + primary('安排练习', 'm/plan')
  if (other && ['detail', 'photo', 'feedback'].includes(v))
    return childHeader() + note('请先为这个孩子关联班级。') + primary('扫码关联班级', 'm/scan')
  switch (v) {
    case 'today':
      return today()
    case 'homework': {
      const list = [
        [state.title, state.status, 'm/detail'],
        ['小数乘除法 · 易错题订正', state.corrected ? '待复核' : '待订正', 'm/feedback'],
        ['简易方程 · 单元练习', '已完成', 'm/report'],
      ]
      const results = list.filter((r) => !state.hwFilter || state.hwFilter === '全部' || state.hwFilter === r[1])
      return (
        childHeader() +
        (other
          ? note('还没有关联班级，扫码后可申请关联。') + primary('扫码关联', 'm/scan')
          : switches(['全部', '待提交', '待批改', '待订正', '已完成'], state.hwFilter || '全部', 'hwFilter') +
            (results
              .map(([name, s, to]) =>
                taskCard('file', name, state.classes[0] + ' · 陈老师', '今天 18:00 截止', s, to, 'blue'),
              )
              .join('') || note('暂无该状态的作业。')) +
            menuCard([['cal', '考试日历', 'm/exams']]))
      )
    }
    case 'detail':
    case 'feedback': {
      const correction = v === 'feedback'
      const submitted = correction ? state.corrected : state.status !== '待提交'
      return (
        panel(
          correction ? '小数乘除法 · 易错题订正' : state.title,
          details,
          statusTag(correction ? (submitted ? '待复核' : '待订正') : state.status),
        ) +
        panel(
          correction ? '老师反馈' : '作业要求',
          correction
            ? '请订正第 4 题，保留首轮作答，写清小数点移动的步骤。'
            : '请在练习本上写出计算过程，检查结果并标明面积单位。可以提交照片或交纸质作业。',
        ) +
        (correction
          ? row('第 1 轮', '85 分 · 已批改')
          : menuCard([['file', '查看题单', 'print', '5 题', 'blue']])) +
        (submitted
          ? note(
              state.status === '已完成' && !correction
                ? state.released[0] && state.released[2]
                  ? '老师已批改，本次得分 ' + state.results[0] + ' 分。'
                  : '老师已批改，成绩和讲评按发布权限开放。'
                : '已收取作业，等待老师处理。请勿重复提交。',
            )
          : primary(correction ? '上传订正照片' : '拍照代交', correction ? 'photoAgain' : 'm/photo', 'camera') +
            (correction ? '' : btn('给孩子在线作答', 'startHomework', 'wide', 'cap')))
      )
    }
    case 'photo':
      return (
        panel(
          state.again ? '小数乘除法 · 易错题订正' : state.title,
          row('孩子', kid()) + row('轮次', state.again ? '第 2 轮 · 订正' : '第 1 轮 · 首次提交'),
        ) +
        panel(
          '作业照片',
          `<div class="photos">${state.photos.map((n, i) => `<div class="photo"><button class="thumb" data-act="zoom">${paper(true, false)}</button><div class="between">第 ${i + 1} 页${i ? link('前移', 'move:' + i) : ''}${ib('close', 'removePhoto:' + i, '删除')}</div></div>`).join('')}<button class="photoAdd" data-act="addPhoto">${ico('camera', 28)}添加示例照片</button></div>`,
          '<small>' + state.photos.length + ' / 6</small>',
        ) +
        note('请检查照片是否清晰、页序是否正确。确认提交后老师才能收到。') +
        primary('确认提交', 'submitPhoto')
      )
    case 'exams':
      return other
        ? note('当前孩子暂无班级考试。')
        : block('12 月 30 日 · 周三') +
            taskCard(
              'cal',
              '数学单元测验',
              cls() + ' · 学校设备作答',
              '09:00 – 09:40',
              '待考',
              'examInfo',
              'blue',
            ) +
            block('已公布') +
            taskCard('exam', '语文阅读测验', '语文 · 纸质考试', '12 月 18 日', '92 分', 'examResult')
    case 'practice':
      return (
        guardianNav() +
        shortcut([
          ['edit', '安排练习', 'm/plan'],
          ['print', '纸笔练习', 'm/print', 'blue'],
          ['book', '错题复习', 'm/mistakes', 'orange'],
          ['chart', '练习报告', 'm/report', 'violet'],
        ]) +
        block('我的练习计划') +
        state.plans
          .filter((p) => p.k === state.kid)
          .map((p) => taskCard('edit', p.t, state.family, p.desc, '待练习', 'start'))
          .join('') +
        (!state.sampleChild
          ? state.plans.some((p) => p.k === state.kid)
            ? ''
            : note('还没有练习计划。') + primary('安排练习', 'm/plan')
          : panel(
              '每日数学练习',
              row('本周进度', '4 / 7 次') +
                bar(57) +
                '<hr>' +
                row('练习内容', state.grades[state.kid] + '上册 · 每日 5 题') +
                row('截止', '每天 19:30') +
                primary('开始今天的练习', 'start'),
              link('调整计划', 'm/plan'),
            ))
      )
    case 'plan':
      return (
        panel(
          '练习内容',
          field('孩子', select(state.kids, '孩子', kid())) +
            field('学科', subjectSelect()) +
            field(
              '教材',
              select(['人教版', '北师大版'].map((p) => p + ' · ' + state.grades[state.kid] + '上册')),
            ) +
            field('知识点', select(familyPoints(), '知识点')) +
            field('题量', select(['5 题', '10 题', '15 题'], '题量')) +
            field('难度', select(['中等', '容易', '较难'])),
        ) +
        panel(
          '时间安排',
          field('周期', select(['单次', '每日'], '周期')) + field('截止时间', '<input type="time" value="19:30">'),
        ) +
        primary('保存练习计划', 'savePlan')
      )
    case 'print':
      return (
        panel(
          '家庭纸笔练习',
          row('学习者', kid()) + row('题量', '5 题') + primary('查看无答案打印页', 'print', 'print'),
        ) +
        panel(
          '完成后核对',
          note('家长登记与自动评分分开统计。') +
            btn('查看核对页', 'keys', 'wide') +
            field('家长登记总分', '<input type="number" min="0" max="100" placeholder="请输入 0 到 100">') +
            primary('登记结果', 'record'),
        )
      )
    case 'mistakes':
      return (
        block('到期复习', badge('3 题', 'orange')) +
        familyPoints()
          .slice(0, 3)
          .map((p, i) =>
            taskCard(
              'book',
              p,
              '家庭练习 · ' + (state.causes?.[state.kid + ':' + i] || '待标注错因'),
              '上次练习 12 月 ' + (28 - i) + ' 日',
              '待复习',
              'mistake:' + i,
              'orange',
            ),
          )
          .join('') +
        primary('开始复习', 'startReview')
      )
    case 'analysis':
    case 'individual':
      return teacherReport()
    case 'report':
    case 'week':
      return (
        childHeader() +
        panel(
          v === 'week' ? '本周学习概况' : '学习概况',
          `<div class="triplet">${[
            ['84%', '首次正确率'],
            ['90%', '订正完成率'],
            ['92%', '新题正确率'],
          ]
            .map(([n, t]) => `<div><b>${n}</b><small>${t}</small></div>`)
            .join('')}</div>`,
          v === 'report' ? link('每周报告', 'm/week') : '<small>近 7 天</small>',
        ) +
        phoneStats() +
        note(
          other
            ? '本周完成 10 道新题。建议多练习读钟面和计算时间。'
            : '本周完成 24 道新题。建议加强三角形的面积，重点区分底和高。',
        ) +
        primary('安排同类再练', 'm/plan')
      )
    case 'family': {
      if (state.familyRole === 'none')
        return `
        <div class="familyIntro">${tile('home')}<h2>创建或加入家庭</h2><p>每位家长只能有一个家庭。<br>一个家庭可以添加多个孩子。</p></div>
        <button class="card familyChoice" data-act="familyNew">${tile('plus')}<span><b>创建家庭</b><small>为孩子建档，邀请家人一起管理</small></span>${ico('next', 16)}</button>
        <button class="card familyChoice" data-act="m/scan">${tile('scan', 'blue')}<span><b>扫码加入家庭</b><small>扫描家人出示的二维码，等待创建人审核</small></span>${ico('next', 16)}</button>`
      if (state.familyRole === 'pending')
        return (
          `<div class="familyIntro">${tile('clock', 'orange')}<h2>等待创建人审核</h2><p>申请在提交后 24 小时内有效。<br>撤回申请后可以重新选择。</p></div>` +
          panel('温暖小家', row('邀请人', '张妈妈') + row('授权范围', '1 个孩子'), statusTag('待审核')) +
          btn('撤回申请', 'withdraw:family', 'wide')
        )
      const members = state.sampleFamily ? (state.familyResult === '已通过' ? 3 : 2) : owner ? 1 : 2
      return (
        panel(
          state.family,
          state.kids.length
            ? childHeader()
            : owner
              ? '<p>先添加孩子，再安排练习或关联班级。</p>' + primary('添加孩子', 'childNew', 'plus')
              : note('请联系创建人授权孩子。'),
          badge(owner ? '创建人' : '受邀家长'),
        ) +
        menuCard([
          ['person', owner ? '孩子档案' : '授权孩子', 'm/children', state.kids.length + ' 人'],
          ['users', '家庭成员', 'm/members', members + ' 人', 'blue'],
          ...(owner && state.kids.length
            ? [
                ['qr', '邀请家长', 'm/familyqr'],
                [
                  'link',
                  '家庭申请',
                  'm/familyapply',
                  state.sampleFamily ? state.familyResult || '1 条待审核' : '暂无申请',
                  'orange',
                ],
              ]
            : []),
        ]) +
        (state.kids.length
          ? menuCard([
              ['scan', '扫码关联班级', 'm/scan'],
              [
                'building',
                '我的班级与申请',
                'm/links',
                state.joined[state.kid] || (other ? '未关联' : state.classes[0]),
                'blue',
              ],
            ])
          : '')
      )
    }
    case 'children':
      if (!owner)
        return panel(
          '授权孩子',
          state.kids.map((n, i) => row(n, state.grades[i])).join('') || note('请联系创建人授权孩子。'),
        )
      return (
        (state.kids.length
          ? menuCard(state.kids.map((n, i) => ['person', n, 'childEdit:' + i, state.grades[i]]))
          : '') +
        primary('添加孩子', 'childNew', 'plus') +
        note('仅需填写称呼和年级，孩子无需手机号。')
      )
    case 'members':
      if (!owner)
        return (
          panel(state.family, row('创建人', '张妈妈') + row(esc(account.name) + '（我）', '受邀家长')) +
          btn('退出家庭', 'leaveFamily', 'wide danger')
        )
      return (
        panel(
          '家庭成员',
          line('person', esc(account.name), 'profile', '创建人') +
            (state.sampleFamily ? line('person', '林爸爸', 'guardian', '管理权限', 'blue') : '') +
            (state.familyResult === '已通过'
              ? line('person', '王奶奶', 'guardian:grandma', '管理权限', 'blue')
              : ''),
        ) +
        (state.kids.length ? primary('邀请家长', 'm/familyqr') : '') +
        btn('解散家庭', 'dissolve', 'wide danger')
      )
    case 'familyqr':
      return invite(true, true)
    case 'familyapply':
      if (!state.sampleFamily) return note('暂无家庭申请。')
      return panel(
        '王奶奶',
        row('申请身份', '受邀家长') +
          row('管理范围', state.kids[0]) +
          row('申请状态', state.familyResult || '待审核') +
          (state.familyResult
            ? ''
            : btn('拒绝', 'familyResult:已拒绝') + btn('通过申请', 'familyResult:已通过', 'primary')),
      )
    case 'links':
      return (
        childHeader() +
        (other
          ? ''
          : panel(
              state.classes[0],
              row('关联孩子', kid()) + row('创建人', '陈老师') + link('解除我的关联', 'unlink'),
            )) +
        (state.joined[state.kid]
          ? panel('五年级（1）班', row('状态', state.joined[state.kid]) + link('撤回申请', 'withdraw'))
          : '') +
        primary('扫码关联班级', 'm/scan', 'scan')
      )
    case 'scan':
      return (
        (guardian ? '' : `<div class="segment stretch">${btn('加入协作', 'm/scan', 'on')}</div>`) +
        `<div class="scanner"><div>${ico('qr', 132)}</div>将邀请二维码放入框内</div>` +
        note('仅支持实时扫码。原型使用模拟镜头，不会开启相机。') +
        primary('模拟扫码成功', 'm/apply') +
        btn('演示过期二维码', 'invalid', 'wide') +
        (guardian && state.scan === '关联班级' ? btn('演示误扫家庭码', 'familyCode', 'wide') : '')
      )
    case 'apply':
      return (
        panel(
          state.scan === '加入家庭' ? '温暖小家' : guardian ? '五年级（1）班' : '六年级（3）班',
          row('邀请人', state.scan === '加入家庭' ? '张妈妈' : '王老师') +
            row('申请身份', guardian ? '家长' : '协作老师') +
            (state.scan === '关联班级'
              ? field('选择孩子', select(state.kids, '孩子', kid())) +
                field('班内姓名', input(kid(), '请输入姓名', 'claim')) +
                field('班内编号', input('', '可选'))
              : row('授权范围', guardian ? '1 个孩子' : '数学')),
        ) +
        note('申请 24 小时内有效，审批通过后才能访问。') +
        primary('提交申请', 'apply') +
        (state.scan === '加入家庭' ? btn('取消', 'm/family', 'wide') : '')
      )
    case 'teacher':
      return (
        head +
        `<div class="mMetrics">${[
          manageRoster()
            ? ['待核对', pending(), 'users', 'm/queue', '']
            : ['在读学生', names.length, 'users', 'm/roster', ''],
          ['未交', waiting(), 'clock', 'unsubmitted', 'orange'],
          ['待批改', toGrade(), 'edit', 'm/grade', 'blue'],
          ['待复核', 2, 'exam', 'm/correct', 'green'],
        ]
          .map(
            ([t, n, g, a, c]) =>
              `<button class="card" data-act="${a}">${tile(g, c)}<div><small>${t}</small><b>${n}</b></div></button>`,
          )
          .join('')}</div>` +
        shortcut([
          manageRoster() ? ['qr', '邀请家长', 'm/invite'] : ['chart', '学科分析', 'm/analysis'],
          ['users', '花名册', 'm/roster', 'blue'],
          ['file', '收取批改', 'm/collect', 'orange'],
          ['monitor', '学校设备', 'm/school', 'violet'],
        ]) +
        (isHead() ? menuCard([['chart', '全科学情', 'overview', '重点关注 ' + attention.length + ' 人']]) : '') +
        block('近期作业', link('全部作业', 'm/collect')) +
        panel(
          state.title,
          row('已交 ' + submittedCount() + ' / 30 人', Math.round((submittedCount() / 30) * 100) + '%') +
            bar((submittedCount() / 30) * 100) +
            '<hr><div class="between">' +
            link('催交 ' + waiting() + ' 人', 'remind') +
            btn('去批改', 'm/grade', 'primary') +
            '</div>',
          badge('收取中'),
        ) +
        panel('提交率趋势', chart(scores, dates, true))
      )
    case 'class':
      return (
        `<div class="between selectRow">${classSelect()}${btn('新建班级', 'createClass', 'soft', 'plus')}</div>` +
        (state.collaborating
          ? panel('六年级（3）班', row('协作申请', '待审核') + link('撤回申请', 'withdraw:teacher'))
          : '') +
        panel(
          '班级信息',
          row('我的职责', (isCreator() ? badge('创建人', 'violet') + ' ' : '') + roleTag()) +
            row('任教学科', mySubjects().join('、')) +
            row('班主任', room().head || '暂未指定') +
            (manageRoster() ? row('已关联家长的学生', names.filter((_, i) => isLinked(i)).length + ' 人') : '') +
            row('在读学生', names.length + ' 人'),
          isCreator() ? link('设置班主任', 'setHead:' + state.groupIndex) : '',
        ) +
        menuCard([
          ['users', '学生花名册', 'm/roster', names.length + ' 人'],
          ...(manageRoster()
            ? [
                ['qr', '邀请和投屏', 'm/invite'],
                ['link', '家校申请', 'm/queue', pending() + ' 条待办', 'orange'],
              ]
            : []),
          ['scan', '扫码加入协作', 'm/scan', '', 'blue'],
        ]) +
        panel(
          '任课老师',
          `<div class="staffList">${Object.entries(room().staff)
            .map(([name, courses]) =>
              row(
                name + (name === state.teacher ? '（我）' : ''),
                (name === room().head ? badge('班主任') + ' ' : '') + courses.join('、'),
              ),
            )
            .join('')}</div>`,
          '<small>创建人 · ' + room().owner + '</small>',
        ) +
        btn(isCreator() ? '解散班级' : '退出班级', 'endClass:' + state.groupIndex, 'wide danger')
      )
    case 'queue':
      if (!state.requests.length) return head + note('暂无家校申请。')
      return (
        head +
        menuCard(
          state.requests.map(([n, k, no, s], i) => [
            'person',
            n + ' · ' + k,
            'approve:' + i,
            s,
            s.includes('待') ? 'orange' : '',
          ]),
        )
      )
    case 'invite':
      return invite(true)
    case 'roster':
    case 'collect':
      return (
        head +
        (v === 'roster' && manageRoster() ? primary('添加学生', 'studentNew', 'plus') : '') +
        (v === 'collect'
          ? panel(
              state.title,
              progress(submittedCount()) +
                '<div class="shareLine">' +
                link('成绩与讲评设置', 'release') +
                '</div>',
              link('催交', 'remind'),
            ) + switches(['全部', '未交', '待批改', '待复核'], state.queueFilter || '全部', 'queueFilter')
          : '') +
        menuCard(
          names
            .slice(0, v === 'roster' ? names.length : state.receipts.length)
            .map((n, i) => {
              const s = state.receipts[i] === '待提交' ? '未交' : state.receipts[i]
              return v === 'roster'
                ? [
                    'person',
                    number(i) + '　' + n,
                    'rosterInfo:' + i,
                    !manageRoster() ? '查看学情' : !isLinked(i) ? '线下通知' : '已关联',
                  ]
                : [
                    'file',
                    number(i) + '　' + n,
                    (s === '未交' ? 'paper:' : s === '待复核' ? 'correction:' : 'grade:') + i,
                    s,
                    s === '未交' ? 'orange' : '',
                  ]
            })
            .filter(
              (a) =>
                v === 'roster' || !state.queueFilter || state.queueFilter === '全部' || a[3] === state.queueFilter,
            ),
        )
      )
    case 'grade':
      return grading(true)
    case 'correct':
      return menuCard(
        names.slice(9, 11).map((n, i) => ['exam', n + ' · 第 4 题', 'correction:' + (i + 9), '待复核']),
      )
    case 'school':
      return (
        panel(
          '指定本次作答',
          field('班级', classSelect()) +
            field(
              '学生',
              select(
                names.map((n, i) => number(i) + ' · ' + n),
                '考生',
                number(state.candidate || 0) + ' · ' + names[state.candidate || 0],
              ),
            ) +
            field('任教学科', subjectSelect()) +
            field('任务', select([state.subject + '单元测验 · 40 分钟'])) +
            note('交给孩子后只开放本次考试，交卷后需老师重新验证。'),
        ) + primary('交给学生', 'school:' + (state.candidate || 0))
      )
    default:
      return learning(v)
  }
}
