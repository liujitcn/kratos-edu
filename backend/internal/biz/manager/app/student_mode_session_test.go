//go:build cgo

package app

import (
	"context"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	"github.com/liujitcn/kratos-kit/auth/authn/engine/jwt"
	"github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/cache"
	"github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/sdk"
	"google.golang.org/grpc/metadata"
	gormdb "gorm.io/gorm"
)

// TestStudyModeIsolation 验证成人两台设备独立、底座会话令牌续期和退出复验。
func TestStudyModeIsolation(t *testing.T) {
	store := relationStore(t)
	manager, user, phone, laptop, device := studyDevices(t)
	base := &biz.BaseCase{}
	family, student, mode := NewFamilyGroupCase(base, store), NewStudentProfileCase(base, store), NewStudentModeSessionCase(base, store)
	group, err := family.CreateFamily(device(phone), &appv1.CreateFamilyRequest{Name: "家庭", Timezone: "Asia/Shanghai", RequestId: "mode"})
	if err != nil {
		t.Fatal(err)
	}
	var child *appv1.CreateChildResponse
	child, err = student.CreateChild(device(phone), &appv1.CreateChildRequest{FamilyId: group.Family.Id, DisplayName: "小安", GradeId: 1})
	if err != nil {
		t.Fatal(err)
	}
	open := &appv1.OpenStudyModeRequest{Learner: &appv1.OpenStudyModeRequest_StudentId{StudentId: child.Child.Id}}
	_, err = mode.OpenStudyMode(device(phone), open)
	if err != nil {
		t.Fatal(err)
	}
	var renewed string
	renewed, err = manager.GenerateAccessTokenForSession(user, "phone")
	if err != nil {
		t.Fatal(err)
	}
	var current *appv1.GetStudyModeResponse
	for _, value := range []string{phone, renewed} {
		current, err = mode.GetStudyMode(device(value), &appv1.GetStudyModeRequest{})
		if err != nil || !current.Active || current.LearnerId != child.Child.Id {
			t.Fatalf("续期后学习身份错误 %v %v", current, err)
		}
	}
	current, err = mode.GetStudyMode(device(laptop), &appv1.GetStudyModeRequest{})
	if err != nil || current.Active {
		t.Fatalf("其他设备受到影响 %v %v", current, err)
	}
	_, err = mode.EndStudyMode(device(renewed), &appv1.EndStudyModeRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if manager.IsAccessTokenValid(1, phone) || manager.IsAccessTokenValid(1, renewed) || !manager.IsAccessTokenValid(1, laptop) {
		t.Fatal("结束后仅当前设备的底座会话应失效")
	}
	_, err = mode.OpenStudyMode(device(laptop), open)
	if err != nil {
		t.Fatal(err)
	}
	g := store.Query(t.Context()).FamilyGuardian
	_, err = g.WithContext(t.Context()).Where(g.TenantID.Eq(1), g.GuardianID.Eq(1), g.StudentID.Eq(child.Child.Id)).UpdateSimple(g.ActiveSlot.Null())
	if err != nil {
		t.Fatal(err)
	}
	_, err = mode.GetStudyMode(device(laptop), &appv1.GetStudyModeRequest{})
	if err == nil || manager.IsAccessTokenValid(1, laptop) {
		t.Fatal("学习授权已失效，原设备须重新登录")
	}
}

// TestSchoolExamWindow 验证老师交出设备前按考生独立核对普通考试和补考的时段与次数。
func TestSchoolExamWindow(t *testing.T) {
	ctx := t.Context()
	q := relationStore(t).Query(ctx)
	db := q.ClassroomInfo.WithContext(ctx).UnderlyingDB().Session(&gormdb.Session{NewDB: true})
	now := time.Now().UTC().Truncate(time.Second)
	exam := &models.ExamSession{ID: 1, TenantID: 1, ClassroomID: 1, PaperID: 1, Status: 2, Mode: 2, StartsAt: now.Add(-2 * time.Hour), EndsAt: now.Add(time.Hour), MaxAttempts: 2}
	candidate := &models.ExamCandidate{ID: 1, TenantID: 1, SessionID: 1, RosterID: 1, Status: 1, ExtraAttempts: 1, MakeupStart: new(now.Add(2 * time.Hour)), MakeupEnd: new(now.Add(3 * time.Hour))}
	var err error
	for _, row := range []any{
		&models.ClassroomInfo{ID: 1, TenantID: 1, Status: 1},
		&models.ClassroomStudent{ID: 1, TenantID: 1, ClassroomID: 1, Status: 1},
		&models.ClassroomMember{ID: 1, TenantID: 1, ClassroomID: 1, TeacherID: 1, Status: 1, ActiveSlot: 1},
		&models.ClassroomTeacherSubject{ID: 1, TenantID: 1, MemberID: 1, SubjectID: 1, ActiveSlot: 1},
		&models.ExamPaper{ID: 1, TenantID: 1, SubjectID: 1}, exam, candidate,
	} {
		err = db.Create(row).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, actor int64, want time.Time) {
		t.Helper()
		var got time.Time
		got, err = relations.SchoolTask(ctx, q, 1, actor, 1, commonv1.TaskKind_TASK_KIND_EXAM, 1)
		if want.IsZero() && !errors.IsForbidden(err) || !want.IsZero() && (err != nil || !got.Equal(want)) {
			t.Fatalf("%s，实际截止时间 %v，预期 %v，错误 %v", name, got, want, err)
		}
	}
	check("提前授权不改变考试时段", 1, exam.EndsAt)
	check("非任课教师不可开考", 2, time.Time{})
	candidate.UsedAttempts = 2
	err = db.Save(candidate).Error
	if err != nil {
		t.Fatal(err)
	}
	check("普通考试不可提前使用补考次数", 1, time.Time{})
	exam.EndsAt = now.Add(-time.Hour)
	err = db.Save(exam).Error
	if err != nil {
		t.Fatal(err)
	}
	check("补考尚未开始", 1, time.Time{})
	candidate.MakeupStart, candidate.UsedAttempts = new(now.Add(-time.Minute)), 0
	err = db.Save(candidate).Error
	if err != nil {
		t.Fatal(err)
	}
	check("缺考后进入补考", 1, *candidate.MakeupEnd)
	err = db.Create(&models.AnswerAttempt{TenantID: 1, SourceKind: 3, SourceID: 1, RoundNo: 1, Purpose: 4}).Error
	if err != nil {
		t.Fatal(err)
	}
	candidate.Status, candidate.UsedAttempts = 2, 1
	err = db.Save(candidate).Error
	if err != nil {
		t.Fatal(err)
	}
	check("补考作答中允许续答", 1, *candidate.MakeupEnd)
	candidate.Status = 3
	err = db.Save(candidate).Error
	if err != nil {
		t.Fatal(err)
	}
	check("缺考次数不可用于补考", 1, time.Time{})
}

// studyDevices 创建同一家长的两个独立设备会话并在用例结束时恢复缓存。
func studyDevices(t *testing.T) (*data.UserToken, *data.UserTokenPayload, string, string, func(string) context.Context) {
	t.Helper()
	memory, cleanup, err := cache.NewCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	previous := sdk.Runtime.GetCache()
	sdk.Runtime.SetCache(memory)
	t.Cleanup(func() { sdk.Runtime.SetCache(previous); cleanup() })
	var authenticator engine.Authenticator
	authenticator, err = jwt.NewAuthenticator(jwt.WithSigningMethod("HS256"), jwt.WithKey([]byte("01234567890123456789012345678901")))
	if err != nil {
		t.Fatal(err)
	}
	manager := data.NewUserToken(memory, authenticator, "uat_", "urt_", time.Hour, 24*time.Hour)
	user := &data.UserTokenPayload{UserId: 1, TenantId: 1, UserName: "测试家长", TenantCode: gorm.DefaultTenantCode}
	var phone, laptop string
	phone, _, err = manager.GenerateTokenForSession(user, "phone")
	if err != nil {
		t.Fatal(err)
	}
	laptop, _, err = manager.GenerateTokenForSession(user, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	device := func(value string) context.Context {
		ctx := engine.ContextWithAuthClaims(t.Context(), user.MakeAuthClaims())
		return metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer "+value))
	}
	return manager, user, phone, laptop, device
}
