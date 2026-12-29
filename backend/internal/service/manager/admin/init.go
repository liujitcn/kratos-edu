package admin

import (
	"github.com/google/wire"
	"github.com/liujitcn/kratos-edu/backend/internal/service/manager/admin/v1"
)

// ProviderSet 汇总当前业务的 admin 端版本依赖。
var ProviderSet = wire.NewSet(v1.ProviderSet)
