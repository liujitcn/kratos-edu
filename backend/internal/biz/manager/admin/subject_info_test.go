//go:build cgo

package admin

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"google.golang.org/protobuf/proto"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// TestTeachingCatalog 验证同租户读写、排序、停用、重复编码和租户隔离。
func TestTeachingCatalog(t *testing.T) {
	c := NewSubjectInfoCase(&biz.BaseCase{}, newCatalogStore(t))
	_, err := c.GetTeachingCatalog(t.Context(), &adminv1.GetTeachingCatalogRequest{})
	if errors.Reason(err) != errorsx.ReasonUnauthenticated {
		t.Fatalf("未登录查询应当失败，实际 %v", err)
	}
	ctx := catalogContext(t, 1)
	other := catalogContext(t, 2)
	catalog := &adminv1.GetTeachingCatalogRequest{}
	var list *adminv1.GetTeachingCatalogResponse
	list, err = c.GetTeachingCatalog(ctx, catalog)
	if err != nil || len(list.Grades) != 0 || len(list.Subjects) != 0 {
		t.Fatalf("初始目录异常 %v %v", list, err)
	}
	form := &adminv1.SaveSubjectInfoRequest{Code: "math", Name: "数学", SortNo: 3, Enabled: new(true)}
	var first *adminv1.SaveSubjectInfoResponse
	first, err = c.SaveSubjectInfo(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	if first.Subject.Id == 0 || first.Subject.TenantId != 1 {
		t.Fatalf("创建结果异常 %v", first)
	}
	_, err = time.Parse(time.RFC3339Nano, first.Subject.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.SaveSubjectInfo(ctx, form)
	if errors.Reason(err) != errorsx.ReasonConflict {
		t.Fatalf("重复学科编码应当冲突，实际 %v", err)
	}
	_, err = c.SaveSubjectInfo(other, form)
	if err != nil {
		t.Fatal(err)
	}
	form.Code, form.Name = "art", "美术"
	var second *adminv1.SaveSubjectInfoResponse
	second, err = c.SaveSubjectInfo(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	list, err = c.GetTeachingCatalog(ctx, catalog)
	if err != nil || len(list.Subjects) != 2 || list.Subjects[0].Id != first.Subject.Id {
		t.Fatalf("同序号应按 ID 排序且只包含本租户，实际 %v %v", list, err)
	}
	form.Id, form.SortNo, form.Enabled = &second.Subject.Id, 0, new(false)
	_, err = c.SaveSubjectInfo(other, form)
	if errors.Reason(err) != errorsx.ReasonResourceNotFound {
		t.Fatalf("跨租户更新应当失败，实际 %v", err)
	}
	_, err = c.SaveSubjectInfo(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	list, err = c.GetTeachingCatalog(ctx, catalog)
	if err != nil || len(list.Subjects) != 2 || list.Subjects[0].Id != second.Subject.Id || list.Subjects[0].Enabled || list.Subjects[0].SortNo != 0 {
		t.Fatalf("停用与排序未持久化 %v %v", list, err)
	}
	list, err = c.GetTeachingCatalog(other, &adminv1.GetTeachingCatalogRequest{SubjectId: form.Id})
	if err != nil || len(list.Subjects) != 0 {
		t.Fatalf("跨租户查询泄露学科 %v %v", list, err)
	}
}

// TestCatalogValidation 验证新增、清空字段和零值的协议边界。
func TestCatalogValidation(t *testing.T) {
	var err error
	for _, req := range []proto.Message{
		&adminv1.SaveGradeRequest{StageCode: " ", GradeCode: "1", Name: "一年级", Enabled: new(true)},
		&adminv1.SaveSubjectInfoRequest{Code: "math", Name: "数学"},
		&adminv1.SaveSubjectInfoRequest{Code: "math", Name: "数学", SortNo: -1, Enabled: new(true)},
		&adminv1.GetTeachingCatalogRequest{GradeId: new(int64(0))},
	} {
		err = protovalidate.Validate(req)
		if err == nil {
			t.Fatalf("应拒绝无效参数 %v", req)
		}
	}
	err = protovalidate.Validate(&adminv1.SaveSubjectInfoRequest{Code: "math", Name: "数学", Enabled: new(false)})
	if err != nil {
		t.Fatal(err)
	}
}

// newCatalogStore 在独立内存库中安装生成模型和仓储。
func newCatalogStore(t *testing.T) *data.Data {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var pool *sql.DB
	pool, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if closeErr := pool.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	// SQLite 仅对 INTEGER 主键分配行号，调整测试库元数据以复用 MySQL 生成模型。
	for _, model := range data.Models() {
		statement := &gorm.Statement{DB: db}
		err = statement.Parse(model)
		if err != nil {
			t.Fatal(err)
		}
		statement.Schema.FieldsByName["ID"].DataType = schema.Int
	}
	err = db.AutoMigrate(data.Models()...)
	if err != nil {
		t.Fatal(err)
	}
	var store *data.Data
	store, err = data.NewData(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// catalogContext 构造指定租户的教师测试上下文。
func catalogContext(t *testing.T, tenantID int64) context.Context {
	t.Helper()
	actor := authdata.UserTokenPayload{UserId: 17, TenantId: tenantID, TenantCode: kitgorm.DefaultTenantCode, UserName: "teacher", RoleCode: "teacher"}
	return engine.ContextWithAuthClaims(t.Context(), actor.MakeAuthClaims())
}
