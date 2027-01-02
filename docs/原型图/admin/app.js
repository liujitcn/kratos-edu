function render(keep = false) {
  const scroll = keep ? document.querySelector('main')?.scrollTop || 0 : 0
  const pos = document.querySelector('aside nav')?.scrollTop || 0
  document.body.className = [
    state.dark ? 'dark' : '',
    ...Object.keys(layout).filter((k) => layout[k] === true),
    layout.size,
  ].join(' ')
  if (account.blocked) return accountGate()
  if (state.locked) {
    const stage = route.slice(studyPrefix.length)
    document.title = '学校设备 · Kratos Edu'
    app.innerHTML = `<section class="examRoom"><header>${stage === 'lock' ? ico('lock') : btn('结束', 'leave', 'text')}<b>${state.subject}单元测验</b>${stage === 'quiz' || stage === 'check' ? '<span id="timer"></span>' : '<span></span>'}</header><main>${learning(stage)}</main></section>`
  } else {
    document.title = pages[route].title + ' · Kratos Edu 管理端'
    app.innerHTML = desktop()
  }
  document.querySelector('main').scrollTop = scroll
  const nav = document.querySelector('aside nav')
  if (nav) {
    nav.scrollTop = pos
    document.querySelector('.tab.active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }
  tick()
}
function navigate() {
  const id = resolveRoute((id) => Object.hasOwn(pages, id))
  if (!id) return
  if (pages[id]) {
    if (id !== 'report/desk') state.group = pages[id].group
    state.fold = innerWidth <= 700 || state.fold
  }
  state.page = 1
  state.option = ''
  state.imported = false
  state.project = false
  route = id
  render()
}
function exportTable() {
  if (['report/class', 'report/learner'].includes(route)) {
    const title = reportStudent() ? state.names[state.learner] : '全班'
    const data = (scope() ? [scope()] : reportCourses()).map((s) => [
      cls(),
      title,
      s,
      ...trendFor(s, reportStudent() ? state.learner : undefined),
    ])
    return downloadRows([
      ['班级', '统计对象', '学科', '五周前', '四周前', '三周前', '两周前', '上周', '本周'],
      ...data,
    ])
  }
  return downloadRows(
    Array.from(document.querySelectorAll('main tr')).map((r) => [...r.cells].map((c) => c.innerText)),
  )
}
function downloadRows(data) {
  const rows = data.map((row) => row.map((v) => '"' + String(v).replaceAll('"', '""') + '"').join(','))
  if (!rows.length) return message('当前没有可导出的记录')
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob(['\uFEFF' + rows.join('\r\n')], { type: 'text/csv' }))
  a.download = pages[route].title + '-当前页.csv'
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 500)
}
function editRecord(i) {
  if (route === 'classroom/list') return editClass(i)
  const data = collection(),
    fresh = i === undefined
  const r = fresh ? [] : data.rows[i]
  const value = (idx) => esc((r[idx] || '').replace(/<[^>]+>/g, ''))
  const fields =
    route === 'classroom/roster'
      ? field('学生姓名', input(value(1), '请输入姓名', 'newName')) +
        field('班内编号', input(value(0) || number(state.names.length), '班内唯一', 'newNum')) +
        note('无需学生账号、手机或家长关联。')
      : route.startsWith('question/item')
        ? field('题目', `<textarea>${value(0)}</textarea>`) +
          field('题型', select(['单选题', '多选题', '判断题', '填空题', '主观题'])) +
          field('知识点', select(points)) +
          field('参考答案', input('', '填写选项或评分要点'))
        : field(data.headers[0], input(value(0), '请输入名称', 'newName')) +
          field('年级', select(['五年级', '四年级', '三年级'])) +
          field('学科', subjectSelect()) +
          (route === 'exam/session'
            ? field('开考时间', '<input type="datetime-local" value="2026-12-30T09:00">') +
              field('时长（分）', input('40'))
            : '')
  dialog(
    fresh ? data.primary : '编辑' + data.headers[0],
    fields,
    confirmButtons('保存', 'saveRow:' + (i ?? '')),
    560,
  )
}
function chooseQuestions() {
  dialog(
    '选择题目',
    examples
      .map(
        ([q], i) =>
          `<label class="row"><input name="pick" type="checkbox" value="${i}" ${state.picked.includes(i) ? 'checked' : ''}>${q}</label>`,
      )
      .join(''),
    confirmButtons('确认选题', 'pickSave'),
    610,
  )
}
function act(action) {
  if (Object.hasOwn(pages, action) || isStudy(action)) {
    if (action === 'homework/detail') {
      state.detailTitle = state.title
      state.filters[action] = ''
    }
    if (action === gradeRoute && state.receipts[state.gradeIndex] !== '待批改' && toGrade())
      changeGradingStudent(state.receipts.indexOf('待批改'))
    if (innerWidth <= 700) state.fold = true
    return go(action)
  }
  const [key, val] = action.split(':'),
    i = Number(val)
  if (route === 'classroom/roster' && !manageRoster() && ['new', 'editRow', 'saveRow', 'stop'].includes(key))
    return
  if (!manageRoster() && ['approve', 'accept', 'reject', 'rejectOK'].includes(key)) return
  switch (key) {
    case 'overview':
    case 'currentCourse':
      state.reportSubject = key === 'overview' ? '' : state.subject
      return go('report/class')
    case 'saved':
      if (route === 'answer/paper' && state.batch) {
        for (const item of state.batch) receive(item.id, '老师纸质收取', item.score)
        state.batch = null
        return done('已登记收取情况')
      }
      return done('演示操作已确认')
    case 'refresh':
      return done('已刷新列表')
    case 'fold':
      state.fold = !state.fold
      return render(true)
    case 'menu':
      state.group = state.group === val && !state.fold ? '' : val
      state.fold = false
      return render(true)
    case 'tab':
      state.tabs = state.tabs.filter((x) => x !== val)
      return route === val ? go(state.tabs.at(-1)) : render(true)
    case 'tabs':
      return dialog(
        '已打开的页面',
        menuCard(state.tabs.map((t) => [pages[t].glyph, pages[t].title, t])),
        link('关闭其他页面', 'clearTabs'),
      )
    case 'clearTabs':
      state.tabs = [...new Set(['report/desk', route])]
      return done('已关闭其他页面')
    case 'fullscreen':
      return (
        document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()
      ).catch(() => message('当前环境不支持全屏'))
    case 'search':
      return dialog(
        '搜索菜单',
        field('页面名称', input('', '例如，花名册', 'menu')) +
          menuCard(
            Object.entries(pages)
              .filter(([t]) => teacherAllowed(t))
              .map(([t, p]) => [p.glyph, p.title, t, p.group]),
          ),
      )
    case 'metric':
      state.measure = val
      return render(true)
    case 'weak':
      return dialog(
        '高频错题 · ' + points[[3, 4, 2, 1, 0][i]],
        examples[[3, 4, 2, 1, 0][i]][0] + note(examples[[3, 4, 2, 1, 0][i]][3]),
        btn('布置同类再练', 'homework/edit', 'primary'),
      )
    case 'filter': {
      const to = route === 'report/desk' ? 'homework/detail' : route
      if (route === 'report/desk') state.detailTitle = state.title
      state.filters[to] = val ?? document.querySelector('[name="filter"]').value
      state.page = 1
      return go(to)
    }
    case 'reset':
      state.option = ''
      state.filters[route] = ''
      state.page = 1
      return render()
    case 'page':
      state.page = i
      return render(true)
    case 'prev':
      state.page = Math.max(1, state.page - 1)
      return render(true)
    case 'next':
      state.page = Math.min(i, state.page + 1)
      return render(true)
    case 'columns':
      return dialog(
        '显示列',
        collection()
          .headers.map(
            (t, j) =>
              `<label class="row">${t}<input type="checkbox" name="column" ${document.querySelectorAll('th')[j].hidden ? '' : 'checked'}></label>`,
          )
          .join(''),
        confirmButtons('确定', 'showCols'),
      )
    case 'showCols':
      modal.querySelectorAll('[name=column]').forEach((box, j) =>
        document.querySelectorAll('tr').forEach((tr) => {
          if (tr.cells[j]) tr.cells[j].hidden = !box.checked
        }),
      )
      return modal.close()
    case 'export':
      return exportTable()
    case 'roster':
    case 'classReport':
      chooseClass(i)
      return go(key === 'roster' ? 'classroom/roster' : 'report/class')
    case 'detail':
      state.filters['homework/detail'] = ''
      state.detailTitle = taskTitles()[i]
      return go('homework/detail')
    case 'student':
      state.reportSubject = ''
      return reportAction('learner', val, i)
    case 'new':
    case 'editRow':
      return editRecord(val === undefined ? undefined : i)
    case 'saveRow': {
      const name = modal.querySelector('[name=newName]')
      if (name && !name.value) return name.focus()
      if (route === 'classroom/roster') {
        const list = state.names
        const no = modal.querySelector('[name=newNum]')
        if (no && Number(no.value) !== (val ? i + 1 : list.length + 1))
          return (no.setCustomValidity('演示名单按编号顺序排列，请使用当前编号或下一空号。'), no.reportValidity())
        list[val ? i : list.length] = esc(name.value)
      }
      return done('表单已确认')
    }
    case 'info': {
      const { rows, headers } = collection()
      return dialog(
        '查看详情',
        rows[i]
          .slice(0, -1)
          .map((c, j) => row(headers[j], c))
          .join(''),
      )
    }
    case 'stop':
      return verify(
        '确认' +
          ({
            'classroom/roster': '转出学生',
            'classroom/guardians': '解除关联',
            'homework/list': i ? '归档作业' : '停止收取',
          }[route] || '操作') +
          '？',
        row('对象', collection().rows[i]?.slice(0, 2).join(' · ')) +
          note('请复核影响范围。相关访问和通知将停止，历史学习记录保留。', 'orange'),
        'saved',
      )
    case 'teacherInvite':
      if (!isCreator()) return
      state.purpose = '邀请老师'
      return go('classroom/invite')
    case 'review':
      return dialog(
        '题目审核 · ' + points[i],
        examples[i][0] +
          (i === 0 && !science() ? triangle() : '') +
          examples[i][1].map((option, j) => row('ABCD'[j], option)).join('') +
          row('正确选项', 'ABCD'[examples[i][2]]) +
          note(examples[i][3]) +
          field('意见', input('', '填写审核意见')),
        btn('退回', 'rejectDraft:' + i) + btn('通过审核', 'approveDraft:' + i, 'primary'),
      )
    case 'approveDraft':
    case 'rejectDraft':
      state.reviews ??= {}
      state.reviews[i] = key === 'approveDraft' ? '已通过' : '已退回'
      go('question/item')
      return message('题目' + state.reviews[i])
    case 'import':
      state.imported = true
      return render(true)
    case 'importOK':
      state.imported = false
      return done('已确认 1 项，重复或错误行已跳过')
    case 'pick':
      return chooseQuestions()
    case 'pickSave':
      state.picked = [...modal.querySelectorAll('[name=pick]:checked')].map((el) => Number(el.value))
      return done('选题已更新')
    case 'drop':
      state.picked = state.picked.filter((x) => x !== i)
      return render(true)
    case 'publish':
      if (!document.querySelector('[name=estimatedMinutes]').reportValidity()) return
      if (!state.picked.length) return message('请先选择题目')
      return verify(
        '发布前核对',
        row('班级', cls()) +
          row('学科', state.subject) +
          row('预计用时', state.estimatedMinutes ? state.estimatedMinutes + ' 分钟' : '未填写') +
          row('应交', '30 人') +
          row('可通知家长', '22 人') +
          row('需线下通知', '10 人') +
          note('发布后锁定题单和名单。'),
        'publishOK',
        '确认发布',
      )
    case 'publishOK':
      go('homework/list')
      return message('已模拟发布，线下通知名单可在花名册查看')
    case 'draft':
      return message('已在当前窗口保存草稿')
    case 'saveExam':
      go('exam/paper')
      return message('已模拟保存试卷')
    case 'publishExam':
      return verify('确认发布考试？', '发布后冻结试卷，并确定考生名单。', 'exam/candidates')
    case 'regrade':
      return dialog(
        '改判 · ' + state.names[i],
        row('当前得分', state.results[i] ?? 85 + (i % 8)) +
          field('新分数', '<input required min="0" max="100" type="number">') +
          field('改判原因', '<textarea required></textarea>'),
        confirmButtons('确认改判', 'regraded:' + i),
      )
    case 'regraded':
      if (modal.querySelector('input').reportValidity() && modal.querySelector('textarea').reportValidity()) {
        state.results[i] = Number(modal.querySelector('input').value)
        done('已确认改判')
      }
      return
    case 'makeup':
      return dialog(
        '补考授权',
        row('考生', state.names[i]) +
          field('补考时间', '<input type="datetime-local" value="2026-12-31T09:00">') +
          field('增加次数', input('1')) +
          field('补考原因', input('', '请输入原因')),
        confirmButtons('确认授权', 'saved'),
      )
    case 'paperCheck': {
      const rows = [...document.querySelectorAll('tbody tr')].filter((r) => r.querySelector('select'))
      if (!rows.length) return message('没有待登记的学生')
      if (!rows.every((r) => r.querySelector('input').reportValidity())) return
      state.batch = rows
        .filter((r) => r.querySelector('select').value === '已收')
        .map((r) => {
          const input = r.querySelector('input')
          return { id: Number(input.dataset.student), score: input.value ? Number(input.value) : null }
        })
      const n = state.batch.length
      return verify(
        '确认纸质收取',
        row('已收', n + ' 人') +
          row('未交', rows.length - n + ' 人') +
          note('未交不创建答卷。仅有总分的记录不参与逐题分析。'),
        'saved',
        '提交登记',
      )
    }
    default:
      return teachingAction(key, val, i)
  }
}
function fieldChange(f, el) {
  if (f.startsWith('收取') && f !== '收取任务') {
    el.closest('tr').querySelector('input').disabled = el.value === '未交'
    return
  }
  if (f === '日期') state.date = el.value
  else if (f === '状态') {
    state.option = el.value
    state.page = 1
  } else if (f === '学生') state.gradeIndex = el.selectedIndex
  else if (f === '批改学生') changeGradingStudent(Number(el.value.split(' ')[0]) - 1)
  else if (f === '接收范围' && el.value === '指定学生')
    return dialog(
      '选择班内学生',
      state.names
        .map((n, j) => `<label class="row">${number(j)} · ${n}<input type="checkbox" checked></label>`)
        .join(''),
      confirmButtons('确认名单', 'saved'),
    )
  else return
  render(true)
}
document.addEventListener('input', (e) => {
  const el = e.target
  if (el.name === 'title') state.title = esc(el.value)
  if (el.name === 'estimatedMinutes') state.estimatedMinutes = el.value
  if (el.name === 'newNum') el.setCustomValidity('')
  if (el.name === 'menu')
    modal.querySelectorAll('.mline').forEach((x) => (x.hidden = !x.innerText.includes(el.value)))
})
startApp()
