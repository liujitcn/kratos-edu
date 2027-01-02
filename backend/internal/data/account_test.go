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
	"gorm.io/gorm"
)

// TestAccountScope 验证代建账号能读取本人状态，不能读取他人、跨学校或改写账号。
func TestAccountScope(t *testing.T) {
	const dialect = "edu-account-sqlite"
	driver.Opens[dialect] = sqlite.Open
	t.Cleanup(func() { delete(driver.Opens, dialect) })
	type account struct {
		ID                 int64
		TenantID           int64
		CreatedBy          int64
		MustChangePassword int32
		DeletedAt          gorm.DeletedAt
	}
	client, cleanup, err := kitgorm.NewGormClient(&configv1.Data_Database{Driver: dialect, Source: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	db := client.DB
	if err = RegisterAccountScope(db); err != nil {
		t.Fatal(err)
	}
	if err = db.Table("base_user").AutoMigrate(&account{}); err != nil {
		t.Fatal(err)
	}
	rows := []account{{ID: 7, TenantID: 1, CreatedBy: 1, MustChangePassword: 1}, {ID: 8, TenantID: 1, CreatedBy: 7}, {ID: 9, TenantID: 2, CreatedBy: 1}}
	if err = db.Table("base_user").Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"teacher", "parent"} {
		user := authdata.UserTokenPayload{UserId: 7, TenantId: 1, TenantCode: kitgorm.DefaultTenantCode, DataScope: kitgorm.DataScopeSelfUser, RoleCode: role}
		ctx := engine.ContextWithAuthClaims(t.Context(), user.MakeAuthClaims())
		var result []account
		err = db.WithContext(ctx).Table("base_user").Find(&result).Error
		if err != nil || len(result) != 1 || result[0].ID != 7 || result[0].MustChangePassword != 1 {
			t.Fatalf("%s 本人范围异常 %v %v", role, result, err)
		}
		update := db.WithContext(ctx).Model(&account{}).Table("base_user").Where(map[string]any{"id": 7}).Update("must_change_password", 2)
		if update.Error != nil || update.RowsAffected != 0 {
			t.Fatalf("%s 写入范围被扩大 %v %d", role, update.Error, update.RowsAffected)
		}
		user.UserId = 9
		ctx = engine.ContextWithAuthClaims(t.Context(), user.MakeAuthClaims())
		err = db.WithContext(ctx).Table("base_user").Find(&result).Error
		if err != nil || len(result) != 0 {
			t.Fatalf("%s 跨校读取 %v %v", role, result, err)
		}
	}
}
