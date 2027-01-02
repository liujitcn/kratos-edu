//go:build cgo

package app

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestReviewAssessment 验证主观错题交卷后恢复原答卷、自评校验与幂等调度。
func TestReviewAssessment(t *testing.T) {
	store := relationStore(t)
	_, _, phone, laptop, device := studyDevices(t)
	ctx := device(phone)
	base := &biz.BaseCase{}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	group, err := NewFamilyGroupCase(base, store).CreateFamily(ctx, &appv1.CreateFamilyRequest{Name: "家庭", Timezone: "Asia/Shanghai", RequestId: "family"})
	must(err)
	var child *appv1.CreateChildResponse
	child, err = NewStudentProfileCase(base, store).CreateChild(ctx, &appv1.CreateChildRequest{FamilyId: group.Family.Id, DisplayName: "学生", GradeId: 1})
	must(err)
	q := store.Query(ctx)
	now := time.Now().UTC()
	must(q.PracticePlan.WithContext(ctx).Create(&models.PracticePlan{ID: 1, TenantID: 1, StudentID: child.Child.Id, SubjectID: 1, Status: 1, StartDate: now, PointIds: "[1]", Selection: "{}"}))
	must(q.PracticeSession.WithContext(ctx).Create(&models.PracticeSession{ID: 1, TenantID: 1, PlanID: 1, Status: 3, StudyDate: now}))
	must(q.PracticeItem.WithContext(ctx).Create(&models.PracticeItem{TenantID: 1, SessionID: 1, Seq: 2, MaxScore: 100, Snapshot: `{"kind":5,"stem":"说明原因","answer_key":["参考答案"],"rubric":"评价要点"}`}))
	must(q.AnswerAttempt.WithContext(ctx).Create(&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 1, SourceID: 1, RoundNo: 1, Status: 3, StartedAt: now, SubmittedAt: &now}))
	must(q.AnswerItem.WithContext(ctx).Create(&models.AnswerItem{ID: 1, TenantID: 1, AttemptID: 1, Seq: 2, Verdict: 2, Response: `["原回答"]`}))
	must(q.ReviewMistake.WithContext(ctx).Create(&models.ReviewMistake{ID: 1, TenantID: 1, LearnerKind: 1, LearnerID: child.Child.Id, AnswerItemID: 1, Status: 1, OpenedAt: now}))
	must(q.ReviewPlan.WithContext(ctx).Create(&models.ReviewPlan{ID: 1, TenantID: 1, MistakeID: 1, NextDueAt: new(now.Add(-time.Hour)), Status: 1, Revision: 1}))

	mode := NewStudentModeSessionCase(base, store)
	open := &appv1.OpenStudyModeRequest{Learner: &appv1.OpenStudyModeRequest_StudentId{StudentId: child.Child.Id}}
	_, err = mode.OpenStudyMode(ctx, open)
	must(err)
	c := NewAnswerAttemptCase(base, store)
	start := &appv1.StartAttemptRequest{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_ReviewPlanId{ReviewPlanId: 1}}, RequestId: "start"}
	var sheet *appv1.StartAttemptResponse
	sheet, err = c.StartAttempt(ctx, start)
	must(err)
	if sheet.PendingReview || len(sheet.Items) != 1 || sheet.Items[0].Seq != 1 || sheet.Items[0].Stem != "说明原因" {
		t.Fatal(sheet)
	}
	var saved *appv1.SaveResponseResponse
	saved, err = NewAnswerItemCase(base, store).SaveResponse(ctx, &appv1.SaveResponseRequest{Id: sheet.AttemptId, Revision: sheet.Revision, Seq: 1, Response: []string{"复习回答"}})
	must(err)
	var result *appv1.SubmitAttemptResponse
	result, err = c.SubmitAttempt(ctx, &appv1.SubmitAttemptRequest{Id: sheet.AttemptId, Revision: saved.Revision, RequestId: "submit"})
	must(err)
	f := result.Feedback
	if f.Status != 2 || f.ScoreVisible || len(f.Items) != 1 || f.Items[0].Verdict != 4 || f.Items[0].Feedback != "评价要点" {
		t.Fatal(f)
	}
	start.RequestId = "resume"
	sheet, err = c.StartAttempt(ctx, start)
	must(err)
	if !sheet.PendingReview || sheet.AttemptId != f.AttemptId || sheet.Revision != f.Revision || len(sheet.Items) != 0 {
		t.Fatalf("未恢复原卷 %v", sheet)
	}
	mark := &appv1.SubmitAttemptRequest{Id: f.AttemptId, Revision: f.Revision, RequestId: "grade", ReviewVerdict: new(commonv1.AnswerVerdict(3)), ReviewScore: new(int32(100))}
	_, err = c.SubmitAttempt(ctx, mark)
	if err == nil {
		t.Fatal("部分正确不得给满分")
	}
	mark.ReviewScore = new(int32(50))
	_, err = c.SubmitAttempt(device(laptop), mark)
	if err == nil {
		t.Fatal("家长不能在其他设备直接补评")
	}
	_, err = mode.OpenStudyMode(device(laptop), open)
	must(err)
	start.RequestId = "takeover"
	_, err = c.StartAttempt(device(laptop), start)
	if err == nil {
		t.Fatal("原会话仍有效时不能接管待自评答卷")
	}
	_, err = mode.EndStudyMode(ctx, &appv1.EndStudyModeRequest{})
	must(err)
	ctx = device(laptop)
	sheet, err = c.StartAttempt(ctx, start)
	must(err)
	if !sheet.PendingReview || sheet.AttemptId != f.AttemptId || sheet.Revision <= mark.Revision {
		t.Fatalf("原会话结束后须恢复原卷并增加版本 %v", sheet)
	}
	_, err = c.SubmitAttempt(ctx, mark)
	if err == nil {
		t.Fatal("接管后不能使用旧版本补评")
	}
	mark.Revision = sheet.Revision
	for range 2 {
		result, err = c.SubmitAttempt(ctx, mark)
		must(err)
		f = result.Feedback
		if f.Status != 3 || f.GetTotalScore() != 50 || len(f.Items) != 1 || len(f.Items[0].GetQuestion().GetResponse()) != 1 || f.Items[0].Question.Response[0] != "复习回答" {
			t.Fatal(f)
		}
	}
	var count int64
	count, err = q.ReviewRecord.WithContext(ctx).Count()
	must(err)
	var plan *models.ReviewPlan
	plan, err = q.ReviewPlan.WithContext(ctx).First()
	must(err)
	if count != 1 || plan.Revision != 2 || plan.NextDueAt == nil || !plan.NextDueAt.After(now) {
		t.Fatalf("重复结算或未推进计划 %d %v", count, plan)
	}
}
