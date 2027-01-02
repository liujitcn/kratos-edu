// 管理端路由使用功能清单中的页面路径。
const menus = [
  ['教学工作台', 'desk', ['report/desk', '教学工作台', 'desk']],
  [
    '班级管理',
    'users',
    ['classroom/list', '我的班级', 'building'],
    ['classroom/roster', '学生花名册', 'users'],
    ['classroom/roster/import', '导入花名册', 'upload'],
    ['classroom/invite', '邀请与投屏', 'qr'],
    ['classroom/applications', '家校申请', 'link'],
    ['classroom/guardians', '家长关联', 'person'],
    ['classroom/teachers', '协作老师', 'cap'],
  ],
  [
    '教学内容',
    'book',
    ['subject/catalog', '学科与年级', 'list'],
    ['subject/textbook', '教材章节', 'book'],
    ['subject/point', '知识点', 'target'],
  ],
  [
    '题库管理',
    'file',
    ['question/bank', '我的题库', 'book'],
    ['question/item', '题目列表', 'list'],
    ['question/import', '导入与 AI 出题', 'upload'],
    ['question/review', '审核中心', 'check'],
    ['question/rule', '出题规则', 'edit'],
  ],
  [
    '作业管理',
    'edit',
    ['homework/list', '作业列表', 'list'],
    ['homework/edit', '布置作业', 'edit'],
    ['homework/detail', '作业详情', 'file'],
    ['answer/paper', '纸质收取', 'file'],
  ],
  [
    '批改中心',
    'exam',
    ['answer/grading', '作业批改', 'edit'],
    ['homework/correction', '退回与订正', 'reload'],
    ['answer/result', '结果与改判', 'ok'],
  ],
  [
    '考试管理',
    'cal',
    ['exam/paper', '试卷库', 'book'],
    ['exam/compose', '组卷', 'edit'],
    ['exam/session', '场次管理', 'cal'],
    ['exam/candidates', '考务与补考', 'users'],
    ['exam/result', '成绩发布', 'send'],
  ],
  ['学情分析', 'chart', ['report/class', '班级学情', 'chart'], ['report/learner', '单生学情', 'trend']],
]
const pages = Object.fromEntries(
  menus.flatMap(([group, icon, ...items]) => items.map(([id, title, glyph]) => [id, { title, glyph, group }])),
)
// 由底座顶栏进入，教育侧栏只显示教学模块。
Object.assign(pages, {
  profile: { title: '个人中心', glyph: 'person', group: '个人中心' },
  'message/inbox': { title: '我的消息', glyph: 'message', group: '消息中心' },
})
function desktop() {
  const { title, glyph, group } = pages[route]
  if (!state.tabs.includes(route)) state.tabs.push(route)
  return `<div class="desktop ${state.fold ? 'fold' : ''}">
 <aside><button class="brand" data-act="report/desk"><img src="../assets/logo.svg" alt=""><b>Kratos Edu</b></button>
 <nav>${menus
   .map(
     ([
       name,
       icon,
       ...items
     ]) => `<button class="parent ${name === title ? 'active' : ''}" title="${name}" data-act="${items.length === 1 ? items[0][0] : 'menu:' + name}">${ico(icon, 19)}<span>${name}</span>${items.length > 1 ? ico('down', 14) : ''}</button>
 ${
   name === state.group && items.length > 1
     ? items
         .filter(([id]) => teacherAllowed(id))
         .map(
           ([id, label, key]) =>
             `<button class="sub ${route === id ? 'active' : ''}" data-act="${id}">${ico(key, 16)}${label}${id === 'classroom/applications' && pending() ? `<small class="count">${pending()}</small>` : ''}</button>`,
         )
         .join('')
     : ''
 }`,
   )
   .join('')}</nav></aside>
 <div class="workspace"><header class="top"><div class="flex">${ib('fold', 'fold', '折叠菜单')}<div class="crumb">${ico('home', 16)} 首页 <i>/</i>${group === title ? '' : group + '<i>/</i>'}${ico(glyph, 15)} ${title}</div></div>
 ${adminTools()}</header>
 <div class="tabs"><div class="tablist">${state.tabs.map((t) => `<div class="tab ${t === route ? 'active' : ''}"><button data-act="${t}">${ico(pages[t].glyph, 15)}${pages[t].title}</button>${t === 'report/desk' ? '' : btn('×', 'tab:' + t, 'text')}</div>`).join('')}</div>${ib('down', 'tabs', '页签管理')}</div>
 <main>${adminPage()}</main><footer class="base">Kratos Edu　·　教师工作台</footer></div></div>`
}
const filters = () =>
  `<div class="flex wrap">${classSelect()}${roleTag()}${subjectSelect()}${select(['2026-12-29', '2026-12-28', '2026-12-27'], '日期', state.date)}</div>`
const table = (heads, rows) =>
  `<div class="scroll"><table><thead><tr>${heads.map((t) => `<th>${t}</th>`).join('')}</tr></thead><tbody>${rows.map((r) => '<tr>' + r.map((c) => `<td>${c}</td>`).join('') + '</tr>').join('') || `<tr><td class="empty" colspan="${heads.length}">暂无符合条件的记录</td></tr>`}</tbody></table></div>`
function metrics(arr) {
  return `<div class="metrics">${arr.map(([t, n, icon, tone, to, hint]) => `<button class="card metric" data-act="${to}"><span class="between">${t}${tile(icon, tone)}</span><span class="between"><strong>${n}</strong><small>${hint || '查看详情'} ${ico('next', 12)}</small></span></button>`).join('')}</div>`
}
const taskTitles = () =>
  science()
    ? [state.title, '电路故障 · 易错题订正', '第三单元 · 电与磁', '连接电路', '开关的作用', '认识电源', '用电安全']
    : [
        state.title,
        '小数乘除法 · 易错题订正',
        '第五单元 · 简易方程',
        '用字母表示数',
        '小数除法的应用',
        '可能性与生活',
        '位置与方向',
      ]
function dashboard() {
  const rate = state.measure === '提交率' ? scores : [58, 65, 74, 72, 81, 78, courseStats[state.subject].correct]
  const fail = [3, 4, 2, 1, 0].map((idx, i) => [points[idx], [12, 9, 7, 5, 3][i]])
  return `<div class="card desk-head">${filters()}<div class="flex wrap">${isHead() ? btn('全科学情', 'overview', '', 'chart') : ''}${btn('纸质收取', 'answer/paper', '', 'file')}${btn('布置作业', 'homework/edit', 'primary', 'plus')}</div></div>
  ${metrics([
    manageRoster()
      ? ['待核对申请', pending(), 'users', '', 'classroom/applications', '家校申请']
      : ['在读学生', state.names.length, 'users', '', 'classroom/roster', '花名册'],
    ['未交作业', waiting(), 'clock', 'orange', 'filter:待提交', '查看名单'],
    ['待批改', toGrade(), 'edit', 'blue', 'answer/grading', '去批改'],
    ['订正待复核', 2, 'exam', 'green', 'homework/correction', '去复核'],
  ])}
  <div class="grid charts">${panel('近七日作业趋势', chart(rate, dates), `<div class="segment">${['提交率', '正确率'].map((v) => btn(v, 'metric:' + v, state.measure === v ? 'on' : '')).join('')}</div>`)}
  ${panel('高频错题', fail.map(([t, v], i) => `<button class="rank" data-act="weak:${i}"><span class="num">${i + 1}</span><span>${t}</span>${bar(v * 7, i === 0 ? '' : 'blue')}<b>${v} 人</b></button>`).join(''), link('查看详情', 'currentCourse'))}</div>
  ${panel(
    '近期作业',
    table(
      ['作业名称', '截止时间', '提交进度', '已批改', '状态', '操作'],
      taskTitles()
        .slice(0, 4)
        .map((n, i) => [
          link(n, 'detail:' + i),
          ['今天 18:00', '今天 20:00', '12-28 18:00', '12-27 18:00'][i],
          progress([submittedCount(), 28, 30, 30][i]),
          [submittedCount() - toGrade(), 28, 30, 30][i] + ' 份',
          badge(['收取中', '订正中', '已完成', '已完成'][i], ['', 'orange', 'green', 'green'][i]),
          link('详情', 'detail:' + i) + link(i ? '查看结果' : '去批改', i ? 'answer/result' : 'answer/grading'),
        ]),
    ),
    link('全部作业　›', 'homework/list'),
  )}`
}
const joinActions = (...args) => args.map((a) => link(...a)).join('')
function collection() {
  const { names, requests } = state
  const num = (r, i) => [number(i), r]
  const actions = (...s) => joinActions(...s)
  const list = (headers, rows, primary, action, extra = '', withClass = true) => ({
    headers,
    rows,
    primary,
    action,
    extra,
    withClass,
  })
  const edit = (i) => actions(['编辑', 'editRow:' + i], ['详情', 'info:' + i])
  const homeRows = taskTitles().map((t, i) => [
    t,
    cls(),
    state.subject,
    i < 2 ? '今天 18:00' : '12-' + (30 - i) + ' 18:00',
    progress([submittedCount(), 28, 30, 30, 30, 29, 30][i]),
    statusTag(i === 0 ? '收取中' : i === 1 ? '订正中' : '已完成'),
    actions(['详情', 'detail:' + i], ['批改', 'answer/grading'], [i ? '归档' : '停止收取', 'stop:' + i]),
  ])
  switch (route) {
    case 'classroom/list':
      return list(
        ['班级名称', '年级', '我的职责', '任教学科', '班主任', '在读学生', '状态', '操作'],
        rooms.map((r, i) => [
          link(r.name, 'classReport:' + i),
          r.grade,
          (isCreator(r) ? badge('创建人', 'violet') + ' ' : '') + roleTag(r),
          mySubjects(r).join('、'),
          r.head || '<span class="muted">暂未指定</span>',
          r.names.length,
          statusTag('正常'),
          actions(
            ['花名册', 'roster:' + i],
            ...(isCreator(r)
              ? [
                  ['设置班主任', 'setHead:' + i],
                  ['编辑', 'editRow:' + i],
                ]
              : []),
            [isCreator(r) ? '解散' : '退出', 'endClass:' + i],
          ),
        ]),
        '新建班级',
        'new',
        '',
        false,
      )
    case 'classroom/roster':
      return list(
        ['班内编号', '学生姓名', '所在班级', '在读状态', '家长关联', '通知方式', '操作'],
        names.map((n, i) => [
          number(i),
          n,
          cls(),
          statusTag('在读'),
          statusTag(isLinked(i) ? '已关联' : '未关联'),
          isLinked(i) ? '站内消息' : '线下通知',
          manageRoster()
            ? actions(['编辑', 'editRow:' + i], ['学情', 'student:' + i], ['转出', 'stop:' + i])
            : link('学情', 'student:' + i),
        ]),
        manageRoster() ? '添加学生' : '班级学情',
        manageRoster() ? 'new' : 'report/class',
        (manageRoster()
          ? btn('导入名单', 'classroom/roster/import', '', 'upload') +
            btn('邀请家长', 'classroom/invite', '', 'qr')
          : '') + btn('线下通知名单', 'filter:线下通知'),
      )
    case 'classroom/applications':
      return list(
        ['申请人', '用途', '填报姓名', '班内编号', '申请时间', '状态', '操作'],
        requests.map(([p, n, no, s], i) => [
          p,
          '关联孩子',
          n,
          no,
          `12-${i < 3 ? 29 : 28} ${number(14 - i)}:20`,
          statusTag(s),
          link(s.includes('待') ? '核对申请' : '详情', 'approve:' + i),
        ]),
        '出示二维码',
        'classroom/invite',
        btn('待审核 ' + pending(), 'filter:待'),
      )
    case 'classroom/guardians':
      return list(
        ['班内编号', '学生', '家长', '关联时间', '状态', '操作'],
        names
          .flatMap((n, i) =>
            !isLinked(i)
              ? []
              : (i === 0 || i === 3 ? ['爸爸', '妈妈'] : ['爸爸']).map((role) => [
                  number(i),
                  n,
                  n[0] + role,
                  '2026-09-01 09:00',
                  statusTag('已关联'),
                ]),
          )
          .map((r, j) => [...r, link('解除关联', 'stop:' + j)]),
        '邀请家长',
        'classroom/invite',
      )
    case 'classroom/teachers':
      return list(
        ['老师', '班级职责', '任教学科', '加入时间', '状态', '操作'],
        Object.entries(room().staff).map(([name, courses], i) => [
          name + (name === state.teacher ? '（我）' : ''),
          (name === room().owner ? badge('创建人', 'violet') + ' ' : '') +
            (name === room().head ? badge('班主任') : badge('任课老师', 'blue')),
          courses.join('、'),
          room().fresh ? '今天' : '2026-09-01',
          statusTag('正常'),
          isCreator() && name !== room().owner
            ? actions(['调整学科', 'staffEdit:' + i], ['移除', 'staffRemove:' + i])
            : '—',
        ]),
        isCreator() ? '邀请老师' : '我的班级',
        isCreator() ? 'teacherInvite' : 'classroom/list',
        isCreator() ? btn('设置班主任', 'setHead:' + state.groupIndex) : '',
      )
    case 'homework/list':
      return list(
        ['作业名称', '班级', '学科', '截止时间', '提交进度', '状态', '操作'],
        homeRows,
        '布置作业',
        'homework/edit',
        btn('纸质收取', 'answer/paper', '', 'file'),
      )
    case 'homework/detail':
      return list(
        ['编号', '学生', '渠道', '提交时间', '轮次', '状态', '操作'],
        names.slice(0, state.receipts.length).map((n, i) => {
          const s = state.receipts[i],
            missing = s === '待提交'
          return [
            number(i),
            n,
            missing ? '—' : channelFor(i),
            missing ? '—' : '今天 14:' + number(i),
            s === '待复核' ? '第 2 轮' : '第 1 轮',
            statusTag(s),
            missing
              ? link(i % 3 === 1 ? '线下通知' : '催交', 'remind')
              : link(s === '已完成' ? '查看' : '批改', 'grade:' + i),
          ]
        }),
        '纸质收取',
        'answer/paper',
        btn('打印题单', 'print', '', 'print') + btn('催交未交学生', 'remind') + btn('开放设置', 'release'),
      )
    case 'homework/correction':
      return list(
        ['学生', '作业', '退回类型', '指定题目', '当前轮次', '状态', '操作'],
        names
          .slice(9, 15)
          .map((n, i) => [
            n,
            state.title,
            i === 3 ? '照片重交' : '错题订正',
            i === 3 ? '—' : '第 4 题',
            '第 2 轮',
            statusTag(i < 2 ? '待复核' : i < 4 ? '待订正' : '已完成'),
            link('查看记录', 'correction:' + (i + 9)),
          ]),
        '返回作业',
        'homework/list',
      )
    case 'answer/result':
    case 'exam/result':
      return list(
        ['学生', '来源', '首轮得分', '当前得分', '评分版本', '状态', '操作'],
        names.flatMap((n, i) =>
          route === 'answer/result' && !['已完成', '待复核'].includes(state.receipts[i])
            ? []
            : [
                [
                  n,
                  route === 'exam/result' ? state.subject + '单元测验' : state.title,
                  85 + (i % 8),
                  state.results[i] ?? 85 + (i % 8),
                  state.results[i] != null ? 'V2' : 'V1',
                  statusTag('已评'),
                  actions(['详情', 'grade:' + i], ['改判', 'regrade:' + i]),
                ],
              ],
        ),
        '发布设置',
        'release',
        btn('查看学情', 'report/class'),
      )
    case 'exam/candidates':
      return list(
        ['编号', '考生', '场次', '考试方式', '次数', '状态', '操作'],
        names.map((n, i) => [
          number(i),
          n,
          state.subject + '单元测验',
          '在线',
          i % 3 ? '1 / 1' : '0 / 1',
          statusTag(['待考', '已交卷', '缺考'][i % 3]),
          link(['学校设备作答', '查看答卷', '授权补考'][i % 3], ['school:', 'grade:', 'makeup:'][i % 3] + i),
        ]),
        '查看场次',
        'exam/session',
      )
    case 'question/item':
    case 'question/review':
      return list(
        ['题目', '题型', '知识点', '难度', '来源', '状态', '操作'],
        examples.map(([q], i) => [
          `<div class="clip" title="${q}">${q}</div>`,
          '单选题',
          points[i],
          ['容易', '中等', '中等', '较难', '中等'][i],
          ['手录', '导入', 'AI 生成', '手录', 'AI 生成'][i],
          statusTag(
            state.reviews?.[i] || (route === 'question/review' || i === 2 || i === 4 ? '待审核' : '已通过'),
          ),
          route === 'question/review'
            ? link('审核', 'review:' + i)
            : actions(['查看', 'review:' + i], ['编辑', 'editRow:' + i]),
        ]),
        '新增题目',
        'new',
        btn('导入与 AI 出题', 'question/import', '', 'upload') + btn('审核中心', 'question/review'),
        false,
      )
  }
  const dictionaries = {
    'subject/catalog': ['学科名称', '数学 语文 英语 科学 美术 音乐 体育 道德与法治', '学段', '小学', '新增学科'],
    'subject/textbook': [
      '教材章节',
      science()
        ? '第一单元·工具 第二单元·能量 第三单元·电与磁'
        : '第一单元·小数乘法 第二单元·位置 第三单元·小数除法 第四单元·可能性 第五单元·简易方程 第六单元·多边形的面积',
      '教材版本',
      '人教版 · ' + room().grade + '上册',
      '新增章节',
    ],
    'subject/point': ['知识点', points.join(' '), '所属章节', science() ? '电与磁' : '多边形的面积', '新增知识点'],
    'question/bank': [
      '题库名称',
      room().grade + '同步练习 单元测试精选 易错题整理 期末复习专题 课堂随堂测评',
      '可见范围',
      '共享',
      '新建题库',
    ],
    'question/rule': [
      '规则名称',
      science() ? '电路连接 串联电路 电与磁' : '三角形面积变式 平行四边形练习 已知面积求底 梯形面积练习',
      '题型',
      '单选题',
      '新建规则',
    ],
    'exam/paper': [
      '试卷名称',
      science()
        ? '科学单元测验 期末模拟卷 电与磁 简单电路'
        : '数学单元测验 期末模拟卷 多边形的面积 小数除法单元测评',
      '总分',
      '100 分',
      '组卷',
    ],
    'exam/session': [
      '场次名称',
      science()
        ? '科学单元测验 期末模拟测验 电与磁随堂测 简单电路练习'
        : '数学单元测验 期末模拟测验 多边形面积随堂测 第五单元练习',
      '考试日期',
      '2026-12-30',
      '创建场次',
    ],
  }
  const [column, namesText, category, value, add] = dictionaries[route]
  return list(
    [column, category, '年级', '更新时间', '状态', '操作'],
    namesText
      .split(' ')
      .map((n, i) => [
        n,
        route === 'question/bank' && i > 1 ? '老师私有' : value,
        room().grade,
        '2026-12-' + (28 - i),
        statusTag(
          route.startsWith('exam') ? (i === 0 ? (route === 'exam/paper' ? '已冻结' : '已发布') : '草稿') : '启用',
        ),
        route === 'exam/session'
          ? actions(['考生', 'exam/candidates'], [i ? '发布' : '成绩', i ? 'publishExam' : 'exam/result'])
          : route === 'exam/paper'
            ? actions(['复制组卷', 'exam/compose'], ['打印', 'print'])
            : edit(i),
      ]),
    add,
    route === 'exam/paper' ? 'exam/compose' : 'new',
    '',
    false,
  )
}
function records() {
  const { headers, rows, primary, action, extra, withClass } = collection()
  const query = state.filters[route] || ''
  const strip = (s) => s.replace(/<[^>]*>/g, '')
  const statusField = headers.at(-2),
    all = '全部' + statusField
  const choices = [...new Set(rows.map((r) => strip(r.at(-2))))],
    filter = state.option || all
  const result = rows.filter(
    (r) => strip(r.join(' ')).includes(query) && (filter === all || strip(r.at(-2)) === filter),
  )
  const page = state.page,
    count = Math.ceil(result.length / 10) || 1
  return `${route === 'homework/detail' ? `<div class="card desk-head"><h3>${state.detailTitle || state.title}</h3><span>应交 30 人　·　已交 ${submittedCount()} 人　·　未交 ${waiting()} 人</span></div>` : ''}
 <section class="card search">${withClass || route.startsWith('exam/') ? field('班级', classSelect()) : ''}${/^(answer|exam|homework)\//.test(route) ? subjectSelect() : ''}${field('关键词', input(esc(query), '请输入关键词', 'filter'))}${field(statusField, select([all, ...choices], '状态', filter))}
 <div class="flex">${btn('搜索', 'filter', 'primary', 'search')}${btn('重置', 'reset', '', 'reload')}</div></section>
 <section class="card records"><div class="between toolbar"><div class="flex wrap">${btn(primary, action, 'primary', action === 'new' ? 'plus' : action.includes('invite') ? 'qr' : 'edit')}${extra}</div><div class="flex">${ib('export', 'export', '导出当前筛选结果')}${ib('reload', 'refresh', '刷新列表')}${ib('filter', 'columns', '显示列')}</div></div>
 ${table(headers, result.slice((page - 1) * 10, page * 10))}
 <div class="pager"><span>共 ${result.length} 条</span><span class="size">10 条 / 页</span>${ib('back', 'prev', '上一页')}${Array.from({ length: count }, (_, i) => btn(i + 1, 'page:' + (i + 1), i + 1 === page ? 'primary' : '')).join('')}${ib('next', 'next:' + count, '下一页')}</div></section>`
}
function editor() {
  const exam = route === 'exam/compose'
  const chosen = state.picked.length
  return `<div class="grid editor">${panel(
    exam ? '编辑试卷' : '布置作业',
    field(exam ? '试卷名称' : '作业标题', input(state.title, '请输入标题', 'title')) +
      field('班级与学科', `<div class="flex">${classSelect()}${subjectSelect()}</div>`) +
      field(
        exam ? '试卷说明' : '作业要求',
        science()
          ? '<textarea>请根据电路图判断，并说明理由。</textarea>'
          : '<textarea>请写出计算过程，检查结果并标明面积单位。</textarea>',
      ) +
      `<div class="between"><h3>题单 · ${chosen} 题</h3>${link('从题库选题', 'pick')}</div>` +
      table(
        ['序号', '知识点', '分值', '操作'],
        state.picked.map((i, j) => [j + 1, points[i], 20, link('移除', 'drop:' + i)]),
      ),
    badge(chosen * 20 + ' 分'),
  )}
 ${panel(
   exam ? '组卷方式' : '发布设置',
   exam
     ? field('选题方式', select(['手动选题', '按规则组卷'])) +
         row('题型', '单选题') +
         row('合计', chosen * 20 + ' 分')
     : field('截止时间', '<input type="datetime-local" value="2026-12-30T18:00">') +
         field(
           '预计用时',
           `<div class="flex"><input name="estimatedMinutes" type="number" min="1" step="1" value="${state.estimatedMinutes}" aria-label="预计用时（分钟）">分钟</div>`,
         ) +
         field('接收范围', select(['全班学生', '指定学生'], '接收范围')) +
         '<label><input type="checkbox" checked> 允许迟交</label>　<label><input type="checkbox" checked> 要求订正</label><hr>' +
         row('应交学生', '30 人') +
         row('可通知家长', '22 人') +
         row('需线下通知', '10 人') +
         note('20 名学生共关联 22 位家长，另有 10 名学生需线下通知。每名学生只生成一份作业。') +
         '',
   '',
 )}</div><div class="card barActions">${btn('预览题单', 'print', '', 'file')}${btn('保存草稿', 'draft')}${btn(exam ? '保存试卷' : '确认发布', exam ? 'saveExam' : 'publish', 'primary', 'send')}</div>`
}
function adminPage() {
  if (route === 'profile') return adminProfile()
  if (route === 'message/inbox') return adminInbox()
  if (!room() && route !== 'classroom/list')
    return panel(
      '还没有班级',
      btn('新建班级', 'createClass', 'primary', 'plus') + note('加入已有班级，请在老师移动端的「班级」中扫码。'),
    )
  if (room()?.fresh && !route.startsWith('classroom/'))
    return panel(
      '尚无教学任务',
      `<div class="flex wrap">${classSelect()}${roleTag()}${subjectSelect()}${btn('查看花名册', 'classroom/roster', 'primary')}</div>` +
        note(
          state.names.length
            ? '新班级还没有教学记录，请切换到示例班级体验作业、考试与学情。'
            : '请先在花名册中添加学生。',
        ),
    )
  if (route === 'report/desk') return dashboard()
  if (route.startsWith('report/')) return teacherReport()
  switch (route) {
    case 'classroom/invite':
      return invite()
    case 'homework/edit':
    case 'exam/compose':
      return editor()
    case 'answer/grading':
      return grading()
    case 'answer/paper':
      return panel(
        '纸质收取',
        `<div class="flex wrap">${classSelect()}${subjectSelect()}${select([state.title, state.subject + '单元测验'], '收取任务')}${badge('未交不计零分', 'orange')}</div><br>` +
          table(
            ['编号', '学生', '通知方式', '收取状态', '总分（选填）', '备注'],
            state.receipts
              .flatMap((s, j) => (s === '待提交' ? [j] : []))
              .map((j, i) => [
                number(j),
                state.names[j],
                j % 3 === 1 ? '线下通知' : '站内消息',
                select(['未交', '已收'], '收取' + j, i < 2 ? '已收' : '未交'),
                `<input data-student="${j}" aria-label="${state.names[j]}总分" type="number" min="0" max="100" placeholder="仅收取" ${i > 1 ? 'disabled' : ''}>`,
                input('', '可选评语'),
              ]),
          ) +
          note('仅登记总分时，不计入逐题正确率及知识点统计。'),
        btn('校验并提交', 'paperCheck', 'primary', 'check'),
      )
    case 'classroom/roster/import':
    case 'question/import': {
      const roster = route.startsWith('classroom')
      return (
        panel(
          roster ? '导入花名册' : '导入题目',
          `<div class="upload" data-act="import">${ico('upload', 42)}<b>载入示例表格</b>按列检查内容，确认后写入</div>` +
            (state.imported
              ? table(
                  ['行号', '内容', '检查结果'],
                  [
                    ['01', roster ? '31 · 许一然' : points[0], statusTag('已通过')],
                    [
                      '02',
                      roster ? '01 · 林知夏' : points[1],
                      badge(roster ? '班内编号重复' : '缺少参考答案', 'red'),
                    ],
                  ],
                ) + btn('导入通过项', 'importOK', 'primary')
              : '') +
            (roster ? note('学生只需姓名和班内编号，无需手机号或账号。') : ''),
        ) +
        (roster
          ? ''
          : panel(
              'AI 出题',
              row('示例知识点', points[4]) +
                row('题型与难度', '单选题 · 中等') +
                btn('生成示例草稿', 'review:4', 'primary', 'sparkle') +
                note('生成后先人工校对，审核通过后才可正式选用。'),
            ))
      )
    }
    default:
      return records()
  }
}
