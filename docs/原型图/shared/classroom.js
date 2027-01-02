// 创建人、班主任和任教范围分别记录。每个入口使用本窗口的班级数据。
const subjects = ['数学', '语文', '英语', '科学']
const rooms = [
  {
    name: '五年级（1）班',
    grade: '五年级',
    owner: '陈老师',
    head: '陈老师',
    staff: { 陈老师: ['数学'], 赵老师: ['语文'], 刘老师: ['英语'], 吴老师: ['科学'] },
  },
  {
    name: '五年级（2）班',
    grade: '五年级',
    owner: '赵老师',
    head: '赵老师',
    staff: { 赵老师: ['语文'], 陈老师: ['数学'], 刘老师: ['英语'] },
  },
  {
    name: '六年级（1）班',
    grade: '六年级',
    owner: '王老师',
    head: '刘老师',
    staff: { 王老师: ['语文'], 刘老师: ['英语'], 陈老师: ['数学', '科学'] },
  },
].map((info, i) => ({
  ...info,
  messageID: 'room' + i + '-',
  names: state.defaultNames.map((n, j) => (i ? (i === 1 ? '沈林周许王' : '赵江牛何冯')[j % 5] + n.slice(1) : n)),
  requests: i ? [] : state.requests,
  tasks: {},
  codes: {},
}))
const room = () => rooms[state.groupIndex]
const isCreator = (r = room()) => r?.owner === state.teacher
const isHead = (r = room()) => r?.head === state.teacher
const manageRoster = () => isCreator() || isHead()
const mySubjects = (r = room()) => r?.staff[state.teacher] || []
const roleTag = (r = room()) => (isHead(r) ? badge('班主任') : badge('任课老师', 'blue'))
const isLinked = (i) => !room().fresh && i < 30 && i % 3 !== 1
const science = () => state.subject === '科学'
const classroomPage = admin ? 'classroom/list' : 'm/class'
const memberPages = [
  'classroom/roster/import',
  'classroom/applications',
  'classroom/guardians',
  'classroom/invite',
  'm/queue',
  'm/invite',
]
function teacherAllowed(id) {
  if (memberRoutes.includes(id)) return true
  if (!rooms.length) return [home, classroomPage, 'm/scan', 'm/apply'].includes(id)
  return !memberPages.includes(id) || manageRoster()
}
function teacherHeader() {
  return `<div class="between selectRow">${classSelect()}<div class="flex">${roleTag()}${subjectSelect()}</div></div>`
}

// 切换授课范围时保留原班的收取、批改和草稿，跨科浏览报告不进入这个流程。
state.estimatedMinutes = 20
const taskFields = [
  'estimatedMinutes',
  'title',
  'receipts',
  'channels',
  'marks',
  'marksByStudent',
  'gradeIndex',
  'feedback',
  'results',
  'released',
  'picked',
  'reviews',
]
const defaultTask = structuredClone(Object.fromEntries(taskFields.map((key) => [key, state[key]])))
const scienceExamples = [
  ['电路中，哪种材料可以导电？', ['铜线', '玻璃', '橡皮', '塑料'], 0, '铜是导体。'],
  ['连接电路时，哪个元件能控制电流通断？', ['导线', '开关', '小灯泡', '电池'], 1, '开关可以控制电路的通断。'],
  ['电池在电路中起什么作用？', ['检测电流', '消耗电能', '提供电能', '断开电路'], 2, '电池是电源。'],
  [
    '两盏灯串联，拧下一盏，另一盏会怎样？',
    ['变亮', '亮度不变', '变暗', '熄灭'],
    3,
    '串联电路只有一条通路，断开一处后电流就会中断。',
  ],
  ['哪种连接方式可以让两盏灯独立工作？', ['并联', '串联', '短路', '断路'], 0, '并联时各支路独立。'],
]
const sciencePoints = ['导体与绝缘体', '开关的作用', '电源', '串联电路', '并联电路']
function chooseClass(index, subject = rooms[index]?.staff[state.teacher][0]) {
  const next = rooms[index]
  if (!next?.staff[state.teacher].includes(subject)) return
  if (room()) room().tasks[state.subject] = Object.fromEntries(taskFields.map((key) => [key, state[key]]))
  const task = next.tasks[subject] || structuredClone(defaultTask)
  if (!next.tasks[subject]) {
    if (next.fresh) task.receipts = []
    if (subject === '科学') {
      task.title = '简单电路 · 探究练习'
      task.estimatedMinutes = 15
    } else if (subject !== '数学') task.title = subject + ' · 课堂练习'
  }
  Object.assign(state, task, {
    learner: index === state.groupIndex ? state.learner || 0 : 0,
    groupIndex: index,
    subject,
    requests: next.requests,
    codes: next.codes,
    purpose: '邀请家长',
    inviteSubject: '数学',
    reportSubject: '',
    candidate: 0,
    filters: {},
    page: 1,
    option: '',
    detailTitle: '',
    queueFilter: '全部',
    project: false,
    batch: null,
    imported: false,
  })
  points = science() ? sciencePoints : mathPoints
  examples = science() ? scienceExamples : mathExamples
  stack = []
  resetInbox()
  state.tabs = state.tabs.filter(teacherAllowed)
}
chooseClass(0)

function editClass(index) {
  const r = rooms[index]
  if (r && !isCreator(r)) return
  dialog(
    r ? '编辑班级' : '新建班级',
    field(
      '班级名称',
      `<input name="className" value="${r?.name || ''}" placeholder="例如 五年级（3）班" required maxlength="128">`,
    ) +
      field('年级', select(['五年级', '一年级', '二年级', '三年级', '四年级', '六年级'], '年级', r?.grade)) +
      (r
        ? row('班主任', r.head || '暂未指定')
        : field('任教学科', select(subjects, '建班学科', '数学')) +
          '<label class="row">我担任班主任<input type="checkbox" name="head" checked></label>' +
          note('可暂不指定班主任。建班后可从本班老师中指定一人，任教学科单独管理。')),
    confirmButtons(r ? '保存' : '创建班级', r ? 'classSave:' + index : 'classSave'),
  )
}
function setHead(index) {
  const r = rooms[index]
  if (!isCreator(r)) return
  dialog(
    '设置班主任',
    row('班级', r.name) +
      row('现任班主任', r.head || '暂未指定') +
      '<hr>' +
      Object.entries(r.staff)
        .map(
          ([name, list]) =>
            `<label class="staffOption"><input type="radio" name="headTeacher" value="${name}" ${name === r.head ? 'checked' : ''}><b>${name}${name === state.teacher ? '（我）' : ''}</b><small>${list.join('、')}</small></label>`,
        )
        .join('') +
      `<label class="staffOption"><input type="radio" name="headTeacher" value="" ${!r.head ? 'checked' : ''}><b>暂不指定</b></label>` +
      note('班主任可管理花名册、核对家长、查看全科学情。调整后原班主任失去全科查看权限，任教学科保持不变。'),
    confirmButtons('确认设置', 'headSave:' + index),
  )
}

function classroomAction(key, val, i) {
  switch (key) {
    case 'createClass':
      return editClass()
    case 'classSave': {
      const input = modal.querySelector('[name=className]')
      if (!input.reportValidity()) return
      const name = esc(input.value),
        grade = chosenField('年级')
      if (val) {
        if (!isCreator(rooms[i])) return
        Object.assign(rooms[i], { name, grade })
        return done('已更新班级')
      }
      rooms.push({
        name,
        grade,
        owner: state.teacher,
        head: modal.querySelector('[name=head]').checked ? state.teacher : '',
        staff: { [state.teacher]: [chosenField('建班学科')] },
        names: [],
        fresh: true,
        requests: [],
        tasks: {},
        codes: {},
      })
      chooseClass(rooms.length - 1)
      return done('已创建班级，请添加学生')
    }
    case 'setHead':
      return setHead(i)
    case 'headSave': {
      const r = rooms[i]
      if (!isCreator(r)) return
      const name = modal.querySelector('[name=headTeacher]:checked').value
      if (name && !r.staff[name]) return
      r.head = name
      if (i === state.groupIndex) state.reportSubject = ''
      return done(name ? '班主任已设为' + name : '已撤销班主任')
    }
    case 'endClass': {
      const r = rooms[i]
      const owner = isCreator(r)
      return verify(
        owner ? '解散班级' : '退出班级',
        row('班级名称', r.name) +
          row('在读学生', r.names.length + ' 人') +
          note(
            owner
              ? '解散后，全班邀请和待审申请将关闭，成员无法再访问本班。'
              : '退出后无法再查看本班学生和教学记录。',
            'orange',
          ) +
          (owner ? field('核对班名', '<input name="confirmClass" placeholder="输入完整班级名称" required>') : ''),
        'endClassOK:' + i,
        owner ? '确认解散' : '确认退出',
      )
    }
    case 'endClassOK': {
      const r = rooms[i]
      if (isCreator(r)) {
        const el = modal.querySelector('[name=confirmClass]')
        el.setCustomValidity(esc(el.value) === r.name ? '' : '请输入完整班级名称')
        if (!el.reportValidity()) return
      }
      if (i === state.groupIndex && rooms.length > 1) chooseClass(i === 0 ? 1 : 0)
      rooms.splice(i, 1)
      if (state.groupIndex > i) state.groupIndex--
      if (!rooms.length) {
        resetInbox()
        state.groupIndex = -1
        state.tabs = [home]
        state.requests = []
      }
      return done(isCreator(r) ? '班级已解散' : '已退出班级')
    }
    case 'staffEdit':
    case 'staffSave':
    case 'staffRemove':
    case 'staffRemoveOK': {
      if (!isCreator()) return
      const r = room(),
        who = Object.keys(r.staff)[i]
      if (!who || who === r.owner) return
      if (key === 'staffEdit')
        return dialog(
          '调整任教学科 · ' + who,
          subjects
            .map(
              (s) =>
                `<label class="row">${s}<input type="checkbox" name="course" value="${s}" ${r.staff[who].includes(s) ? 'checked' : ''}></label>`,
            )
            .join('') + note('至少保留一门任教学科。班主任职责单独设置。'),
          confirmButtons('保存', 'staffSave:' + i),
        )
      if (key === 'staffSave') {
        const list = [...modal.querySelectorAll('[name=course]:checked')].map((el) => el.value)
        if (!list.length) return modal.querySelector('.notice').classList.add('orange')
        r.staff[who] = list
        return done('已更新任教学科')
      }
      if (who === r.head) return message('请先更换或撤销班主任')
      if (key === 'staffRemove')
        return verify(
          '移除老师',
          row('老师', who) + note('将停止该老师在本班的访问，保留历史记录。'),
          'staffRemoveOK:' + i,
        )
      delete r.staff[who]
      return done('已移除老师')
    }
  }
}
