// 移动端会员页沿用 KratosMyPage 的资料卡和业务扩展区。
const english = () => account.language === 'English'
const localText = (zh, en) => (english() ? en : zh)
function memberTitle(id) {
  if (!english()) return ''
  return (
    {
      me: 'Me',
      profile: 'Profile',
      settings: 'Settings',
      password: 'Password',
      messages: 'Inbox',
      message: 'Message',
    }[id] || ''
  )
}
function identityCard(edit = false) {
  return `<button class="card accountCard" data-act="${edit ? 'baseAvatar' : 'm/profile'}">${personIcon()}<div><b>${esc(account.name)}</b><small>${account.login}</small></div><span>${edit ? localText('更换头像', 'Change') : localText('个人信息', 'Profile')} ${ico('next', 12)}</span></button>`
}
function familyExtension() {
  if (!state.kids.length)
    return menuCard([
      [
        'home',
        '我的家庭',
        'm/family',
        state.familyRole === 'pending' ? '申请待审核' : state.family || '创建或加入',
      ],
    ])
  return (
    panel(
      '我的家庭',
      childHeader() +
        '<hr>' +
        `<div class="accountLinks">
     ${[
       ['person', '孩子档案', 'm/children'],
       ['users', '家庭成员', 'm/members'],
       ['building', '班级与申请', 'm/links'],
     ]
       .map(([icon, label, target]) => `<button data-act="${target}">${ico(icon, 20)}${label}</button>`)
       .join('')}
     </div>`,
      link('管理家庭', 'm/family'),
    ) +
    menuCard([
      ['chart', '学习报告', 'm/report', kid(), 'blue'],
      ['cal', '考试日历', 'm/exams', '', 'violet'],
      ['scan', '扫码关联班级', 'm/scan'],
    ])
  )
}
function classExtension() {
  if (!room()) return menuCard([['building', '我的班级', 'm/class', '创建或扫码加入']])
  return (
    panel(
      '我的班级',
      `<div class="between selectRow">${classSelect()}<div class="flex">${isCreator() ? badge('创建人', 'violet') : ''}${roleTag()}</div></div>` +
        row('任教学科', mySubjects().join('、')),
      link('管理班级', 'm/class'),
    ) +
    menuCard([
      ['exam', '收取与批改', 'm/collect', room().fresh ? '暂无任务' : toGrade() + ' 份待批改', 'blue'],
      ['users', '学生花名册', 'm/roster', state.names.length + ' 人'],
      ['scan', '扫码加入协作', 'm/scan', '', 'violet'],
    ])
  )
}
function mobileMember(v, list, unread) {
  switch (v) {
    case 'me':
      return (
        identityCard() +
        (parentApp ? familyExtension() : classExtension()) +
        menuCard([
          [
            'message',
            localText('消息', 'Inbox'),
            'm/messages',
            unread
              ? badge(unread + ' ' + localText('条未读', 'unread'), 'red')
              : localText('全部已读', 'All read'),
          ],
          [
            'settings',
            localText('设置', 'Settings'),
            'm/settings',
            localText('账户安全、外观', 'Security & theme'),
          ],
        ])
      )
    case 'profile':
      return identityCard(true) + panel(localText('个人信息', 'Profile'), accountForm())
    case 'settings':
      return settingsPage()
    case 'password':
      return account.passwordSet ? note('已设置登录密码。') : passwordForm()
    case 'messages':
      return mobileInbox(list, unread)
    case 'message':
      return `<section class="card pad">${mailDetail(list.find((m) => m.id === inbox.current))}</section>`
  }
}
function mobileInbox(list, unread) {
  const visible = visibleMail(list)
  const who = parentApp
    ? state.kids.length
      ? btn(kid() + ico('down', 13), 'switchChild', 'text', 'person')
      : '我的消息'
    : room()
      ? `<div class="flex">${classSelect()}${subjectSelect()}</div>`
      : '我的消息'
  const tools = `<div class="between mailTop">${who}${inbox.view !== '已归档' && unread ? link(localText('全部已读', 'Mark all read'), 'baseReadAll') : ''}</div>`
  const categories = `<div class="mailChips">${mailCategories(list)
    .map((c) => btn(c, 'baseCategory:' + c, c === inbox.category ? 'soft' : ''))
    .join('')}</div>`
  const filters = `<div class="segment mailTabs">${notificationViews.map((name, i) => btn(localText(name, ['All', 'Unread', 'Archived'][i]) + (i === 1 && unread ? '  ' + unread : ''), 'baseView:' + name, inbox.view === name ? 'on' : '')).join('')}</div>`
  const cards = visible
    .map(
      (item) =>
        `<section class="card mailItem ${item.read ? '' : 'newMail'}"><button class="openMail" data-act="baseOpen:${item.id}">${tile(item.icon, item.tone)}<span><b>${item.title}</b><small>${item.category}<time>${item.time}</time></small></span></button><div class="mailOps">${mailActions(item)}</div></section>`,
    )
    .join('')
  return (
    tools +
    categories +
    filters +
    (cards ||
      `<div class="mailEmpty">${tile('message')}<h3>暂无消息</h3><small>${inbox.category !== '全部分类' ? '可切换分类查看其他消息' : inbox.view === '已归档' ? '归档的消息将在此显示' : inbox.view === '未读' ? '全部消息均已读完' : '新消息将在此显示'}</small></div>`)
  )
}
function settingsPage() {
  const section = (zh, en, items) =>
    `<section class="settingGroup"><h3>${localText(zh, en)}</h3>${items.map((r) => `<div class="card">${line(...r)}</div>`).join('')}</section>`
  return (
    section('账户安全', 'Account security', [
      [
        'shield',
        localText('多因素认证', 'Two-step verification'),
        'baseMfa',
        account.mfa ? localText('已启用', 'On') : localText('未启用', 'Off'),
      ],
      ...(!account.passwordSet
        ? [['lock', localText('重置密码', 'Reset password'), 'm/password', localText('设置', 'Set'), 'orange']]
        : []),
    ]) +
    section('外观', 'Appearance', [
      [
        'moon',
        localText('主题外观', 'Theme'),
        'baseThemeMenu',
        localText(account.theme, { 跟随系统: 'System', 浅色: 'Light', 深色: 'Dark' }[account.theme]),
      ],
      ['language', localText('语言', 'Language'), 'baseLanguage', account.language, 'blue'],
    ]) +
    section('更多服务', 'More services', [
      ['settings', localText('授权管理', 'Permissions'), 'baseWeChat:授权管理', '', 'orange'],
      ['message', localText('问题反馈', 'Feedback'), 'baseWeChat:问题反馈', '', 'violet'],
      ['phone', localText('联系我们', 'Contact us'), 'baseWeChat:联系我们'],
    ]) +
    btn(localText('退出登录', 'Log out'), 'baseLogout', 'wide danger')
  )
}
function memberAction(key, val) {
  switch (key) {
    case 'baseLanguage':
    case 'baseThemeMenu': {
      const theme = key === 'baseThemeMenu'
      const items = theme ? ['跟随系统', '深色', '浅色'] : ['简体中文', 'English']
      return dialog(
        theme ? localText('主题外观', 'Theme') : localText('语言', 'Language'),
        menuCard(
          items.map((s, i) => [
            theme ? ['phone', 'moon', 'sun'][i] : 'language',
            theme ? localText(s, ['System', 'Dark', 'Light'][i]) : s,
            (theme ? 'baseChooseTheme:' : 'baseChooseLang:') + s,
            s === (theme ? account.theme : account.language) ? ico('check') : '',
          ]),
        ),
      )
    }
    case 'baseChooseTheme':
      modal.close()
      return setAppearance(val)
    case 'baseChooseLang':
      account.language = val
      return done(localText('会员页面已切换至简体中文', 'English preview for member navigation and settings'))
    case 'baseWeChat': {
      const actions = {
        授权管理: '在微信小程序设置中查看相机和相册权限。扫码时需要相机权限。',
        问题反馈: '通过微信反馈页面提交问题描述和截图。',
        联系我们: '打开微信小程序客服会话。',
      }
      return dialog(
        val,
        actions[val] + note('此处为原生服务的入口预览，未调用微信或发送信息。'),
        btn('知道了', 'close', 'primary'),
      )
    }
  }
}
