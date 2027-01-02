# Proto 服务设计

[文档导航](README.md) · [表结构](表结构设计.md) · [管理端功能](管理端功能清单.md) · [移动端功能](移动端功能清单.md)

## 契约约定

业务服务按主表和访问端划分，管理端 25 个、应用端 26 个。每个服务标题给出完整包名和服务名，表中列出 RPC、HTTP 映射、关键输入与返回内容。消息示例与 `docs/proto` 下的枚举一起编译。实际请求和响应以 [业务 Proto](../backend/api/proto/manager) 为准。

| 约定 | 设计 |
| --- | --- |
| 契约位置 | `backend/api/proto/manager/<admin或app>/v1/<service>.proto`。服务名去掉 Service 后转 snake_case 得文件名，包名与目录一致。枚举定义和导入路径见下节 |
| 主表命名 | `classroom_info` 对应 `classroom_info.proto` 和 `ClassroomInfoService`，`subject_info` 对应 `subject_info.proto` 和 `SubjectInfoService`。两者都在管理端包 `manager.admin.v1` 中，主表资源路径为 `/classroom/info` 和 `/subject/info` |
| 请求路径 | 下表中的路径按包名加上 `/api/v1/admin` 或 `/api/v1/app` 前缀。授权操作名为 `/<完整服务名>/<RPC>`，如 `/manager.admin.v1.ClassroomInfoService/PageClassroomInfo` 对应 `GET /api/v1/admin/classroom/info` |
| 消息与编号 | 默认 `<Rpc>Request` 和 `<Rpc>Response`。无返回使用 `google.protobuf.Empty`。表映射按表列顺序连续编号，业务请求按语义顺序连续编号，已发布字段不复用，删除后保留编号和名称。消息、字段、服务和方法补齐中文注释与 OpenAPI 说明 |
| HTTP 绑定 | GET 路径外字段走查询串，POST、PUT 使用 `body: "*"` 并绑定路径参数。表中 `{id}` 表示请求字段 `id`，修改命令同时校验归属。写请求不得提交租户、操作者、批改人和授权结论 |
| 类型 | ID 用 int64，在前端按十进制字符串保留精度。数量、分值、版本用 int32，分值为百分之一分。时间用 RFC3339 字符串，业务日期用 YYYY-MM-DD。枚举 0 为未指定，禁用未知枚举值。可选分数用 optional 区分零分与无评分 |
| 分页 | Page 方法含 `page_num = 101`、`page_size = 102`，从 1 开始，默认每页 20，上限 100。返回 `items` 与 `total`，先做数据授权再计数与分页，同排序值以 ID 稳定排序 |
| 互斥字段 | HTTP JSON 直接使用 `oneof` 选中的分支名。例如 `task` 中传 `{"practice_session_id":"123"}`。同时指定多个分支时拒绝请求 |
| 校验 | 用 buf.validate 约束必填、正数、长度、集合上限和 oneof。跨记录的学科、有效期、身份、任务窗口与可见范围由 Case 校验 |
| 重试 | 对提交申请、审批、发布、交卷、改判等有副作用的命令传 `request_id`，同一成人、操作和请求号仅执行一次。记录结果引用，重试重新校验可见性。请求内容不同时报冲突。普通编辑传 `revision`，申请传 `application_version` |
| 返回 | 写入返回资源 ID、新状态和当前版本。批处理返回每项的原输入标识、结果、错误原因和当前版本。批量审批可部分成功。导入先校验，确认时只按已校验的同一批内容提交 |
| 权限 | admin 为老师工作台，app 为家长、受邀成人扫码及受限学习操作。移动老师复用明确授权的 admin 操作，客户端仅引入选定契约。登录身份与资源归属都在服务端检查 |

底座复用 `base.v1.LoginService`、`base.v1.NotificationService` 和 `base.v1.FileService`。上传使用私有模式，底座 `FileInfo` 返回 url、name、extname。业务收到 `file_urls` 后由服务端核对本租户、本次操作者、文件用途与类型，解析为底座文件 ID。只接受受管存储的已上传文件，不抓取任意地址。查看作业附件和打印件时重新校验业务权限，不能把已登录等同于可看任意学生的文件。

AI 会话、知识库选项和检索引用沿用底座 `base.v1`、`rag.admin.v1` 契约。接口路径、选库字段和教育授权见 [AI 助手与知识库设计](AI助手与知识库设计.md#现有实现与接口)。题目审核、正式评分、练习安排与已开放讲解继续使用各自的业务 RPC。

## 底座账号与通知

[管理端顶栏](管理端功能清单.md#顶栏与个人中心)与[家长、老师会员页](移动端功能清单.md#消息我的与设置)沿用底座服务。`manager` 不重复定义用户资料、密码、站内信表或同名 RPC。以下底座方法不计入教育业务的 126 个 RPC。

| 能力 | 当前底座 0.1.50 契约 | 业务约束 |
| --- | --- | --- |
| 本人资料 | `system/app/v1/auth.proto`、`system/admin/v1/auth.proto` 中的 `GetUserProfile`、`UpdateUserProfile` | 读取和修改当前成人资料。昵称不作为家庭成员、花名册或老师授权的标识 |
| 安全设置 | `GetMfaStatus`、`GetCurrentPasswordPolicy`、`SetWechatMiniPassword`、`UpdateUserPassword` | 按平台和账号绑定情况走底座验证流程。学生模式不得调用 |
| 收件箱 | `base.v1.NotificationService` 的 `ListNotificationCategories`、`PageNotification`、`GetNotificationSummary`、`GetNotification` | 按有效授权返回列表、数量与详情。投递摘要避免写入成绩、答案、附件和邀请凭据 |
| 阅读状态 | `MarkNotificationRead`、`MarkNotificationUnread`、`MarkAllNotificationRead` | 标记使用投递 ID。管理端支持标为未读。阅读状态独立于申请、收取与评分结果 |
| 消息管理 | `ArchiveNotification`、`RestoreNotification`、`DeleteNotification` | 服从 `allow_archive`、`allow_delete`。恢复前重新核验可见性，删除仅影响本人收件箱 |

**教育范围需要接入时补齐。** 当前 `PageNotificationRequest` 支持视图、分类、优先级和分页，`GetNotificationSummaryRequest` 为空，`MarkAllNotificationReadRequest` 仅带 `before_delivery_id`。三者没有孩子、班级或学科字段。原型中按当前范围展示和全部已读是目标行为，不能直接把账号总数当作某个孩子或班级的未读数。

1. 服务端按登录账号、入口、有效关系和资源授权筛选投递，再统计和分页。系统提醒归账号，家庭审批归创建人，作业与周报归授权孩子或班级学科。切换对象、撤权和学生交接时清理旧详情与摘要。
2. 「全部已读」覆盖当前授权范围内、操作开始前已投递的未归档消息，不受当前分类筛选影响。若只处理部分范围，按核验过的投递 ID 分批调用 `MarkNotificationRead`。仅当操作范围覆盖整个账号收件箱时，才将摘要的 `latest_delivery_id` 作为 `before_delivery_id` 调用 `MarkAllNotificationRead`。新到消息保持未读。
3. `action_target` 和 `action_params` 只用于定位业务对象。管理端 `utils/notification-action.ts` 与两端 `pagesMember/message/detail` 目前未提供教育动作映射。接入时限定本端可用的作业、复核、申请、报告等目标，按业务 ID 重查授权，禁止直接打开任意地址。目标过期、角色不符或资源失权时提示不可用，不切换身份。

## 枚举与字段注释

以 `docs/proto` 为导入根目录。教育枚举共用 `manager.common.v1` 包，位于 `manager/common/v1/`。通用枚举放在 `enum.proto`，各领域的枚举放在 `<领域>_enum.proto`。管理端、移动端、筛选条件与表映射共用同一类型。[表结构设计](表结构设计.md)按列给出注释和定义链接。

| 定义文件 | 使用范围 |
| --- | --- |
| [跨领域通用](proto/manager/common/v1/enum.proto) | 档案状态、成员状态、申请状态、学习者类型、个人任务类型、成绩开放范围 |
| [学生](proto/manager/common/v1/student_enum.proto) · [家庭](proto/manager/common/v1/family_enum.proto) · [班级](proto/manager/common/v1/classroom_enum.proto) | 学生模式范围和结束原因、两类成员角色、花名册状态、邀请用途 |
| [题库](proto/manager/common/v1/question_enum.proto) · [练习](proto/manager/common/v1/practice_enum.proto) | 题库可见性和状态、题目来源、题型、难度、版本审核、练习来源与周期、计划和练习状态 |
| [作业](proto/manager/common/v1/homework_enum.proto) · [考试](proto/manager/common/v1/exam_enum.proto) | 作业和接收状态、试卷、考试方式、场次与考生状态 |
| [答题](proto/manager/common/v1/answer_enum.proto) · [复习](proto/manager/common/v1/review_enum.proto) · [学情](proto/manager/common/v1/report_enum.proto) | 答卷用途、渠道和状态、纸质收取、逐题判定、评分、错因与复习、班级统计对象 |
| [事务记录](proto/manager/common/v1/task_enum.proto) | 请求结果和事件目标的对象类型、事件类型与处理状态 |

- 枚举字段使用完整类型名，列注释、字段注释和 OpenAPI 描述使用相同的短名。例如 `classroom_info.status` 在表映射中排第 6，声明为 `.manager.common.v1.Status status = 6;`，注释为 `状态：枚举【Status】`，OpenAPI 属性为 `(gnostic.openapi.v3.property) = {description: "状态：枚举【Status】"}`。
- 每个枚举的 0 值保留给 `UNSPECIFIED`。写入单值时校验 `defined_only: true` 并排除 0。可选字段未传时保留缺省语义，筛选项未传表示不限。枚举编号固定，删除时保留名称和编号。
- `ReleaseHomework` 和 `ReleaseExam` 的 `release_flags` 均为 `repeated .manager.common.v1.ReleaseFlag`，逐项校验并拒绝重复项与 0。组合值只在存储层使用。练习选题条件和题单快照中的题型、难度沿用 `QuestionKind` 和 `QuestionDifficulty`。
- 在 `docs/proto` 目录执行 `buf lint .` 和 `buf build . -o /dev/null` 可检查全部枚举文件。

## 家庭、档案与学生模式

### `manager.app.v1.FamilyGroupService`

[契约](../backend/api/proto/manager/app/v1/family_group.proto) · 主表 `family_group`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetCurrentFamily` | `GET /family` | 由登录账号确定当前家庭或本人待审申请，无需传家庭 ID |
| `CreateFamily` | `POST /family` | 名称、时区、request_id，仅无家庭且无待审申请时可创建，同一事务返回家庭和创建人成员 ID |
| `GetFamily` | `GET /family/{id}` | 仅查询本人当前有效家庭与获准范围。创建人可看成员和待审批数 |
| `UpdateFamily` | `PUT /family/{id}` | 修改名称、时区和版本 |
| `DissolveFamily` | `POST /family/{id}/dissolve` | 创建人核对名称、版本后归档，关闭邀请与待审申请，结束所有成员关系和授权 |

`GetCurrentFamilyResponse` 的 `oneof result` 只返回以下两种摘要之一。未设置 `result` 表示无家庭且无待审申请，客户端展示创建或扫码加入。三种情况均返回 HTTP 200。独立字段 `is_teacher = 3` 用于显示教师入口，后端仍会核验每个操作的角色、班级和任教学科。

- `family = 1` 包含唯一有效家庭、本人角色 `FamilyMemberRole` 和获授权的孩子摘要。即使孩子列表为空，仍属于该家庭。
- `pending_application = 2` 包含申请 ID、版本、家庭名称、创建人昵称、授权数量及到期时间。仅返回本人尚未过期的待审申请，不下发孩子资料。

### `manager.app.v1.FamilyGuardianService`

[契约](../backend/api/proto/manager/app/v1/family_guardian.proto) · 主表 `family_guardian`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SetGuardianChildren` | `PUT /family/{id}/guardian` | member_id、student_ids，创建人调整授权，移除孩子时撤销依赖的班级访问 |

### `manager.app.v1.FamilyMemberService`

[契约](../backend/api/proto/manager/app/v1/family_member.proto) · 主表 `family_member`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `RemoveFamilyMember` | `POST /family/{id}/remove` | 创建人移除受邀家长，释放该家长的成员资格并返回撤销数量 |
| `LeaveFamily` | `POST /family/{id}/leave` | 仅受邀家长可退出本人当前家庭，退出后可重新选择 |

### `manager.app.v1.FamilyInviteService`

[契约](../backend/api/proto/manager/app/v1/family_invite.proto) · 主表 `family_invite`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetFamilyInviteQr` | `POST /family/{id}/qr` | student_ids、refresh，签发或复用单人二维码，返回 token、expires_at、valid_seconds |
| `StopFamilyInvite` | `POST /family/{id}/qr/stop` | invite_id、version_no，停止当前邀请，不撤销已提交申请 |
| `PreviewFamilyInvite` | `POST /family/invite/preview` | token，已有家庭或待审申请时拒绝。仅返回名称、创建人昵称、邀请用途及授权数量，不核销 |

### `manager.app.v1.FamilyApplicationService`

[契约](../backend/api/proto/manager/app/v1/family_application.proto) · 主表 `family_application`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ApplyFamily` | `POST /family/invite/apply` | token、request_id，复核无家庭且无待审申请，申请与单人码核销同时提交，返回申请 ID、版本和到期时间 |
| `PageFamilyApplications` | `GET /family/applications` | 自己的申请或本人创建家庭的待审记录，按状态筛选 |
| `ReviewFamilyApplication` | `POST /family/applications/{id}/review` | 仅创建人审批。传 application_version、approve、reason，批准前复核申请人仍无家庭且该申请仍有效，同事务结束待审、生成成员和孩子授权 |
| `WithdrawFamilyApplication` | `POST /family/applications/{id}/withdraw` | application_version，仅申请人撤回待审申请 |

### `manager.app.v1.StudentProfileService`

[契约](../backend/api/proto/manager/app/v1/student_profile.proto) · 主表 `student_profile`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ListChildren` | `GET /student` | family_id，列出有权管理的孩子、年级和已关联班级摘要 |
| `CreateChild` | `POST /student` | family_id、display_name、grade_id，创建人建档并绑定，无账号字段 |
| `GetChild` | `GET /student/{id}` | 返回档案、各科偏好和本人关联状态 |
| `UpdateChild` | `PUT /student/{id}` | 修改称呼和年级，不改花名册 |
| `ArchiveChild` | `POST /student/{id}/archive` | 创建人确认后终止当前授权，保留历史记录 |

### `manager.app.v1.StudentPreferenceService`

[契约](../backend/api/proto/manager/app/v1/student_preference.proto) · 主表 `student_preference`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SetStudyPreference` | `PUT /student/{id}/preference` | subject_id、textbook_id、daily_goal、reminder_time |

### `manager.app.v1.StudentModeSessionService`

[契约](../backend/api/proto/manager/app/v1/student_mode_session.proto) · 主表 `student_mode_session`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `OpenStudyMode` | `POST /student/mode/open` | 家长选 student_id，或老师选 roster_id 与 task_ref。验证成人及任务资格，返回受限范围和到期时间 |
| `GetStudyMode` | `GET /student/mode` | 当前设备实际模式、获准操作和剩余时间，不含成人消息 |
| `EndStudyMode` | `POST /student/mode/end` | 结束当前模式并清理设备，恢复成人页面须通过底座重新验证 |

## 班级和家校协作

### `manager.admin.v1.ClassroomInfoService`

[契约](../backend/api/proto/manager/admin/v1/classroom_info.proto) · 主表 `classroom_info`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageClassroomInfo` | `GET /classroom/info` | 按校区、年级、任教学科和状态查询本人班级。传入 `include_campuses` 可同时获取本校校区选项 |
| `CreateClassroomInfo` | `POST /classroom/info` | 可通过 `project_id` 指定本校启用校区，只有一个启用校区时可省略。建班后可将本人新成员 ID 写入 `head_teacher_id` |
| `GetClassroomInfo` | `GET /classroom/info/{id}` | 班级详情含 `tenant_id` 和 `project_id`，`project_id=0` 表示历史归属待补录 |
| `UpdateClassroomInfo` | `PUT /classroom/info/{id}` | 创建人按 `revision` 更新班名、年级、校区或班主任。省略 `project_id` 沿用原归属。`head_teacher_id` 未传则沿用，为零则撤销，正数须为本班有效成员 ID |
| `DissolveClassroomInfo` | `POST /classroom/info/{id}/dissolve` | 核对班名和版本，归档本班、终止推送和授权 |

### `manager.admin.v1.ClassroomTeacherSubjectService`

[契约](../backend/api/proto/manager/admin/v1/classroom_teacher_subject.proto) · 主表 `classroom_teacher_subject`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SetTeacherSubjects` | `PUT /classroom/info/{id}/subjects` | 创建人按 member_id、subject_ids 修改有效任教授权，班主任职责保持不变 |

### `manager.admin.v1.ClassroomMemberService`

[契约](../backend/api/proto/manager/admin/v1/classroom_member.proto) · 主表 `classroom_member`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `RemoveTeacher` | `POST /classroom/info/{id}/remove` | 移除协作老师，停止其相关访问和学校设备模式 |
| `LeaveClassroomInfo` | `POST /classroom/info/{id}/leave` | 协作老师主动退出，若本人是班主任则同步清空该职责，保留历史教学记录 |

学生名单由班级创建人或班主任维护。任课老师可以读取本班名单与线下通知标记。家长邀请、审批及解绑由创建人或班主任处理，协作老师邀请、审批及任教授权只允许创建人操作。服务端按当前班级和用途过滤消息、申请列表并复核写入权限。

### `manager.admin.v1.ClassroomStudentService`

[契约](../backend/api/proto/manager/admin/v1/classroom_student.proto) · 主表 `classroom_student`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageRoster` | `GET /classroom/{id}/roster` | 按班内编号、姓名、在读和关联状态筛选，返回名单与线下通知标记 |
| `AddRosterStudent` | `POST /classroom/{id}/roster` | roster_no、display_name，返回 roster_id，不创建账号 |
| `UpdateRosterStudent` | `PUT /classroom/roster/{id}` | 修改姓名和编号，班内编号重复报冲突 |
| `CheckRosterImport` | `POST /classroom/{id}/roster/check` | 文件引用，返回列错误、重复编号、同名提示、校验摘要 |
| `ImportRoster` | `POST /classroom/{id}/roster/import` | 文件引用、校验摘要，确认无误才按名单创建，返回新增数 |
| `TransferOut` | `POST /classroom/roster/{id}/transfer` | 归档原班在读行，撤销家校授权、待交或订正资格和未交的考试资格，作废在答的作业与考试答卷。保留已交记录，新班独立建档 |

### `manager.admin.v1.ClassroomInviteService`

[契约](../backend/api/proto/manager/admin/v1/classroom_invite.proto) · 主表 `classroom_invite`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetClassroomInviteQr` | `POST /classroom/{id}/qr` | purpose、subject_ids、refresh。邀家长多人共用，邀老师单人使用 |
| `StopClassroomInvite` | `POST /classroom/{id}/qr/stop` | 按用途、邀请 ID 与版本停用 |

### `manager.admin.v1.ClassroomApplicationService`

[契约](../backend/api/proto/manager/admin/v1/classroom_application.proto) · 主表 `classroom_application`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageClassroomApplications` | `GET /classroom/{id}/applications` | 按用途和状态列出申请、填报姓名、班内编号、版本与到期时间 |
| `ReviewClassroomApplications` | `POST /classroom/{id}/applications/review` | 逐项核对，批准关联孩子时必须给 roster_id。每项独立返回，旧版本不得覆盖新申请 |

### `manager.admin.v1.ClassroomGuardianService`

[契约](../backend/api/proto/manager/admin/v1/classroom_guardian.proto) · 主表 `classroom_guardian`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ListClassroomGuardians` | `GET /classroom/roster/{id}/guardians` | 创建人或班主任查询该生已批准家长和授权状态，不展开家庭其他孩子 |
| `RevokeClassroomGuardian` | `POST /classroom/guardians/{id}/revoke` | 指定家校授权 ID 与原因。停止指定家长的查询和推送，不改变成绩 |

### `manager.app.v1.ClassroomInviteService`

[契约](../backend/api/proto/manager/app/v1/classroom_invite.proto) · 主表 `classroom_invite`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PreviewClassroomInvite` | `POST /classroom/invite/preview` | token，返回班级、邀请人、受邀身份和权限摘要，不返回花名册 |

### `manager.app.v1.ClassroomApplicationService`

[契约](../backend/api/proto/manager/app/v1/classroom_application.proto) · 主表 `classroom_application`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ApplyClassroom` | `POST /classroom/invite/apply` | 家长选孩子并填班内姓名，受邀老师只确认授权。返回待审版本和到期时间 |
| `PageMyClassroomApplications` | `GET /classroom/applications` | 本人申请及处理结果，含孩子、班级和审批状态 |
| `WithdrawClassroomApplication` | `POST /classroom/applications/{id}/withdraw` | application_version，撤回自己的待审记录 |

### `manager.app.v1.ClassroomStudentLinkService`

[契约](../backend/api/proto/manager/app/v1/classroom_student_link.proto) · 主表 `classroom_student_link`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ListChildClassrooms` | `GET /classroom/links` | student_id，返回本人对该孩子的有效家校关联及班级摘要 |

### `manager.app.v1.ClassroomGuardianService`

[契约](../backend/api/proto/manager/app/v1/classroom_guardian.proto) · 主表 `classroom_guardian`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `UnlinkClassroom` | `POST /classroom/links/{id}/unlink` | 取消本人这一条关联，不影响其他家长或班内学生 |

## 学科、题库与家庭练习

### `manager.admin.v1.SubjectInfoService`

[契约](../backend/api/proto/manager/admin/v1/subject_info.proto) · 主表 `subject_info`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetTeachingCatalog` | `GET /subject/catalog` | 按年级、学科、教材返回目录树、知识点和启用状态 |
| `SaveSubjectInfo` | `PUT /subject/info` | 学科编码、名称、排序及启用状态 |

### `manager.admin.v1.SubjectGradeService`

[契约](../backend/api/proto/manager/admin/v1/subject_grade.proto) · 主表 `subject_grade`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SaveGrade` | `PUT /subject/grade` | 学段、年级编码、名称、排序及启用状态 |

### `manager.admin.v1.SubjectTextbookService`

[契约](../backend/api/proto/manager/admin/v1/subject_textbook.proto) · 主表 `subject_textbook`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SaveTextbook` | `PUT /subject/textbook` | 学科、年级、教材、版本、册次和启用状态 |

### `manager.admin.v1.SubjectChapterService`

[契约](../backend/api/proto/manager/admin/v1/subject_chapter.proto) · 主表 `subject_chapter`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SaveChapter` | `PUT /subject/chapter` | 教材、父章节、名称、顺序、知识点列表，检查树环与跨科引用 |

### `manager.admin.v1.SubjectKnowledgePointService`

[契约](../backend/api/proto/manager/admin/v1/subject_knowledge_point.proto) · 主表 `subject_knowledge_point`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SaveKnowledgePoint` | `PUT /subject/point` | 学科、知识点编码、父节点、名称与排序。停用后保留历史 |

目录维护限获授该项权限的老师。Save 类资源以带类型的表单写入，省略 ID 表示创建，提供 ID 表示修改，返回 ID 和当前数据。字段版本控制见对应表。

### `manager.app.v1.SubjectInfoService`

[契约](../backend/api/proto/manager/app/v1/subject_info.proto) · 主表 `subject_info`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetStudyCatalog` | `GET /subject/catalog` | 选年级、学科、教材，返回已启用条目和可选知识点，建档前可读取年级选项 |

### `manager.admin.v1.QuestionBankService`

[契约](../backend/api/proto/manager/admin/v1/question_bank.proto) · 主表 `question_bank`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageQuestionBanks` | `GET /question/banks` | 学科、共享范围、状态，返回可用题库与写权限 |
| `SaveQuestionBank` | `PUT /question/bank` | 名称、学科、可见性、启用状态，共享发布另验权限 |

### `manager.admin.v1.QuestionItemService`

[契约](../backend/api/proto/manager/admin/v1/question_item.proto) · 主表 `question_item`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageQuestions` | `GET /question` | 先选取每题最新可见版本，组卷时使用当前审核版。按题库、知识点、年级、难度、题型、状态和关键字筛选后分页 |
| `GetQuestion` | `GET /question/{id}` | 可指定版本，返回授权题目内容、评分要点、审核信息和引用情况 |
| `SaveQuestionDraft` | `POST /question/draft` | 题面、材料、选项、答案、解析、知识点，保存新版本草稿 |
| `ImportQuestions` | `POST /question/import` | 文件、题库、是否仅校验和校验摘要，返回行错误或导入的草稿列表 |
| `GenerateQuestionDrafts` | `POST /question/generate` | 题型、难度、知识点与数量，AI 仅产生待审核草稿 |
| `ArchiveQuestion` | `POST /question/{id}/archive` | 停止新任务选用，不更改已发试题 |

### `manager.admin.v1.QuestionVersionService`

[契约](../backend/api/proto/manager/admin/v1/question_version.proto) · 主表 `question_version`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ReviewQuestionVersion` | `POST /question/versions/{id}/review` | 通过或退回及原因，通过后切换当前版本 |

### `manager.admin.v1.QuestionRuleService`

[契约](../backend/api/proto/manager/admin/v1/question_rule.proto) · 主表 `question_rule`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageQuestionRules` | `GET /question/rules` | 题库、知识点、状态，返回规则与版本 |
| `SaveQuestionRule` | `PUT /question/rule` | 类型、参数和启用状态，校验后返回规则及示例题 |

### `manager.app.v1.QuestionItemService`

[契约](../backend/api/proto/manager/app/v1/question_item.proto) · 主表 `question_item`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ListPracticeChoices` | `GET /question/choices` | 年级、学科和知识点，返回共享范围内的可用题型、难度、规则和数量。仅使用启用的年级、学科及知识点，固定题关联的所有知识点都须有效。动态规则每次最多 100 道，不返回答案 |

### `manager.app.v1.PracticePlanService`

[契约](../backend/api/proto/manager/app/v1/practice_plan.proto) · 主表 `practice_plan`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `CreatePracticePlan` | `POST /practice/plans` | student_id、学科、知识点、题量、单次或每日、日期、截止时间、来源，返回计划和首份题单 ID |
| `PagePracticePlans` | `GET /practice/plans` | 孩子、日期和状态，返回计划、实际练习记录和进度。每日题量不足时仅该计划返回 `insufficient_questions`，仍可修改或停用 |
| `UpdatePracticePlan` | `PUT /practice/plans/{id}` | 修改未来题量、周期、截止或停用。已生成题目不变 |

### `manager.app.v1.PracticeSessionService`

[契约](../backend/api/proto/manager/app/v1/practice_session.proto) · 主表 `practice_session`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetPracticeSession` | `GET /practice/sessions/{id}` | 返回当前孩子的题单、完成状态、获准查看的结果及自评依据。在线练习含主观题时，交卷后状态为 4（待自评或家长确认），补评后为 3（已完成） |
| `PrintPractice` | `POST /practice/sessions/{id}/print` | 返回无答案练习单，家长单独确认后可获取核对页 |
| `RecordPracticeResult` | `POST /practice/sessions/{id}/result` | 家长登记纸质结果，或由学生自评、家长确认在线主观题。在线补评沿用原答卷及客观题自动判分，分别统计正式判定、自评和家长评价。部分正确须提交大于零且小于该题满分的得分，单位为百分之一分 |

## 班级作业和考试

### `manager.admin.v1.HomeworkTaskService`

[契约](../backend/api/proto/manager/admin/v1/homework_task.proto) · 主表 `homework_task`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageHomework` | `GET /homework` | 班级、学科、状态、日期，返回作业及提交和批改进度 |
| `GetHomework` | `GET /homework/{id}` | 题单与规则、发布范围、当前开放状态 |
| `SaveHomework` | `PUT /homework` | 班级、任教学科、题单、预计用时 estimated_minutes、截止、迟交、订正要求，保存草稿 |
| `PublishHomework` | `POST /homework/{id}/publish` | 全班或指定 roster_ids，返回应交、通知目标和线下通知人数 |
| `PrintHomework` | `POST /homework/{id}/print` | 分开生成无答案题单、收取名单或获准教师答案页 |
| `ReleaseHomework` | `PUT /homework/{id}/release` | 分数、讲评和家长分享分别控制，返回实际生效范围 |
| `CloseHomework` | `POST /homework/{id}/close` | 停止收取时按已保存的答案结算无时限和已到期的在答卷。仍有未到期的限时答卷时拒绝停止。归档前检查在答、待批和待复核记录 |

### `manager.admin.v1.HomeworkRecipientService`

[契约](../backend/api/proto/manager/admin/v1/homework_recipient.proto) · 主表 `homework_recipient`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageRecipients` | `GET /homework/{id}/recipients` | 状态、是否关联家长、姓名，返回逐生提交渠道、轮次、交卷时间和评分版本。复核使用最新轮次，成绩取最近一次非订正终评，保留零分 |
| `RemindRecipients` | `POST /homework/{id}/remind` | 选择待交或待订正接收记录，返回已安排提醒及需线下提醒人数。催交和退回分别去重 |
| `ReturnHomework` | `POST /homework/recipients/{id}/return` | 指定重交或订正、原因、题序及版本，开启下一轮 |
| `CheckCorrection` | `POST /homework/recipients/{id}/check` | 复核指定订正轮次，通过或退回，保存反馈 |

### `manager.app.v1.HomeworkRecipientService`

[契约](../backend/api/proto/manager/app/v1/homework_recipient.proto) · 主表 `homework_recipient`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageChildHomework` | `GET /homework` | 孩子、班级、状态和日期，仅列当前家长绑定的接收任务 |
| `GetChildHomework` | `GET /homework/recipients/{id}` | 题单、截止、轮次、提交状态、允许的动作和当前可见反馈 |

### `manager.app.v1.AnswerAttachmentService`

[契约](../backend/api/proto/manager/app/v1/answer_attachment.proto) · 主表 `answer_attachment`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SubmitHomeworkPhotos` | `POST /homework/recipients/{id}/photos` | 轮次、接收版本、私有文件引用，首次代交和订正代交共用。返回已收待批或待复核 |

### `manager.admin.v1.ExamPaperService`

[契约](../backend/api/proto/manager/admin/v1/exam_paper.proto) · 主表 `exam_paper`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PagePapers` | `GET /exam/papers` | 学科、年级、状态，显示分值、题数和冻结情况 |
| `GetPaper` | `GET /exam/papers/{id}` | 试题顺序、题型分布、总分和引用场次 |
| `SavePaper` | `PUT /exam/paper` | 手选题或按规则组卷，返回实际题单、分值和缺题提示。复制用新 ID |
| `PrintPaper` | `POST /exam/papers/{id}/print` | 分离空白试卷与老师评分参考，按当前授权输出 |

### `manager.admin.v1.ExamSessionService`

[契约](../backend/api/proto/manager/admin/v1/exam_session.proto) · 主表 `exam_session`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageExams` | `GET /exam/sessions` | 班级、时间窗、纸质或在线模式、场次状态 |
| `GetExam` | `GET /exam/sessions/{id}` | 场次、考生人数、补考窗口、成绩及讲评开放情况 |
| `SaveExam` | `PUT /exam/session` | 试卷、班级、时段、时长、次数、方式和场次名称 |
| `PublishExam` | `POST /exam/sessions/{id}/publish` | 固定考生名单并冻结试卷，返回人数和通知情况 |
| `ReleaseExam` | `PUT /exam/sessions/{id}/release` | 检查未评卷后设置成绩、讲评和家长分享，返回生效状态 |

### `manager.admin.v1.ExamCandidateService`

[契约](../backend/api/proto/manager/admin/v1/exam_candidate.proto) · 主表 `exam_candidate`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageCandidates` | `GET /exam/sessions/{id}/candidates` | 考生、进度、缺考、次数、有效成绩和历史答卷 ID。`grading_attempt_id` 指向最新一份已交或已评答卷，跳过在答和作废轮次。服务端按在读状态、考试方式、正常及补考窗口、剩余次数和答卷时限返回 `can_handoff` |
| `GrantMakeup` | `POST /exam/candidates/{id}/makeup` | 增加次数、时间窗和原因，仅针对选定考生 |

### `manager.app.v1.ExamCandidateService`

[契约](../backend/api/proto/manager/app/v1/exam_candidate.proto) · 主表 `exam_candidate`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageChildExams` | `GET /exam` | 当前孩子可见的考试日历、交卷状态、已发布成绩 |
| `GetExamFeedback` | `GET /exam/candidates/{id}` | 返回当前可见的个人成绩、讲评和练习建议。不提供家长开考动作 |

## 答题、错题与学情

### `manager.admin.v1.AnswerAttemptService`

[契约](../backend/api/proto/manager/admin/v1/answer_attempt.proto) · 主表 `answer_attempt`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `RecordPaperBatch` | `POST /answer/paper` | 作业或考生资格列表，逐人登记未交、收取、仅总分或逐题结果，返回逐人处理状态。未交不生成答卷 |
| `PageGradingQueue` | `GET /answer/grading` | 班级、学科、任务、状态、渠道，返回待批改和已评卷 |
| `GetGradingSheet` | `GET /answer/grading/{id}` | 答卷、受保护附件、评分标准、当前评分和历史版本 |

### `manager.admin.v1.AnswerGradingService`

[契约](../backend/api/proto/manager/admin/v1/answer_grading.proto) · 主表 `answer_grading`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SuggestGrading` | `POST /answer/grading/{id}/suggest` | 按评分要点返回 AI 分项建议与需复核项，不产生正式分数 |
| `GradeAttempt` | `POST /answer/grading/{id}/grade` | 总分或分题判定、评语、期望评分版本，返回新版本与待订正项 |
| `RegradeAttempt` | `POST /answer/grading/{id}/regrade` | 期望评分版本、改判依据和完整新结果，保留旧结果并触发重算 |

### `manager.app.v1.AnswerAttemptService`

[契约](../backend/api/proto/manager/app/v1/answer_attempt.proto) · 主表 `answer_attempt`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `StartAttempt` | `POST /answer/attempts` | 传具体任务资格，返回轮次、去答案题单、已存进度、截止和服务器时间。正式考试必须是学校指定考生模式。主观错题已交待评时返回原答卷 ID 和 `pending_review`，客户端重新查询讲评 |
| `SubmitAttempt` | `POST /answer/attempts/{id}/submit` | 版本和请求号，结算已存答案，返回提交状态、时间和可见结果。家庭学生可对本人最新的待评复习卷用新请求号提交 `review_verdict`，部分正确还须提交 `review_score`。自评只推进一次复习计划 |
| `GetAttemptFeedback` | `GET /answer/attempts/{id}/feedback` | 按来源重新检查授权，返回答卷版本和公开范围内的评分及讲评。待自评的主观复习题返回原回答和评分依据 |

### `manager.app.v1.AnswerItemService`

[契约](../backend/api/proto/manager/app/v1/answer_item.proto) · 主表 `answer_item`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `SaveResponse` | `PUT /answer/attempts/{id}/items/{seq}` | 按题序和版本保存答案。填空题只提交一个回答，可匹配多个等价答案中的任意一个。即时练习可返回本题反馈，考试只返回保存结果 |
| `ExplainItem` | `POST /answer/attempts/{id}/items/{seq}/explain` | 只讲解获准查看的题目，模型不可用时返回现有解析或明确提示无解析 |

### `manager.app.v1.ReviewMistakeService`

[契约](../backend/api/proto/manager/app/v1/review_mistake.proto) · 主表 `review_mistake`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `PageMistakes` | `GET /review/mistakes` | 依据家庭孩子或当前受限范围筛选学科、知识点、错因和状态 |
| `GetMistake` | `GET /review/mistakes/{id}` | 原题、原作答、授权解析、复习历史及下次安排 |
| `SetMistakeCause` | `PUT /review/mistakes/{id}/cause` | 人工标注错因，后续建议不得覆盖 |

### `manager.app.v1.ReviewPlanService`

[契约](../backend/api/proto/manager/app/v1/review_plan.proto) · 主表 `review_plan`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `ListDueReviews` | `GET /review/due` | 日期、孩子、学科，返回当前可用计划 ID 与到期时间，复习使用 StartAttempt |

### `manager.admin.v1.ReportClassSummaryService`

[契约](../backend/api/proto/manager/admin/v1/report_class_summary.proto) · 主表 `report_class_summary`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetTeachingDesk` | `GET /report/desk` | 当前班级职责、任教学科、获准处理的待核对、未交、待批及待订正任务。已停止收取的作业仍统计待批和待复核 |
| `GetClassReport` | `GET /report/classrooms/{id}` | 班主任可用 `ai_weekly` 主动请求近七日全科周报。普通查询按学科、时间、任务返回提交进度、分布、高频错题和样本量。班主任可省略学科查看各科趋势、预计作业负担、重点关注学生和综合周报 |
| `ExportClassReport` | `POST /report/classrooms/{id}/export` | 另验导出权限和班主任或任教关系，直接返回当前范围的 CSV 内容、文件名及条数，避免产生长期下载地址 |

缺考统计与考生名单使用同一判定，包含正常考试及补考窗口。成绩分布以范围内有有效终评的测验人次为分母，先换算为百分制。缺考或未评不进入分布，零分进入最低分段。重点关注按每名学生每科最近三次有有效终评的测验开场顺序判断，三次得分连续下降才提示。分科预计用时按选定范围末尾最多七个 UTC 自然日内截止的作业计算，累计已填估时乘以实际接收人数，再除以当前报告名单人数和统计天数。未填写估时的作业仅计份数。

测验成绩分布按场次筛选，作业进度按任务截止日筛选。正确率和测验成绩的趋势数据再按交卷时间剔除选期之外的记录，随后按自然日或 UTC 周一聚合。

### `manager.admin.v1.ReportMasteryService`

[契约](../backend/api/proto/manager/admin/v1/report_mastery.proto) · 主表 `report_mastery`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetLearnerReport` | `GET /report/roster/{id}` | 按任教学科查看班内学生表现、订正和新题结果。班主任可查看全科趋势和跨科只读摘要。排除家庭私有学习 |

### `manager.app.v1.ReportClassSummaryService`

[契约](../backend/api/proto/manager/app/v1/report_class_summary.proto) · 主表 `report_class_summary`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetTeacherDesk` | `GET /report/teacher/desk` | 可按班级和学科筛选，返回本人任教班级与待办数。待核对为班级级别，逾期已计入未交。指定无权访问的范围会被拒绝 |
| `GetTeacherReport` | `GET /report/teacher/classrooms/{id}` | 按任教关系、学科、UTC 日期、作业或考试查询班级统计、趋势、分布及预计负担。指定任务编号时必须同时选择任务类型。响应排除学生明细、题干、答案和 AI 周报 |

### `manager.app.v1.ReportMasteryService`

[契约](../backend/api/proto/manager/app/v1/report_mastery.proto) · 主表 `report_mastery`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetToday` | `GET /report/today` | 孩子、日期，返回家庭练习、班级任务、考试与待复习，携带来源引用。按家庭时区分别匹配普通考试和补考，同日时普通考试结束后显示补考，各自计算交卷进度 |
| `GetChildReport` | `GET /report/child` | 孩子、学科、日期，返回首次作答、订正、同类新题的独立统计与薄弱点 |

管理端与应用端的学情 `Metrics` 分别返回首次正确、已通过订正和同类新题正确的题数及各自的分母。三个万分比字段仅在有分母时返回。管理端的 `SaveHomework` 接受同类再练的可选来源 `followup_source`，由原任务类型、ID 和题序组成。作业详情返回保存的来源，班级高频错题返回原题的知识点 ID。家庭薄弱点返回所属学科，供全科报告下钻。

### `manager.app.v1.ReportWeeklyService`

[契约](../backend/api/proto/manager/app/v1/report_weekly.proto) · 主表 `report_weekly`

| RPC | HTTP | 输入、响应与边界 |
| --- | --- | --- |
| `GetWeeklyReport` | `GET /report/weekly` | student_id、week_start，按当前家长授权返回周报。旧授权的快照不可复用 |

## 关键消息示例

下面两段分别属于不同 Proto 文件，只展示消息与 RPC 签名。两段都从上面的枚举文件导入类型。实际接口的 HTTP 注解使用上表，生产定义须补齐验证与 OpenAPI 描述。聚合消息显式引用业务对象，家长提交时无需知道班内学生 ID。

```proto
syntax = "proto3";
package manager.app.v1;

import "manager/common/v1/enum.proto";

// 家长提交本人已绑定孩子的信息，老师核对班内身份。
message ChildClaim {
  int64 student_id = 1; // 家庭孩子档案 ID
  string claimed_name = 2; // 班内姓名
  optional string claimed_no = 3; // 班内编号
}

// 受邀老师确认签发时的任教范围。
message TeacherConfirmation {}

// 申请人和租户从当前会话取得。
message ApplyClassroomRequest {
  string token = 1; // 仅由扫码取得
  oneof applicant {
    ChildClaim child = 2; // 家长申请
    TeacherConfirmation teacher = 3; // 老师申请
  }
  string request_id = 4; // 本次操作标识
}

// 提交成功只代表进入待审。
message ApplyClassroomResponse {
  int64 application_id = 1; // 申请记录
  int32 application_version = 2; // 本次版本
  string expires_at = 3; // 申请到期时间
  .manager.common.v1.ApplicationStatus status = 4; // 申请状态：枚举【ApplicationStatus】
}

// 班级关联申请服务节选。
service ClassroomApplicationService {
  // 提交关联申请。
  rpc ApplyClassroom(ApplyClassroomRequest) returns (ApplyClassroomResponse);
}
```

```proto
syntax = "proto3";
package manager.app.v1;

import "manager/common/v1/homework_enum.proto";

// 本轮作业代交，不能由客户端指定提交人或得分。
message SubmitHomeworkPhotosRequest {
  int64 id = 1; // 接收记录 ID
  int32 round_no = 2; // 当前轮次
  int32 revision = 3; // 接收记录版本
  repeated string file_urls = 4; // 已上传的私有文件引用，按页排列
  string request_id = 5; // 网络重试保持一致
}

// 返回服务端确认的收取结果。
message SubmitHomeworkPhotosResponse {
  int64 attempt_id = 1; // 答卷 ID
  int32 round_no = 2; // 已收轮次
  int32 revision = 3; // 更新后的接收版本
  string submitted_at = 4; // 服务器收取时间
  .manager.common.v1.ReceiptStatus status = 5; // 接收状态：枚举【ReceiptStatus】
}

// 作答附件服务节选。
service AnswerAttachmentService {
  // 提交本轮照片。
  rpc SubmitHomeworkPhotos(SubmitHomeworkPhotosRequest) returns (SubmitHomeworkPhotosResponse);
}
```

### 其他关键消息字段

| 消息 | 关键字段与约束 |
| --- | --- |
| ReviewClassroomApplicationsRequest | id 为班级 ID，decisions 为非空审批项列表。每项包括 application_id、application_version、approve、可选 roster_id、reason、request_id。批准孩子关联时必须指定 roster_id，老师邀请禁止指定 |
| ReviewClassroomApplicationsResponse | 每项按原顺序返回申请 ID、申请状态 `ApplicationStatus`、关联 ID 或失败原因，拒绝项不产生关联 |
| TaskRef | 使用 oneof 指定 practice_session_id、homework_recipient_id、exam_candidate_id 或 review_plan_id。服务端推导孩子、实际题单、可用轮次和截止时间 |
| RecordPaperBatchRequest | 每项含 TaskRef、round_no、revision、receipt（收取结果：枚举【PaperReceipt】）、optional total_score、题序与判定列表（单题判定：枚举【AnswerVerdict】）、request_id。只能指向本老师获授权的作业或考试。未交不生成答卷，无明细时不填虚拟逐题结果 |
| StartAttemptResponse | attempt_id、revision、round_no、server_time、可选 deadline_at、题序和题面列表、已存回答。不得包含 answer_key、rubric、原始规则及未开放解析 |
| RegradeAttemptRequest | id 为答卷 ID，expected_grading_version、change_reason、total_score、item_results 和 request_id。按题序校验分数上限、总分与明细一致性 |

## 失败与恢复

| 业务原因 | HTTP | 页面处理 |
| --- | --- | --- |
| `INVALID_INPUT` | 400 | 指出错误字段或导入行，不清空用户输入 |
| `ACCESS_REVOKED` | 403 | 关闭当前详情、清理缓存并重新获取获准范围，禁止继续下载附件 |
| `INVITE_INVALID` | 400 | 预览失败、过期、停用或已使用时提示重新扫码，不透露其他家庭或班级信息 |
| `FAMILY_ALREADY_JOINED` | 409 | 已创建或加入家庭，重读 `GetCurrentFamily`，显示当前家庭。审批冲突时创建人刷新申请，不显示对方的其他家庭信息 |
| `FAMILY_APPLICATION_PENDING` | 409 | 已有待审申请，显示申请摘要与撤回操作。两类冲突均不核销本次二维码 |
| `APPLICATION_EXPIRED` | 409 | 从待办移除，允许重新扫码 |
| `ROSTER_CONFLICT` | 409 | 保留待审，提示老师人工核对，禁止静默改绑 |
| `VERSION_CONFLICT` | 409 | 重新读取当前版本，提示用户检查差异后再操作 |
| `ALREADY_SUBMITTED` | 409 | 另一操作者已完成收取，展示已有提交状态，不覆盖。相同请求号重试返回原成功结果 |
| `WINDOW_CLOSED` | 409 | 停止编辑，查询最终交卷状态。不得在本地推断交卷成功 |
| `NOT_RELEASED` | 403 | 只展示可见的交卷进度，不展示错因和讲解入口 |
| `MODEL_UNAVAILABLE` | 503 | 保留人工录入、手动批改与已有解析入口，不阻断核心学习流程 |
