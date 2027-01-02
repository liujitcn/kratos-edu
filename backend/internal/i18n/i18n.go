package i18n

import (
	"cmp"
	"context"
	"embed"
	"io/fs"
	"strings"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/resource/i18n"
)

//go:embed assets/*.json
var localesData embed.FS

// 业务统计也会在没有请求中间件的定时任务中运行，复用同一份嵌入词典。
var messages = func() *i18n.I18n {
	catalog, err := i18n.NewI18n("manager", Assets())
	if err != nil {
		panic(err)
	}
	return catalog
}()

// Assets 返回当前项目的语言文件系统，交由 Core 统一加载。
func Assets() fs.FS {
	value, err := fs.Sub(localesData, "assets")
	if err != nil {
		panic(err)
	}
	return value
}

// Text 按请求语言渲染教育业务文案，无请求的后台任务使用简体中文。
func Text(ctx context.Context, key string, args map[string]any) string {
	locale := cmp.Or(biz.LocaleFromContext(ctx), "zh-CN")
	return messages.Localize(locale, "zh-CN", key, args, key)
}

// MatchesHeader 匹配任一已发布语言的完整模板，允许切换语言后使用原文件。
func MatchesHeader(key string, columns []string) bool {
	for _, column := range columns {
		if strings.Contains(column, ",") {
			return false
		}
	}
	actual, ok := messages.KeyForSource(strings.Join(columns, ","))
	return ok && actual == key
}
