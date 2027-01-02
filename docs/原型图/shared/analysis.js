// 报告只包含本班教学样本。班主任查看其他学科时不改变授课上下文。
const courseStats = {
  数学: {
    tone: '',
    trend: [78, 82, 80, 85, 84, 88],
    load: 18,
    count: 5,
    skills: ['已知面积求高', '等底等高的图形', '梯形的面积'],
    correct: 84,
    submit: 87,
  },
  语文: {
    tone: 'blue',
    trend: [80, 78, 82, 85, 86, 84],
    load: 16,
    count: 4,
    skills: ['概括段意', '阅读理解', '词语运用'],
    correct: 86,
    submit: 93,
  },
  英语: {
    tone: 'orange',
    trend: [75, 78, 82, 81, 79, 76],
    load: 12,
    count: 4,
    skills: ['一般过去时', '听力理解', '单词拼写'],
    correct: 78,
    submit: 83,
  },
  科学: {
    tone: 'violet',
    trend: [83, 86, 84, 85, 88, 90],
    load: 6,
    count: 2,
    skills: ['串联电路', '并联电路', '导体与绝缘体'],
    correct: 91,
    submit: 97,
  },
}
const attention = [
  {
    index: 0,
    course: '英语',
    reason: '连续退步',
    scores: [86, 88, 85, 81, 75, 68],
    tip: '与英语老师核对听力和拼写失分情况。',
  },
  {
    index: 1,
    course: '数学',
    reason: '学科差距',
    scores: [69, 72, 65, 69, 70, 71],
    tip: '用拼图复习面积公式，再练习已知面积求高。',
  },
  {
    index: 2,
    course: '语文',
    reason: '连续退步',
    scores: [85, 82, 87, 83, 79, 74],
    tip: '与语文老师一起查看阅读题的答题步骤。',
  },
]
const reportCourses = () => (isHead() ? subjects : mySubjects())
const scope = () => (isHead() ? state.reportSubject : state.subject)
const reportStudent = () => ['m/individual', 'report/learner'].includes(route)
const focusList = () => attention.filter((a) => !scope() || a.course === scope())
const minutes = () => subjects.reduce((total, s) => total + courseStats[s].load, 0)
function trendFor(s, index) {
  const stats = courseStats[s]
  if (index === undefined) return stats.trend
  const watch = attention.find((a) => a.index === index && a.course === s)
  return watch?.scores || stats.trend.map((value, i) => Math.min(100, value + ((index + i) % 4) + 2))
}
function reportAction(key, val, i) {
  switch (key) {
    case 'reportScope':
      if (!isHead() || (val && !reportCourses().includes(val))) return
      state.reportSubject = val
      return render()
    case 'learner':
      if (!state.names[i]) return
      state.learner = i
      return go(admin ? 'report/learner' : 'm/individual')
    case 'allLearners':
      return dialog(
        '选择学生',
        menuCard(state.names.map((name, j) => ['person', number(j) + '　' + name, 'learner:' + j, '查看学情'])),
      )
    case 'weekly':
      if (!isHead() || room().fresh) return
      return dialog(
        'AI 综合周报',
        `<div class="between"><b>${cls()}</b><small>12/23 – 12/29</small></div>` +
          '<hr><div class="weekly"><h3>本周变化</h3><p>数学均分从 84 分升至 88 分。英语近三周从 81 分降至 76 分，建议与英语老师核对听力和拼写题的失分情况。</p>' +
          `<h3>作业安排</h3><p>全科日均预计 ${minutes()} 分钟，数学和语文合计 34 分钟。建议两科错开长作业的截止日。</p><h3>跟进建议</h3>` +
          attention.map((a) => `<p><b>${state.names[a.index]}</b>　${a.tip}</p>`).join('') +
          '</div>' +
          note('本地示例，仅使用本班作业和测验数据。请结合课堂观察核实。'),
        btn('知道了', 'close', 'primary'),
        540,
      )
  }
}
function reportHeader() {
  const single = reportStudent()
  const person = single
    ? select(
        state.names.map((name, i) => number(i) + ' · ' + name),
        '报告学生',
        number(state.learner) + ' · ' + state.names[state.learner],
      )
    : ''
  const scopeTabs = isHead()
    ? `<div class="segment subjects">${['', ...reportCourses()].map((s) => btn(s || '综合', 'reportScope:' + s, s === scope() ? 'on' : '')).join('')}</div>`
    : subjectSelect()
  const title = `<div class="flex wrap">${classSelect()}${roleTag()}${person}</div>`
  const week = isHead() && !single ? btn('AI 综合周报', 'weekly', admin ? 'primary' : 'text', 'sparkle') : ''
  const back = single && admin ? link('返回班级学情', 'report/class') : ''
  if (admin)
    return `<div class="card desk-head"><div class="flex wrap">${title}${scopeTabs}</div><div class="flex wrap">${back}${week}${single && state.learner >= 30 ? '' : btn('导出成绩趋势', 'export', '', 'export')}</div></div>`
  return `<div class="reportNav"><div class="between">${classSelect()}${roleTag()}${isHead() ? week : scopeTabs}</div>${person}${isHead() ? scopeTabs : ''}</div>`
}
function reportMetrics(title, values, hint = '近 7 天') {
  return panel(
    title,
    `<div class="reportMetrics">${values.map(([v, label]) => `<div><b>${v}</b><small>${label}</small></div>`).join('')}</div>`,
    hint ? `<small>${hint}</small>` : '',
  )
}
function trendRow(s, index) {
  const values = trendFor(s, index)
  const last = values.at(-1),
    diff = last - values.at(-2)
  const path = values.map((v, i) => (i ? 'L' : 'M') + (4 + 24 * i) + ' ' + (36 - (v - 60) * 0.84)).join(' ')
  const color = courseStats[s].tone
  return `<button class="trendRow ${color}" data-act="reportScope:${s}" aria-label="查看${s}学情，近六周 ${values.join('、')} 分">
    <span><i></i>${s}</span><svg viewBox="0 0 128 40" role="img" aria-label="${values.join('、')} 分"><title>${values.join(' → ')} 分</title>
    <path d="M4 32H124" stroke="var(--line)" stroke-dasharray="3 3"/><path d="${path}" stroke="currentColor" fill="none" stroke-linejoin="round" stroke-width="2.4"/>
    ${values.map((v, i) => `<circle cx="${4 + 24 * i}" cy="${36 - (v - 60) * 0.84}" r="${i === 5 ? 3.5 : 2.2}" fill="currentColor"/>`).join('')}</svg>
    <b>${last} 分</b><span class="${diff > 0 ? 'positive' : 'negative'}">${diff > 0 ? '↗ +' : '↘ '}${diff}</span>${ico('next', 14)}</button>`
}
function studentList(list) {
  const items = list.map((a) => {
    if (scope())
      return {
        ...a,
        reason: a.reason === '学科差距' ? '基础待巩固' : a.reason,
        detail: a.scores.slice(-3).join(' → ') + ' 分',
      }
    const gap = Math.max(...subjects.map((s) => trendFor(s, a.index).at(-1))) - a.scores.at(-1)
    const detail = a.reason === '学科差距' ? '与最高科相差 ' + gap + ' 分' : a.scores.slice(-3).join(' → ') + ' 分'
    return { ...a, detail }
  })
  const all = link('全部学生', 'allLearners')
  if (!items.length) return panel('重点关注', '本周暂无需要跟进的学生。', all)
  if (admin)
    return panel(
      '重点关注',
      table(
        ['学生', '学科', '关注原因', '本周表现', '跟进建议', '操作'],
        items.map((a) => [
          state.names[a.index],
          a.course,
          badge(a.reason, 'orange'),
          a.detail,
          a.tip,
          link('查看学情', 'learner:' + a.index),
        ]),
      ),
      all,
    )
  return panel(
    '重点关注',
    items
      .map(
        (a) =>
          `<button class="watchRow" data-act="learner:${a.index}"><span><b>${state.names[a.index]}</b><small>${a.course} · ${a.detail}</small></span>${badge(a.reason, 'orange')}${ico('next', 14)}</button>`,
      )
      .join(''),
    all,
  )
}
function overviewReport() {
  const personal = reportStudent(),
    index = personal ? state.learner : undefined
  const heading = personal ? state.names[index] + ' · 全科表现' : '全班概况'
  const latest = subjects.map((s) => trendFor(s, index).at(-1))
  const stats = personal
    ? [
        [subjects[latest.indexOf(Math.max(...latest))], '优势学科'],
        [subjects[latest.indexOf(Math.min(...latest))], '待加强'],
        [Math.max(...latest) - Math.min(...latest) + ' 分', '学科分差'],
      ]
    : [
        [state.names.length + ' 人', '在读学生'],
        [subjects.length + ' 科', '统计学科'],
        [attention.length + ' 人', '重点关注'],
      ]
  const trend = panel(
    personal ? '各科成绩趋势' : '各科均分趋势',
    subjects.map((s) => trendRow(s, index)).join('') +
      '<div class="reportHint">满分 100 分，箭头表示较上周的分数变化</div>',
    '<small>近 6 周</small>',
  )
  const focus = attention.find((a) => a.index === index)
  const work = personal
    ? panel(
        '学习建议',
        focus
          ? badge(focus.course + ' · ' + focus.reason, 'orange') +
              '<p>' +
              focus.tip +
              '</p>' +
              row('近三次测验', focus.scores.slice(-3).join(' → ') + ' 分')
          : '本周各科表现平稳，可继续巩固薄弱知识点。',
        '<small>本班任务</small>',
      )
    : panel(
        '作业负担',
        `<div class="loadTotal"><strong>${minutes()}</strong> 分钟 / 天</div><div class="loadBar">${subjects.map((s) => `<i class="${courseStats[s].tone}" style="flex:${courseStats[s].load}"></i>`).join('')}</div>
    <div class="loads">${subjects.map((s) => `<div class="${courseStats[s].tone}"><i></i>${s}<small>${courseStats[s].count} 份</small><b>${courseStats[s].load} 分钟</b></div>`).join('')}</div>`,
        '<small>近 7 天 · 日均预计</small>',
      )
  return (
    reportMetrics(heading, stats, '12/23 – 12/29') +
    (admin ? `<div class="grid two reportGrid">${trend}${work}</div>` : trend + work) +
    (personal ? '' : studentList(attention)) +
    '<small class="reportHint">仅统计本班作业和测验，不含家庭私人练习。</small>'
  )
}
function courseReport() {
  const s = scope(),
    stats = courseStats[s],
    personal = reportStudent()
  const readOnly = !mySubjects().includes(s)
  const who = personal ? state.names[state.learner] : s + ' · 班级学情'
  const values = trendFor(s, personal ? state.learner : undefined)
  const correct = personal ? values.at(-1) : stats.correct
  const scores7 = [-12, -8, -10, -4, -6, -2, 0].map((n) => correct + n)
  const skills = stats.skills
    .map((p, i) => {
      const rate = Math.min(100, correct - 12 + 12 * i)
      return `<div class="skill"><div class="between"><b>${p}</b>${rate}%</div>${bar(rate, i ? '' : 'orange')}</div>`
    })
    .join('')
  const metrics = reportMetrics(
    who,
    [
      [correct + '%', '首次正确率'],
      [Math.min(100, correct + 6) + '%', '订正完成率'],
      [Math.min(100, correct + 8) + '%', '新题正确率'],
    ],
    personal ? s + ' · 25 题' : '近 7 天 · 120 题',
  )
  const trend = panel('近七日正确率', chart(scores7, dates, !admin), '<small>按首次作答</small>')
  const mastery = panel('知识点掌握情况', skills)
  const frequent = panel(
    personal ? '易错知识点' : '本周高频错题',
    stats.skills.map((p, i) => row(p, personal ? [3, 2, 1][i] + ' 次' : [12, 9, 7][i] + ' 人')).join(''),
    admin && !readOnly ? link('布置再练', 'homework/edit') : '',
  )
  const roster = personal ? '' : studentList(focusList())
  const activity = personal
    ? ''
    : panel(
        '作业进度',
        row('近 7 天 · ' + stats.count + ' 份作业', '提交率 ' + stats.submit + '%') + bar(stats.submit),
      )
  return (
    (readOnly ? `<div class="readOnly">${ico('lock', 16)}${s}学情只读，教学操作仅限本人任教学科。</div>` : '') +
    metrics +
    (admin ? `<div class="grid charts">${trend}${mastery}</div>` : trend + mastery) +
    (admin && !personal ? `<div class="grid two reportGrid">${frequent}${activity}</div>` : frequent + activity) +
    roster +
    (personal ? note('建议结合近期作答，重点复习「' + stats.skills[0] + '」。') : '')
  )
}
function teacherReport() {
  if (reportStudent() && state.learner >= 30)
    return reportHeader() + panel(state.names[state.learner], note('新加入的学生暂无本班作业或测验记录。'))
  return reportHeader() + (scope() ? courseReport() : overviewReport())
}
