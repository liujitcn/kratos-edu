//go:build cgo

package admin

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/sdk"
	"gorm.io/gorm"
)

// TestClassroomPermissions 验证建班、同名学生、跨家长复用关系与独立撤权。
func TestClassroomPermissions(t *testing.T) {
	store := relationStore(t)
	ctx, other := relationContext(t, 1), relationContext(t, 2)
	base := &biz.BaseCase{}
	rooms, roster, invites := NewClassroomInfoCase(base, store), NewClassroomStudentCase(base, store), NewClassroomInviteCase(base, store)
	applications := NewClassroomApplicationCase(base, store)
	guardians := NewClassroomGuardianCase(base, store)
	created, err := rooms.CreateClassroomInfo(ctx, &adminv1.CreateClassroomInfoRequest{Name: "一班", GradeId: 1, SubjectIds: []int64{1}, IsHeadTeacher: true})
	if err != nil {
		t.Fatal(err)
	}
	room := created.Classroom
	var page *adminv1.PageClassroomInfoResponse
	page, err = rooms.PageClassroomInfo(ctx, &adminv1.PageClassroomInfoRequest{SubjectId: new(int64(1)), IsHeadTeacher: new(true)})
	if err != nil || len(page.Items) != 1 || page.Total != 1 {
		t.Fatalf("我的班级 %v %v", page, err)
	}
	_, err = roster.PageRoster(other, &adminv1.PageRosterRequest{Id: room.Id})
	if err == nil {
		t.Fatal("非成员读取了花名册")
	}
	add := &adminv1.AddRosterStudentRequest{Id: room.Id, RosterNo: "001", DisplayName: "小安"}
	var first *adminv1.AddRosterStudentResponse
	first, err = roster.AddRosterStudent(ctx, add)
	if err != nil {
		t.Fatal(err)
	}
	_, err = roster.AddRosterStudent(ctx, add)
	if errors.Reason(err) != "ROSTER_CONFLICT" {
		t.Fatalf("重复编号应冲突 %v", err)
	}
	add.RosterNo = "002"
	var second *adminv1.AddRosterStudentResponse
	second, err = roster.AddRosterStudent(ctx, add)
	if err != nil {
		t.Fatal(err)
	}
	var qr *adminv1.GetClassroomInviteQrResponse
	qr, err = invites.GetClassroomInviteQr(ctx, &adminv1.GetClassroomInviteQrRequest{Id: room.Id, Purpose: 1})
	if err != nil {
		t.Fatal(err)
	}
	q := store.Query(ctx)
	err = q.FamilyGroup.WithContext(ctx).Create(&models.FamilyGroup{ID: 1, TenantID: 1, Status: 1, OwnerID: 2})
	if err != nil {
		t.Fatal(err)
	}
	err = q.StudentProfile.WithContext(ctx).Create(&models.StudentProfile{ID: 1, TenantID: 1, FamilyID: 1, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	review := &adminv1.ReviewClassroomApplicationsRequest{Id: room.Id}
	for _, id := range []int64{2, 3, 4} {
		err = q.FamilyMember.WithContext(ctx).Create(&models.FamilyMember{ID: id, TenantID: 1, FamilyID: 1, UserID: id, Status: 1, ActiveSlot: 1})
		if err != nil {
			t.Fatal(err)
		}
		err = q.FamilyGuardian.WithContext(ctx).Create(&models.FamilyGuardian{ID: id, TenantID: 1, FamilyID: 1, MemberID: id, StudentID: 1, GuardianID: id, ActiveSlot: 1})
		if err != nil {
			t.Fatal(err)
		}
		err = q.ClassroomApplication.WithContext(ctx).Create(&models.ClassroomApplication{ID: id, TenantID: 1, ClassroomID: room.Id, InviteID: qr.InviteId, Purpose: 1, ApplicantID: id, StudentID: 1, ClaimedName: "小安", Status: 1, VersionNo: 1, ActiveSlot: 1, ExpiresAt: time.Now().Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		decision := &adminv1.ApplicationDecision{ApplicationId: id, ApplicationVersion: 1, Approve: new(true), RosterId: &first.RosterId, RequestId: strconv.FormatInt(id, 10)}
		if id == 4 {
			decision.RosterId = &second.RosterId
		}
		review.Decisions = append(review.Decisions, decision)
	}
	var outcomes *adminv1.ReviewClassroomApplicationsResponse
	outcomes, err = applications.ReviewClassroomApplications(ctx, review)
	if err != nil || len(outcomes.Items) != 3 || outcomes.Items[0].Status != 2 || outcomes.Items[1].Status != 2 || outcomes.Items[2].ErrorReason != "ROSTER_CONFLICT" {
		t.Fatalf("独立批量审批 %v %v", outcomes, err)
	}
	var linked *adminv1.PageRosterResponse
	linked, err = roster.PageRoster(ctx, &adminv1.PageRosterRequest{Id: room.Id, Linked: new(true)})
	if err != nil || len(linked.Items) != 1 || linked.Items[0].GuardianCount != 2 {
		t.Fatalf("名册关联数 %v %v", linked, err)
	}
	_, err = guardians.RevokeClassroomGuardian(ctx, &adminv1.RevokeClassroomGuardianRequest{Id: outcomes.Items[0].LinkId, Reason: "家长主动申请"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = relations.LinkedGuardian(ctx, q, 1, 2, first.RosterId)
	if err == nil {
		t.Fatal("已撤销的家长仍可查看")
	}
	_, err = relations.LinkedGuardian(ctx, q, 1, 3, first.RosterId)
	if err != nil {
		t.Fatal(err)
	}
	_, err = roster.TransferOut(ctx, &adminv1.TransferOutRequest{Id: first.RosterId, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = relations.LinkedGuardian(ctx, q, 1, 3, first.RosterId)
	if err == nil {
		t.Fatal("转出后仍可查看")
	}
	_, err = rooms.DissolveClassroomInfo(ctx, &adminv1.DissolveClassroomInfoRequest{Id: room.Id, Name: room.Name, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = rooms.GetClassroomInfo(ctx, &adminv1.GetClassroomInfoRequest{Id: room.Id})
	if err == nil {
		t.Fatal("解散后仍可进入班级")
	}
	page, err = rooms.PageClassroomInfo(ctx, &adminv1.PageClassroomInfoRequest{SubjectId: new(int64(1)), IsHeadTeacher: new(true), Status: new(commonv1.Status(2))})
	if err != nil || len(page.Items) != 1 || len(page.Items[0].SubjectIds) != 1 || page.Items[0].SubjectIds[0] != 1 {
		t.Fatalf("解散班级应能按解散前的学科和身份查阅历史 %v %v", page, err)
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
	store := newCatalogStore(t)
	db := store.Query(t.Context()).FamilyMember.WithContext(t.Context()).UnderlyingDB().Session(&gorm.Session{NewDB: true})
	old := sdk.Runtime.GetKey()
	sdk.Runtime.SetKey(invitationTestKey{})
	t.Cleanup(func() { sdk.Runtime.SetKey(old) })
	err := db.AutoMigrate(&relationUser{}, &classroomCampusFixture{})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Create(&classroomCampusFixture{ID: 1, TenantID: 1, Name: "主校区", Status: 1}).Error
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
	return store
}
