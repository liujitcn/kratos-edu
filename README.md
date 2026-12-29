# kratos-edu

Kratos Edu 面向老师、家长和学生。项目使用 `kratos-admin` CLI 创建，Go 后端、管理端、uni-app 和 Taro 共用一个本地业务模块 `manager`。[教育业务设计](docs/README.md)列出家庭、班级、题库、考试等 11 个业务领域。当前已接入项目骨架，教育业务接口和页面仍处于设计状态。

后端服务按端使用 `manager.admin.v1` 和 `manager.app.v1`，共用枚举使用 `manager.common.v1`。设计文档中的领域名保留为表名和 HTTP 资源前缀。例如，班级表使用 `classroom_info`，班级分页对应 `/manager.admin.v1.ClassroomInfoService/PageClassroomInfo` 和 `GET /api/v1/admin/classroom/info`。

管理端通过官方 npm 包加载 RAG 知识库和 BI 分析，模块注册见 `frontend/admin/apps/admin/src/module-manifest.ts`。对应服务由 Admin Backend 提供，无需创建同名本地模块。

## 目录

```text
.
├── backend
│   ├── AGENTS.md
│   ├── api/proto
│   ├── internal/{biz,data,service,server,task,module}
│   ├── configs
│   ├── migration/assets/v0.0.1/mysql
│   ├── scripts
│   └── Makefile
├── docs
│   ├── README.md
│   └── proto
├── frontend
│   ├── AGENTS.md
│   ├── admin/AGENTS.md
│   ├── uni-app/AGENTS.md
│   └── taro-app/AGENTS.md
├── scripts
├── AGENTS.md
├── Makefile
└── README.md
```

后端业务位于 `backend/internal/{biz,service,server}/manager`。三端业务位于 `frontend/<端>/packages/modules/manager`，由各自宿主加载。

## 启动与验证

本地运行前，按 [后端配置说明](backend/README.md) 准备 MySQL 数据库 `kratos_edu`、Redis 和外部根密钥。只做静态检查和测试可直接安装依赖后执行 `make check`。

```bash
make -C backend init
make -C frontend init
make -C backend run-only
make -C backend test
make -C frontend check
```

具体配置位于 `backend/configs`。部署时按实际环境设置数据库、缓存和密钥文件路径。

## 微信小程序构建

在项目根目录执行 `make build-mp-weixin` 构建两个微信生产包。只构建一端时使用 `make -C frontend build-uni-app-mp-weixin` 或 `make -C frontend build-taro-app-mp-weixin`。`make build` 不包含小程序。

| 端 | 微信开发者工具导入目录 |
| --- | --- |
| uni-app | `frontend/uni-app/apps/uni-app/dist/build/mp-weixin` |
| Taro | `frontend/taro-app/apps/taro-app/dist/build/mp-weixin` |

使用配套的移动端底座处理会员分包和默认图片，业务图片优先通过模块导入，不要在宿主重复注册打包插件。发布前在微信开发者工具「代码依赖分析」中检查主包大小和分包引用。

## Docker 构建与运行

默认镜像名为 `kratos/kratos-edu`，标签取自 `backend/internal/const/app.go` 的 `Version`。首次构建前运行 `make -C frontend init` 安装三个工作区的依赖。

```bash
make docker-buildx-check
make docker-build
make docker-config
```

构建先生成三个 H5 宿主，再由 Buildx 在镜像内编译 Linux AMD64 和 ARM64 程序。本机需要支持多架构的 Docker 镜像存储。只构建单个平台可用 `make docker-build DOCKER_PLATFORM=linux/amd64`，显式设置的 `DOCKER_PLATFORMS` 优先。

镜像排除本机数据库、密钥和开发环境配置。`make docker-config` 首次生成 `backend/runtime/configs`，保留已有目录。运行前核对其中的 `data.yaml` 和 `key.yaml`，通过 `DOCKER_RUN_ARGS` 只读挂载外部根密钥，确保配置指向容器内可读路径。使用 `make docker-run APP_ENV=prod` 启动，使用 `make docker-stop` 停止。

手动发布前先登录华为云 SWR。执行 `make docker-push` 或 `make docker-push-hw` 将本地镜像推送到 `swr.cn-north-4.myhuaweicloud.com/liujitcn/kratos/kratos-edu`。构建时若覆盖了 `IMAGE` 或 `TAG`，运行和推送时使用相同参数。成功推送后会清理本地推送标签和构建标签。

## 版本发布

[CI](.github/workflows/ci.yml) 检查推送到 `main` 的提交和面向 `main` 的拉取请求。[镜像发布](.github/workflows/release.yml) 只在推送与后端版本一致的根标签 `vX.Y.Z` 时，检查并发布 `linux/amd64` 和 `linux/arm64` 镜像到 `swr.cn-north-4.myhuaweicloud.com/liujitcn/kratos/kratos-edu:X.Y.Z`。

在仓库的 Actions Secrets 中配置 `SWR_USERNAME` 和 `SWR_PASSWORD`。从 Actions 选择「华为云 SWR 镜像发布」并在 `main` 手动运行，可验证登录和双架构构建，不会推送镜像。

```bash
make tag DRY_RUN=1
make tag VERSION=0.0.1
make tag
```

`make tag` 更新 `backend/internal/const/app.go` 的 `Version`，检查国际化、执行后端测试，提交并推送默认分支以及 `vX.Y.Z`、`backend/vX.Y.Z` 两个 tag。不指定版本时依据已有 tag 自动递增，已发布的同一提交只补推缺失的 tag。Docker 镜像默认使用该后端版本作为 tag。前端业务包为私有包，仅支持本地构建和打包。

## 扩展业务模块

开发前先读[项目规则](AGENTS.md)，再按改动范围查阅[后端规则](backend/AGENTS.md)、[前端通用规则](frontend/AGENTS.md) 以及相应端的 `AGENTS.md`。首个业务页面可直接参考官方模块中的页面和请求封装。

新增模块时，在下列目录增加同名业务代码和资源：

```text
backend/api/proto/<module>
backend/internal/{biz,data,service,server,task}/<module>
backend/internal/module
backend/internal/i18n/assets
backend/internal/openapi/assets
```

数据库迁移遵循 `backend/AGENTS.md`，按执行依赖顺序将新增 SQL 追加到对应的已有脚本末尾，不为新模块单独创建迁移文件。初始化 SQL 使用单条幂等 `INSERT`；已有数据库的兼容性更新写入 `default_data_update.up.sql`，国际化 SQL 按 `target_key` 表名前缀分块维护。

完成 Proto、代码生成、模型注册、迁移和前端 RPC 后，执行 `make -C backend gen`、`make -C backend test` 和 `make -C frontend check`。
