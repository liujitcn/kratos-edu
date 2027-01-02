# Kratos Edu 交互原型

[设计文档](../README.md) · [管理端功能清单](../管理端功能清单.md) · [移动端功能清单](../移动端功能清单.md) · [AI 助手与知识库设计](../AI助手与知识库设计.md)

保留整个 `原型图` 目录，使用浏览器直接打开对应 HTML。每个入口独立运行，管理端、家长端、老师端之间没有切换按钮或跳转。学生不需要手机或账号，由成人交接设备后使用受限页面。

| 入口 | 直接体验 | 截图 |
| --- | --- | ---: |
| [管理端](admin/index.html) | [教学工作台](admin/index.html#report/desk) · [题库审核](admin/index.html#question/review) · [作业批改](admin/index.html#answer/grading) | 55 |
| [移动端 · 家长](mobile/parent.html) | [首次使用](mobile/parent.html?family=none#m/family) · [我的家庭](mobile/parent.html#m/family) · [家庭练习](mobile/parent.html#m/practice) · [学习报告](mobile/parent.html#m/report) | 48 |
| [移动端 · 老师](mobile/teacher.html) | [班级](mobile/teacher.html#m/class) · [作业批改](mobile/teacher.html#m/grade) · [班级学情](mobile/teacher.html#m/analysis) | 37 |

图册共 140 张，包含 77 个常规页面和 63 张操作状态及受限页面截图。代码托管平台若只显示 HTML 源码，可直接查看下方 PNG。旧地址 [index.html](index.html) 只进入管理端。

## 按班级查看老师职责

从[管理端学情](admin/index.html#report/class)或[老师端学情](mobile/teacher.html#m/analysis)切换班级。登录人始终是陈老师，各班的职责和可见数据随班级更新。

| 示例班级 | 陈老师的职责 | 可以体验的操作 |
| --- | --- | --- |
| 五年级（1）班 | 创建人、班主任、数学老师 | 看全科趋势、作业负担和重点关注学生，点英语查看只读报告，点学生查看个人表现，打开 AI 综合周报 |
| 五年级（2）班 | 数学老师 | 显示固定数学标签，仅看数学学情和教学任务。工作台、消息和花名册没有家校审批操作 |
| 六年级（1）班 | 数学、科学老师 | 在两门任教学科间切换，查看各自的知识点、作业、批改和考试内容 |

在[管理端我的班级](admin/index.html#classroom/list)或[老师端班级](mobile/teacher.html#m/class)为五年级（1）班设置班主任。选择赵老师或「暂不指定」并保存，陈老师保留创建人和数学老师职责。回到学情页只能看到数学，再指定陈老师即可恢复全科视图。建班时也可以取消勾选「我担任班主任」。

## 管理端

[打开管理端](admin/index.html)　左侧按教学业务分组，个人功能沿用底座顶栏。点铃铛查看最新消息，点「查看全部」进入[我的消息](admin/index.html#message/inbox)。点头像进入[个人中心](admin/index.html#profile)、锁屏或退出。点调色板打开主题设置。

[![教学工作台](admin/screens/report-desk.png)](admin/screens/report-desk.png)

- **出题与审核**　进入[导入与 AI 出题](admin/index.html#question/import)，生成示例草稿，核对选项、答案和解析，通过或退回后查看题目状态。
- **班级教学**　从[我的班级](admin/index.html#classroom/list)进入花名册，导入名单，发布作业，登记纸质收取。在[作业批改](admin/index.html#answer/grading)中查看本题评分要点，修改并采纳建议评语，再手动确认分数。
- **家校协作**　在[邀请与投屏](admin/index.html#classroom/invite)展示二维码。在「家校申请」核对许妈妈的申请，按编号区分两名许诺。扫码和审批各使用独立示例。

| 业务 | 页面与关键状态 |
| --- | --- |
| 教学工作台 | [工作台](admin/screens/report-desk.png) · [暗色主题](admin/screens/report-desk-dark.png) |
| 通知 | [铃铛浮层](admin/screens/notification-panel.png) · [我的消息](admin/screens/message-inbox.png) · [消息详情抽屉](admin/screens/message-detail.png) |
| 个人中心 | [头像菜单](admin/screens/user-menu.png) · [账号信息](admin/screens/profile.png) · [编辑资料](admin/screens/profile-edit.png) · [安全设置](admin/screens/profile-security.png) · [修改密码](admin/screens/profile-password.png) · [登录会话](admin/screens/profile-session.png) · [登录记录](admin/screens/profile-log.png) |
| 外观 | [主题设置](admin/screens/theme-settings.png) |
| 班级职责 | [新建班级](admin/screens/classroom-create.png) · [指定或撤销班主任](admin/screens/classroom-head.png) |
| 班级管理 | [我的班级](admin/screens/classroom-list.png) · [学生花名册](admin/screens/classroom-roster.png) · [导入预检](admin/screens/classroom-roster-import.png) · [家长关联](admin/screens/classroom-guardians.png) · [协作老师](admin/screens/classroom-teachers.png) |
| 邀请与审批 | [邀请设置](admin/screens/classroom-invite.png) · [投屏](admin/screens/classroom-projection.png) · [家校申请](admin/screens/classroom-applications.png) · [同名核对](admin/screens/classroom-confirm.png) |
| 教学内容 | [学科与年级](admin/screens/subject-catalog.png) · [教材章节](admin/screens/subject-textbook.png) · [知识点](admin/screens/subject-point.png) |
| 题库 | [我的题库](admin/screens/question-bank.png) · [题目列表](admin/screens/question-item.png) · [导入与 AI 出题](admin/screens/question-import.png) · [审核中心](admin/screens/question-review.png) · [单题审核](admin/screens/question-review-item.png) · [出题规则](admin/screens/question-rule.png) |
| 作业 | [作业列表](admin/screens/homework-list.png) · [布置作业](admin/screens/homework-edit.png) · [发布前核对](admin/screens/homework-publish.png) · [作业详情](admin/screens/homework-detail.png) · [纸质收取](admin/screens/answer-paper.png) |
| 批改 | [原件与逐题评分](admin/screens/answer-grading.png) · [辅助批改](admin/screens/answer-suggestion.png) · [退回与订正](admin/screens/homework-correction.png) · [结果与改判](admin/screens/answer-result.png) · [成绩与讲评设置](admin/screens/answer-release.png) |
| 考试 | [试卷库](admin/screens/exam-paper.png) · [组卷](admin/screens/exam-compose.png) · [场次管理](admin/screens/exam-session.png) · [考务与补考](admin/screens/exam-candidates.png) · [成绩发布](admin/screens/exam-result.png) |
| 班主任学情 | [全科概况](admin/screens/report-class.png) · [单生学情](admin/screens/report-learner.png) · [跨科只读](admin/screens/report-readonly.png) · [综合周报](admin/screens/report-weekly.png) |
| 任课老师学情 | [仅教数学](admin/screens/report-subject.png) · [兼教科学](admin/screens/report-science.png) |
| 学校设备 | [在电脑上受限作答](admin/screens/exam-device.png) |

## 移动端

uni-app 和 Taro 参考同一套教育交互。家长端和老师端分别使用各自的页面、底部导航和扫码用途。

原型按微信小程序布局展示。顶部右侧的胶囊仅作占位，没有点击操作。二级页从左侧返回，答题倒计时固定在导航栏下方。[正式接入](../移动端功能清单.md#微信小程序导航与入口)由底座按设备读取状态栏和胶囊位置。

### 消息、我的、设置

| 入口 | 消息 | 我的与设置 | 扫码入口 |
| --- | --- | --- | --- |
| 家长 | [收件箱](mobile/parent.html#m/messages) · [作业详情通知](mobile/screens/parent-message.png) | [我的](mobile/parent.html#m/me) · [个人信息](mobile/parent.html#m/profile) · [设置](mobile/parent.html#m/settings) | [首次使用](mobile/parent.html?family=none#m/family)扫码加入家庭，有孩子后从「我的」扫码关联班级 |
| 老师 | [收件箱](mobile/teacher.html#m/messages) · [家校申请通知](mobile/screens/teacher-message.png) | [我的](mobile/teacher.html#m/me) · [个人信息](mobile/teacher.html#m/profile) · [设置](mobile/teacher.html#m/settings) | [班级](mobile/teacher.html#m/class)或「我的」扫码加入协作 |

| 老师的消息 | 老师的「我的」 | 设置 |
| --- | --- | --- |
| ![消息与分类](mobile/screens/teacher-messages.png) | ![老师的班级与账号](mobile/screens/teacher-me.png) | ![设置](mobile/screens/teacher-settings.png) |

- 打开「消息」，点一条未读通知，再从详情进入作业、家校申请或学情。角标与「我的」同步更新。归档后可在「已归档」恢复，阅读、归档或删除不改变业务待办。
- 家长切换孩子，老师切换班级和学科，列表和未读数随当前可见范围更新。消息直接跳转教育业务与限定范围的全部已读属于[正式接入设计](../Proto服务设计.md#底座账号与通知)。
- 在「我的」点资料卡进入个人信息。点「设置」体验多因素认证、密码设置、主题和语言选择。微信原生服务只展示入口说明。学生模式下不会出现以上入口。

### 家长端

**一个家长同时只能属于一个家庭。** 以下链接分别演示不同的初始数据。进入家庭后只能切换孩子。

| [首次使用](mobile/parent.html?family=none#m/family) | [已创建家庭](mobile/parent.html#m/family) | [已获批加入](mobile/parent.html?family=member#m/family) |
| --- | --- | --- |
| ![创建或扫码加入](mobile/screens/parent-family-first.png) | ![家庭创建人](mobile/screens/parent-family.png) | ![受邀家长](mobile/screens/parent-family-member.png) |

- 从「首次使用」选择「创建家庭」，填写名称并确认。添加孩子后可安排练习、邀请家人或扫码关联班级。
- 从「首次使用」选择「扫码加入家庭」，模拟扫码，核对邀请人和授权数量后提交。待审期间家庭页仅允许查看或撤回本人申请，系统消息和个人设置仍可用。创建人审批和获批后的效果使用独立样例，窗口之间不传递数据。
- 已有家庭时，误扫其他家庭码会收到提示。打开「家庭成员」，受邀家长可退出，创建人需核对名称后解散。关系结束后回到创建或加入页面。

[打开今日学习](mobile/parent.html)　默认样例中有两个孩子。底部导航为今日、作业、练习、消息和我的。「我的」包含家庭管理和孩子切换，「今日」和「我的」都能进入学习报告。暂无可见孩子时底部显示家庭、消息、我的。

| 今日学习 | 安排练习 | 学习报告 |
| --- | --- | --- |
| ![今日学习](mobile/screens/parent-today.png) | ![安排练习](mobile/screens/parent-plan.png) | ![学习报告](mobile/screens/parent-report.png) |

- 点「今日」的孩子姓名选择林小禾，体验未关联班级的家庭练习。在「练习」中选择「认识时间」，核对题量和周期后保存计划。
- 选择林知夏，进入「拍照代交」，添加示例照片并确认提交。扫码关联时，选择孩子并核对班内信息后提交申请。
- 「给孩子做题」打开受限任务，已开放的错题可查看单题 AI 讲解。交卷后需模拟成人验证才回到家长端。

| 业务 | 页面与关键状态 |
| --- | --- |
| 今日 | [今日学习](mobile/screens/parent-today.png) · [未关联班级](mobile/screens/parent-family-only.png) · [暗色主题](mobile/screens/parent-today-dark.png) |
| 消息 | [收件箱](mobile/screens/parent-messages.png) · [消息详情](mobile/screens/parent-message.png) · [归档与恢复](mobile/screens/parent-message-archived.png) |
| 我的与设置 | [我的](mobile/screens/parent-me.png) · [个人信息](mobile/screens/parent-profile.png) · [设置](mobile/screens/parent-settings.png) · [深色设置](mobile/screens/parent-settings-dark.png) · [重置密码](mobile/screens/parent-password.png) |
| 创建家庭 | [首次使用](mobile/screens/parent-family-first.png) · [填写名称](mobile/screens/parent-family-create.png) · [首次添加孩子](mobile/screens/parent-family-created.png) |
| 加入家庭 | [扫码加入](mobile/screens/parent-family-scan.png) · [核对邀请](mobile/screens/parent-family-preview.png) · [等待审批](mobile/screens/parent-family-pending.png) · [获批后](mobile/screens/parent-family-member.png) |
| 家庭关系 | [已有家庭时误扫家庭码](mobile/screens/parent-family-conflict.png) · [受邀家长退出](mobile/screens/parent-family-leave.png) · [创建人解散](mobile/screens/parent-family-dissolve.png) |
| 家庭 | [我的家庭](mobile/screens/parent-family.png) · [孩子档案](mobile/screens/parent-children.png) · [家庭成员](mobile/screens/parent-members.png) · [邀请家长](mobile/screens/parent-familyqr.png) · [家庭申请](mobile/screens/parent-familyapply.png) |
| 关联班级 | [扫一扫](mobile/screens/parent-scan.png) · [关联班级](mobile/screens/parent-apply.png) · [班级与申请](mobile/screens/parent-links.png) · [申请待审核](mobile/screens/parent-application.png) |
| 作业与考试 | [作业列表](mobile/screens/parent-homework.png) · [作业详情](mobile/screens/parent-detail.png) · [拍照代交](mobile/screens/parent-photo.png) · [订正与反馈](mobile/screens/parent-feedback.png) · [考试日历](mobile/screens/parent-exams.png) |
| 练习与报告 | [家庭练习](mobile/screens/parent-practice.png) · [安排练习](mobile/screens/parent-plan.png) · [纸笔练习](mobile/screens/parent-print.png) · [错题与复习](mobile/screens/parent-mistakes.png) · [学习报告](mobile/screens/parent-report.png) · [每周报告](mobile/screens/parent-week.png) |
| 家庭设备交接 | [当前任务](mobile/screens/parent-task.png) · [在线答题](mobile/screens/parent-quiz.png) · [即时反馈](mobile/screens/parent-practice-feedback.png) · [交卷核对](mobile/screens/parent-check.png) · [已开放讲评](mobile/screens/parent-explain.png) · [单题 AI 讲解](mobile/screens/parent-ai-explain.png) · [成人验证](mobile/screens/parent-lock.png) |

### 老师端

[打开老师端](mobile/teacher.html)　底部导航为工作台、班级、学情、消息和我的。从「工作台」或「我的」进入收取与批改。未加入班级时隐藏学情。

| 教学工作台 | 班级学情 | 批改建议 |
| --- | --- | --- |
| ![老师工作台](mobile/screens/teacher-desk.png) | ![班级学情](mobile/screens/teacher-analysis.png) | ![评语确认](mobile/screens/teacher-ai-suggest.png) |

- 「班级」中新建班级，进入花名册添加学生。未关联家长的学生仍可由老师登记纸质收取。回到示例班级可核对申请和演示批改。
- 「学情」里选择数学，查看高频错题和知识点掌握情况。综合视图中的跨科比较仅班主任可见。「作业批改」采纳建议只更新评语，老师需另外确认分数。
- 「学校设备」选择考生和任务，确认后交给学生。考试页没有即时正误、助手或资料入口。交卷或超时后，返回操作不能跳过成人验证。

| 业务 | 页面与关键状态 |
| --- | --- |
| 工作台 | [教学工作台](mobile/screens/teacher-desk.png) · [暗色主题](mobile/screens/teacher-desk-dark.png) |
| 消息 | [收件箱](mobile/screens/teacher-messages.png) · [消息详情](mobile/screens/teacher-message.png) · [归档与恢复](mobile/screens/teacher-message-archived.png) |
| 我的与设置 | [我的](mobile/screens/teacher-me.png) · [个人信息](mobile/screens/teacher-profile.png) · [设置](mobile/screens/teacher-settings.png) · [深色设置](mobile/screens/teacher-settings-dark.png) · [重置密码](mobile/screens/teacher-password.png) |
| 班级 | [我的班级](mobile/screens/teacher-class.png) · [新建班级](mobile/screens/teacher-new-class.png) · [花名册](mobile/screens/teacher-roster.png) · [添加学生](mobile/screens/teacher-new-student.png) |
| 邀请与审批 | [邀请与投屏](mobile/screens/teacher-invite.png) · [家校申请](mobile/screens/teacher-queue.png) · [同名核对](mobile/screens/teacher-confirm.png) · [扫码协作](mobile/screens/teacher-scan.png) · [协作申请](mobile/screens/teacher-apply.png) |
| 收取与批改 | [进度和名单](mobile/screens/teacher-collect.png) · [纸质登记](mobile/screens/teacher-paper.png) · [作业批改](mobile/screens/teacher-grade.png) · [批改建议](mobile/screens/teacher-ai-suggest.png) · [订正复核](mobile/screens/teacher-correct.png) · [成绩与讲评设置](mobile/screens/teacher-release.png) |
| 班主任设置 | [指定班主任](mobile/screens/teacher-class-head.png) · [暂未指定](mobile/screens/teacher-class-vacant.png) |
| 班主任学情 | [全科概况](mobile/screens/teacher-analysis.png) · [单生学情](mobile/screens/teacher-individual.png) · [跨科只读](mobile/screens/teacher-analysis-readonly.png) · [综合周报](mobile/screens/teacher-analysis-weekly.png) |
| 任课老师学情 | [仅教数学](mobile/screens/teacher-analysis-subject.png) · [兼教科学](mobile/screens/teacher-analysis-science.png) |
| 学校设备交接 | [选择考生](mobile/screens/teacher-school.png) · [限定任务](mobile/screens/teacher-task.png) · [限时考试](mobile/screens/teacher-exam.png) · [成人验证](mobile/screens/teacher-lock.png) |

## 样式依据

原型沿用 kratos-admin 的组件与入口，当前项目依赖 `0.1.50`，保留 `manager` 单模块的业务划分。下表路径相对各端宿主的 `node_modules/@liujitcn/`。

| 参考位置 | 应用到原型 |
| --- | --- |
| `kratos-admin-core/dist/package/src/layouts/LayoutVertical/`、`styles/element.scss`、`config/index.ts` | 240 像素白色侧栏、55 像素顶栏、下划线页签、浅灰工作区、6 像素圆角、主色 `#009688`。标识和头像沿用该包 `assets/images/` |
| `kratos-admin-system/dist/package/src/views/base/dashboard/index.vue` 和 `views/base/post/index.vue` | 工作台指标与图表、独立搜索区、表头操作栏、表格、分页、编辑和确认弹窗 |
| `kratos-admin-core/dist/package/src/layouts/components/Header/ToolBarRight.vue`、`Header/components/Avatar.vue` 和 `ThemeDrawer/index.vue` | 顶栏操作顺序、头像下拉和主题抽屉 |
| `kratos-admin-system/dist/package/src/components/notification/Notification.vue`、`views/message/inbox/index.vue`、`views/profile/index.vue` | 铃铛浮层、ProTable 收件箱、详情抽屉和个人中心五个页签 |
| `kratos-uni-app-core/src/components/KratosNavBar.uvue`、`kratos-taro-app-core/src/components/KratosNavBar.tsx` 与同名 SCSS、两端 `src/utils/index.ts` 的 `getMpCapsuleRightGap` | 小程序状态栏、标题居中、左侧返回与原生胶囊避让。HTML 仅模拟胶囊外观与占位 |
| `kratos-uni-app-core/src/styles/theme.scss`、`src/styles/components.scss` | 浅色背景、卡片和操作区，亮色主色 `#039e8c`，暗色主色 `#28f0d4` |
| `kratos-uni-app-system` 与 `kratos-taro-app-system` 的 `src/module.ts`、`src/components/KratosMyPage` 和 `src/views/pagesMember/` | 资料卡与业务扩展、个人资料、密码、消息列表、详情和归档操作 |
| `kratos-uni-app-core/src/components/KratosSettingsPage.uvue`、`kratos-taro-app-system/src/views/pagesMember/settings/settings.tsx` | 安全、外观、微信服务和退出登录。小程序示例把设置与全部已读移到内容区 |

## 演示范围

原型只使用本地 HTML、CSS、JavaScript 和图片。各入口的数据互相独立，刷新恢复初始样例。学生模式中刷新会清空当前作答并要求成人验证。AI 助手和知识库沿用 kratos-admin 已有功能，仅在文档中说明。综合周报、出题、批改和已开放题目的讲解使用本地示例。新建班级可操作名单、邀请和班主任设置，已有作业和报告使用三个预设班级演示。资料编辑、消息状态、锁屏、账号验证及会话管理只在当前窗口模拟。语言切换仅预览移动端会员导航与设置、管理端顶栏。没有真实的跨端同步、模型调用、权限校验、文件上传或消息推送。二维码不含真实邀请凭据，扫码与成人验证均为模拟。数据隔离和授权以[正式接入设计](../AI助手与知识库设计.md)为准。

## 更新图册

修改原型后可在仓库根目录执行以下命令。截图需要本机 Chrome 和 Node.js，依赖装在临时目录。脚本从本地 HTML 逐页截图，电脑端宽 1440 像素，移动端宽 390 像素，长页面按内容延长。

```sh
capture_dir="$(mktemp -d)"
npm install --prefix "$capture_dir" --no-save playwright-core@1.65.1
NODE_PATH="$capture_dir/node_modules" node docs/原型图/capture.cjs
```

仅更新移动端时，可在上述截图命令末尾追加 `parent teacher`。脚本检查标题与胶囊间距、学生模式隔离、消息已读与归档、详情抽屉、深色设置和班级学情权限。
