package kratosedu

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-admin/backend"
	"github.com/liujitcn/kratos-admin/backend/pkg/projectaccess"
	kratoscore "github.com/liujitcn/kratos-core"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/config"
	coredata "github.com/liujitcn/kratos-core/data"
	"github.com/liujitcn/kratos-core/job"
	"github.com/liujitcn/kratos-core/mcp"
	"github.com/liujitcn/kratos-core/module"
	"github.com/liujitcn/kratos-core/mqtt"
	"github.com/liujitcn/kratos-core/queue"
	"github.com/liujitcn/kratos-core/resource"
	"github.com/liujitcn/kratos-core/server"
	"github.com/liujitcn/kratos-core/sse"
	educationdata "github.com/liujitcn/kratos-edu/backend/internal/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	projectModule "github.com/liujitcn/kratos-edu/backend/internal/module"
	"github.com/liujitcn/kratos-edu/backend/internal/task"
	"github.com/liujitcn/kratos-kit/database/gorm"
)

// ProviderSet 提供当前项目独立应用所需的 Core、Admin 和业务模块依赖。
var ProviderSet = wire.NewSet(
	// 沿用 Core 的装配顺序，仅扩展默认中间件链，避免覆盖 Admin 已注册的路由中间件。
	config.ProviderSet,
	biz.ProviderSet,
	module.ProviderSet,
	coredata.ProviderSet,
	resource.ProviderSet,
	sse.ProviderSet,
	queue.ProviderSet,
	job.ProviderSet,
	mcp.ProviderSet,
	mqtt.ProviderSet,
	server.NewHTTPServer,
	server.NewGRPCServer,
	projectModule.NewHTTPMiddleware,
	projectModule.NewGRPCMiddleware,
	kratoscore.NewApp,
	backend.ProviderSet,
	hostProviderSet,
)

// hostProviderSet 将当前项目业务模块与 Admin 的具名贡献合并为 Core 集合。
var hostProviderSet = wire.NewSet(
	data.NewData,
	projectaccess.NewLifecycle,
	ProvideResources,
	ProvideModules,
	ProvideTasks,
	ProvideStreams,
	ProvideConsumers,
)

// ProvideResources 在业务模块内部创建项目资源，并合并 Admin 的静态资源。
func ProvideResources(adminResources backend.AdminResources) module.Resources {
	projectResources := projectModule.NewModuleResources()
	resources := make(module.Resources, 0, len(adminResources)+len(projectResources))
	resources = append(resources, module.Resources(adminResources)...)
	resources = append(resources, projectResources...)
	return resources
}

// ProvideModules 注册教育数据范围和只读助手工具，合并底座与教育协议模块。
func ProvideModules(adminModules backend.AdminModules, baseCase *biz.BaseCase, databases map[string]*gorm.Client, store *data.Data) (module.Modules, func(), error) {
	projectModules, cleanup, err := projectModule.BuildModules(baseCase, databases)
	if err != nil {
		return nil, nil, err
	}
	// 同租户的教师共享目录，写入仍由菜单授权和数据范围约束。
	db := databases[gorm.DefaultClientName].DB
	err = gorm.RegisterDataScopeExcludes(db, models.TableNameSubjectGrade, models.TableNameSubjectInfo)
	if err == nil {
		err = educationdata.RegisterAccountScope(db)
	}
	if err == nil {
		err = projectModules.RegisterAgentTools(adminModules, store)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	// 先注册移动入口，在底座写入安全响应头后执行。教育附件拦截仍位于静态文件处理之前。
	modules := make(module.Modules, 0, 1+len(adminModules)+len(projectModules))
	modules = append(modules, projectModule.MobileWeb{})
	modules = append(modules, module.Modules(adminModules)...)
	modules = append(modules, projectModules...)
	return modules, cleanup, nil
}

// ProvideTasks 合并底座任务与教育收卷、通知任务。
func ProvideTasks(adminTasks backend.AdminTasks, store *data.Data) job.Tasks {
	return append(job.Tasks(adminTasks), task.NewEducationTask(store))
}

// ProvideStreams 将 Admin SSE 流转换为 Core 流集合。
func ProvideStreams(adminStreams backend.AdminStreams) sse.Streams {
	return sse.Streams(adminStreams)
}

// ProvideConsumers 将 Admin 队列消费者转换为 Core 消费者集合。
func ProvideConsumers(adminConsumers backend.AdminConsumers) queue.Consumers {
	return queue.Consumers(adminConsumers)
}
