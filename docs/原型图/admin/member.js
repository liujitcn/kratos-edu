// 顶栏与系统页面参照 kratos-admin 的 ToolBarRight、Notification 和 Profile。
const layout = {
  size: 'defaultSize',
  hideTabs: false,
  hideCrumb: false,
  grayMode: false,
  weakMode: false,
  color: '',
}
const colors = { 默认: '', 蓝色: '#287bd6', 紫色: '#7862d8', 橙色: '#ce6814', 玫红: '#db4072' }
const adminText = (zh, en) => (account.language === 'English' ? en : zh)
function adminTools() {
  const count = unreadCount()
  return `<div class="tools"><span class="inboxBell">${ib('bell', 'baseNotifications', adminText('我的消息', 'Inbox'))}${count ? '<i>' + count + '</i>' : ''}</span>
    ${ib('language', 'baseLocale', adminText('语言', 'Language'))}${ib('size', 'baseSize', adminText('组件大小', 'Size'))}
    ${ib('search', 'search', adminText('搜索菜单', 'Search'))}${ib('palette', 'baseAppearance', adminText('主题设置', 'Theme'))}${ib('full', 'fullscreen', adminText('全屏显示', 'Fullscreen'))}
    <button data-act="baseUserMenu" class="user" aria-label="${adminText('用户菜单', 'User menu')}">${personIcon()}<span>${esc(account.name)}</span>${ico('down', 13)}</button></div>`
}
// 浮层就近对齐触发按钮，收件箱详情与主题使用不同宽度的抽屉。
function toolPopup(action, content, width) {
  const right = document.querySelector(`.tools [data-act="${action}"]`).getBoundingClientRect().right
  dialog('', content, '', width)
  modal.className = 'accountPop'
  modal.querySelector('.dialogBody button')?.focus()
  modal.style.setProperty('--offset', Math.max(10, Math.min(innerWidth - right, innerWidth - width - 12)) + 'px')
}
function adminDrawer(title, content, width) {
  dialog(title, content, '', width)
  modal.className = 'drawer'
}
function notificationPopup() {
  const list = notifications().filter((m) => !m.archived)
  const entries = list
    .map(
      (m) =>
        `<button class="quickMail ${m.read ? '' : 'fresh'}" data-act="baseOpen:${m.id}">${tile(m.icon, m.tone)}<span>${m.title}</span><small>${m.time}</small></button>`,
    )
    .join('')
  return toolPopup(
    'baseNotifications',
    `<div class="between"><b>${adminText('我的消息', 'Inbox')}</b>${link(adminText('全部已读', 'Mark all read'), 'baseReadAll')}</div>
    ${entries || '<p class="noMail">暂无消息</p>'}<button class="moreMail" data-act="baseAllMail">${adminText('查看全部', 'View all')} ${ico('next', 14)}</button>`,
    360,
  )
}
function adminInbox() {
  const list = notifications()
  const visible = visibleMail(list)
  const rows = visible.map((m) => [
    link(m.title, 'baseOpen:' + m.id),
    badge(m.category, m.tone),
    m.read ? '已读' : badge('未读', 'red'),
    m.time,
    link('查看', 'baseOpen:' + m.id) + mailActions(m),
  ])
  return `<div class="card search">
    ${field('消息分类', select(mailCategories(list), '消息分类', inbox.category))}
    ${field('阅读状态', select(notificationViews, '阅读状态', inbox.view))}
    <div class="flex">${btn('重置', 'baseReset', '', 'reload')}</div></div>
    <section class="card records"><div class="toolbar between">
      ${btn('全部已读', 'baseReadAll', 'primary', 'check')}
      <div class="flex wrap">${room() ? classSelect() + subjectSelect() : ''}${ib('reload', 'refresh', '刷新')}</div>
    </div>${table(['消息标题', '分类', '阅读状态', '接收时间', '操作'], rows)}
    <div class="pager">共 ${rows.length} 条 <span class="tag">1</span></div></section>`
}
const profileTabs = [
  ['account', '账号信息', '管理头像和个人资料'],
  ['security', '安全设置', '登录密码、手机号和多因素认证'],
  ['password', '修改密码', '更新账号的登录密码'],
  ['session', '登录会话', '管理已登录的设备'],
  ['login-log', '登录记录', '查看最近的登录活动'],
]
function adminProfile() {
  const nav = profileTabs
    .map(
      ([key, label, hint]) =>
        `<button data-act="baseTab:${key}" class="${account.tab === key ? 'current' : ''}"><span><strong>${label}</strong><small>${hint}</small></span>${ico('next', 14)}</button>`,
    )
    .join('')
  return `<div class="profileShell"><nav class="card profileNav">${nav}</nav><div>${profileContent()}</div></div>`
}
function profileContent() {
  switch (account.tab) {
    case 'account': {
      const entries = [
        ['用户名', account.login],
        ['昵称', account.name],
        ['性别', account.gender],
        ['手机号', account.phone],
        ['邮箱', account.email],
        ['证件类型', account.idType],
        ['证件号码', account.idCode],
        ['角色', '老师'],
        ['部门', '教学组'],
        ['创建时间', '2026-09-01 08:30:00'],
      ]
      return panel(
        '账号信息',
        `<div class="profileBase"><div class="profilePortrait"><button data-act="baseAvatar" aria-label="更换头像">${personIcon()}${tile('camera')}</button><b>个人头像</b><small>点击头像更换</small></div>
        <div class="profileFields">${entries.map(([label, v]) => `<div><small>${label}</small>${esc(v || '未填写')}</div>`).join('')}</div></div>`,
        btn('编辑资料', 'baseEdit', 'soft', 'edit'),
      )
    }
    case 'security':
      return panel(
        '安全设置',
        [
          [
            '登录密码',
            account.passwordSet ? '密码已更新' : '建议定期更新登录密码',
            '修改密码',
            'baseTab:password',
          ],
          ['手机号', esc(account.phone || '未绑定'), account.phone ? '更换手机号' : '绑定手机号', 'basePhone'],
          [
            '多因素认证',
            account.mfa ? '已启用身份验证器' : '启用后，登录时将增加一次身份验证',
            account.mfa ? '关闭认证' : '启用认证',
            'baseMfa',
          ],
        ]
          .map(
            ([label, desc, title, action]) =>
              `<div class="securityRow between"><div><b>${label}</b><p>${desc}</p></div>${btn(title, action, 'soft')}</div>`,
          )
          .join(''),
        badge('账号正常', 'green'),
      )
    case 'password':
      return `<div class="profilePassword">${passwordForm()}</div>`
    case 'session':
      return panel(
        '登录会话',
        table(
          ['设备', '最近活动', '登录方式', '操作'],
          [
            ['Chrome · macOS', '刚刚', '账号密码', badge('当前会话')],
            ...(account.otherSession
              ? [['微信 · iOS', '昨天 18:30', '微信登录', link('退出会话', 'baseRevoke')]]
              : []),
          ],
        ),
      )
    case 'login-log':
      return panel(
        '登录记录',
        table(
          ['登录时间', '设备', '登录方式', '状态'],
          [
            ['2026-12-29 08:16', 'Chrome · macOS', '账号密码', badge('成功', 'green')],
            ['2026-12-28 18:30', '微信 · iOS', '微信登录', badge('成功', 'green')],
            ['2026-12-27 09:20', 'Chrome · macOS', '账号密码', badge('成功', 'green')],
          ],
        ),
      )
  }
}
function appearanceDrawer() {
  const toggle = (label, key, checked) =>
    `<div class="between"><span>${label}</span><button role="switch" aria-label="${label}" aria-checked="${checked}" data-act="baseToggle:${key}"></button></div>`
  const swatches = Object.entries(colors)
    .map(
      ([name, value]) =>
        `<button style="background:${value || '#009688'}" aria-label="${name}" title="${name}" data-act="baseColor:${name}">${layout.color === value ? ico('check', 15) : ''}</button>`,
    )
    .join('')
  return adminDrawer(
    adminText('主题设置', 'Theme'),
    `<section class="themeOptions">
    <h3>全局主题</h3><div class="between">主题颜色<div class="swatches">${swatches}</div></div>
    ${toggle('深色模式', 'dark', state.dark)}${toggle('灰色模式', 'grayMode', layout.grayMode)}${toggle('色弱模式', 'weakMode', layout.weakMode)}
    <hr><h3>界面设置</h3>${toggle('折叠菜单', 'fold', state.fold)}${toggle('面包屑', 'hideCrumb', !layout.hideCrumb)}${toggle('页签', 'hideTabs', !layout.hideTabs)}
  </section>`,
    290,
  )
}
function memberAction(key, val) {
  switch (key) {
    case 'baseNotifications':
      return notificationPopup()
    case 'baseAllMail':
      resetInbox()
      return go('message/inbox')
    case 'baseReset':
      resetInbox()
      return render()
    case 'baseUserMenu':
      return toolPopup(
        key,
        `<div class="userSummary">${personIcon()}<div><strong>${esc(account.name)}</strong><small>老师 / 教学组</small></div></div>` +
          (room()
            ? `<div class="currentClass"><b>${cls()}</b><small>${[isCreator() ? '创建人' : '', isHead() ? '班主任' : '任课老师', mySubjects().join('、')].filter(Boolean).join(' · ')}</small></div>`
            : '') +
          [
            ['person', adminText('个人中心', 'Profile'), 'profile'],
            ['lock', adminText('锁定屏幕', 'Lock screen'), 'baseLock'],
            ['exit', adminText('退出登录', 'Log out'), 'baseLogout'],
          ]
            .map(([i, t, k]) => btn(t, k, '', i))
            .join(''),
        226,
      )
    case 'baseTab':
      account.tab = val
      return render()
    case 'baseEdit':
      return dialog('编辑资料', accountForm(), '', 550)
    case 'basePhone':
      return verify(
        '绑定手机号',
        field('新手机号', '<input name="replacement" required maxlength="20" placeholder="填写虚构号码">') +
          note('演示不会发送验证码。'),
        'basePhoneOK',
        '模拟验证并保存',
      )
    case 'basePhoneOK': {
      const phone = modal.querySelector('[name=replacement]')
      if (!phone.reportValidity()) return
      account.phone = phone.value
      return done('手机号已更新')
    }
    case 'baseRevoke':
      return verify('退出其他会话', '该设备需要重新登录。', 'baseRevokeOK', '退出会话')
    case 'baseRevokeOK':
      account.otherSession = false
      return done('该会话已退出')
    case 'baseSize':
    case 'baseLocale': {
      const size = key === 'baseSize'
      const choices = size
        ? [
            ['largeSize', '大型'],
            ['defaultSize', '默认'],
            ['smallSize', '小型'],
          ]
        : [
            ['简体中文', '简体中文'],
            ['English', 'English'],
          ]
      return toolPopup(
        key,
        choices
          .map(([value, title]) =>
            btn(
              title,
              (size ? 'baseChooseSize:' : 'baseChooseLang:') + value,
              (size ? layout.size : account.language) === value ? 'soft' : '',
            ),
          )
          .join(''),
        135,
      )
    }
    case 'baseChooseSize':
      layout.size = val
      return done('已切换表单和表格尺寸')
    case 'baseChooseLang':
      account.language = val
      return done(adminText('顶栏已切换至简体中文', 'English toolbar preview'))
    case 'baseAppearance':
      return appearanceDrawer()
    case 'baseColor':
      layout.color = colors[val]
      document.body.style.setProperty('--p', layout.color)
      document.body.style.setProperty('--soft', layout.color ? 'color-mix(in srgb,var(--p) 12%,var(--bg))' : '')
      return appearanceDrawer()
    case 'baseToggle':
      if (val === 'dark') setAppearance(state.dark ? '浅色' : '深色')
      else {
        if (val === 'fold') state.fold = !state.fold
        else layout[val] = !layout[val]
        if (layout.grayMode && layout.weakMode) layout[val === 'grayMode' ? 'weakMode' : 'grayMode'] = false
        render(true)
      }
      return appearanceDrawer()
  }
}
