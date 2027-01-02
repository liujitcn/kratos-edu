import { strict as assert } from 'node:assert'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { buildSync } from 'esbuild'

// 页面交互只依赖本端设备协议，测试无需小程序运行时。
const source = buildSync({
  entryPoints: [
    fileURLToPath(
      new URL('../packages/modules/manager/src/views/teacher/index.ts', import.meta.url),
    ),
  ],
  bundle: true,
  format: 'esm',
  write: false,
}).outputFiles[0]
const { Page, points, resetSelection, menus } = await import(
  'data:text/javascript;base64,' + Buffer.from(source.contents).toString('base64')
)

/** 测试用设备仅记录当前场景允许的操作。 */
function device(t, entry, api, query = {}, methods = {}) {
  resetSelection()
  const errors = []
  const host = {
    api: {
      GetStudyMode: async () => ({ active: false }),
      GetCurrentFamily: async () => ({ is_teacher: true }),
      PageClassroomInfo: async () => ({ items: [], total: '0' }),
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
  for (const area of ['admin', 'app']) {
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
  assert.equal(routes.has('CreateFamily'), false)
  assert.equal(routes.has('ListChildren'), false)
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
  const keys = (linked, restricted = false, canTeach = true) =>
    menus(base, linked, restricted, (key) => key, canTeach)
      .filter((item) => item.inTabBar)
      .map((item) => item.viewKey)
  assert.deepEqual(keys(false), ['HOME', 'APP_REPORT', 'MESSAGE_INBOX', 'PROFILE_HOME'])
  assert.deepEqual(keys(false, false, false), ['HOME', 'MESSAGE_INBOX', 'PROFILE_HOME'])
  assert.deepEqual(keys(true), [
    'HOME',
    'APP_REPORT',
    'APP_ANALYTIC',
    'MESSAGE_INBOX',
    'PROFILE_HOME',
  ])
  assert.deepEqual(keys(true, true), [])
})

test('工作台与消息页在首次请求内容时显示对应骨架，空结果与重新进入不再显示', async (t) => {
  const teacher = {
    GetCurrentFamily: async () => ({ is_teacher: true }),
    PageClassroomInfo: async () => ({
      items: [{ id: '1', role: 1, subject_ids: ['10'] }],
      total: '1',
    }),
    GetStudyCatalog: async () => ({ subjects: [{ id: '10', name: 'Math' }] }),
  }
  for (const [entry, layout, method, empty, api] of [
    ['home', 'desk', 'GetTeachingDesk', { tasks: [] }, teacher],
    ['inbox', 'inbox', 'ListNotificationCategories', { categories: [] }, teacher],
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
      if (layout === 'desk')
        assert.equal(page.skeletonBlocks.find((block) => block.kind === 'stats').cells, 4)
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

test('教师没有班级时展示普通空数据，只在班级管理保留建班和扫码入口', async (t) => {
  for (const entry of ['home', 'learn', 'work']) {
    await t.test(entry, async (subtest) => {
      const { page } = device(subtest, entry, {})
      await page.show()
      assert.deepEqual(
        page.blocks.filter((block) => block.kind === 'empty').map((block) => block.text),
        ['empty'],
      )
      assert.deepEqual(
        page.blocks.flatMap((block) => block.controls ?? []).map((control) => control.label),
        entry === 'work' ? ['createClass', 'collaborate', 'links'] : [],
      )
      assert.equal(page.error, '')
    })
  }
})

test('切换班级重新读取实授科目与待办', async (t) => {
  const calls = []
  const { page } = device(t, 'home', {
    GetCurrentFamily: async () => ({ is_teacher: true }),
    PageClassroomInfo: async () => ({
      items: [
        { name: 'A', id: '1', subject_ids: ['10'] },
        { name: 'B', id: '2', subject_ids: ['20', '30'] },
      ],
    }),
    GetStudyCatalog: async () => ({
      subjects: [
        { id: '10', name: 'Math' },
        { id: '20', name: 'Art' },
        { id: '30', name: 'PE' },
      ],
    }),
    GetTeachingDesk: async (request) => {
      calls.push(request)
      return {}
    },
  })
  await page.show()
  await page.run(page.blocks[0].run)
  await press(page, 'B')
  assert.deepEqual(calls.at(-1), { classroom_id: '2', subject_id: '20' })
  await press(page, 'PE')
  assert.deepEqual(calls.at(-1), { classroom_id: '2', subject_id: '30' })
})

test('工作台按应交人数合并每日提交率，复核与批改保留筛选和目标', async (t) => {
  const actions = []
  const due_at = new Date().toISOString()
  const { page } = device(
    t,
    'home',
    {
      GetCurrentFamily: async () => ({ is_teacher: true }),
      PageClassroomInfo: async () => ({
        items: [{ id: '31', name: 'A', subject_ids: ['2'] }],
      }),
      GetStudyCatalog: async () => ({ subjects: [{ id: '2', name: 'Math' }] }),
      GetTeachingDesk: async () => ({
        tasks: [
          {
            target_kind: 1,
            target_id: '99',
            due_at,
            assigned_count: 4,
            submitted_count: 1,
          },
          {
            target_kind: 2,
            target_id: '78',
            due_at,
            assigned_count: 1,
            submitted_count: 1,
          },
        ],
      }),
    },
    {},
    { view: (key, query) => actions.push([key, query]) },
  )
  await page.show()
  assert.equal(page.blocks.find((item) => item.tone === 'stats').controls.length, 3)
  const chart = decodeURIComponent(page.blocks.find((item) => item.tone === 'trend').text)
  assert.match(chart, />40%<\/text>/)
  assert.equal(chart.match(/<circle /g).length, 1)
  await press(page, 'correct')
  const tasks = page.blocks.filter((item) => item.kind === 'meter')
  assert.equal(tasks[0].badge, '25%')
  await page.run(tasks[1].action.run)
  assert.deepEqual(actions, [
    ['EDU_DETAIL', { page: 'collect', filter: '2' }],
    ['EDU_DETAIL', { page: 'grading', examId: '78' }],
  ])
})

test('教师学情区分三项指标的分母、真实零值和无样本', async (t) => {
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
  for (const view of ['analysis', 'individual']) {
    const { page } = device(
      t,
      view === 'analysis' ? 'learn' : 'detail',
      {
        PageClassroomInfo: async () => ({
          items: [{ id: '7', name: 'Class A', subject_ids: ['2'] }],
        }),
        GetStudyCatalog: async () => ({
          subjects: [{ id: '2', name: 'Math' }],
        }),
        GetClassReport: async () => ({ metrics }),
        GetLearnerReport: async () => ({ metrics }),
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
        ['similarRate', '66.67%', '2 / 3'],
      ],
      view,
    )
    assert.equal(decodeURIComponent(cards[0].chart).match(/<circle /g).length, 1)
    assert.equal(decodeURIComponent(cards[1].chart).match(/<circle /g).length, 2)
    assert.equal(Boolean(cards[2].chart), true)
    const score = page.blocks.find((item) => item.badge === 'score · 0')
    assert.equal(score?.hint, 'correction · 6 · similar · 3 · self · 1')
  }
})

test('班主任按科查看百分制测验成绩，钻取后仍调用原班级的授权查询', async (t) => {
  const queries = []
  const { page } = device(t, 'learn', {
    GetCurrentFamily: async () => ({ is_teacher: true }),
    PageClassroomInfo: async () => ({
      items: [{ id: '7', name: 'A', is_head_teacher: true, subject_ids: ['2'] }],
    }),
    GetStudyCatalog: async () => ({
      subjects: [
        { id: '2', name: 'Math' },
        { id: '3', name: 'Art' },
      ],
    }),
    GetClassroomInfo: async () => ({ teachers: [{ subject_ids: ['2', '3'] }] }),
    GetClassReport: async (request) => {
      queries.push(request)
      return {
        trends: [
          {
            date: '2026-12-21',
            subject_id: '2',
            metrics: { total_score: 8750 },
          },
          { date: '2026-12-21', subject_id: '3', metrics: { total_score: 0 } },
          { date: '2026-12-22', subject_id: '3', metrics: { sample_count: 0 } },
        ],
      }
    },
  })
  await page.show()
  const charts = () => page.blocks.filter((block) => block.tone === 'trend')
  assert.deepEqual(
    charts().map((block) => block.alt),
    ['Math · 2026-12-21 87.5', 'Art · 2026-12-21 0'],
  )
  await page.run(page.blocks.find((block) => block.text === 'Art').run)
  assert.equal(queries.at(-1).id, '7')
  assert.equal(queries.at(-1).subject_id, '3')
  assert.equal(charts().length, 0)
  await press(page, 'examTrend')
  assert.deepEqual(
    charts().map((block) => block.alt),
    ['examTrend · 2026-12-21 0'],
  )
})

test('单生报告保留学生、学科和日期，切换学生时保留提交率分母与空档', async (t) => {
  const requests = []
  const dates = { start_date: '2026-12-21', end_date: '2026-12-27' }
  const { page } = device(
    t,
    'detail',
    {
      GetCurrentFamily: async () => ({ is_teacher: true }),
      PageClassroomInfo: async () => ({
        items: [{ id: '7', name: 'Class A', subject_ids: ['2', '3'] }],
      }),
      GetStudyCatalog: async () => ({
        subjects: [
          { id: '2', name: 'Math' },
          { id: '3', name: 'Art' },
        ],
      }),
      GetLearnerReport: async (request) => {
        requests.push(request)
        return {
          learners: [
            {
              roster_id: request.id,
              roster_no: request.id,
              display_name: request.id === '6' ? 'New student' : 'Second student',
            },
          ],
          tasks:
            request.id === '6'
              ? []
              : [
                  {
                    due_at: '2026-12-21T08:00:00Z',
                    assigned_count: 4,
                    submitted_count: 1,
                  },
                  {
                    due_at: '2026-12-21T09:00:00Z',
                    assigned_count: 1,
                    submitted_count: 1,
                  },
                  { due_at: '2026-12-22T08:00:00Z' },
                  {
                    due_at: '2026-12-23T08:00:00Z',
                    assigned_count: 2,
                  },
                ],
        }
      },
      PageRoster: async () => ({
        items: [{ id: '8', roster_no: '8', display_name: 'Second student' }],
        total: 1,
      }),
    },
    { page: 'individual', id: '6', subject: '3', ...dates },
  )
  await page.show()
  assert.deepEqual(requests[0], { id: '6', subject_id: '3', ...dates })
  await page.run(page.blocks.find((block) => block.text === '6 · New student').run)
  await page.run(page.blocks.find((block) => block.text === '8 · Second student').run)
  assert.deepEqual(requests.at(-1), { id: '8', subject_id: '3', ...dates })
  assert.equal(
    page.blocks.find((block) => block.kind === 'meter' && block.text === 'completion')?.badge,
    '28.57%',
  )
  await press(page, 'completion')
  const trend = page.blocks.find((block) => block.tone === 'trend')
  assert.equal(trend.alt, 'completion · 2026-12-21 40% · 2026-12-23 0%')
  assert.match(decodeURIComponent(trend.text), /d="M38 82 M134 122"/)
})

test('综合周报仅班主任全科视图可主动生成，失败保留普通报告且请求不包含名单', async (t) => {
  const calls = []
  const room = {
    id: '7',
    name: 'Class A',
    subject_ids: ['2'],
    is_head_teacher: true,
  }
  const { page, errors } = device(t, 'learn', {
    GetCurrentFamily: async () => ({ is_teacher: true }),
    PageClassroomInfo: async () => ({ items: [room] }),
    GetStudyCatalog: async () => ({ subjects: [{ id: '2', name: 'Math' }] }),
    GetClassroomInfo: async () => ({ teachers: [{ subject_ids: ['2'] }] }),
    GetClassReport: async (request) => {
      if (!request.ai_weekly)
        return {
          narrative: 'ordinary',
          learners: [{ display_name: 'Student A' }],
        }
      calls.push(request)
      if (calls.length === 1) throw new Error('offline')
      return { narrative: 'weekly advice' }
    },
  })
  const buttonVisible = () =>
    page.blocks.some((item) => item.controls?.some((button) => button.label === 'generateWeekly'))
  await page.show()
  assert.equal(calls.length, 0)
  await press(page, 'generateWeekly')
  assert.deepEqual(errors, ['offline'])
  assert.equal(
    page.blocks.some((item) => item.text === 'ordinary'),
    true,
  )
  await press(page, 'generateWeekly')
  assert.deepEqual(calls[1], {
    id: '7',
    ai_weekly: true,
    start_date: '',
    end_date: '',
  })
  assert.equal(
    page.blocks.some((item) => item.text === 'aiWeeklyHint\n\nweekly advice'),
    true,
  )
  await press(page, 'Math')
  assert.equal(buttonVisible(), false)
  assert.equal(
    page.blocks.some((item) => item.text.includes('weekly advice')),
    false,
  )
  await press(page, 'all')
  assert.equal(buttonVisible(), true)
  room.is_head_teacher = false
  await press(page, 'refresh')
  assert.equal(buttonVisible(), false)
  assert.equal(calls.length, 2)
})

test('分布环图保留零样本，关注名单与作业负担沿用当前范围下钻', async (t) => {
  const requests = []
  const navigations = []
  const room = {
    id: '7',
    name: 'Class A',
    subject_ids: ['2'],
    is_head_teacher: true,
  }
  const { page } = device(
    t,
    'learn',
    {
      GetCurrentFamily: async () => ({ is_teacher: true }),
      PageClassroomInfo: async () => ({ items: [room] }),
      GetStudyCatalog: async () => ({
        subjects: [
          { id: '2', name: 'Math' },
          { id: '3', name: 'Art' },
        ],
      }),
      GetClassroomInfo: async () => ({
        teachers: [{ subject_ids: ['2', '3'] }],
      }),
      GetClassReport: async (request) => {
        requests.push(request)
        if (request.subject_id) return { distribution: [{ name: '<60', count: 0 }] }
        return {
          distribution: [{ name: '<60', count: 1 }, { name: '90–100' }],
          workload: {
            start_date: '2026-12-01',
            end_date: '2026-12-07',
            subjects: [
              {
                subject_id: '2',
                daily_minutes: 1.5,
                task_count: 1,
                estimated_count: 1,
              },
              { subject_id: '3', task_count: 1, estimated_count: 0 },
            ],
          },
          learners: [
            {
              roster_id: '5',
              display_name: 'Student A',
              declines: [{ subject_id: '3', scores: [9000, 7000, 0] }],
            },
            { roster_id: '6', display_name: 'Student B', declines: [] },
          ],
        }
      },
    },
    { start_date: '2026-12-01', end_date: '2026-12-07' },
    { view: (...args) => navigations.push(args) },
  )
  await page.show()
  const graphs = () =>
    page.blocks.filter((block) => block.kind === 'image' && block.tone === 'ring')
  assert.equal(graphs().length, 2)
  assert.match(graphs()[1].alt, /<60 1 · 100% · 90–100 0 · 0%/)
  assert.ok(graphs().every((block) => block.text !== block.darkSrc))
  const art = page.blocks.find((block) => block.text === 'Art' && block.kind === 'line')
  assert.equal(art.badge, '—')
  const focus = page.blocks.filter((block) => block.badge === 'scoreDecline')
  assert.equal(focus.length, 1)
  assert.match(focus[0].hint, /90 → 70 → 0/)
  await page.run(focus[0].run)
  const range = { start_date: '2026-12-01', end_date: '2026-12-07' }
  assert.deepEqual(navigations[0], [
    'EDU_DETAIL',
    { page: 'individual', id: '5', subject: '3', ...range },
  ])
  await page.run(art.run)
  assert.deepEqual(requests.at(-1), { id: '7', subject_id: '3', ...range })
  assert.ok(page.blocks.some((block) => block.text === 'readOnly'))
  assert.equal(graphs().length, 0)
})

test('学校交接限定到单个考生，保存后按返回版本交卷且隐藏即时正误', async (t) => {
  const calls = []
  const task = { exam_candidate_id: '90' }
  const { page } = device(
    t,
    'study',
    {
      GetStudyMode: async () => ({
        active: true,
        scope: 2,
        learner_id: '4',
        display_name: 'test',
        valid_seconds: 120,
        task_ref: task,
      }),
      GetCurrentFamily: async () => {
        throw new Error('unexpected adult request')
      },
      StartAttempt: async (input) => {
        calls.push(input.task)
        return {
          attempt_id: '5',
          revision: 1,
          items: [
            {
              seq: 1,
              stem: 'test',
              kind: 1,
              options: [
                { id: 'A', content: '1' },
                { id: 'B', content: '2' },
              ],
            },
          ],
        }
      },
      SaveResponse: async (input) => {
        calls.push(input)
        return { revision: 2, result: { verdict: 1, explanation: 'hidden' } }
      },
      SubmitAttempt: async (input) => {
        calls.push(input)
        return {}
      },
    },
    {},
    { lock: () => calls.push('locked') },
  )
  await page.show()
  await press(page, 'start')
  await press(page, 'B · 2')
  await press(page, 'check')
  assert.equal(
    page.blocks.some((item) => item.text.includes('hidden')),
    false,
  )
  await press(page, 'submit')
  assert.deepEqual(calls[0], task)
  assert.deepEqual(calls[1], { id: '5', seq: 1, response: ['B'], revision: 1 })
  assert.equal(calls[2].revision, 2)
  assert.equal(calls[3], 'locked')
  assert.equal(page.attempt, undefined)
  assert.equal(page.blocks.length, 0)
})

test('批改冲突时重新读取有效评分，改判使用新版本和新请求号', async (t) => {
  const attempts = []
  const state = {
    id: '44',
    classroom_id: '1',
    subject_id: '10',
    grading_version: 0,
    status: 2,
  }
  const { page, errors } = device(
    t,
    'detail',
    {
      GetCurrentFamily: async () => ({ is_teacher: true }),
      PageClassroomInfo: async () => ({
        items: [{ id: '1', subject_ids: ['10'] }],
      }),
      GetStudyCatalog: async () => ({}),
      GetGradingSheet: async () => ({ attempt: { ...state } }),
      GradeAttempt: async (request) => {
        attempts.push(request)
        Object.assign(state, {
          grading_version: 1,
          status: 3,
          total_score: 6850,
        })
        throw Object.assign(new Error('conflict'), { statusCode: 409 })
      },
      RegradeAttempt: async (request) => {
        attempts.push(request)
        Object.assign(state, {
          grading_version: 2,
          total_score: request.total_score,
        })
      },
    },
    { page: 'grade', id: '44' },
  )
  await page.show()
  page.form.score = '91'
  await press(page, 'grade')
  assert.deepEqual(errors, ['changed'])
  assert.equal(page.form.score, '68.5')
  page.form.reason = 'test'
  page.form.score = '72.25'
  await press(page, 'regrade')
  assert.equal(attempts[1].expected_grading_version, 1)
  assert.equal(attempts[1].total_score, 7225)
  assert.notEqual(attempts[0].request_id, attempts[1].request_id)
  assert.deepEqual(errors, ['changed', 'saved'])
})

test('老师从收件箱切换班级和任教学科后只看到新范围的教育通知', async (t) => {
  const queries = []
  const notices = [101, 102, 201].map((id) => ({
    id,
    title: 'grading ' + id,
    action_target: 'EDU_DETAIL',
    action_params: JSON.stringify({
      target_kind: 'answer_attempt',
      target_id: String(id),
    }),
  }))
  const { page } = device(t, 'inbox', {
    GetCurrentFamily: async () => ({ is_teacher: true }),
    PageClassroomInfo: async () => ({
      items: [
        { id: '10', name: 'Class A', subject_ids: ['1', '2'] },
        { id: '20', name: 'Class B', subject_ids: ['3'] },
      ],
    }),
    GetStudyCatalog: async () => ({
      subjects: [
        { id: '1', name: 'Math' },
        { id: '2', name: 'Art' },
        { id: '3', name: 'PE' },
      ],
    }),
    ListNotificationCategories: async () => ({ categories: [] }),
    PageNotification: async () => ({ notifications: notices }),
    PageGradingQueue: async ({ classroom_id, subject_id }) => {
      queries.push([classroom_id, subject_id])
      const id = classroom_id === '20' ? '201' : subject_id === '1' ? '101' : '102'
      return { items: [{ id }], total: '1' }
    },
  })
  const shown = () =>
    page.blocks.map((block) => block.text).filter((text) => text.startsWith('grading '))
  await page.show()
  assert.deepEqual(shown(), ['grading 101'])
  for (const title of ['学习任务更新', '__I18N__:manager.notice.taskTitle']) {
    notices[0].title = title
    notices[0].category_name = '任务消息'
    await page.show()
    assert.ok(
      page.blocks.some(
        (block) =>
          block.text === 'notice.taskTitle' && block.hint.startsWith('notice.category.task'),
      ),
    )
  }
  await press(page, 'Art')
  assert.deepEqual(queries.at(-1), ['10', '2'])
  assert.deepEqual(shown(), ['grading 102'])
  await page.run(page.blocks.find((block) => block.text === 'Class A').run)
  await press(page, 'Class B')
  assert.deepEqual(queries.at(-1), ['20', '3'])
  assert.deepEqual(shown(), ['grading 201'])
  assert.equal(page.unread, 1)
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

test('普通账号无法进入教师工作台，也不会请求班级列表', async (t) => {
  const changes = []
  const { page } = device(
    t,
    'home',
    {
      GetCurrentFamily: async () => ({
        is_teacher: false,
        family: { id: '10' },
      }),
      PageClassroomInfo: async () => {
        assert.fail('普通账号不应请求教师班级列表')
      },
    },
    {},
    { menus: (...args) => changes.push(args) },
  )
  await page.show()
  assert.equal(page.adult, false)
  assert.deepEqual(changes, [[false, false]])
  assert.ok(page.blocks.some((item) => item.text === 'teacherRequired'))
})

test('教师端拒绝家庭交接会话', async (t) => {
  let locked = false
  const { page } = device(
    t,
    'study',
    {
      GetStudyMode: async () => ({ active: true, scope: 1, learner_id: '5' }),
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

test('已交和已评考生仍可按服务器授权再次交接，耗尽次数的考生隐藏入口', async (t) => {
  const { page } = device(
    t,
    'detail',
    {
      PageClassroomInfo: async () => ({ items: [{ id: '1', name: 'A', subject_ids: ['10'] }] }),
      GetStudyCatalog: async () => ({ subjects: [{ id: '10', name: 'Math' }] }),
      GetExam: async () => ({ exam: { classroom_id: '1', subject_id: '10', mode: 2 } }),
      PageCandidates: async () => ({
        items: [
          { status: 3, can_handoff: true, name: 'A' },
          { status: 4, can_handoff: true, name: 'B' },
          { status: 4, name: 'C' },
        ],
      }),
    },
    { page: 'recipients', id: '2', school: '1', exam: '1' },
  )
  await page.show()
  const buttons = page.blocks.flatMap((block) => block.controls ?? [])
  assert.equal(buttons.filter((b) => b.label === 'handoff').length, 2, page.error)
})

test('复核订正时先展示题目、选项、作答与评分依据，只允许填写复核意见', async (t) => {
  const checks = []
  const { page } = device(
    t,
    'detail',
    {
      PageClassroomInfo: async () => ({
        items: [{ id: '1', name: 'A', subject_ids: ['10'] }],
      }),
      GetStudyCatalog: async () => ({ subjects: [{ id: '10', name: '数学' }] }),
      CheckCorrection: async (params) => checks.push(params),
      GetGradingSheet: async () => ({
        attempt: {
          classroom_id: '1',
          subject_id: '10',
          status: 2,
          round_no: 2,
        },
        items: [
          {
            question: {
              seq: 3,
              stem: '选择偶数',
              options: [{ id: 'B', content: '四' }],
              answer_key: ['B'],
              rubric: '能被二整除',
              max_score: 100,
            },
            response: ['学生回答'],
          },
        ],
      }),
    },
    { page: 'correct', id: '44' },
    { reset: () => {} },
  )
  await page.show()
  const approve = page.blocks.findIndex((b) => b.controls?.some((c) => c.label === 'approve'))
  assert.ok(approve > 0, page.error)
  const content = page.blocks.slice(0, approve)
  const question = content.find((b) => b.text?.includes('选择偶数'))
  assert.match(question.hint, /B · 四/)
  assert.match(question.hint, /学生回答/)
  assert.ok(content.some((b) => b.text?.includes('能被二整除')))
  assert.deepEqual(
    content.filter((b) => b.kind === 'field').map((b) => b.field),
    ['comment'],
  )
  page.form.comment = '  '
  await press(page, 'approve')
  assert.equal(page.error, 'required · comment')
  assert.equal(checks.length, 0)
  page.form.comment = '已订正'
  await press(page, 'approve')
  assert.equal(checks.length, 1)
  assert.equal(checks[0].feedback, '已订正')
})

test('考试批改只打开服务端给出的最新可批答卷，只有在答轮次时隐藏入口', async (t) => {
  const views = []
  const { page } = device(
    t,
    'detail',
    {
      PageClassroomInfo: async () => ({
        items: [{ id: '1', name: 'A', subject_ids: ['10'] }],
      }),
      GetStudyCatalog: async () => ({ subjects: [{ id: '10', name: '数学' }] }),
      GetExam: async () => ({
        exam: { classroom_id: '1', subject_id: '10', mode: 2 },
      }),
      PageCandidates: async () => ({
        items: [
          { name: '甲', attempt_ids: ['8', '7', '6'], grading_attempt_id: '7' },
          { name: '乙', attempt_ids: ['9'] },
        ],
      }),
    },
    { page: 'recipients', id: '2', exam: '1' },
    { view: (...args) => views.push(args) },
  )
  await page.show()
  const buttons = page.blocks.flatMap((block) => block.controls ?? [])
  assert.equal(buttons.filter((b) => b.label === 'grade').length, 1, page.error)
  await press(page, 'grade')
  assert.deepEqual(views, [['EDU_DETAIL', { page: 'grade', id: '7' }]])
})

test('学校设备填空题只提交一个回答，主观题保留多行输入', async (t) => {
  const saved = []
  const { page } = device(t, 'study', {
    GetStudyMode: async () => ({
      active: true,
      scope: 2,
      learner_id: '4',
      valid_seconds: 120,
      task_ref: { exam_candidate_id: '90' },
    }),
    StartAttempt: async () => ({
      attempt_id: '5',
      revision: 1,
      items: [
        { seq: 1, kind: 4, stem: '填空' },
        { seq: 2, kind: 5, stem: '说明' },
      ],
    }),
    SaveResponse: async (req) => {
      saved.push(req.response)
      return { revision: 2 }
    },
  })
  await page.show()
  await press(page, 'start')
  assert.equal(page.blocks.find((b) => b.field === 'q1').input, 'text')
  page.form.q1 = '一\n二'
  await press(page, 'next')
  assert.deepEqual(saved, [['一\n二']])
  assert.equal(page.blocks.find((b) => b.field === 'q2').input, 'textarea')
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
      scope: 2,
      learner_id: '11',
      valid_seconds: 120,
      task_ref: { exam_candidate_id: '90' },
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
  await press(page, 'start')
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

test('设备复核发现同一学生换了考试，立即清空旧答卷', async (t) => {
  let changed = false
  let locked = false
  const { page } = device(
    t,
    'study',
    {
      GetStudyMode: async () => ({
        active: true,
        scope: 2,
        learner_id: '11',
        valid_seconds: 120,
        task_ref: { exam_candidate_id: changed ? '91' : '90' },
      }),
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
