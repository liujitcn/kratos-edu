//go:build cgo

package app

import (
	"strings"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/admin"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestTeacherReportScope 验证跨学校、非任教学科、已撤销教师均无法读取班级，并且只返回汇总。
func TestTeacherReportScope(t *testing.T) {
	store := relationStore(t)
	ctx := relationContext(t, 1)
	q := store.Query(ctx)
	now := time.Now().UTC()
	err := q.ClassroomInfo.WithContext(ctx).Create(
		&models.ClassroomInfo{ID: 1, TenantID: 1, GradeID: 1, Name: "本班", Status: 1},
		&models.ClassroomInfo{ID: 2, TenantID: 2, GradeID: 1, Name: "外校", Status: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	m := q.ClassroomMember
	err = m.WithContext(ctx).Create(
		&models.ClassroomMember{ID: 1, TenantID: 1, ClassroomID: 1, TeacherID: 1, JoinedAt: now, Status: 1, ActiveSlot: 1},
		&models.ClassroomMember{ID: 2, TenantID: 2, ClassroomID: 2, TeacherID: 1, JoinedAt: now, Status: 1, ActiveSlot: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = q.ClassroomTeacherSubject.WithContext(ctx).Create(&models.ClassroomTeacherSubject{TenantID: 1, MemberID: 1, SubjectID: 1, GrantedAt: now, ActiveSlot: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ClassroomStudent.WithContext(ctx).Create(&models.ClassroomStudent{ID: 1, TenantID: 1, ClassroomID: 1, EnrolledAt: now, DisplayName: "学生姓名", RosterNo: "私人学号", Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkTask.WithContext(ctx).Create(
		&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: now, Status: 2},
		&models.HomeworkTask{ID: 2, TenantID: 1, ClassroomID: 1, SubjectID: 2, DueAt: now, Status: 2},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkRecipient.WithContext(ctx).Create(
		&models.HomeworkRecipient{ID: 1, TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 3},
		&models.HomeworkRecipient{ID: 2, TenantID: 1, HomeworkID: 2, RosterID: 1, Status: 3},
	)
	if err != nil {
		t.Fatal(err)
	}
	base := &biz.BaseCase{}
	c := NewReportClassSummaryCase(base, admin.NewReportClassSummaryCase(base, store))
	var desk *appv1.GetTeacherDeskResponse
	desk, err = c.GetTeacherDesk(ctx, &appv1.GetTeacherDeskRequest{SubjectId: new(int64(1))})
	if err != nil || desk.MissingCount != 1 || len(desk.Classes) != 1 || desk.Classes[0].Name != "本班" {
		t.Fatalf("任教范围异常 %v %v", desk, err)
	}
	for _, req := range []*appv1.GetTeacherDeskRequest{{ClassroomId: new(int64(2))}, {SubjectId: new(int64(2))}} {
		_, err = c.GetTeacherDesk(ctx, req)
		if !errors.IsForbidden(err) {
			t.Fatalf("不可将无权查询解释为零待办 %v", err)
		}
	}
	var report *appv1.GetTeacherReportResponse
	report, err = c.GetTeacherReport(ctx, &appv1.GetTeacherReportRequest{Id: 1})
	if err != nil || len(report.Tasks) != 1 || report.Tasks[0].TargetId != 1 || strings.Contains(report.String(), "学生姓名") || strings.Contains(report.String(), "私人学号") {
		t.Fatalf("报告应仅返回授权学科汇总 %v %v", report, err)
	}
	for _, req := range []*appv1.GetTeacherReportRequest{{Id: 2}, {Id: 1, SubjectId: new(int64(2))}} {
		_, err = c.GetTeacherReport(ctx, req)
		if !errors.IsForbidden(err) {
			t.Fatalf("不可查询其他学校或学科 %v", err)
		}
	}
	_, err = c.GetTeacherReport(ctx, &appv1.GetTeacherReportRequest{Id: 1, TargetId: new(int64(1))})
	if !errors.IsBadRequest(err) {
		t.Fatalf("作业和考试可能同号，不能只指定任务编号 %v", err)
	}
	_, err = m.WithContext(ctx).Where(m.ID.Eq(1)).UpdateSimple(m.Status.Value(2), m.ActiveSlot.Value(0))
	if err != nil {
		t.Fatal(err)
	}
	desk, err = c.GetTeacherDesk(ctx, &appv1.GetTeacherDeskRequest{})
	if err != nil || len(desk.Classes) != 0 {
		t.Fatalf("撤权后应显示空范围 %v %v", desk, err)
	}
	_, err = c.GetTeacherReport(ctx, &appv1.GetTeacherReportRequest{Id: 1})
	if !errors.IsForbidden(err) {
		t.Fatalf("撤权后不能读班级汇总 %v", err)
	}
}
