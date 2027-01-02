# kratos-edu 后端

Go module 为 `github.com/liujitcn/kratos-edu/backend`。项目使用单个 `manager` 业务模块，后端服务入口、业务代码、Proto 和生成文件属于同一个 Go module。

## 结构

```text
api/proto
internal/{biz,data,service,server,task,module}
configs
migration/assets/v0.0.1/{mysql,postgres}
scripts
Makefile
```

每个业务模块都可以拥有自己的 Proto、模型、Service、Server、Task、国际化、OpenAPI 和迁移资源。`internal/module` 负责汇总各层 ProviderSet。

## 配置和启动

```bash
make init
make run-only
```

运行前检查以下两份配置。

- `configs/data.yaml` 指向本地 MySQL 数据库 `kratos_edu`。请先准备数据库和 Redis，并核对连接配置。启动时已启用数据库迁移。
- `configs/key.yaml` 的 `file.path` 为 `/Users/liujun/Documents/certs/root.key`。服务进程需要能读取该文件。密钥保存在仓库外，其他开发机和容器应配置各自可读取的路径。

`internal/cmd/server/main.go` 注册 MySQL 和 PostgreSQL 驱动，默认使用 MySQL。使用 PostgreSQL 时，在 `configs/data.yaml` 中将数据库的 `driver` 改为 `postgres`，用 PostgreSQL 连接串设置 `source`，确保当前 schema 可建表并将会话时区设为 UTC。需要服务注册时，在 `configs/registry.yaml` 中将 `registry.type` 设为 `consul` 并配置连接地址。启动失败时，入口会记录错误和堆栈。默认 Zap 日志文件为 `logs/info.log`。

## 开发命令

```bash
make gen
make test
make build
```

标准单表 CRUD 使用管理端代码生成器维护模型、数据层依赖、接口、页面和服务注册，并执行 Go、OpenAPI、脱敏、TypeScript 和 Wire 生成命令。手写扩展仍通过 `internal/data.Models()` 注册模型。Biz 组织和数据库迁移遵循本目录的 [AGENTS.md](AGENTS.md)。

## 按表组织服务

`GORM_TABLE` 包含 47 张业务表和两张事务表。首次启动空库时由已注册的模型执行自动迁移。开发库修改表结构后执行 `make gorm-gen`，再从仓库根目录运行 `make gen I18N_OFFLINE=1` 和 `make check`。菜单、角色与动态译文见 [MySQL 与 PostgreSQL 初始化说明](migration/assets/v0.0.1/mysql/README.md)。

[服务清单](../docs/Proto服务设计.md)按管理端 69 个操作、应用端 57 个操作列出对应的 51 个服务。以考试为例，`exam_paper`、`exam_session` 和 `exam_candidate` 分别处理试卷、场次和考生资格。同一张表在不同端使用各自的包、权限和投影。题单明细、章节和知识点关系、题目版本和知识点关系、复习记录、请求去重和事务事件在所属业务事务内维护。

`api/proto/manager/<端>/v1/<表名>.proto` 只声明该表的服务。手写 Case 位于 `internal/biz/manager/<端>/<表名>.go`。生成时 [适配器生成工具](../scripts/manager_adapters.py)检查同名模型与唯一服务声明，按契约生成服务、注册代码及管理端请求。跨表写入仍需在 Case 内核权并控制事务。

## 定时任务与可选教学模型

`manager.Education` 每 30 秒检查到期答卷和待处理事件，每 15 分钟按计划时区补齐当日题单。消息发送前重验收件人关系，失败按退避时间重试。评分事件按最新有效明细重算掌握度和班级汇总。家庭报告读取时重验授权。导出班级学情需单独授权，响应包含当次查询的 CSV，服务端不保留公开下载链接。

使用教学模型时由服务进程读取 `EDU_AI_BASE_URL`、`EDU_AI_MODEL`、`EDU_AI_API_KEY`。仅在用户发起教学操作时调用兼容接口。未配置模型时仍可手工出题和批改、查阅已开放的解析和确定性统计。模型建议不能发布题目或改写正式评分。

[通用助手与智能问数](../docs/AI助手与知识库设计.md#三端问数与快捷入口)使用底座的模型、会话、内置业务工具和 BI 工作台。在 [assistant.go](internal/module/assistant.go) 显式登记管理端 3 个、应用端 6 个教育只读工具。每次调用复核设备模式，再由业务服务校验学校、任教或监护关系。初始化与存量授权见 [迁移说明](migration/assets/v0.0.1/mysql/README.md#智能问数与快捷助手)。

班级报表按 UTC 自然日筛选。七天以内的正确率趋势按提交日期统计，更长周期按周汇总。工作台上的日期仅选择趋势的截止日，待办仍按当前状态统计。班主任主动请求全科周报时，服务端固定取截至当天的七个 UTC 自然日，只向模型发送去除业务编号、题面和姓名的汇总数据，并在生成后复核班主任权限。
