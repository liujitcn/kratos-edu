// 对照底座 System 会员页面。资料和收件箱只在当前演示窗口内更新。
Object.assign(icons, {
  settings: 'M4 7h6m4 0h6M4 17h10m4 0h2M10 4v6h4V4zM14 14v6h4v-6z',
  message: 'M4 4h16v13H9l-5 4zM8 9h8M8 13h5',
  shield: 'M12 3 4 6v6c0 5 4 8 8 10 4-2 8-5 8-10V6zM9 12l2 2 4-5',
  language: 'M12 2a10 10 0 1 1-.01 0M2 12h20M12 2q-9 10 0 20 9-10 0-20',
  exit: 'M13 4H4v16h9M10 12h11m-4-4 4 4-4 4',
  palette: 'M12 3a9 9 0 1 0 0 18c3 0-1-5 3-5h2a5 5 0 0 0 4-5 9 9 0 0 0-9-8M7 11h.3M10 7h.3M15 7h.3M17 11h.3',
  size: 'M4 6V4h16v2M12 4v16M8 20h8',
})
const memberRoutes = admin
  ? ['profile', 'message/inbox']
  : ['m/me', 'm/messages', 'm/message', 'm/profile', 'm/settings', 'm/password']
const account = {
  name: parentApp ? '林妈妈' : state.teacher,
  login: parentApp ? 'parent_1026' : 'teacher_0216',
  gender: parentApp ? '女' : '男',
  phone: parentApp ? '138****3602' : '139****2816',
  email: parentApp ? 'lin@example.com' : 'chen@example.com',
  idType: '未填写',
  idCode: '',
  avatar: 'default',
  theme: '浅色',
  language: '简体中文',
  mfa: false,
  passwordSet: false,
  blocked: '',
  tab: 'account',
  otherSession: true,
}
const inbox = { read: new Map(), archived: new Set(), deleted: new Set() }
function resetInbox() {
  Object.assign(inbox, { category: '全部分类', view: '全部', current: '' })
}
resetInbox()
const notificationViews = ['全部', '未读', '已归档']
const systemTheme = matchMedia('(prefers-color-scheme: dark)')
function setAppearance(value) {
  account.theme = value
  state.dark = value === '深色' || (value === '跟随系统' && systemTheme.matches)
  render(true)
}
systemTheme.addEventListener('change', () => {
  if (account.theme === '跟随系统') setAppearance(account.theme)
})
const personIcon = () =>
  account.avatar === 'default'
    ? '<img class="memberAvatar" src="../assets/avatar.png" alt="">'
    : `<span class="memberAvatar monogram">${esc(Array.from(account.name)[0])}</span>`

// 只构造当前授权范围的示例。业务待办与消息读状态独立，点击详情操作时再次查找。
function notifications() {
  const list = []
  function add(
    id,
    category,
    icon,
    title,
    time,
    description,
    target = '',
    action = '',
    tone = '',
    removable = true,
    read = false,
  ) {
    if (!inbox.deleted.has(id))
      list.push({
        id,
        category,
        icon,
        title,
        time,
        description,
        target,
        action,
        tone,
        removable,
        read: inbox.read.get(id) ?? read,
        archived: inbox.archived.has(id),
      })
  }
  if (parentApp) {
    if (state.sampleChild) {
      if (state.linked && state.status === '待提交')
        add(
          'homework',
          '作业',
          'file',
          '数学作业今天 18:00 截止',
          '今天 14:00',
          '你有一份数学作业还未代交。孩子完成后可拍照代交，纸质作业也可以交给老师。',
          'm/detail',
          '查看作业',
          'blue',
          false,
        )
      add(
        'week' + state.kid,
        '学情',
        'chart',
        kid() + '的学习周报已生成',
        '昨天 19:30',
        '本周报告已更新。可查看首次作答、订正和同类新题的表现。',
        'm/week',
        '查看周报',
      )
    }
    if (state.sampleFamily && state.familyRole === 'owner' && !state.familyResult)
      add(
        'family',
        '家庭',
        'users',
        '王奶奶申请加入家庭',
        '昨天 10:24',
        '有家长申请加入当前家庭。请先核实申请人及孩子的授权范围。',
        'm/familyapply',
        '核对申请',
        'orange',
        false,
        true,
      )
  } else if (room() && !room().fresh) {
    const key = room().messageID
    if (manageRoster() && pending())
      add(
        key + 'family',
        '家校',
        'users',
        '有新的家校申请',
        '今天 14:02',
        cls() + '有 ' + pending() + ' 条家长申请待核对。请核实学生姓名和班内编号，同名学生需手动选择。',
        admin ? 'classroom/applications' : 'm/queue',
        '核对申请',
        'orange',
        false,
      )
    add(
      key + state.subject + 'correction',
      '作业',
      'exam',
      state.subject + '作业收到一份订正',
      '今天 13:55',
      cls() + '有一份' + state.subject + '作业待复核。请查看第 4 题的原作答与订正记录。',
      admin ? 'homework/correction' : 'm/correct',
      '查看订正',
      'blue',
    )
    if (isHead())
      add(
        key + 'report',
        '学情',
        'chart',
        '班级综合周报已更新',
        '昨天 18:00',
        cls() + '近 7 天的各科成绩、预计作业负担和重点关注名单已整理完毕。',
        admin ? 'report/class' : 'm/analysis',
        '查看学情',
        '',
        true,
        true,
      )
  }
  add(
    'system',
    '系统',
    'shield',
    '账号登录提醒',
    '12/27 09:20',
    '你的账号已在' + (admin ? '电脑浏览器' : '微信小程序') + '登录。如非本人操作，请检查账户安全设置。',
    admin ? 'profile' : 'm/settings',
    '查看安全设置',
    'violet',
    true,
    true,
  )
  return list
}
const unreadCount = (list = notifications()) => list.filter((item) => !item.archived && !item.read).length
const mailCategories = (list) => ['全部分类', ...new Set(list.map((item) => item.category))]
function visibleMail(list) {
  if (!mailCategories(list).includes(inbox.category)) inbox.category = '全部分类'
  return list.filter(
    (item) =>
      (inbox.category === '全部分类' || item.category === inbox.category) &&
      item.archived === (inbox.view === '已归档') &&
      (inbox.view !== '未读' || !item.read),
  )
}
function mailActions(item) {
  return (
    (admin && item.read ? link('标为未读', 'baseUnread:' + item.id) : '') +
    (item.archived ? link('恢复', 'baseRestore:' + item.id) : link('归档', 'baseArchive:' + item.id)) +
    (item.removable ? btn('删除', 'baseDelete:' + item.id, 'text danger') : '')
  )
}
function mailDetail(item) {
  if (!item)
    return note('此消息已删除或不在当前可见范围。') + link('返回消息', admin ? 'message/inbox' : 'm/messages')
  return `<article class="mailDetail">${admin ? '' : '<h2>' + item.title + '</h2>'}<div class="flex wrap">${badge(item.category, item.tone)}<small>${item.time}</small></div><p>${item.description}</p>${item.target ? btn(item.action, 'baseVisit:' + item.id, admin ? 'primary' : 'primary wide') : ''}</article>`
}
function accountForm() {
  const edit = (label, key, extra = '') =>
    field(
      label,
      `<input name="${key}" value="${esc(account[key])}" maxlength="${key === 'phone' ? 20 : 50}" autocomplete="off" ${extra}>`,
    )
  return `<form class="memberForm" onsubmit="return false">
    ${field('用户名', `<b>${account.login}</b>`)}
    ${edit('手机号', 'phone', 'inputmode="tel"')}
    ${edit('昵称', 'name', 'required')}
    ${edit('邮箱', 'email', 'type="email"')}
    ${field('证件类型', select(['未填写', '居民身份证', '护照'], '证件类型', account.idType))}
    ${edit('证件号码', 'idCode', 'placeholder="选填"')}
    <div class="field"><span>性别</span><div class="gender">${['男', '女', '未知'].map((x) => `<label><input type="radio" name="gender" value="${x}" ${account.gender === x ? 'checked' : ''}> ${x}</label>`).join('')}</div></div>
    <small>仅本窗口演示，请使用虚构资料。</small>
    <div class="memberSave">${btn('保存', 'baseSave', admin ? 'primary' : 'primary wide')}</div>
  </form>`
}
function passwordForm() {
  const rows = admin ? ['当前密码', '新密码', '确认密码'] : ['新密码', '确认密码']
  return panel(
    admin ? '修改密码' : '重置密码',
    note('原型使用模拟密码，不需要输入真实凭据。') +
      rows
        .map((label) => field(label, '<span class="mockPassword" aria-label="示例密码">••••••••••••</span>'))
        .join('') +
      '<div class="between"><small>密码强度</small>' +
      badge('强', 'green') +
      '</div>' +
      bar(100, 'green') +
      '<div class="memberSave">' +
      btn(admin ? '确认修改' : '设置密码', 'basePassword', admin ? 'primary' : 'primary wide') +
      '</div>',
  )
}
function accountGate() {
  const locked = account.blocked === 'lock'
  document.title = locked ? '屏幕已锁定' : '已退出登录'
  app.innerHTML = `<main class="accountGate"><section class="card">${tile(locked ? 'lock' : 'person')}<h2>${document.title}</h2><p>Kratos Edu · ${admin ? '管理端' : state.kind + '端'}</p>${btn(locked ? '模拟验证并解锁' : '模拟重新登录', 'baseResume', 'primary')}</section></main>`
}
function accountAction(key, val) {
  const item = notifications().find((m) => m.id === val)
  if (state.locked || (account.blocked && key !== 'baseResume')) return
  switch (key) {
    case 'baseOpen':
      if (!item) return
      inbox.current = val
      inbox.read.set(val, true)
      if (!admin) return go('m/message')
      render(true)
      return adminDrawer(item.title, mailDetail(item), 720)
    case 'baseVisit':
      if (!item?.target) return done('消息已失效，请返回列表')
      if (item.category === '学情' && !parentApp) state.reportSubject = ''
      if (item.target === 'profile') account.tab = 'security'
      return go(item.target)
    case 'baseCategory':
    case 'baseView':
      inbox[key === 'baseCategory' ? 'category' : 'view'] = val
      return render()
    case 'baseReadAll':
      for (const m of notifications()) if (!m.archived) inbox.read.set(m.id, true)
      return done('已将当前范围的消息全部标为已读')
    case 'baseUnread':
      if (!admin || !item) return
      inbox.read.set(val, false)
      return render(true)
    case 'baseDelete':
    case 'baseArchive':
      if (!item || (key === 'baseDelete' && !item.removable)) return
      return verify(
        key === 'baseDelete' ? '删除消息' : '归档消息',
        row('消息', item.title) +
          note(
            key === 'baseDelete'
              ? '删除后不能恢复，业务记录仍然保留。'
              : '可在「已归档」中恢复。归档不影响业务待办。',
          ),
        key + 'OK:' + val,
        key === 'baseDelete' ? '确认删除' : '确认归档',
      )
    case 'baseRestore':
    case 'baseArchiveOK':
    case 'baseDeleteOK':
      if (!item) return
      if (key === 'baseRestore') inbox.archived.delete(val)
      else if (key === 'baseArchiveOK') inbox.archived.add(val)
      else if (item.removable) inbox.deleted.add(val)
      return done(key === 'baseRestore' ? '消息已恢复' : key === 'baseArchiveOK' ? '消息已归档' : '消息已删除')
    case 'baseSave': {
      const form = document.querySelector('.memberForm')
      if (!form.reportValidity()) return
      const fields = Object.fromEntries(new FormData(form))
      Object.assign(account, fields, { idType: chosenField('证件类型') })
      return done('个人信息已保存')
    }
    case 'baseAvatar':
      return dialog(
        '更换头像',
        `<div class="avatarOptions"><button data-act="baseChoose:default"><img class="memberAvatar" src="../assets/avatar.png" alt="">默认头像</button><button data-act="baseChoose:initial"><span class="memberAvatar monogram">${esc(Array.from(account.name)[0])}</span>昵称头像</button></div>`,
      )
    case 'baseChoose':
      account.avatar = val
      modal.close()
      document.querySelectorAll('.memberAvatar').forEach((el) => {
        if (!el.closest('dialog')) el.outerHTML = personIcon()
      })
      return message('头像已更新')
    case 'baseMfa':
      return verify(
        '多因素认证',
        row('验证方式', '身份验证器') +
          note(
            account.mfa
              ? '关闭后登录时将不再进行二次验证。'
              : '正式启用前需完成身份验证，并绑定验证器。此处仅模拟成功状态。',
          ),
        'baseMfaOK',
        account.mfa ? '模拟验证并关闭' : '模拟验证并启用',
      )
    case 'baseMfaOK':
      account.mfa = !account.mfa
      return done(account.mfa ? '已模拟启用多因素认证' : '已模拟关闭多因素认证')
    case 'basePassword':
      account.passwordSet = true
      if (!admin) act('mBack')
      return message('已模拟设置密码')
    case 'baseLogout':
      return verify('退出登录', '退出后需重新登录才能访问当前账号。', 'baseLeave', '确认退出')
    case 'baseLock':
    case 'baseLeave':
      account.blocked = key === 'baseLock' ? 'lock' : 'logout'
      modal.close()
      modal.replaceChildren()
      stack = []
      return render()
    case 'baseResume': {
      const locked = account.blocked === 'lock'
      account.blocked = ''
      if (locked) return render()
      resetInbox()
      account.tab = 'account'
      if (admin) state.tabs = [home]
      return go(home)
    }
    default:
      return memberAction(key, val)
  }
}
