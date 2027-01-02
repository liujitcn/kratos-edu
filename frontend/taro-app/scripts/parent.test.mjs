import { strict as assert } from 'node:assert'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { buildSync } from 'esbuild'

// 页面交互只依赖本端设备协议，测试无需小程序运行时。
const source = buildSync({
  entryPoints: [
    fileURLToPath(
      new URL('../packages/modules/manager/src/views/parent/index.ts', import.meta.url),
    ),
  ],
  bundle: true,
  format: 'esm',
  write: false,
}).outputFiles[0]
const { Page, points, resetSelection, menus, familyDate } = await import(
  'data:text/javascript;base64,' + Buffer.from(source.contents).toString('base64')
)

/** 测试用设备仅记录当前场景允许的操作。 */
function device(t, entry, api, query = {}, methods = {}) {
  resetSelection()
  const errors = []
  const host = {
    api: {
      GetStudyMode: async () => ({ active: false }),
      GetCurrentFamily: async () => ({ family: { id: '2', name: 'family' } }),
      ListChildren: async () => ({
        items: [
          { id: '11', display_name: 'A', grade_id: '1' },
          { id: '12', display_name: 'B', grade_id: '2' },
        ],
      }),
      PageNotification: async () => ({ notifications: [] }),
      ...api,
    },
    t: (key) => key.replace('module.edu.', ''),
    authenticated: () => true,
    canAsk: () => false,
    prompt: async () => true,
    alert: (text) => errors.push(text),
    menus: () => {},
    badge: () => {},
    ...methods,
  }
  const page = new Page(host, entry, query, () => {})
  t.after(() => {
    page.hide()
    resetSelection()
  })
  return { page, errors }
}

/** 通过用户能看到的控件触发操作。 */
async function press(page, label) {
  const control = page.blocks
    .flatMap((item) => item.controls ?? [])
    .find((item) => item.label === label)
  assert.ok(control, label + ' / ' + page.error)
  await page.run(control.run)
}

test('本端教育服务文件、请求方法和公共前缀拼接后的路径与 Proto 对应', () => {
  const proto = new URL('../../../backend/api/proto/manager/', import.meta.url)
  const routes = new Map()
  for (const area of ['app']) {
    const root = new URL(
      '../packages/modules/manager/src/api/manager/' + area + '/v1/',
      import.meta.url,
    )
    for (const file of readdirSync(root).filter((name) => name.endsWith('.ts'))) {
      const name = area + '/v1/' + file.slice(0, -3)
      const binding = readFileSync(new URL(file, root), 'utf8')
      const definition = readFileSync(new URL(name + '.proto', proto), 'utf8')
      const service = /service\s+(\w+)/.exec(definition)?.[1]
      assert.ok(service && binding.includes('service<' + service + '>'), name)
      assert.ok(binding.includes('rpc/manager/' + name + "'"), name)
      const methods = new Map(
        Array.from(
          definition.matchAll(
            /rpc\s+(\w+)\s*\([^{}]+\{\s*option\s+\(google.api.http\)\s*=\s*\{\s*(\w+):\s*"([^"]+)"/g,
          ),
          ([, method, verb, path]) => [method, verb.toUpperCase() + ' ' + path],
        ),
      )
      const operations = Array.from(binding.matchAll(/(\w+): '(\w+) (\/v1\/[^']+)'/g))
      assert.ok(operations.length, name)
      for (const [, method, verb, path] of operations) {
        const route = verb + ' /api' + path
        assert.equal(methods.get(method), route, name + '.' + method)
        assert.equal(routes.has(method), false, method)
        routes.set(method, route)
      }
    }
  }
  assert.ok(routes.size)
  assert.equal(routes.has('PageClassroomInfo'), false)
  assert.equal(routes.has('PageGradingQueue'), false)
})

test('动态菜单去重并按本端授权增减 Tab，独立详情不激活底栏', () => {
  const base = [
    'HOME',
    'APP_REPORT',
    'APP_ANALYTIC',
    'MESSAGE_INBOX',
    'PROFILE_HOME',
    'EDU_DETAIL',
    'EDU_STUDY',
  ].map((viewKey, id) => ({ viewKey, id, inTabBar: id < 5 }))
  const keys = (linked, restricted = false) =>
    menus(base, linked, restricted, (key) => key)
      .filter((item) => item.inTabBar)
      .map((item) => item.viewKey)
  assert.deepEqual(keys(false), ['HOME', 'MESSAGE_INBOX', 'PROFILE_HOME'])
  assert.deepEqual(keys(true), [
    'HOME',
    'APP_REPORT',
    'APP_ANALYTIC',
    'MESSAGE_INBOX',
    'PROFILE_HOME',
  ])
  assert.deepEqual(keys(true, true), [])
})

test('切换孩子保留新身份，清理旧表单、上传引用与请求编号', async (t) => {
  const calls = []
  const { page } = device(t, 'home', {
    GetToday: async (request) => {
      calls.push(request.student_id)
      return { items: [] }
    },
  })
  await page.show()
  assert.equal(page.child.id, '11')
  const key = page.key()
  page.photos = [{ src: 'old' }]
  page.form.date = '2026-01-01'
  await page.run(page.blocks[0].run)
  await press(page, 'B')
  assert.equal(page.child.id, '12')
  assert.equal(page.family.id, '2')
  assert.equal(page.form.date, undefined)
  assert.equal(page.photos.length, 0)
  assert.notEqual(page.key(), key)
  assert.equal(calls.at(-1), '12')
})

test('今日、作业与消息页在首次请求内容时显示对应骨架，空结果与重新进入不再显示', async (t) => {
  for (const [entry, layout, method, empty, api] of [
    ['home', 'today', 'GetToday', { items: [] }, {}],
    ['work', 'homework', 'PageChildHomework', { items: [], total: '0' }, {}],
    ['inbox', 'inbox', 'ListNotificationCategories', { categories: [] }, {}],
  ]) {
    await t.test(layout, async (subtest) => {
      let started = Promise.withResolvers()
      let result = Promise.withResolvers()
      const { page } = device(subtest, entry, {
        ...api,
        [method]: () => {
          started.resolve()
          return result.promise
        },
      })
      const first = page.show()
      assert.equal(page.skeleton, undefined)
      await started.promise
      assert.equal(page.skeleton, layout)
      result.resolve(empty)
      await first
      assert.equal(page.skeleton, undefined)
      assert.ok(page.blocks.some((item) => item.kind === 'empty'))

      page.hide()
      started = Promise.withResolvers()
      result = Promise.withResolvers()
      const refresh = page.show()
      await started.promise
      assert.equal(page.skeleton, undefined)
      result.resolve(empty)
      await refresh
    })
  }
})

test('首屏错误退出骨架并支持重试，日期切换不重新显示骨架', async (t) => {
  let started = Promise.withResolvers()
  let result = Promise.withResolvers()
  const { page } = device(t, 'home', {
    GetToday: () => {
      started.resolve()
      return result.promise
    },
  })
  const first = page.show()
  await started.promise
  assert.equal(page.skeleton, 'today')
  result.reject(new Error('offline'))
  await first
  assert.equal(page.skeleton, undefined)
  assert.equal(page.failed, true)
  assert.equal(page.error, 'offline')

  started = Promise.withResolvers()
  result = Promise.withResolvers()
  const retry = page.show()
  await started.promise
  assert.equal(page.skeleton, 'today')
  result.resolve({ items: [] })
  await retry
  assert.equal(page.failed, false)

  started = Promise.withResolvers()
  result = Promise.withResolvers()
  const changeDay = press(page, 'day0')
  await started.promise
  assert.equal(page.skeleton, undefined)
  result.resolve({ items: [] })
  await changeDay
})

test('访客、受限模式和无孩子的家庭入口不显示学习首页骨架', async (t) => {
  for (const [name, api, host] of [
    ['访客', {}, { authenticated: () => false }],
    ['受限模式', { GetStudyMode: async () => ({ active: true, scope: 1 }) }, { reset: () => {} }],
    ['无孩子', { GetCurrentFamily: async () => ({}) }, {}],
  ]) {
    await t.test(name, async (subtest) => {
      const { page } = device(subtest, 'home', api, {}, host)
      const frames = []
      page.render = () => frames.push(page.skeleton)
      await page.show()
      assert.ok(frames.length)
      assert.ok(frames.every((frame) => frame === undefined))
    })
  }
})

test('失焦前的请求延迟完成时不得覆盖重新进入后的作业内容', async (t) => {
  const pending = Promise.withResolvers()
  const started = Promise.withResolvers()
  let calls = 0
  const { page } = device(t, 'home', {
    GetToday: async () => {
      if (calls++) return { items: [{ title: 'fresh', kind: 2 }] }
      started.resolve()
      return pending.promise
    },
  })
  const first = page.show()
  await started.promise
  assert.equal(page.skeleton, 'today')
  page.hide()
  assert.equal(page.skeleton, undefined)
  await page.show()
  pending.resolve({ items: [{ title: 'stale', kind: 2 }] })
  await first
  assert.equal(
    page.blocks.some((item) => item.text === 'stale'),
    false,
  )
  assert.equal(
    page.blocks.some((item) => item.text === 'fresh'),
    true,
  )
})

test('扫码加入须预览并确认，取消不消耗凭据，已有申请时只可撤回', async (t) => {
  let confirmed = false
  let pending_application
  const calls = []
  const { page } = device(
    t,
    'home',
    {
      GetCurrentFamily: async () => ({ pending_application }),
      PreviewFamilyInvite: async ({ token }) => {
        calls.push('preview:' + token)
        return { family_name: 'A', owner_name: 'B', student_count: 2 }
      },
      ApplyFamily: async ({ token }) => {
        calls.push('apply:' + token)
        pending_application = { id: '2', family_name: 'A' }
      },
    },
    {},
    {
      scan: async () => 'test',
      prompt: async (hint) => confirmed && hint.includes('A · B · children · 2'),
      reset: () => {},
    },
  )
  await page.show()
  await press(page, 'scanJoin')
  assert.deepEqual(calls, ['preview:test'])
  confirmed = true
  await press(page, 'scanJoin')
  await page.show()
  assert.deepEqual(calls, ['preview:test', 'preview:test', 'apply:test'])
  assert.deepEqual(
    page.blocks.flatMap((item) => item.controls ?? []).map((item) => item.label),
    ['withdraw'],
  )
})

test('同名入口只在填写表单后使用提交按钮，连点仅发一次，失败保留输入并可重试', async (t) => {
  const pending = Promise.withResolvers()
  const requests = []
  const { page, errors } = device(
    t,
    'home',
    {
      GetCurrentFamily: async () => ({}),
      CreateFamily: async (request) => {
        requests.push(request)
        if (requests.length === 1) await pending.promise
      },
    },
    {},
    { reset: () => {} },
  )
  await page.show()
  const controls = () => page.blocks.flatMap((item) => item.controls ?? [])
  assert.ok(controls().every((button) => !button.submit))
  await press(page, 'createFamily')
  assert.deepEqual(
    controls()
      .filter((button) => button.submit)
      .map((button) => button.label),
    ['createFamily'],
  )
  await press(page, 'createFamily')
  assert.equal(requests.length, 0)
  assert.equal(page.busy, false)
  page.form.familyName = '家庭'
  const first = press(page, 'createFamily')
  await press(page, 'createFamily')
  assert.equal(page.busy, true)
  assert.equal(page.skeleton, undefined)
  assert.equal(requests.length, 1)
  pending.reject(new Error('retry'))
  await first
  assert.equal(errors.at(-1), 'retry')
  assert.equal(page.busy, false)
  assert.equal(page.form.familyName, '家庭')
  await press(page, 'createFamily')
  assert.equal(requests.length, 2)
  assert.deepEqual(requests[1], requests[0])
})

test('家庭报告和周报按首答题量汇总趋势，缺样本留空且保留真实零值', async (t) => {
  const trends = [
    {
      date: '2026-12-21',
      subject_id: '1',
      metrics: { sample_count: 4, correct_count: 1 },
    },
    {
      date: '2026-12-21',
      subject_id: '2',
      metrics: { sample_count: 1, correct_count: 1 },
    },
    {
      date: '2026-12-22',
      subject_id: '1',
      metrics: { sample_count: 0, total_score: 8500 },
    },
    {
      date: '2026-12-23',
      subject_id: '1',
      metrics: { sample_count: 2, correct_count: 0 },
    },
  ]
  for (const entry of ['report', 'week']) {
    const { page } = device(
      t,
      'detail',
      {
        GetStudyCatalog: async () => ({ subjects: [] }),
        GetChildReport: async () => ({ trends }),
        GetWeeklyReport: async () => ({ trends }),
      },
      { page: entry },
    )
    Object.assign(page.form, {
      startDate: '2026-12-21',
      endDate: '2026-12-27',
      weekStart: '2026-12-21',
    })
    await page.show()
    const chart = page.blocks.find((block) => block.tone === 'trend')
    assert.equal(chart.alt, 'trend · 2026-12-21 40% · 2026-12-23 0%')
    const svg = decodeURIComponent(chart.text)
    assert.match(svg, /d="M38 82 M134 122"/)
    assert.match(decodeURIComponent(chart.darkSrc), /stroke="#28f0d4"/)
  }
})

test('家庭报告区分三项指标的分母、真实零值和无样本', async (t) => {
  const metrics = {
    sample_count: 4,
    rate_bp: 0,
    correction_count: 6,
    correction_assigned_count: 2,
    correction_completed_count: 1,
    correction_rate_bp: 5000,
    similar_count: 3,
    similar_correct_count: 2,
    similar_rate_bp: 6667,
    self_count: 1,
    total_score: 0,
  }
  const dates = { start_date: '2026-12-21', end_date: '2026-12-27' }
  for (const view of ['report', 'week']) {
    const { page } = device(
      t,
      'detail',
      {
        GetStudyCatalog: async () => ({
          subjects: [{ id: '2', name: 'Math' }],
        }),
        GetChildReport: async () => ({ metrics }),
        GetWeeklyReport: async () => ({
          metrics: {
            ...metrics,
            similar_count: 0,
            similar_rate_bp: undefined,
            similar_correct_count: undefined,
          },
        }),
      },
      { page: view, id: '6', subject: '2', ...dates },
    )
    await page.show()
    const cards = page.blocks.find((item) => item.kind === 'metrics')?.reportMetrics
    assert.ok(cards, view)
    assert.deepEqual(
      cards.map(({ label, value, count }) => [label, value, count]),
      [
        ['accuracy', '0%', '0 / 4'],
        ['correctionRate', '50%', '1 / 2'],
        view === 'week' ? ['similarRate', '—', ''] : ['similarRate', '66.67%', '2 / 3'],
      ],
      view,
    )
    assert.equal(decodeURIComponent(cards[0].chart).match(/<circle /g).length, 1)
    assert.equal(decodeURIComponent(cards[1].chart).match(/<circle /g).length, 2)
    assert.equal(Boolean(cards[2].chart), view !== 'week')
    const score = page.blocks.find((item) => item.badge === 'score · 0')
    assert.equal(
      score?.hint,
      'correction · 6 · similar · ' + (view === 'week' ? 0 : 3) + ' · self · 1',
    )
  }
})

test('家庭全科报告从薄弱点安排再练时携带知识点和所属学科', async (t) => {
  const navigations = []
  const { page } = device(
    t,
    'detail',
    {
      GetStudyCatalog: async () => ({ subjects: [{ id: '2', name: 'Math' }] }),
      GetChildReport: async () => ({
        points: [
          {
            point_id: '3',
            subject_id: '2',
            name: 'Fractions',
            sample_count: 2,
          },
        ],
      }),
    },
    { page: 'report' },
    { view: (key, query) => navigations.push([key, query]) },
  )
  await page.show()
  await press(page, 'similar')
  assert.deepEqual(navigations, [['EDU_DETAIL', { page: 'plan', point: '3', subject: '2' }]])
})

test('照片部分上传失败可续传，提交失败沿用原编号并保持页序', async (t) => {
  const uploaded = []
  const requests = []
  const homework = {
    id: '41',
    title: 'homework',
    revision: 2,
    round_no: 1,
    can_submit: true,
  }
  const { page } = device(
    t,
    'detail',
    {
      GetChildHomework: async () => ({ homework }),
      SubmitHomeworkPhotos: async (input) => {
        requests.push(input)
        if (requests.length === 1) throw new Error('retry')
        homework.can_submit = false
      },
    },
    { id: '41', page: 'photo' },
    {
      choose: async () => ['first', 'second'],
      upload: async (src) => {
        uploaded.push(src)
        if (uploaded.length === 2) throw new Error('retry')
        return src + '-private'
      },
    },
  )
  await page.show()
  await press(page, 'addPhoto')
  await press(page, 'submit')
  assert.equal(requests.length, 0)
  await press(page, 'submit')
  await press(page, 'submit')
  assert.deepEqual(uploaded, ['first', 'second', 'second'])
  assert.deepEqual(requests[0], requests[1])
  assert.deepEqual(requests[0].file_urls, ['first-private', 'second-private'])
  assert.equal(page.photos.length, 0)
})

test('每次提交前复核作业轮次，过期照片不参与重交', async (t) => {
  let revision = 1
  const { page, errors } = device(
    t,
    'detail',
    {
      GetChildHomework: async () => ({
        homework: { id: '4', revision, round_no: revision, can_submit: true },
      }),
    },
    { page: 'photo', id: '4' },
    { choose: async () => ['one'] },
  )
  await page.show()
  await press(page, 'addPhoto')
  revision++
  await press(page, 'submit')
  assert.equal(page.photos.length, 0)
  assert.deepEqual(errors, ['changed'])
  await press(page, 'addPhoto')
  revision++
  await page.show()
  assert.equal(page.photos.length, 0)
  assert.deepEqual(errors, ['changed', 'changed'])
})

test('家长端详情识别新旧任务模板，保留自定义标题和正文', async (t) => {
  const item = {
    id: 1,
    action_target: 'EDU_DETAIL',
    action_params: JSON.stringify({
      target_kind: 'homework_recipient',
      target_id: '11',
    }),
    category_name: '任务消息',
    read_at: '2026-12-30T00:00:00Z',
  }
  const { page } = device(
    t,
    'message',
    {
      GetNotification: async () => item,
      PageChildHomework: async () => ({ items: [{ id: '11' }] }),
    },
    { id: '1' },
  )
  for (const [title, content] of [
    ['学习任务更新', '请进入学习中心查看最新进度。'],
    ['__I18N__:manager.notice.taskTitle', '__I18N__:manager.notice.taskContent'],
  ]) {
    Object.assign(item, { title, content })
    await page.show()
    assert.ok(page.blocks.some((block) => block.text === 'notice.taskTitle'))
    assert.ok(page.blocks.some((block) => block.text === 'notice.taskContent'))
  }
  Object.assign(item, { title: '朗读', content: '课文第三段' })
  await page.show()
  assert.ok(page.blocks.some((block) => block.text === '朗读'))
  assert.ok(page.blocks.some((block) => block.text === '课文第三段'))
})

test('家长能从收件箱切换孩子，全部已读跨分类但不标记其他孩子和新到消息', async (t) => {
  const updates = []
  const items = [11, 12].map((id) => ({
    id,
    title: 'task' + id,
    category_id: 1,
    action_target: 'EDU_DETAIL',
    action_params: JSON.stringify({
      target_kind: 'homework_recipient',
      target_id: String(id),
    }),
  }))
  items.push({ id: 20, title: 'system', category_id: 2 })
  items.push({
    id: 30,
    title: 'archived',
    category_id: 2,
    archived_at: '2026-12-30T00:00:00Z',
  })
  const { page } = device(t, 'inbox', {
    PageNotification: async ({ view, category_id }) => ({
      notifications: items.filter(
        (item) =>
          Boolean(item.archived_at) === (view === 3) &&
          (view !== 2 || !item.read_at) &&
          (!category_id || category_id === item.category_id),
      ),
    }),
    ListNotificationCategories: async () => ({
      categories: [
        { id: 1, name: 'Homework' },
        { id: 2, name: 'System' },
      ],
    }),
    PageChildHomework: async ({ student_id }) => ({
      items: [{ id: student_id }],
    }),
    MarkNotificationRead: async ({ ids }) => {
      updates.push(ids)
      items.push({ id: 22, title: 'new after action began', category_id: 2 })
      for (const item of items) {
        if (ids.includes(item.id)) item.read_at = '2026-12-30T00:00:00Z'
      }
    },
  })
  await page.show()
  assert.equal(page.unread, 2)
  await press(page, 'Homework')
  items.push({ id: 21, title: 'new before action began', category_id: 2 })
  await press(page, 'readAll')
  assert.deepEqual(updates, [[11, 20, 21]])
  assert.equal(page.unread, 1)
  assert.equal(page.form.category, '1')
  await press(page, 'archived')
  assert.ok(
    !page.blocks.some((block) => block.controls?.some((button) => button.label === 'readAll')),
  )
  await page.run(page.blocks.find((block) => block.text === 'A').run)
  await press(page, 'B')
  assert.equal(page.child.id, '12')
  assert.equal(page.unread, 2)
  assert.ok(page.blocks.some((block) => block.text === 'task12'))
  assert.ok(!page.blocks.some((block) => block.text === 'task11'))
})

test('分值传输按百分之一分，零分和未评分别显示', (t) => {
  const { page } = device(t, 'home', {})
  assert.equal(page.score('score'), undefined)
  for (const value of [0, 1, 29, 125, 8795, 10000]) {
    page.form.score = points(value)
    assert.equal(page.score('score'), value)
  }
  for (const input of ['0.001', '-1', '10e2', '!']) {
    page.form.score = input
    assert.throws(() => page.score('score'), /invalid/)
  }
})

test('有教师权限的家长登录后仍使用家庭学习入口', async (t) => {
  const { page } = device(t, 'home', {
    GetCurrentFamily: async () => ({ is_teacher: true, family: { id: '2' } }),
    GetToday: async () => ({ items: [] }),
  })
  await page.show()
  assert.equal(page.page, 'today')
  assert.equal(page.child.id, '11')
  assert.equal(page.error, '')
})

test('家长端拒绝学校交接会话', async (t) => {
  let locked = false
  const { page } = device(
    t,
    'study',
    {
      GetStudyMode: async () => ({ active: true, scope: 2, learner_id: '5' }),
    },
    {},
    {
      lock: () => {
        locked = true
      },
    },
  )
  await page.show()
  assert.equal(locked, true)
  assert.equal(page.mode, undefined)
})

test('按规则出题默认五道，题量超出范围不提交', async (t) => {
  const created = []
  const { page } = device(
    t,
    'detail',
    {
      GetStudyCatalog: async () => ({ subjects: [{ id: '2', name: 'Math' }] }),
      ListPracticeChoices: async () => ({ items: [{ rule_id: '7', count: 100, kind: 4 }] }),
      CreatePracticePlan: async (req) => created.push(req),
    },
    { page: 'plan', subject: '2' },
    { view: () => {} },
  )
  await page.show()
  assert.equal(page.form.count, '5')
  page.form.count = '101'
  await press(page, 'save')
  assert.equal(created.length, 0)
  page.form.count = '5'
  await press(page, 'save')
  assert.equal(created[0].rule_id, '7')
  assert.equal(created[0].item_count, 5)
})

test('纸质练习部分正确须提交大于零且小于满分的逐题得分', async (t) => {
  const saved = []
  const { page } = device(
    t,
    'detail',
    {
      GetPracticeSession: async () => ({
        session: { status: 1, revision: 1 },
        items: [{ seq: 1, max_score: 100, stem: '题目' }],
      }),
      PrintPractice: async () => ({ answers: [{ seq: 1, answer_key: ['参考'] }] }),
      RecordPracticeResult: async (req) => saved.push(req),
    },
    { page: 'print', id: '3' },
  )
  await page.show()
  await press(page, 'checkPaper')
  await press(page, 'verdict3')
  for (const invalid of ['', '0', '1']) {
    page.form.partial1 = invalid
    await press(page, 'save')
    assert.equal(saved.length, 0)
  }
  page.form.partial1 = '0.5'
  await press(page, 'save')
  assert.equal(saved[0].items[0].score, 50)
})

test('学生重新进入待评练习只补评主观题，完成后读取同一答卷的反馈', async (t) => {
  const saved = []
  const { page } = device(t, 'study', {
    GetStudyMode: async () => ({ active: true, scope: 1, learner_id: '11', valid_seconds: 120 }),
    GetToday: async () => ({
      items: [{ task: { practice_session_id: '5' }, kind: 1, title: '练习', status: 4 }],
    }),
    GetPracticeSession: async () => ({
      session: { status: 4, revision: 3 },
      items: [{ seq: 1, max_score: 100 }, { seq: 2, max_score: 100 }],
      results: [
        { seq: 1, verdict: 1, score: 100 },
        { seq: 2, verdict: 4, answer_key: ['参考'], feedback: '评价要点' },
      ],
    }),
    RecordPracticeResult: async (req) => {
      saved.push(req)
      return { attempt_id: '8' }
    },
    GetAttemptFeedback: async ({ id }) => ({ feedback: { attempt_id: id, status: 3 } }),
  })
  await page.show()
  await page.run(page.blocks.find((b) => b.text === '练习').run)
  assert.ok(page.blocks.some((b) => b.text?.includes('评价要点')))
  await press(page, 'verdict1')
  await press(page, 'save')
  assert.equal(saved[0].self_assessed, true)
  assert.deepEqual(saved[0].items.map((v) => v.seq), [2])
  assert.equal(page.feedback.attempt_id, '8')
})

test('家长交接非今日的待评练习后，学生直接补评原答卷', async (t) => {
  const { page } = device(
    t,
    'learn',
    {
      PagePracticePlans: async () => ({
        items: [{ id: '2', status: 2, sessions: [{ id: '5', study_date: '2026-01-01', status: 4 }] }],
      }),
      OpenStudyMode: async () => ({}),
      GetToday: async () => ({ items: [] }),
      GetPracticeSession: async ({ id }) => ({
        session: { id, status: 4, revision: 3 },
        items: [{ seq: 1, max_score: 100 }],
        results: [{ seq: 1, verdict: 4, feedback: '待补评' }],
      }),
    },
    {},
    { reset: () => {} },
  )
  await page.show()
  await press(page, 'handoff')
  page.hide()
  page.host.api.GetStudyMode = async () => ({
    active: true, scope: 1, learner_id: '11', valid_seconds: 120,
  })
  const student = new Page(page.host, 'study', {}, () => {})
  t.after(() => student.hide())
  await student.show()
  assert.equal(student.page, 'explain')
  assert.equal(student.query.practice, '5')
  assert.ok(student.blocks.some((block) => block.text?.includes('待补评')))
})

test('家庭学生只查看本人作业和考试历史，权限撤回后清空讲评并锁定', async (t) => {
  const students = []
  let locked = false
  const { page } = device(
    t,
    'study',
    {
      GetStudyMode: async () => ({
        active: true,
        scope: 1,
        learner_id: '11',
        valid_seconds: 120,
      }),
      GetToday: async () => ({
        items: [
          {
            task: { homework_recipient_id: '3' },
            kind: 2,
            title: '今日作业',
            completed: true,
          },
        ],
      }),
      PageChildHomework: async ({ student_id }) => {
        students.push(student_id)
        return { items: [{ id: '3', title: '已交作业' }] }
      },
      GetChildHomework: async ({ id }) => ({
        homework: { id, title: '已交作业', can_submit: true, round_no: 2 },
        attempt_ids: ['8', '7'],
      }),
      GetAttemptFeedback: async ({ id }) => ({
        feedback: {
          status: 3,
          feedback_visible: true,
          items: [{ seq: 1, explanation: '讲评' + id }],
        },
      }),
      PageChildExams: async ({ student_id }) => {
        students.push(student_id)
        return { items: [{ id: '4', title: '已交考试' }] }
      },
      GetExamFeedback: async () => ({
        exam: { title: '考试' },
        feedback: { status: 3, score_visible: true, total_score: 0 },
      }),
    },
    {},
    {
      lock: () => {
        locked = true
      },
    },
  )
  const open = (text) => page.run(page.blocks.find((b) => b.text === text).run)
  const buttons = () => page.blocks.flatMap((b) => b.controls?.map((c) => c.label) ?? [])
  await page.show()
  await open('今日作业')
  assert.equal(page.page, 'detail')
  assert.ok(!buttons().some((b) => ['photo', 'handoff'].includes(b)))
  await open('round · 2')
  assert.ok(page.blocks.some((b) => b.text === '讲评8'))
  await press(page, 'task')
  await press(page, 'exams')
  assert.ok(!buttons().includes('scanClass'))
  await open('已交考试')
  assert.ok(page.blocks.some((b) => b.text === 'feedback' && b.badge === '0'))
  assert.ok(page.blocks.some((b) => b.text === 'notReleased'))
  await press(page, 'task')
  await press(page, 'homework')
  assert.deepEqual(students, ['11', '11'])
  await page.go('photo')
  assert.equal(page.page, 'homework')
  await open('已交作业')
  page.host.api.GetAttemptFeedback = async () => {
    throw Object.assign(new Error(), { statusCode: 403 })
  }
  await open('round · 2')
  assert.equal(locked, true)
  assert.deepEqual(page.blocks, [])
  assert.equal(page.mode, undefined)
})

test('主观错题交卷后可恢复待评原卷，部分分校验通过才结算', async (t) => {
  const submitted = []
  const question = { seq: 1, stem: '说明原因', kind: 5, max_score: 100 }
  const { page } = device(t, 'study', {
    GetStudyMode: async () => ({
      active: true,
      scope: 1,
      learner_id: '11',
      valid_seconds: 120,
    }),
    GetToday: async () => ({
      items: [{ task: { review_plan_id: '6' }, kind: 4, title: '复习' }],
    }),
    StartAttempt: async () =>
      submitted.length
        ? { attempt_id: '9', revision: 3, pending_review: true }
        : { attempt_id: '9', revision: 1, items: [question] },
    SaveResponse: async () => ({ revision: 2 }),
    GetAttemptFeedback: async ({ id }) => ({
      feedback: {
        attempt_id: id,
        status: 2,
        revision: 3,
        items: [
          {
            question,
            verdict: 4,
            answer_key: ['参考答案'],
            feedback: '评价要点',
          },
        ],
      },
    }),
    SubmitAttempt: async (req) => {
      submitted.push(req)
      return {
        feedback: { attempt_id: req.id, status: req.review_verdict ? 3 : 2 },
      }
    },
  })
  const open = () => page.run(page.blocks.find((b) => b.text === '复习').run)
  await page.show()
  await open()
  assert.equal(page.blocks.find((b) => b.field === 'q1').input, 'textarea')
  page.form.q1 = '回答'
  await press(page, 'check')
  await press(page, 'submit')
  assert.equal(page.query.review, '9')
  assert.ok(page.blocks.some((b) => b.text?.includes('评价要点')))
  await press(page, 'task')
  await open()
  assert.equal(page.query.review, '9')
  assert.equal(page.attempt, undefined)
  await press(page, 'verdict3')
  page.form.partial1 = '1'
  await press(page, 'save')
  assert.equal(submitted.length, 1)
  page.form.partial1 = '0.5'
  await press(page, 'save')
  assert.equal(submitted.length, 2)
  const [first, second] = submitted
  assert.equal(first.revision, 2)
  assert.notEqual(first.request_id, second.request_id)
  assert.equal(second.id, '9')
  assert.equal(second.revision, 3)
  assert.equal(second.review_verdict, 3)
  assert.equal(second.review_score, 50)
  assert.equal(page.feedback.status, 3)
})

test('家庭学生填空题恢复单行输入并只提交一个回答', async (t) => {
  const saved = []
  const { page } = device(t, 'study', {
    GetStudyMode: async () => ({
      active: true,
      scope: 1,
      learner_id: '11',
      valid_seconds: 120,
    }),
    GetToday: async () => ({
      items: [{ task: { practice_session_id: '6' }, kind: 1, title: '填空练习' }],
    }),
    StartAttempt: async () => ({
      attempt_id: '9',
      revision: 1,
      items: [{ seq: 1, kind: 4, stem: '填空', response: ['旧值'] }],
    }),
    SaveResponse: async (req) => {
      saved.push(req.response)
      return { revision: 2 }
    },
  })
  await page.show()
  await page.run(page.blocks.find((b) => b.text === '填空练习').run)
  assert.equal(page.blocks.find((b) => b.field === 'q1').input, 'text')
  assert.equal(page.form.q1, '旧值')
  page.form.q1 = '一\n二'
  await press(page, 'save')
  assert.deepEqual(saved, [['一\n二']])
})

test('个人中心只在宿主允许时展示 AI 助手并通过已注册视图打开', async (t) => {
  let enabled = false
  const routes = []
  const { page } = device(
    t,
    'me',
    { ListChildren: async () => ({ items: [] }) },
    {},
    {
      canAsk: () => enabled,
      view: (key) => routes.push(key),
    },
  )
  const entry = () => page.blocks.find((item) => item.text === 'system.ai.chat_title')
  await page.show()
  assert.equal(entry(), undefined)
  enabled = true
  await page.show()
  assert.ok(entry()?.run, page.error)
  await page.run(entry().run)
  assert.deepEqual(routes, ['AI'])
})

test('判断题恢复原选择，失败保留新选项并按协议重试', async (t) => {
  const saved = []
  const { page } = device(t, 'study', {
    GetStudyMode: async () => ({
      active: true,
      scope: 1,
      learner_id: '11',
      valid_seconds: 120,
    }),
    GetToday: async () => ({
      items: [{ task: { practice_session_id: '6' }, kind: 1, title: '判断练习' }],
    }),
    StartAttempt: async () => ({
      attempt_id: '9',
      revision: 1,
      items: [{ seq: 1, kind: 3, stem: '判断', response: ['true'] }],
    }),
    SaveResponse: async (req) => {
      saved.push(req)
      if (saved.length === 1) throw new Error('网络中断')
      return { revision: 2 }
    },
  })
  await page.show()
  await page.run(page.blocks.find((b) => b.text === '判断练习').run)
  const selected = () =>
    page.blocks.flatMap((b) => b.controls ?? []).find((c) => c.tone === 'active')
  assert.equal(selected()?.label, 'verdict1')
  await press(page, 'verdict2')
  await press(page, 'save')
  assert.equal(selected()?.label, 'verdict2')
  await press(page, 'save')
  assert.equal(saved.length, 2)
  assert.deepEqual(saved[0], saved[1])
  assert.deepEqual(saved[1].response, ['false'])
  assert.equal(page.attempt.data.revision, 2)
})

test('家庭日期跨越设备午夜，缺少时区支持时由服务端选取今日', async () => {
  const instant = new Date('2026-12-31T18:00:00Z')
  assert.equal(familyDate('Asia/Shanghai', instant), '2027-01-01')
  assert.equal(familyDate('America/Los_Angeles', instant), '2026-12-31')
  assert.equal(familyDate('Invalid/Timezone', instant), '')
})

test('设备复核发现同一编号切换到学校模式，立即清空家庭任务', async (t) => {
  let changed = false
  let locked = false
  const { page } = device(
    t,
    'study',
    {
      GetStudyMode: async () => ({
        active: true,
        scope: changed ? 2 : 1,
        learner_id: '11',
        valid_seconds: 120,
      }),
      GetToday: async () => ({ items: [] }),
    },
    {},
    {
      lock: () => {
        locked = true
      },
    },
  )
  await page.show()
  assert.ok(page.mode)
  page.form.answer = '旧答案'
  changed = true
  for (let i = 0; i < 30; i++) page.tick()
  await new Promise((resolve) => setTimeout(resolve, 0))
  assert.equal(locked, true)
  assert.equal(page.mode, undefined)
  assert.deepEqual(page.form, {})
  assert.deepEqual(page.blocks, [])
})
