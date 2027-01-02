# Kratos Edu 设计文档

学生可以全程没有手机和账号。老师按班级花名册组织教学，家长按孩子档案安排学习。需要家校协作时，家长扫描老师出示的动态二维码，老师核对班内学生后授予该家长访问权。任一方都能独立使用。

老师在[不同班级](原型图/README.md#按班级查看老师职责)可以同时担任创建人、班主任和任课老师。换班后自动更新职责。班主任可查看本班全科学情，布置作业、考试和批改按任教学科独立授权。

同一租户内，一位家长同时只能属于一个家庭。[首次使用](原型图/mobile/parent.html?family=none#m/family)时选择创建家庭或扫码加入。已有家庭后可以切换获授权的孩子，分别关联班级。

管理端、uni-app 教师端和 Taro 家长端各自在本端工程内装配 `manager` 模块，并调用后端的教育业务接口。下表按 11 个业务领域划分职责。[后端契约](../backend/api/proto/manager)按访问端和主表组织，关联、快照及事务表由所属业务维护。

## 从哪里读

| 需要确认的问题 | 文档 | 主要内容 |
| --- | --- | --- |
| 三种学习场景如何独立运行、如何协同 | [产品与业务设计](产品与业务设计.md) | 二维码、家庭、花名册、纸笔作业、共用设备与端到端验收 |
| 管理端如何操作 | [管理端原型](原型图/admin/index.html) · [管理端图册](原型图/README.md#管理端) | 教学工作台、题库审核、班级和考试管理 |
| 三端页面如何统一使用组件 | [UI 设计规范](design-language.md) | 管理端列表、教师与家长的移动端导航、表单和提交反馈 |
| 家长和老师在手机上如何操作 | [家长端原型](原型图/mobile/parent.html) · [老师端原型](原型图/mobile/teacher.html) · [移动端图册](原型图/README.md#移动端) | 两个独立入口，身份固定。学生由成人交接设备进入受限任务 |
| 消息、我的、设置如何复用底座 | [家长我的](原型图/mobile/parent.html#m/me) · [老师我的](原型图/mobile/teacher.html#m/me) · [管理端个人中心](原型图/admin/index.html#profile) · [通知与账号契约](Proto服务设计.md#底座账号与通知) | 资料和设置沿用底座，教育业务限定消息和跳转的可见范围 |
| 如何使用已有的 AI 助手和知识库 | [AI 助手与知识库设计](AI助手与知识库设计.md) | 三端快捷提问、问数来源和统计口径、模型配置、资料范围与授权边界 |
| 哪个模块负责写入、何时通知家长 | [业务模块划分](业务模块划分.md) | 11 个业务领域，授权边界、事务、失败恢复和统计口径 |
| 每条数据存在哪里、如何避免重复 | [表结构设计](表结构设计.md) | 47 张业务表与 2 张共用事务表，列顺序、类型、空值、唯一键、索引、枚举字段注释和关系图 |
| 枚举值和编号在哪里查 | [通用枚举](proto/manager/common/v1/enum.proto) · [各领域枚举索引](Proto服务设计.md#枚举与字段注释) | 53 个表字段可直接跳到 Proto 定义。42 个枚举中，41 个用于表字段，另有纸质收取命令的 `PaperReceipt` |
| 前端调用哪个操作、提交什么 | [Proto 服务设计](Proto服务设计.md) | 51 个服务、126 个业务 RPC、HTTP 映射、关键消息和失败处理 |
| 老师在电脑上如何完成教学 | [管理端功能清单](管理端功能清单.md) | 工作台、班级、教学内容、题库、作业、阅卷、考试和学情 |
| 家长、老师、孩子在手机或共用设备上能做什么 | [移动端功能清单](移动端功能清单.md) | 家长端、老师移动工作台、学生模式、相机扫码、弱网和设备交接 |

## 业务领域一览

表数仅统计本项目设计。admin 和 app 两列按 Proto 服务数统计，RPC 按方法数统计。老师移动工作台复用教学接口，跨端使用同一方法只计一次。底座登录、文件、权限、站内信、定时任务和模型服务不重复计入。

| 领域 | 业务表 | admin | app | RPC | 从页面追到数据的例子 |
| --- | ---: | ---: | ---: | ---: | --- |
| `student` | 3 | 0 | 3 | 9 | 进入学生模式 → `OpenStudyMode` → `student_mode_session` |
| `family` | 5 | 0 | 5 | 15 | 邀请第二位家长 → `ApplyFamily` → `family_application` |
| `classroom` | 8 | 7 | 4 | 26 | 老师核对孩子 → `ReviewClassroomApplications` → `classroom_student_link`、`classroom_guardian` |
| `subject` | 6 | 5 | 1 | 7 | 维护知识点 → `SaveKnowledgePoint` → `subject_knowledge_point` |
| `question` | 5 | 4 | 1 | 12 | 审核题目 → `ReviewQuestionVersion` → `question_version` |
| `practice` | 3 | 0 | 2 | 6 | 安排再练 → `CreatePracticePlan` → `practice_plan`、`practice_session` |
| `homework` | 3 | 2 | 1 | 13 | 发布作业 → `PublishHomework` → `homework_recipient` |
| `exam` | 4 | 3 | 1 | 13 | 补考授权 → `GrantMakeup` → `exam_candidate` |
| `answer` | 4 | 2 | 3 | 12 | 老师改判 → `RegradeAttempt` → `answer_grading` |
| `review` | 3 | 0 | 2 | 4 | 到期复习 → `ListDueReviews` → `review_plan` |
| `report` | 3 | 2 | 3 | 9 | 家长周报 → `GetWeeklyReport` → `report_weekly` |
| 合计 | 47 | 25 | 26 | 126 | 另有 `task_request` 与 `task_event` 保障重试和事务通知 |

## 用一份作业走查设计

| 谁在操作 | 页面动作与契约 | 需要核对的结果 |
| --- | --- | --- |
| 老师 | 导入花名册 `ImportRoster`，发布 `PublishHomework` | 未关联家长的学生也有一份接收记录，进入线下通知名单 |
| 家长、老师 | `ApplyClassroom` 申请，`ReviewClassroomApplications` 核对 | 权限关联到现有学生，重复扫码不会补建学生或作业 |
| 学生、家长或老师 | 纸笔完成后由家长 `SubmitHomeworkPhotos` 或老师 `RecordPaperBatch` 收取，也可用 `SubmitAttempt` 在线提交 | 同一轮保留一份有效答卷，记录是谁操作、谁学习。只有总分时不推断逐题对错 |
| 老师 | `GradeAttempt` 评分，`ReleaseHomework` 控制公开范围，`ReturnHomework` 指定订正 | 公布成绩、开放答案、允许家长查阅分别控制，未开放内容不能进入讲解或推送 |
| 家长、学生、老师 | 新轮次提交，`CheckCorrection` 复核，`CreatePracticePlan` 安排新题 | 原始成绩不变，报告区分首次表现、订正情况和新题表现 |
| 家长或老师 | `UnlinkClassroom` 或 `RevokeClassroomGuardian` 解除关系 | 即时收回该授权下的可见内容，保留学习事实和其他家长的权限 |

## 文档边界

业务规则以产品设计和模块边界为依据。表结构负责存储约束，Proto 负责传输和操作权限，两端清单负责交互与验收。新增功能时沿着页面、方法、业务写入方、表和验收场景逐项核对。表名采用领域前缀。没有学校、机构或学生登录的前置条件。
