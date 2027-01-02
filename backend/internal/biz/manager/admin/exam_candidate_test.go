//go:build cgo

package admin

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestCandidateWindows 核对正常考试、补考的可交接次数和缺考统计。
func TestCandidateWindows(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	base := &biz.BaseCase{}
	now := time.Now().UTC()
	err := q.ExamPaper.WithContext(ctx).Create(&models.ExamPaper{ID: 1, TenantID: 1, SubjectID: 1, TotalScore: 100})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ExamSession.WithContext(ctx).Create(
		&models.ExamSession{ID: 1, TenantID: 1, ClassroomID: 1, PaperID: 1, Status: 2, Mode: 2, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), MaxAttempts: 3},
		&models.ExamSession{ID: 2, TenantID: 1, ClassroomID: 1, PaperID: 1, Status: 2, Mode: 2, StartsAt: now.Add(-2 * time.Hour), EndsAt: now.Add(-time.Hour), MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ExamCandidate.WithContext(ctx).Create(
		&models.ExamCandidate{ID: 1, TenantID: 1, SessionID: 1, RosterID: 1, Status: 3, UsedAttempts: 2},
		&models.ExamCandidate{ID: 2, TenantID: 1, SessionID: 1, RosterID: 2, Status: 2, UsedAttempts: 3},
		&models.ExamCandidate{ID: 3, TenantID: 1, SessionID: 2, RosterID: 1, Status: 1},
		&models.ExamCandidate{ID: 4, TenantID: 1, SessionID: 2, RosterID: 2, Status: 4, UsedAttempts: 1, ExtraAttempts: 1, MakeupStart: new(now.Add(-time.Minute)), MakeupEnd: new(now.Add(time.Hour))})
	if err != nil {
		t.Fatal(err)
	}
	err = q.AnswerAttempt.WithContext(ctx).Create(
		&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 3, StartedAt: now.Add(-time.Minute), SourceID: 1, RoundNo: 1, Status: 3, SubmittedAt: &now},
		&models.AnswerAttempt{ID: 2, TenantID: 1, SourceKind: 3, StartedAt: now.Add(-time.Minute), SourceID: 1, RoundNo: 2, Status: 2, SubmittedAt: &now},
		&models.AnswerAttempt{ID: 3, TenantID: 1, SourceKind: 3, StartedAt: now.Add(-time.Minute), SourceID: 2, RoundNo: 1, Status: 3, SubmittedAt: &now},
		&models.AnswerAttempt{ID: 4, TenantID: 1, SourceKind: 3, StartedAt: now.Add(-time.Minute), SourceID: 2, RoundNo: 2, Status: 4},
		&models.AnswerAttempt{ID: 5, TenantID: 1, SourceKind: 3, StartedAt: now.Add(-time.Minute), SourceID: 2, RoundNo: 3, Status: 1, DeadlineAt: &now})
	if err != nil {
		t.Fatal(err)
	}
	c := NewExamCandidateCase(base, store)
	var page *adminv1.PageCandidatesResponse
	page, err = c.PageCandidates(ctx, &adminv1.PageCandidatesRequest{Id: 1})
	if err != nil || len(page.Items) != 2 || !page.Items[0].CanHandoff || page.Items[1].CanHandoff {
		t.Fatalf("普通考试剩余次数不符 %v %v", page, err)
	}
	if page.Items[0].GetGradingAttemptId() != 2 || page.Items[1].GetGradingAttemptId() != 3 {
		t.Fatalf("批改应选择最近已交轮次，跳过未交卷 %v", page)
	}
	// 在答轮次交卷后，即使已评也不能超出普通考试次数再次交接。
	a, candidate := q.AnswerAttempt, q.ExamCandidate
	_, err = a.WithContext(ctx).Where(a.ID.Eq(5)).UpdateSimple(a.Status.Value(3), a.SubmittedAt.Value(now))
	if err != nil {
		t.Fatal(err)
	}
	_, err = candidate.WithContext(ctx).Where(candidate.ID.Eq(2)).UpdateSimple(candidate.Status.Value(4))
	if err != nil {
		t.Fatal(err)
	}
	page, err = c.PageCandidates(ctx, &adminv1.PageCandidatesRequest{Id: 1})
	if err != nil || len(page.Items) != 2 || page.Items[1].CanHandoff || page.Items[1].GetGradingAttemptId() != 5 {
		t.Fatalf("次数耗尽时只能批改最新答卷 %v %v", page, err)
	}
	page, err = c.PageCandidates(ctx, &adminv1.PageCandidatesRequest{Id: 2})
	if err != nil || len(page.Items) != 2 || page.Items[0].Status != 5 || page.Items[0].CanHandoff || !page.Items[1].CanHandoff {
		t.Fatalf("补考与缺考状态不符 %v %v", page, err)
	}
	var report *adminv1.GetClassReportResponse
	report, err = NewReportClassSummaryCase(base, store).GetClassReport(ctx, &adminv1.GetClassReportRequest{Id: 1, TargetId: new(int64(2))})
	if err != nil || len(report.Learners) != 2 || report.Learners[0].MissingCount != 1 || report.Learners[1].MissingCount != 0 {
		t.Fatalf("缺考统计应与名单一致 %v %v", report, err)
	}
	page, err = c.PageCandidates(ctx, &adminv1.PageCandidatesRequest{Id: 2, PageSize: new(int32(1)), PageNum: new(int32(2))})
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Id != 4 {
		t.Fatalf("分页后应保留考生总数和名册顺序 %v %v", page, err)
	}
	_, err = candidate.WithContext(ctx).Where(candidate.ID.Eq(4)).UpdateSimple(candidate.Status.Value(1))
	if err != nil {
		t.Fatal(err)
	}
	for status, id := range map[commonv1.ExamCandidateStatus]int64{5: 3, 1: 4} {
		page, err = c.PageCandidates(ctx, &adminv1.PageCandidatesRequest{Id: 2, Status: &status, PageSize: new(int32(1))})
		if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != id || page.Items[0].Status != status {
			t.Fatalf("缺考和待补考应在分页前分开筛选 %v %v", page, err)
		}
	}
}
