//go:build cgo

package app

import (
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
)

// TestExamForDay 验证正常考试和补考跨日、同日以及交卷进度互相独立。
func TestExamForDay(t *testing.T) {
	ctx := t.Context()
	scope := &assessment.Scope{Q: relationStore(t).Query(ctx), TenantID: 1}
	day := time.Date(2026, 12, 30, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	start := day.Add(8 * time.Hour)
	end := start.Add(time.Hour)
	next := day.AddDate(0, 0, 1)
	c := &models.ExamCandidate{ID: 1, TenantID: 1, Status: 4, MakeupStart: new(start.AddDate(0, 0, 1)), MakeupEnd: new(end.AddDate(0, 0, 1))}
	src := &assessment.Source{TenantID: 1, Kind: 3, ID: 1, Candidate: c, Exam: &models.ExamSession{StartsAt: start, EndsAt: end, Status: 2}}
	err := scope.Q.AnswerAttempt.WithContext(ctx).Create(&models.AnswerAttempt{TenantID: 1, SourceKind: 3, SourceID: 1, Purpose: 1, RoundNo: 1, Status: 3, StartedAt: start, SubmittedAt: new(start.Add(15 * time.Minute))})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		day, now, due time.Time
		status        int32
		sameDay       bool
	}{
		{day, end, end, 4, false},
		{next, end, *c.MakeupEnd, 1, false},
		{next, next.Add(12 * time.Hour), *c.MakeupEnd, 5, false},
		{day, start.Add(30 * time.Minute), end, 4, true},
		{day, end, end.Add(2 * time.Hour), 1, true},
	} {
		if tc.sameDay {
			c.MakeupStart, c.MakeupEnd = new(end.Add(time.Hour)), new(end.Add(2*time.Hour))
		}
		var item *appv1.TodayItem
		item, err = examForDay(ctx, scope, src, tc.day, tc.now)
		if err != nil || item == nil || item.DueAt != relations.Stamp(tc.due) || item.Status != tc.status || item.Completed != (tc.status == 4) {
			t.Fatalf("考试窗口错误 %v %v %v", tc, item, err)
		}
	}
}

// TestChildTaskScope 按当前家庭授权和家庭日历查询，旧授权不能在重新加入后恢复。
func TestChildTaskScope(t *testing.T) {
	ctx := relationContext(t, 1)
	store := relationStore(t)
	q := store.Query(ctx)
	base := &biz.BaseCase{}
	day := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	due := day.Add(6 * time.Hour)
	records := []any{
		&models.FamilyGroup{ID: 1, TenantID: 1, OwnerID: 1, Status: 1, Timezone: "Asia/Shanghai"},
		&models.FamilyMember{ID: 1, TenantID: 1, FamilyID: 1, UserID: 1, Status: 1, ActiveSlot: 1},
		&models.StudentProfile{ID: 1, TenantID: 1, FamilyID: 1, Status: 1},
		&models.FamilyGuardian{ID: 2, TenantID: 1, FamilyID: 1, MemberID: 1, StudentID: 1, GuardianID: 1, ActiveSlot: 1},
		&models.ClassroomInfo{ID: 1, TenantID: 1, Status: 1},
		&models.ClassroomStudent{ID: 1, TenantID: 1, ClassroomID: 1, Status: 1},
		&models.ClassroomStudentLink{ID: 1, TenantID: 1, ClassroomID: 1, RosterID: 1, StudentID: 1, ActiveSlot: 1},
		&models.ClassroomGuardian{ID: 1, TenantID: 1, LinkID: 1, FamilyGuardianID: 1, GuardianID: 1, ActiveSlot: 1},
		&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, Title: "作业", Status: 2, ReleaseFlags: 7, PublishedAt: &day, DueAt: due},
		&models.HomeworkRecipient{ID: 1, TenantID: 1, RosterID: 1, HomeworkID: 1, Status: 3, RoundNo: 1},
		&models.ExamPaper{ID: 1, TenantID: 1, SubjectID: 1},
		&models.ExamSession{ID: 1, TenantID: 1, ClassroomID: 1, PaperID: 1, Title: "考试", Status: 2, StartsAt: due, EndsAt: due.Add(time.Hour)},
		&models.ExamCandidate{ID: 1, TenantID: 1, RosterID: 1, SessionID: 1, Status: 1},
	}
	db := q.ClassroomGuardian.WithContext(ctx).UnderlyingDB().Session(&gorm.Session{NewDB: true})
	var err error
	for _, record := range records {
		if err = db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	report := NewReportMasteryCase(base, store, NewPracticePlanCase(base, store), NewReviewPlanCase(base, store))
	date := "2026-12-31"
	request := &appv1.GetTodayRequest{StudentId: 1, Date: date}
	var today *appv1.GetTodayResponse
	today, err = report.GetToday(ctx, request)
	if err != nil || len(today.Items) != 0 {
		t.Errorf("已失效授权仍可查看今日任务 %v %v", today, err)
	}
	var classes *appv1.ListChildClassroomsResponse
	classes, err = NewClassroomStudentLinkCase(base, store).ListChildClassrooms(ctx, &appv1.ListChildClassroomsRequest{StudentId: 1})
	if err != nil || len(classes.Items) != 0 {
		t.Errorf("已失效授权仍可查看班级 %v %v", classes, err)
	}
	g := q.ClassroomGuardian
	_, err = g.WithContext(ctx).Where(g.ID.Eq(1)).UpdateSimple(g.FamilyGuardianID.Value(2))
	if err != nil {
		t.Fatal(err)
	}
	today, err = report.GetToday(ctx, request)
	if err != nil || len(today.Items) != 2 || today.Items[0].Title != "作业" || today.Items[1].Title != "考试" {
		t.Fatalf("家庭日期任务错误 %v %v", today, err)
	}
	homework := NewHomeworkRecipientCase(base, store)
	var work *appv1.PageChildHomeworkResponse
	work, err = homework.PageChildHomework(ctx, &appv1.PageChildHomeworkRequest{StudentId: 1, Date: &date})
	if err != nil || len(work.Items) != 1 {
		t.Errorf("作业日期筛选与今日不一致 %v %v", work, err)
	}
	exams := NewExamCandidateCase(base, store)
	var sessions *appv1.PageChildExamsResponse
	sessions, err = exams.PageChildExams(ctx, &appv1.PageChildExamsRequest{StudentId: 1, Date: &date})
	if err != nil || len(sessions.Items) != 1 {
		t.Errorf("考试日期筛选与今日不一致 %v %v", sessions, err)
	}
	r, c := q.HomeworkRecipient, q.ExamCandidate
	// 次日才完成订正时，首交日统计完成率，次日统计实际订正次数。
	corrected := due.AddDate(0, 0, 1)
	_, err = r.WithContext(ctx).Where(r.ID.Eq(1)).UpdateSimple(r.Status.Value(6), r.RoundNo.Value(2), r.FirstSubmittedAt.Value(due), r.CorrectionSeqs.Value("[1]"))
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []any{
		&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 2, SourceID: 1, Purpose: 3, RoundNo: 2, StartedAt: corrected, SubmittedAt: &corrected, GradingVersion: 1, Status: 3},
		&models.AnswerGrading{ID: 1, TenantID: 1, AttemptID: 1, VersionNo: 1, Method: 2, ItemResults: "[]", GradedAt: corrected},
		&models.AnswerItem{ID: 1, TenantID: 1, AttemptID: 1, Seq: 1, Response: "[]", Verdict: 1},
	} {
		if err = db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, check := range []struct {
		date                             string
		assigned, completed, corrections int32
	}{{date, 1, 1, 0}, {"2027-01-01", 0, 0, 1}, {"2027-01-02", 0, 0, 0}} {
		var result *appv1.GetChildReportResponse
		result, err = report.GetChildReport(ctx, &appv1.GetChildReportRequest{StudentId: 1, StartDate: check.date, EndDate: check.date})
		if err != nil || result.Metrics.CorrectionAssignedCount != check.assigned || result.Metrics.CorrectionCompletedCount != check.completed || result.Metrics.CorrectionCount != check.corrections {
			t.Fatalf("家庭跨期订正统计错误 %s %v %v", check.date, result, err)
		}
	}
	_, err = r.WithContext(ctx).Where(r.ID.Eq(1)).UpdateSimple(r.Status.Value(7))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.WithContext(ctx).Where(c.ID.Eq(1)).UpdateSimple(c.Status.Value(6))
	if err != nil {
		t.Fatal(err)
	}
	_, err = homework.GetChildHomework(ctx, &appv1.GetChildHomeworkRequest{Id: 1})
	if !errors.IsForbidden(err) {
		t.Errorf("取消接收后仍可打开作业 %v", err)
	}
	_, err = exams.GetExamFeedback(ctx, &appv1.GetExamFeedbackRequest{Id: 1})
	if !errors.IsForbidden(err) {
		t.Errorf("取消资格后仍可打开考试 %v", err)
	}
}
