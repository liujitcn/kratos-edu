// 公用的邀请、审批与收取交互。导航及角色入口由各端独立声明。
const pending = () => state.requests.filter((r) => r[3].includes('待')).length
const classSelect = () => select(state.classes, '班级', cls())
const subjectSelect = () =>
  parentApp
    ? select(['数学', '语文', '英语'], '学科', state.subject)
    : mySubjects().length > 1
      ? select(mySubjects(), '学科', state.subject)
      : badge(state.subject, 'gray')
const scores = [62, 76, 71, 87, 80, 94, 87],
  dates = ['12/23', '12/24', '12/25', '12/26', '12/27', '12/28', '12/29']
function progress(n, max = 30) {
  return `<div class="progress">${bar((n / max) * 100)}<span>${n} / ${max}</span></div>`
}
function statusTag(s) {
  return badge(
    s,
    /拒绝|未交|缺考|未关联|逾期|停用/.test(s)
      ? 'red'
      : /待|核对|草稿|订正/.test(s)
        ? 'orange'
        : /已通过|完成|正常|在读|启用|已关联/.test(s)
          ? 'green'
          : /撤回|结束|归档|转出/.test(s)
            ? 'gray'
            : '',
  )
}
// 同一班级的家长码和协作码各自计时，家庭邀请另行管理。
function inviteCode(renew = false) {
  const family = route === 'm/familyqr'
  const key = family ? 'family' : state.purpose
  const scope = family ? state.invitedChild : state.purpose === '邀请老师' ? state.inviteSubject : ''
  const code = state.codes[key]
  if (!code || renew || code.scope !== scope || (code.end > 0 && code.end <= Date.now())) {
    state.codes[key] = {
      scope,
      end: Date.now() + 300000,
      version: code ? (code.version + 1) % 3 : family ? 2 : state.purpose === '邀请老师' ? 1 : 0,
    }
  }
  return state.codes[key]
}
function invite(mobile = false, family = false) {
  const code = inviteCode()
  const title = family ? state.family : cls(),
    live = code.end > 0
  const qr = `<div class="qrWrap">${live ? `<img alt="仅用于原型展示的二维码" width="216" height="216" src="../assets/code${code.version}.svg">` : `<div class="expired">${ico('qr', 92)}二维码已失效</div>`}
 <div><b>${family ? '加入家庭' : state.purpose === '邀请老师' ? '加入班级协作' : '关联班内学生'}</b></div>
 <p class="muted">请使用手机扫码　<span class="accent" id="qrClock"></span></p>
 <small>演示二维码 · 不含真实邀请凭证</small></div>`
  if (state.project) return `<div class="projection"><h1>${title}</h1>${qr}${btn('退出投屏', 'project')}</div>`
  const controls = `<div class="flex center">${btn('刷新二维码', 'qrRefresh', 'primary', 'reload')}${live ? btn('停止邀请', 'qrStop') : ''}</div>`
  const purpose = family
    ? field('授权孩子', select(state.kids, '邀请对象', state.kids[state.invitedChild]))
    : !isCreator()
      ? badge('邀请家长')
      : `<div class="segment">${['邀请家长', '邀请老师'].map((x) => btn(x, 'invite:' + x, state.purpose === x ? 'on' : '')).join('')}</div>`
  const hint = family
    ? '仅一位家长可申请，提交后由创建人审批。'
    : state.purpose === '邀请老师'
      ? '仅限一位协作老师使用。请核对任教学科。'
      : '家长扫码后选择孩子，由班主任或创建人核对。多人可使用同一张码。'
  const form =
    purpose +
    (!family && state.purpose === '邀请老师'
      ? field('任教学科', select(subjects, '邀请学科', state.inviteSubject))
      : '') +
    note(hint) +
    row('二维码有效期', '5 分钟') +
    row('申请有效期', '24 小时')
  if (mobile) return panel(title, form + qr + controls, family ? '' : link('投屏', 'project'))
  return `<div class="grid two">${panel('邀请设置', field('当前班级', classSelect()) + form + btn('查看家校申请', 'classroom/applications', 'text', 'users'))}${panel(title, qr + controls, btn('投屏', 'project', 'text', 'monitor'))}</div>`
}
function grading(mobile = false) {
  const i = state.gradeIndex
  const queue = state.names.flatMap((name, j) => (state.receipts[j] === '待批改' || j === i ? [j] : []))
  const cursor = queue.indexOf(i)
  const score = state.marks.reduce((a, b) => a + b, 0)
  const form = `<div class="between"><h3>逐题评分</h3><b class="accent" id="sum">${score} / 100 分</b></div>
 ${state.marks.map((n, j) => `<div class="markRow"><b>${j + 1}.</b><span>${points[j]}</span><input aria-label="第${j + 1}题得分" data-mark="${j}" type="number" min="0" max="20" value="${n}">/ 20</div>`).join('')}
 ${field('老师评语', `<textarea name="feedback">${state.feedback?.[i] ?? (science() ? '第 4 题请再看看，拧下灯泡后电路还能形成通路吗？' : '第 4 题请再想想，已知三角形的面积，求高时要先乘 2。')}</textarea>`)}
 <div class="flex wrap">${btn('退回重交', 'return') + btn('指定订正', 'assign') + btn('确认评分', 'gradeSave', 'primary')}</div>`
  const student = state.names[i] + '　' + number(i) + ' 号'
  const preview = panel('作业原件', paper(true), link('放大查看', 'zoom'))
  if (mobile)
    return (
      panel(student, state.title, badge(state.subject + ' · 待批改', 'orange')) +
      preview +
      panel('教师评分', form, link('AI 批改建议', 'suggest'))
    )
  return `<div class="card desk-head"><div class="flex"><h3>${state.title}</h3>${badge(state.subject + ' · 第 1 轮')}</div><div class="flex">${btn('上一份', 'grade:' + queue.at(cursor - 1), '', 'back')}${select(
    queue.map((j) => number(j) + ' · ' + state.names[j]),
    '批改学生',
    number(i) + ' · ' + state.names[i],
  )}${btn('下一份', 'grade:' + queue[(cursor + 1) % queue.length], 'primary')}</div></div><div class="grid grading">${preview}${panel(student, row('提交渠道', channelFor(i) + ' · 今天 14:' + number(i)) + '<hr>' + form, link('AI 批改建议', 'suggest'))}</div>`
}
const line = (icon, title, action, info = '', tone = '') =>
  `<button class="mline" data-act="${action}">${tile(icon, tone)}<span>${title}</span><small>${info}</small>${ico('next', 15)}</button>`
const menuCard = (items) => `<section class="card links">${items.map((r) => line(...r)).join('')}</section>`
const primary = (t, a, ico = '') => btn(t, a, 'primary wide', ico)
function tick() {
  const qr = document.getElementById('qrClock')
  if (qr) {
    const code = inviteCode()
    if (qr.dataset.version && qr.dataset.version !== String(code.version)) {
      render(true)
      return
    }
    qr.dataset.version = code.version
    const remaining = Math.ceil((code.end - Date.now()) / 1000)
    qr.textContent = remaining > 0 ? clockText(remaining) + ' 后失效' : '已停止'
  }
  const timer = document.getElementById('timer')
  if (timer) timer.textContent = clockText(Math.max(0, Math.ceil((state.end - Date.now()) / 1000)))
  if (state.locked && state.end && Date.now() >= state.end) endStudy()
}
function showRequest(i) {
  const [name, k, no, s] = state.requests[i]
  const options = state.names.map((n, j) => [n, number(j)]).filter((a) => a[0] === k)
  dialog(
    '核对家校申请',
    panel('家长填报', row('申请人', name) + row('孩子姓名', k) + row('班内编号', no), statusTag(s)) +
      (s.includes('待')
        ? note(
            options.length > 1
              ? '本班有同名学生，请核实班内编号后手动选择。'
              : '请与花名册核对，通过后仅向这位家长开放该生的授权内容。',
            options.length > 1 ? 'orange' : '',
          ) +
          field('花名册', select(['请选择班内学生', ...options.map((r) => r[1] + ' 号 · ' + r[0])], '名单选择')) +
          '<label><input type="checkbox" id="confirmed"> 已核对姓名、编号和家长身份</label>'
        : ''),
    s.includes('待')
      ? btn('拒绝', 'reject:' + i, 'danger') + btn('批准关联', 'accept:' + i, 'primary')
      : btn('关闭', 'close'),
  )
}
function setApproval(i, status) {
  state.requests[i][3] = status
  done(status + '，已更新申请记录')
}
function showRelease() {
  const labels = ['公布成绩', '开放讲评与解析', '允许家长查看已开放内容']
  dialog(
    '成绩与讲评设置',
    labels
      .map(
        (t, i) =>
          `<label class="row">${t}<input type="checkbox" name="release" ${state.released[i] ? 'checked' : ''}></label>`,
      )
      .join('') + note('关闭家长分享会立即停止对应的讲评、附件与报告访问。'),
    confirmButtons('保存设置', 'saveRelease'),
  )
}
const chosenField = (key) => document.querySelector('[data-field="' + key + '"]')?.value

function changeGradingStudent(id) {
  state.marksByStudent[state.gradeIndex] = state.marks
  state.gradeIndex = id
  state.marks = state.marksByStudent[id] || [20, 20, 20, 5, 20]
}

function teachingAction(key, val, i) {
  if (key.startsWith('base')) return accountAction(key, val)
  switch (key) {
    case 'createClass':
    case 'classSave':
    case 'setHead':
    case 'headSave':
    case 'endClass':
    case 'endClassOK':
    case 'staffEdit':
    case 'staffSave':
    case 'staffRemove':
    case 'staffRemoveOK':
      if (!parentApp) return classroomAction(key, val, i)
      return
    case 'reportScope':
    case 'weekly':
    case 'learner':
    case 'allLearners':
      if (!parentApp) return reportAction(key, val, i)
      return
    case 'close':
      return modal.close()
    case 'theme':
      return setAppearance(state.dark ? '浅色' : '深色')
    case 'approve':
      return showRequest(i)
    case 'accept': {
      const n = chosenField('名单选择')
      if (n.startsWith('请') || !document.querySelector('#confirmed').checked)
        return (modal.querySelector('.notice span').textContent = '请先选择学生并勾选核对确认。')
      state.requests[i][2] = n.slice(0, 2)
      return setApproval(i, '已通过')
    }
    case 'reject':
      return dialog(
        '拒绝申请',
        field('拒绝原因', '<textarea required placeholder="请填写原因"></textarea>'),
        confirmButtons('确认拒绝', 'rejectOK:' + i),
      )
    case 'rejectOK':
      if (modal.querySelector('textarea').reportValidity()) setApproval(i, '已拒绝')
      return
    case 'invite':
      if (!isCreator() && val === '邀请老师') return
      state.purpose = val
      return render(true)
    case 'qrRefresh':
      inviteCode(true)
      return render(true)
    case 'qrStop':
      inviteCode().end = -1
      return render(true)
    case 'project':
      state.project = !state.project
      return render(true)
    case 'grade':
      changeGradingStudent(i)
      return go(gradeRoute)
    case 'gradeSave':
      return verify(
        '确认评分？',
        row('学生', state.names[state.gradeIndex]) +
          row('得分', state.marks.reduce((a, b) => a + b, 0) + ' 分') +
          note('保存评分后需另行设置是否公布成绩。'),
        'graded',
      )
    case 'graded':
      state.feedback ??= {}
      state.feedback[state.gradeIndex] = esc(document.querySelector('[name=feedback]').value)
      state.results[state.gradeIndex] = state.marks.reduce((a, b) => a + b, 0)
      if (state.receipts[state.gradeIndex] === '待批改') state.receipts[state.gradeIndex] = '已完成'
      state.queueFilter = '全部'
      go(admin ? 'answer/result' : 'm/collect')
      return message('已保存评分')
    case 'suggest':
      return dialog(
        'AI 批改建议',
        badge('第 4 题 · ' + points[3]) +
          (science()
            ? '<h3 class="excerptTitle">忽略了串联电路的通路条件</h3><p>请学生在电路图上标出断开的位置。</p>' +
              field(
                '建议评语',
                '<textarea name="suggestion">试着沿着导线从电池正极走回负极，拧下灯泡后还能走通吗？</textarea>',
              )
            : '<h3 class="excerptTitle">列式时漏乘了 2</h3><p>学生写出了 36 ÷ 9，已找到底与面积的关系。建议按评分标准复核过程分。</p>' +
              '<details class="rubric"><summary>查看本题评分要点</summary><p>分别核对面积公式、等式变形、计算与单位。已正确完成的步骤可单独给分。</p></details>' +
              field(
                '建议评语',
                '<textarea name="suggestion">试着把两个相同的三角形拼起来。拼好的图形面积是多少？再用这个面积除以底，看看能否求出高。</textarea>',
              )) +
          note('AI 示例仅供参考。采纳后只填入评语，分数由老师确认。'),
        btn('返回评分', 'close') + btn('采纳为评语', 'takeFeedback', 'primary'),
      )
    case 'takeFeedback': {
      const feedback = document.querySelector('[name=feedback]')
      feedback.value = modal.querySelector('[name=suggestion]').value
      modal.close()
      feedback.focus()
      return
    }
    case 'assign':
    case 'return':
      return dialog(
        key === 'assign' ? '指定订正' : '退回重交',
        field(
          '原因',
          input(
            key === 'assign' ? (science() ? '请画出串联电路图' : '请写出求高的完整算式') : '照片模糊，请重新拍摄',
          ),
        ) +
          (key === 'assign'
            ? field(
                '指定题目',
                select(
                  points.map((p, j) => '第 ' + (j + 1) + ' 题'),
                  '订正题',
                  '第 4 题',
                ),
              )
            : ''),
        confirmButtons('确认退回', 'saved'),
      )
    case 'correction':
      return dialog(
        '订正复核',
        row('学生', state.names[i]) +
          row('首次作答', science() ? '亮度不变' : '36 ÷ 9 = 4 cm') +
          row('第 2 轮', science() ? '熄灭' : '36 × 2 ÷ 9 = 8 cm') +
          note('复核后保留原始评分和订正记录。'),
        btn('再次退回', 'return') + btn('复核通过', 'saved', 'primary'),
      )
    case 'release':
      return showRelease()
    case 'saveRelease': {
      const values = [...modal.querySelectorAll('[name=release]')].map((x) => x.checked)
      if (!values[0] && (values[1] || values[2]))
        return (modal.querySelector('.notice span').textContent = '请先公布成绩，再开放讲评或允许家长查看。')
      state.released = values
      return done('开放设置已更新')
    }
    case 'remind':
      return verify(
        '确认催交',
        note('只提醒未交学生的已关联家长。请同步通知未关联家长的学生。'),
        'saved',
        '发送提醒',
      )
    case 'print':
    case 'zoom':
      return dialog(
        key === 'print' ? '打印预览 · 学生用卷' : '查看原件',
        paper(key === 'zoom', key === 'zoom' && route !== 'm/photo'),
        key === 'print' ? btn('打印', 'printPage', 'primary', 'print') : '',
        765,
      )
    case 'printPage':
      return window.print()
    default:
      return studyAction(key, val, i)
  }
}
document.addEventListener('click', (e) => {
  const b = e.target.closest('[data-act]')
  if (b) act(b.dataset.act)
  if (e.target === modal) {
    const { left, right, top, bottom } = modal.getBoundingClientRect()
    if (e.clientX < left || e.clientX > right || e.clientY < top || e.clientY > bottom) modal.close()
  }
})
document.addEventListener('change', (e) => {
  const el = e.target,
    f = el.dataset.field
  if (el.dataset.mark !== undefined) {
    const score = Number(el.value)
    if (!el.value || !el.checkValidity()) {
      el.value = state.marks[el.dataset.mark]
      return message('每题可得 0 到 20 分')
    }
    state.marks[el.dataset.mark] = score
    document.querySelector('#sum').textContent = state.marks.reduce((a, b) => a + b, 0) + ' / 100 分'
    return
  }
  if (!f || el.closest('dialog')) return
  if (f === '消息分类' || f === '阅读状态') {
    inbox[f === '消息分类' ? 'category' : 'view'] = el.value
    return render()
  }
  if (f === '邀请对象') state.invitedChild = el.selectedIndex
  else if (f === '学科' && parentApp) state.subject = el.value
  else if (f === '邀请学科') state.inviteSubject = el.value
  else if (f === '班级' || f === '学科') {
    if (f === '班级') chooseClass(el.selectedIndex)
    else chooseClass(state.groupIndex, el.value)
    if (!teacherAllowed(route)) return go(classroomPage)
    return render()
  } else if (f === '报告学生') state.learner = el.selectedIndex
  else if (f === '考生') state.candidate = el.selectedIndex
  else return fieldChange(f, el)
  render(true)
})
document.addEventListener('keydown', (e) => {
  if (admin && e.key === 'Enter' && e.target.name === 'filter') act('filter')
  if (e.key === 'Escape' && state.project) {
    state.project = false
    render()
  }
})
function startApp() {
  window.addEventListener('hashchange', navigate)
  // 刷新受限页面时不保留答题内容，只恢复到对应入口的成人验证。
  if (history.state?.study) {
    state.adult = home
    state.exam = !parentApp
    state.handoff = true
    history.replaceState({ study: true }, '', '#' + studyPath('lock'))
  }
  navigate()
  setInterval(tick, 1000)
}
function resolveRoute(isValid) {
  if (account.blocked) {
    history.replaceState(null, '', '#' + route)
    return
  }
  let id = location.hash.slice(1) || home
  if (!isValid(id) && !(isStudy(id) && (state.locked || state.handoff))) {
    id = home
    history.replaceState(null, '', '#' + home)
  }
  if (!parentApp && !isStudy(id) && !teacherAllowed(id)) {
    id = classroomPage
    history.replaceState(null, '', '#' + id)
  }
  if (!guardStudy(id) || id === route) return
  modal.close()
  state.project = false
  return id
}
