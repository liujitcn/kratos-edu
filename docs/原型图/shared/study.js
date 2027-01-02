// 学生只能由当前成人交接设备。交卷后必须在原入口恢复身份。
const studyPrefix = admin ? 'study/' : 'm/'
const studyPath = (v) => studyPrefix + v
const isStudy = (id) =>
  id.startsWith(studyPrefix) && ['task', 'quiz', 'check', 'lock', 'explain'].includes(id.slice(studyPrefix.length))
function guardStudy(id) {
  if (
    state.locked &&
    (!isStudy(id) || route === studyPath('lock') || (state.channel !== '家庭练习' && id === studyPath('explain')))
  ) {
    history.replaceState({ study: true }, '', '#' + route)
    return false
  }
  if (isStudy(id)) {
    if (!state.adult || (!state.locked && !state.handoff)) return false
    state.handoff = false
    state.locked = true
    history.replaceState({ study: true }, '', '#' + id)
    if (id === studyPath('quiz') && !state.end) state.end = Date.now() + (state.exam ? 2400 : 900) * 1000
  }
  return true
}

function endStudy() {
  state.end = null
  state.answers = []
  state.flags = []
  state.question = 0
  state.photos = []
  stack = []
  go(studyPath('lock'))
}
function selectStudent(start, mode = '家庭练习') {
  state.channel = mode
  state.exam = mode === '学校考试'
  state.task = mode === '班级作业' ? state.title : familyPoints()[0]
  state.adult = route
  state.question = 0
  state.answers = []
  state.flags = []
  verify(
    '进入学生模式',
    row('学习者', state.exam ? state.names[state.candidate] : kid()) +
      row('任务', state.exam ? state.subject + '单元测验' : state.task) +
      note('请将设备交给孩子。学习期间仅展示允许的任务，结束后需要成人验证。'),
    'handoff:' + start,
    '交给孩子',
  )
}
function studyAction(key, val, i) {
  switch (key) {
    case 'handoff':
      state.handoff = true
      return go(val)
    case 'explainItem':
      if (state.channel !== '家庭练习' || route !== studyPath('explain')) return
      return dialog(
        'AI 讲解 · 已开放题目',
        badge(familyPoints()[3]) +
          '<h3 class="excerptTitle">' +
          (familyExamples() === timeExamples ? '从开始的时间往后数' : '先把三角形拼成平行四边形') +
          '</h3><p>' +
          (familyExamples() === timeExamples
            ? '在钟面上找到 8 时 10 分，分针向前走 4 个大格，一共走了 20 分钟。此时分针指着 6，是 8 时 30 分。'
            : '两个一样的三角形拼成的平行四边形面积是 72 平方厘米。它的底还是 9 厘米，所以高是 72 ÷ 9 = 8 厘米。把 8 代回三角形面积公式试一试。') +
          '</p>' +
          note('示例讲解仅针对这道题。'),
        btn('知道了', 'close', 'primary'),
      )
    case 'school':
      state.candidate = i
      return selectStudent(studyPath('task'), '学校考试')
    case 'self':
      return dialog(
        '自主练习',
        field('学科', subjectSelect()) + field('知识点', select(familyPoints())) + note('仅本次练习，5 道题。'),
        confirmButtons('开始', studyPath('quiz')),
      )
    case 'answer':
      state.answers[state.question] = i
      return render(true)
    case 'flag':
      state.flags[state.question] = !state.flags[state.question]
      return render(true)
    case 'jump':
      state.question = i
      return go(studyPath('quiz'))
    case 'leave':
      return verify('结束学习？', '退出后将清理本次作答界面，请将设备交还成人。', 'end', '结束学习')
    case 'finish':
      if (state.channel === '班级作业') receive(0, '学生在线')
      return endStudy()
    case 'end':
      return endStudy()
    case 'verifyAdult':
      return dialog(
        '成人身份验证',
        note('原型仅模拟底座身份验证，无需输入账号或密码。'),
        confirmButtons('模拟验证通过', 'unlock'),
      )
    case 'unlock':
      state.locked = false
      state.back = false
      return go(state.adult || home)
  }
}
function learning(v) {
  const content = state.exam ? examples : familyExamples()
  const i = state.question,
    [q, options, correct, hint] = content[i]
  const count = state.answers.filter((a) => a !== undefined).length
  const chosen = state.answers[i]
  const who = state.exam ? state.names[state.candidate] : kid()
  const label = state.exam ? state.subject + '单元测验' : state.task
  const meta = `<div class="between"><b>${who}　·　${state.channel}</b>${badge('学生模式')}</div>`
  if (v === 'lock')
    return (
      `<div class="locked">${tile('lock')}<h2>本次学习已结束</h2><p>请将设备交还给${state.exam ? '老师' : '家长'}。</p></div>` +
      primary('成人验证', 'verifyAdult', 'lock')
    )
  if (v === 'task')
    return (
      meta +
      panel(
        label,
        row(
          '任务范围',
          state.exam ? '仅限本场考试' : state.channel === '班级作业' ? '仅限本次作业' : '仅限当前孩子',
        ) +
          row('题量', '5 题') +
          row('时长', state.exam ? '40 分钟' : '15 分钟') +
          primary('开始作答', studyPath('quiz')),
      ) +
      (state.exam || state.channel === '班级作业'
        ? ''
        : menuCard([
            ['book', '错题讲评与复习', studyPath('explain')],
            ['edit', '自主练习', 'self'],
          ]))
    )
  if (v === 'check')
    return (
      meta +
      panel(
        '答题卡',
        row('已完成', count + ' / 5 题') +
          `<div class="answerSheet">${examples.map((x, j) => btn(j + 1, 'jump:' + j, state.flags[j] ? 'warn orange' : state.answers[j] === undefined ? '' : 'primary')).join('')}</div><small>深色为已答，橙色为已标记，空白为未答。</small>` +
          note(
            count === 5
              ? '全部题目已作答，确认后将结束本次学习。'
              : '还有 ' + (5 - count) + ' 道未答题，点击题号可返回。',
            'orange',
          ),
      ) +
      primary('确认交卷', 'finish') +
      btn('继续检查', studyPath('quiz'), 'wide')
    )
  if (v === 'explain')
    return (
      meta +
      panel(
        '错题讲评 · 已开放',
        content[3][0] +
          '<hr>' +
          row('上次作答', 'B. ' + content[3][1][1]) +
          row('正确答案', 'D. ' + content[3][1][3]) +
          note(content[3][3]) +
          btn('看看 AI 讲解', 'explainItem', 'soft wide', 'sparkle'),
      ) +
      primary('复习这道题', 'jump:3')
    )
  return (
    meta +
    `<section class="card quiz"><div class="between">${badge('单选题')}<span><b>${i + 1}</b> / 5</span></div>${bar((i + 1) * 20)}<h3>${q}</h3>${content === mathExamples && i === 0 ? triangle() : ''}
 ${options.map((x, j) => `<button class="answer ${chosen === j ? 'picked' : ''}" data-act="answer:${j}"><b>${'ABCD'[j]}</b>${x}${chosen === j ? '<small>已选</small>' : ''}</button>`).join('')}
 ${state.channel === '家庭练习' && chosen !== undefined ? note(chosen === correct ? '答对了！' + hint : '再想一想。' + hint) : ''}
 <div class="between">${btn(state.flags[i] ? '已标记' : '标记本题', 'flag', 'text', 'flag')}<small>${chosen !== undefined ? '已保存' : '未作答'}</small></div></section>
 <div class="quizNav">${i ? btn('上一题', 'jump:' + (i - 1)) : ''}${btn('答题卡', studyPath('check'))}${btn(i === 4 ? '核对交卷' : '下一题', i === 4 ? studyPath('check') : 'jump:' + (i + 1), 'primary')}</div>`
  )
}
