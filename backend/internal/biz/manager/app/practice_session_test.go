//go:build cgo

package app

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestOnlinePracticeAssessment 验证混合练习复用原答卷，客观题不可改写，主观题可单独自评或由家长确认。
func TestOnlinePracticeAssessment(t *testing.T) {
	for _, self := range []bool{true, false} {
		ctx, store := relationContext(t, 1), relationStore(t)
		q := store.Query(ctx)
		base := &biz.BaseCase{}
		family, err := NewFamilyGroupCase(base, store).CreateFamily(ctx, &appv1.CreateFamilyRequest{Name: "测试", Timezone: "Asia/Shanghai", RequestId: "family"})
		if err != nil {
			t.Fatal(err)
		}
		var kid *appv1.CreateChildResponse
		kid, err = NewStudentProfileCase(base, store).CreateChild(ctx, &appv1.CreateChildRequest{FamilyId: family.Family.Id, DisplayName: "学生", GradeId: 1})
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		err = q.PracticePlan.WithContext(ctx).Create(&models.PracticePlan{ID: 1, TenantID: 1, StudentID: kid.Child.Id, SubjectID: 1, ItemCount: 2, Status: 1, StartDate: now, PointIds: "[1]"})
		if err != nil {
			t.Fatal(err)
		}
		err = q.PracticeSession.WithContext(ctx).Create(&models.PracticeSession{ID: 1, TenantID: 1, PlanID: 1, StudyDate: now, Status: 2, Revision: 2})
		if err != nil {
			t.Fatal(err)
		}
		err = q.PracticeItem.WithContext(ctx).Create(
			&models.PracticeItem{TenantID: 1, SessionID: 1, Seq: 1, MaxScore: 100, Snapshot: `{"kind":4,"stem":"1+1","answer_key":["2"],"point_ids":[1]}`},
			&models.PracticeItem{TenantID: 1, SessionID: 1, Seq: 2, MaxScore: 100, Snapshot: `{"kind":5,"stem":"说明原因","answer_key":["参考答案"],"rubric":"评价要点","point_ids":[1]}`})
		if err != nil {
			t.Fatal(err)
		}
		a := &models.AnswerAttempt{TenantID: 1, ActorID: 1, SourceKind: 1, SourceID: 1, Purpose: 1, RoundNo: 1, Channel: 1, Status: 1, StartedAt: now, Revision: 1}
		if err = q.AnswerAttempt.WithContext(ctx).Create(a); err != nil {
			t.Fatal(err)
		}
		err = q.AnswerItem.WithContext(ctx).Create(
			&models.AnswerItem{TenantID: 1, AttemptID: a.ID, Seq: 1, Response: `["2"]`},
			&models.AnswerItem{TenantID: 1, AttemptID: a.ID, Seq: 2, Response: `["原回答"]`})
		if err != nil {
			t.Fatal(err)
		}
		var src *assessment.Source
		src, err = assessment.Load(ctx, q, 1, 1, 1, false)
		if err != nil {
			t.Fatal(err)
		}
		if err = src.Settle(ctx, q, a, now); err != nil {
			t.Fatal(err)
		}
		c := NewPracticeSessionCase(base, store)
		get := &appv1.GetPracticeSessionRequest{Id: 1}
		var detail *appv1.GetPracticeSessionResponse
		detail, err = c.GetPracticeSession(ctx, get)
		if err != nil || detail.Session.Status != 4 || len(detail.Results) != 2 || detail.Results[0].GetScore() != 100 || detail.Results[1].Verdict != 4 || detail.Results[1].Feedback != "评价要点" {
			t.Fatalf("待评结果错误 %v %v", detail, err)
		}
		req := &appv1.RecordPracticeResultRequest{Id: 1, Revision: detail.Session.Revision, RequestId: "mark", SelfAssessed: self, Items: []*appv1.PracticeMark{{Seq: 1, Verdict: 2}}}
		_, err = c.RecordPracticeResult(ctx, req)
		if err == nil {
			t.Fatal("不应允许覆盖客观题")
		}
		req.Items[0] = &appv1.PracticeMark{Seq: 2, Verdict: 3, Score: new(int32(50)), Response: []string{"改写"}}
		_, err = c.RecordPracticeResult(relationContext(t, 2), req)
		if err == nil {
			t.Fatal("禁止跨家庭评分")
		}
		for range 2 {
			var result *appv1.RecordPracticeResultResponse
			result, err = c.RecordPracticeResult(ctx, req)
			if err != nil || result.AttemptId != a.ID || result.FormalCount != 1 || result.SelfCount+result.GuardianCount != 1 || self != (result.SelfCount == 1) {
				t.Fatalf("评价或幂等重放错误 %v %v", result, err)
			}
		}
		detail, err = c.GetPracticeSession(ctx, get)
		if err != nil || detail.Session.Status != 3 || len(detail.Results) != 2 || detail.Results[0].GetScore() != 100 || detail.Results[1].GetScore() != 50 || detail.Results[1].Question.Response[0] != "原回答" {
			t.Fatalf("终评结果错误 %v %v", detail, err)
		}
		req.RequestId, req.Revision = "again", detail.Session.Revision
		_, err = c.RecordPracticeResult(ctx, req)
		if err == nil {
			t.Fatal("不能重复评价已完成的练习")
		}
		var weekly *appv1.GetWeeklyReportResponse
		weekly, err = NewReportWeeklyCase(base, store).GetWeeklyReport(ctx, &appv1.GetWeeklyReportRequest{StudentId: kid.Child.Id})
		if err != nil || weekly.Metrics.SelfCount != 1 || weekly.Metrics.SampleCount != 1 || weekly.Metrics.CorrectCount != 1 {
			t.Fatalf("混合练习应分别统计 %v %v", weekly, err)
		}
	}
}
