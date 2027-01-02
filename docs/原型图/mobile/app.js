// 固定入口决定可访问的页面，共用的消息与扫码按本端身份渲染。
const allowed = (id) => id.startsWith('m/') && Object.hasOwn(views, id.slice(2))
// 退出、解散和首次使用都从空家庭开始，不能把原孩子的任务和授权带入新家庭。
function clearFamily() {
  stack = []
  resetInbox()
  Object.assign(state, {
    family: '',
    timezone: '',
    familyRole: 'none',
    sampleFamily: false,
    familyResult: '',
    invitedChild: 0,
    kids: [],
    grades: [],
    kid: 0,
    joined: {},
    codes: {},
    preview: '',
    photos: [],
    plans: [],
    causes: {},
    again: false,
    corrected: false,
    hwFilter: '全部',
    weekDay: 1,
    adult: '',
    back: false,
  })
}

// 默认样例为已有孩子的创建人，首次使用和获批后的样例分别从独立链接打开。
if (parentApp) {
  const example = new URLSearchParams(location.search).get('family')
  if (example === 'none' || example === 'member') {
    clearFamily()
    account.name = '周女士'
  }
  if (example === 'member') {
    Object.assign(state, { family: '温暖小家', familyRole: 'member', kids: ['小满'], grades: ['五年级'] })
  }
}

// 返回、旧链接和直接访问都按当前家庭关系判断。学生模式优先执行交接和锁屏校验。
function parentRoute(id) {
  if (isStudy(id) || id === 'm/family' || memberRoutes.includes(id)) return id
  if (state.familyRole === 'pending') return 'm/family'
  if (id === 'm/apply' && state.preview !== state.scan) id = 'm/scan'
  if (state.familyRole === 'none') return ['m/scan', 'm/apply'].includes(id) ? id : 'm/family'
  if (!state.kids.length && !['m/members', 'm/children', 'm/familyapply'].includes(id)) return 'm/family'
  if (state.familyRole !== 'owner' && ['m/familyqr', 'm/familyapply'].includes(id)) return 'm/family'
  return id
}
function render(keep = false) {
  const scroll = keep ? document.querySelector('main')?.scrollTop || 0 : 0
  document.body.className = 'hand ' + (state.dark ? 'dark' : '')
  if (account.blocked) return accountGate()
  document.title =
    (route === 'm/apply' ? state.scan : views[route.slice(2)] || studyTitles[route.slice(2)]) +
    ' · ' +
    state.kind +
    '端 · Kratos Edu'
  app.innerHTML = mobile()
  document.querySelector('main').scrollTop = scroll
  tick()
}
function navigate() {
  let id = resolveRoute(allowed)
  if (!id) return
  if (parentApp) {
    const next = parentRoute(id)
    if (next !== id) history.replaceState(null, '', '#' + next)
    id = next
    if (id !== 'm/apply') state.preview = ''
  }
  if (state.back) state.back = false
  else if (stack.at(-1) === id) stack.pop()
  else if (route && !isStudy(route) && !isStudy(id)) stack.push(route)
  if (activeTabs().some((t) => t[0] === id.slice(2))) stack = []
  if (id === 'm/message') {
    const item = notifications().find((m) => m.id === inbox.current)
    if (item) inbox.read.set(item.id, true)
    else {
      id = 'm/messages'
      stack = []
      history.replaceState(null, '', '#' + id)
    }
  }
  route = id
  render()
}
function act(action) {
  if (action === 'overview') {
    state.reportSubject = ''
    return go('m/analysis')
  }
  if (allowed(action) || isStudy(action)) {
    if (parentApp && action === 'm/apply' && route === 'm/scan') state.preview = state.scan
    if (action === 'm/photo') state.again = false
    if (action === 'm/collect') state.queueFilter = '全部'
    if (action === gradeRoute && state.receipts[state.gradeIndex] !== '待批改' && toGrade())
      changeGradingStudent(state.receipts.indexOf('待批改'))
    return go(action)
  }
  const [key, val] = action.split(':'),
    i = Number(val)
  if (
    !parentApp &&
    !manageRoster() &&
    ['studentNew', 'studentSave', 'unlink', 'approve', 'accept', 'reject', 'rejectOK'].includes(key)
  )
    return
  const owner = state.familyRole === 'owner'
  if (['familyNew', 'familySave'].includes(key) && state.familyRole !== 'none')
    return message(state.familyRole === 'pending' ? '请先撤回家庭申请' : '你已有家庭，不能重复创建或加入')
  if (
    !owner &&
    ['childNew', 'childEdit', 'childSave', 'guardian', 'familyResult', 'dissolve', 'dissolveOK'].includes(key)
  )
    return message('仅家庭创建人可操作')
  switch (key) {
    case 'studentNew':
      return dialog(
        '添加学生',
        field('姓名', input('', '输入学生姓名', 'studentName')) +
          row('班内编号', number(state.names.length)) +
          note('按班内编号区分同名学生。'),
        confirmButtons('添加学生', 'studentSave'),
      )
    case 'studentSave': {
      const el = modal.querySelector('[name=studentName]')
      if (!el.value) return el.focus()
      state.names.push(esc(el.value))
      return done('已添加学生')
    }
    case 'profile':
      return dialog('家庭成员', row('姓名', esc(account.name)) + row('身份', '家庭创建人'))

    case 'saved':
      if (route === 'm/collect' && modal.querySelector('[data-field="收取情况"]')) {
        const score = modal.querySelector('input')
        if (chosenField('收取情况') === '已收') {
          if (!score.reportValidity()) return
          receive(state.paperStudent, '老师纸质收取', score.value ? Number(score.value) : null)
        }
        return done('已登记收取情况')
      }
      return done('演示操作已确认')
    case 'mBack':
      state.back = true
      return go(
        stack.pop() ||
          {
            'm/links': 'm/family',
            'm/familyapply': 'm/family',
            'm/profile': 'm/me',
            'm/settings': 'm/me',
            'm/password': 'm/settings',
            'm/message': 'm/messages',
            'm/family': 'm/me',
            'm/collect': 'm/teacher',
          }[route] ||
          home,
      )
    case 'switchChild':
      return dialog(
        '切换孩子',
        menuCard(state.kids.map((n, j) => ['person', n, 'child:' + j, j === state.kid ? '当前孩子' : ''])),
        link(owner ? '管理孩子档案' : '查看授权孩子', 'm/children'),
      )
    case 'child':
      state.kid = i
      resetInbox()
      state.photos = []
      state.again = false
      state.weekDay = 1
      return done('已切换至' + kid())
    case 'childNew':
    case 'childEdit':
      return dialog(
        '孩子档案',
        field('称呼', input(state.kids[i] || '', '请输入称呼', 'childName')) +
          field(
            '年级',
            select(['五年级', '二年级', '一年级', '三年级', '四年级', '六年级'], '年级', state.grades[i]),
          ) +
          field('偏好学科', subjectSelect()),
        confirmButtons('保存', 'childSave:' + (val || '')),
      )
    case 'childSave': {
      const n = modal.querySelector('[name=childName]').value
      if (!n) return modal.querySelector('input').reportValidity() && modal.querySelector('input').focus()
      const index = val ? i : state.kids.length
      state.kids[index] = esc(n)
      state.grades[index] = chosenField('年级')
      return done('已保存孩子档案')
    }
    case 'familyNew':
      return dialog(
        '创建家庭',
        field('家庭名称', '<input name="familyName" placeholder="输入家庭名称" required maxlength="128">') +
          field('时区', select(['亚洲 / 上海', '亚洲 / 香港', '亚洲 / 新加坡'], '时区')) +
          note('每位家长只能有一个家庭。家人已创建家庭时，请取消后扫码加入。'),
        confirmButtons('创建家庭', 'familySave'),
      )
    case 'familySave': {
      const n = modal.querySelector('[name=familyName]')
      if (!n || !n.reportValidity()) return
      state.family = esc(n.value)
      state.familyRole = 'owner'
      state.timezone = chosenField('时区')
      return done('已创建家庭，请添加孩子')
    }
    case 'familyResult':
      if (!state.sampleFamily || state.familyResult || route !== 'm/familyapply') return
      state.familyResult = val
      return done('家庭申请' + val)
    case 'guardian':
      return dialog(
        '家长权限 · ' + (val === 'grandma' ? '王奶奶' : '林爸爸'),
        state.kids
          .map((n, j) => `<label class="row">${n}<input type="checkbox" ${j ? '' : 'checked'}></label>`)
          .join('') + note('取消授权将同时停止对应的班级访问。'),
        confirmButtons('保存权限', 'saved'),
      )
    case 'dissolve':
      return verify(
        '解散家庭',
        note('所有成员将失去家庭和相关班级访问权，邀请和待审申请同时关闭。') +
          row('当前家庭', state.family) +
          field('核对名称', '<input name="confirmFamily" placeholder="输入完整家庭名称" required>'),
        'dissolveOK',
        '确认解散',
      )
    case 'leaveFamily':
      if (state.familyRole !== 'member') return
      return verify(
        '退出家庭',
        '退出「' + state.family + '」后，你将无法再查看孩子档案、相关班级和学习记录。其他成员不受影响。',
        'leaveOK',
        '确认退出',
      )
    case 'dissolveOK':
    case 'leaveOK':
      if (key === 'dissolveOK') {
        const name = modal.querySelector('[name=confirmFamily]')
        if (!name) return
        name.setCustomValidity(esc(name.value) === state.family ? '' : '请输入正确的家庭名称')
        if (!name.reportValidity()) return
      } else if (state.familyRole !== 'member') return
      clearFamily()
      go('m/family')
      return message(key === 'dissolveOK' ? '家庭已解散' : '已退出家庭')
    case 'unlink':
      return verify('解除班级关联？', '相关授权和推送将停止，保留原班的学习记录。', 'saved')
    case 'day':
      state.weekDay = i
      return render(true)
    case 'queueFilter':
    case 'hwFilter':
      state[key] = val
      return render(true)
    case 'familyCode':
      return dialog(
        '已有家庭',
        '你已属于「' + state.family + '」，不能再加入其他家庭。本次扫码未使用邀请名额。',
        btn('知道了', 'close', 'primary'),
      )
    case 'invalid':
      return dialog('二维码已失效', '请联系邀请人刷新二维码，然后重新扫描。', btn('重新扫码', 'close', 'primary'))
    case 'apply':
      if (route !== 'm/apply') return
      if (!parentApp) {
        state.collaborating = true
        go('m/class')
      } else {
        if (state.preview !== state.scan || state.familyRole === 'pending') return message('请重新扫码')
        state.preview = ''
        if (state.familyRole === 'none') {
          state.familyRole = 'pending'
          // 原型以提交时间计算待审期限，二维码失效不会中断已提交的申请。
          state.applicationTimer = setTimeout(
            () => {
              state.familyRole = 'none'
              go('m/family')
              message('家庭申请已过期，请重新选择')
            },
            24 * 60 * 60 * 1000,
          )
          go('m/family')
        } else {
          state.joined[state.kid] = '待审核'
          // 提交后返回发起扫码的页面，跳过已使用的二维码与申请表。
          state.back = true
          if (stack.at(-1) === 'm/scan') stack.pop()
          if (stack.at(-1) === 'm/links') stack.pop()
          go('m/links')
        }
      }
      return message(state.scan === '关联班级' ? '已提交，请等待老师审核' : '已提交，请等待创建人审核')
    case 'withdraw':
      if (val === 'teacher') state.collaborating = false
      else if (val === 'family') {
        if (state.familyRole !== 'pending') return
        clearTimeout(state.applicationTimer)
        state.familyRole = 'none'
      } else delete state.joined[state.kid]
      return done('已撤回申请')
    case 'photoAgain':
      state.again = true
      state.photos = []
      return go('m/photo')
    case 'addPhoto':
      if (state.photos.length < 6) {
        state.photos.push(state.photos.length)
        render(true)
      }
      return
    case 'removePhoto':
      state.photos.splice(i, 1)
      return render(true)
    case 'move':
      state.photos.splice(i - 1, 0, state.photos.splice(i, 1)[0])
      return render(true)
    case 'submitPhoto':
      if (!state.photos.length) return message('请先添加作业照片')
      if (!state.again && state.status !== '待提交') return message('这份作业已经提交，无需重复提交')
      return verify(
        '确认代交作业',
        row('孩子', kid()) + row('照片', state.photos.length + ' 页') + note('提交后同一轮不能重复代交。'),
        'submitOK',
        '确认提交',
      )
    case 'submitOK':
      if (state.again) state.corrected = true
      else {
        receive(0, '家长拍照')
        changeGradingStudent(0)
      }
      state.back = true
      if (stack.at(-1) === (state.again ? 'm/feedback' : 'm/detail')) stack.pop()
      go(state.again ? 'm/feedback' : 'm/detail')
      state.again = false
      state.photos = []
      return message('作业已收取')
    case 'examInfo':
    case 'examResult':
      return dialog(
        '考试信息',
        row('方式', key === 'examInfo' ? '学校设备作答' : '纸质考试') +
          row('状态', key === 'examInfo' ? '待考' : '已公布 · 92 分') +
          note(key === 'examInfo' ? '由老师在学校设备上开启。' : '建议加强阅读理解中的信息提取。'),
      )
    case 'savePlan':
      state.plans.push({
        k: state.kid,
        t: chosenField('知识点'),
        desc: chosenField('题量') + ' · ' + chosenField('周期'),
      })
      go('m/practice')
      return message('已安排练习')
    case 'keys':
      return dialog(
        '家长核对页',
        familyPoints()
          .map((t, j) => row(t, 'ABCD'[familyExamples()[j][2]]))
          .join(''),
      )
    case 'record':
      go('m/practice')
      return message('已登记为家长评价')
    case 'mistake':
      return dialog(
        '错题详情',
        familyExamples()[i][0] +
          note(familyExamples()[i][3]) +
          field('错因', select(['审题有误', '方法选择不当', '知识点未掌握', '解答过程出错'], '原因')),
        confirmButtons('保存错因', 'cause:' + i),
      )
    case 'cause':
      state.causes ??= {}
      state.causes[state.kid + ':' + i] = chosenField('原因')
      return done('已保存错因')
    case 'startReview':
      return selectStudent('m/quiz', '错题复习')
    case 'startHomework':
      return selectStudent('m/task', '班级作业')
    case 'start':
      return selectStudent('m/task')
    case 'rosterInfo':
      state.reportSubject = ''
      if (!manageRoster()) return reportAction('learner', val, i)
      return dialog(
        state.names[i],
        row('班内编号', number(i)) + row('家长关联', isLinked(i) ? state.names[i][0] + '爸爸' : '未关联'),
        (room().fresh ? '' : link('查看学情', 'learner:' + i)) +
          (isLinked(i) ? btn('解除关联', 'unlink') : btn('邀请家长', 'm/invite')),
      )
    case 'unsubmitted':
      state.queueFilter = '未交'
      return go('m/collect')
    case 'paper':
      state.paperStudent = i
      return dialog(
        '纸质收取 · ' + state.names[i],
        field('收取情况', select(['已收', '未交'], '收取情况')) +
          field('总分', '<input type="number" min="0" max="100" placeholder="可选">') +
          note('未交不记零分。无逐题记录时不生成错题。'),
        confirmButtons('登记', 'saved'),
      )
    default:
      return teachingAction(key, val, i)
  }
}
function fieldChange(f, el) {
  if (f === '孩子') {
    state.kid = el.selectedIndex
    resetInbox()
    state.photos = []
    const claim = document.querySelector('[name=claim]')
    if (claim) claim.value = kid()
    if (route === 'm/plan') render(true)
    return
  }
}
startApp()
