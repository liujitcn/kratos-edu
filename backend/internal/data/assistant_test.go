//go:build cgo

package data

import (
	"testing"

	configv1 "github.com/liujitcn/kratos-kit/api/gen/go/config/v1"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/database/gorm/driver"
	"gorm.io/driver/sqlite"
)

// TestAssistantScope 教育账号可读取内置 API 工具及本校安装信息，不能修改定义或读取他人插件。
func TestAssistantScope(t *testing.T) {
	const dialect = "edu-plugin-sqlite"
	driver.Opens[dialect] = sqlite.Open
	t.Cleanup(func() { delete(driver.Opens, dialect) })
	client, cleanup, err := kitgorm.NewGormClient(&configv1.Data_Database{Driver: dialect, Source: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	db := client.DB
	err = RegisterAccountScope(db)
	if err != nil {
		t.Fatal(err)
	}
	type entry struct {
		ID        int64
		TenantID  int64
		PluginID  int64
		CreatedBy int64
	}
	for _, table := range []string{"ai_plugin", "ai_plugin_installation", "ai_plugin_tool", "ai_plugin_connection"} {
		err = db.Table(table).AutoMigrate(&entry{})
		if err != nil {
			t.Fatal(err)
		}
		rows := []entry{{ID: 1, TenantID: 1, PluginID: 1}, {ID: 2, TenantID: 1, PluginID: 2}, {ID: 3, TenantID: 1, PluginID: 3, CreatedBy: 7}}
		if table == "ai_plugin_installation" {
			rows = append(rows, entry{ID: 4, TenantID: 2, PluginID: 1})
		}
		err = db.Table(table).Create(&rows).Error
		if err != nil {
			t.Fatal(err)
		}
		for _, role := range []string{"teacher", "parent", "user"} {
			user := authdata.UserTokenPayload{UserId: 7, TenantId: 1, TenantCode: kitgorm.DefaultTenantCode, RoleCode: role, DataScope: kitgorm.DataScopeSelfUser}
			ctx := engine.ContextWithAuthClaims(t.Context(), user.MakeAuthClaims())
			var got []entry
			err = db.WithContext(ctx).Table(table).Order("id").Find(&got).Error
			if err != nil {
				t.Fatal(err)
			}
			if role == "user" || table == "ai_plugin_connection" {
				if len(got) != 1 || got[0].ID != 3 {
					t.Errorf("%s 不应放宽 %s 范围 %v", role, table, got)
				}
			} else if len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 {
				t.Errorf("%s 内置目录异常 %s %v", role, table, got)
			}
			update := db.WithContext(ctx).Model(&entry{}).Table(table).Where(map[string]any{"id": 1}).Update("plugin_id", 2)
			if update.Error != nil || update.RowsAffected != 0 {
				t.Fatalf("%s 不应修改内置定义 %s %v", role, table, update.Error)
			}
		}
	}
}
