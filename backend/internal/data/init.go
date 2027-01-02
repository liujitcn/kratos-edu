package data

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
)

// ProviderSet 提供业务仓储、查询和事务依赖。
var ProviderSet = wire.NewSet(
	data.ProviderSet,
	wire.Bind(new(data.QueryProvider), new(*data.Data)),
)

// Models 汇总业务数据库的迁移模型。
func Models() []any {
	return data.Models()
}
