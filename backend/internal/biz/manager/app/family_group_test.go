//go:build cgo

package app

import (
	"context"
	"database/sql"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/sdk"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// TestFamilyLifecycle 覆盖家庭资格互斥、撤回重试、审批版本、成员撤权与解散。
func TestFamilyLifecycle(t *testing.T) {
	store := relationStore(t)
	owner, guest := relationContext(t, 1), relationContext(t, 2)
	base := &biz.BaseCase{}
	family, student, invite := NewFamilyGroupCase(base, store), NewStudentProfileCase(base, store), NewFamilyInviteCase(base, store)
	applications := NewFamilyApplicationCase(base, store)
	guardians := NewFamilyGuardianCase(base, store)
	members := NewFamilyMemberCase(base, store)
	create := &appv1.CreateFamilyRequest{Name: "小家", Timezone: "Asia/Shanghai", RequestId: "family"}
	first, err := family.CreateFamily(owner, create)
	if err != nil {
		t.Fatal(err)
	}
	var again *appv1.CreateFamilyResponse
	again, err = family.CreateFamily(owner, create)
	if err != nil || again.MemberId != first.MemberId {
		t.Fatalf("重复创建 %v %v", again, err)
	}
	id := first.Family.Id
	var child *appv1.CreateChildResponse
	child, err = student.CreateChild(owner, &appv1.CreateChildRequest{FamilyId: id, DisplayName: "小安", GradeId: 1})
	if err != nil {
		t.Fatal(err)
	}
	var code *appv1.GetFamilyInviteQrResponse
	qr := &appv1.GetFamilyInviteQrRequest{Id: id, StudentIds: []int64{child.Child.Id}}
	code, err = invite.GetFamilyInviteQr(owner, qr)
	if err != nil {
		t.Fatal(err)
	}
	_, err = invite.PreviewFamilyInvite(guest, &appv1.PreviewFamilyInviteRequest{Token: code.Token + "x"})
	if errors.Reason(err) != "INVITE_INVALID" {
		t.Fatalf("应拒绝无效邀请 %v", err)
	}
	var pending *appv1.ApplyFamilyResponse
	apply := &appv1.ApplyFamilyRequest{Token: code.Token, RequestId: "join"}
	pending, err = applications.ApplyFamily(guest, apply)
	if err != nil {
		t.Fatal(err)
	}
	_, err = applications.ApplyFamily(guest, apply)
	if err != nil {
		t.Fatal(err)
	}
	_, err = family.CreateFamily(guest, create)
	if errors.Reason(err) != "FAMILY_APPLICATION_PENDING" {
		t.Fatalf("待审期间创建应失败 %v", err)
	}
	var state *appv1.GetCurrentFamilyResponse
	state, err = family.GetCurrentFamily(guest, &appv1.GetCurrentFamilyRequest{})
	if err != nil || state.GetPendingApplication() == nil || len(state.GetPendingApplication().StudentIds) != 0 {
		t.Fatalf("申请摘要泄漏 %v %v", state, err)
	}
	_, err = applications.WithdrawFamilyApplication(guest, &appv1.WithdrawFamilyApplicationRequest{Id: pending.ApplicationId, ApplicationVersion: pending.ApplicationVersion})
	if err != nil {
		t.Fatal(err)
	}
	code, err = invite.GetFamilyInviteQr(owner, qr)
	if err != nil {
		t.Fatal(err)
	}
	pending, err = applications.ApplyFamily(guest, &appv1.ApplyFamilyRequest{Token: code.Token, RequestId: "again"})
	if err != nil {
		t.Fatal(err)
	}
	review := &appv1.ReviewFamilyApplicationRequest{Id: pending.ApplicationId, ApplicationVersion: 1, RequestId: "review", Approve: new(true)}
	_, err = applications.ReviewFamilyApplication(owner, review)
	if errors.Reason(err) != "VERSION_CONFLICT" {
		t.Fatalf("旧版本审批应失败 %v", err)
	}
	review.ApplicationVersion = pending.ApplicationVersion
	var approved *appv1.ReviewFamilyApplicationResponse
	approved, err = applications.ReviewFamilyApplication(owner, review)
	if err != nil {
		t.Fatal(err)
	}
	_, err = applications.ReviewFamilyApplication(owner, review)
	if err != nil {
		t.Fatal(err)
	}
	_, err = student.GetChild(guest, &appv1.GetChildRequest{Id: child.Child.Id})
	if err != nil {
		t.Fatal(err)
	}
	_, err = student.UpdateChild(guest, &appv1.UpdateChildRequest{Id: child.Child.Id, DisplayName: "修改", GradeId: 1, Revision: 1})
	if err == nil {
		t.Fatal("受邀家长不能修改档案")
	}
	_, err = guardians.SetGuardianChildren(owner, &appv1.SetGuardianChildrenRequest{Id: id, MemberId: approved.MemberId})
	if err != nil {
		t.Fatal(err)
	}
	state, err = family.GetCurrentFamily(guest, &appv1.GetCurrentFamilyRequest{})
	if err != nil || state.GetFamily() == nil || len(state.GetFamily().Children) != 0 {
		t.Fatalf("撤权后仍应保留家庭 %v %v", state, err)
	}
	_, err = members.LeaveFamily(guest, &appv1.LeaveFamilyRequest{Id: id})
	if err != nil {
		t.Fatal(err)
	}
	_, err = family.CreateFamily(guest, create)
	if err != nil {
		t.Fatal(err)
	}
	_, err = family.DissolveFamily(owner, &appv1.DissolveFamilyRequest{Id: id, Name: create.Name, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	state, err = family.GetCurrentFamily(owner, &appv1.GetCurrentFamilyRequest{})
	if err != nil || state.Result != nil {
		t.Fatalf("解散后仍有关系 %v %v", state, err)
	}
}

// invitationTestKey 在隔离库中为二维码签名提供测试密钥。
type invitationTestKey struct{}

// Derive 返回隔离用的用途密钥，不访问本机运行配置。
func (invitationTestKey) Derive(context.Context, string) ([]byte, error) {
	return []byte("01234567890123456789012345678901"), nil
}

// relationUser 是底座账号表的最小测试投影。
type relationUser struct {
	ID, TenantID, DeletedAt int64
	NickName                string
}

// TableName 指定测试表与生产账号表同名。
func (relationUser) TableName() string { return "base_user" }

// relationContext 构造当前租户内互相独立的调用人。
func relationContext(t *testing.T, id int64) context.Context {
	t.Helper()
	a := authdata.UserTokenPayload{UserId: id, TenantId: 1, TenantCode: kitgorm.DefaultTenantCode, UserName: "account", RoleCode: "teacher"}
	return engine.ContextWithAuthClaims(t.Context(), a.MakeAuthClaims())
}

// relationStore 使用项目生成的真实模型和隔离内存库验证事务与授权。
func relationStore(t *testing.T) *data.Data {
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
	old := sdk.Runtime.GetKey()
	sdk.Runtime.SetKey(invitationTestKey{})
	t.Cleanup(func() {
		sdk.Runtime.SetKey(old)
		if closeErr := pool.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	for _, model := range data.Models() {
		stmt := &gorm.Statement{DB: db}
		err = stmt.Parse(model)
		if err != nil {
			t.Fatal(err)
		}
		stmt.Schema.FieldsByName["ID"].DataType = schema.Int
	}
	err = db.AutoMigrate(append(data.Models(), &relationUser{})...)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		err = db.Create(&relationUser{ID: int64(i + 1), TenantID: 1, NickName: "昵称"}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	err = db.Create(&models.SubjectGrade{ID: 1, TenantID: 1, Name: "一年级", Enabled: true}).Error
	if err != nil {
		t.Fatal(err)
	}
	err = db.Create(&models.SubjectInfo{ID: 1, TenantID: 1, Name: "数学", Enabled: true}).Error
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
