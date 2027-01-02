//go:build cgo

package admin

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestExamSettlement 验证考试冻结、限时结算、改判、公开边界和补考隔离。
func TestExamSettlement(t *testing.T) {
	ctx, store := teachingStore(t)
	c := NewExamSessionCase(&biz.BaseCase{}, store)
	g := NewAnswerGradingCase(&biz.BaseCase{}, store)
	papers := NewExamPaperCase(&biz.BaseCase{}, store)
	input := &adminv1.SavePaperRequest{RequestId: "paper", SubjectId: 1, GradeId: 1, Title: "随堂测验", Items: []*adminv1.TeachingItemInput{{QuestionVersionId: new(int64(1)), MaxScore: 100}}}
	paper, err := papers.SavePaper(ctx, input)
	if err != nil || paper.Paper.TotalScore != 100 {
		t.Fatalf("试卷保存异常 %v %v", paper, err)
	}
	// 补考在场次结束时即可开始，边界用与 API 相同的整秒时间。
	now := time.Now().UTC().Truncate(time.Second)
	var exam *adminv1.SaveExamResponse
	exam, err = c.SaveExam(ctx, &adminv1.SaveExamRequest{RequestId: "exam", PaperId: paper.Paper.Id, ClassroomId: 1, Mode: 2, Title: "一班测验", StartsAt: now.Add(-time.Hour).Format(time.RFC3339), EndsAt: now.Add(time.Hour).Format(time.RFC3339), DurationSeconds: 90, MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	var published *adminv1.PublishExamResponse
	published, err = c.PublishExam(ctx, &adminv1.PublishExamRequest{RequestId: "start", Id: exam.Id, Revision: exam.Revision, RosterIds: []int64{1}})
	if err != nil || published.Count != 1 {
		t.Fatalf("考试发布异常 %v %v", published, err)
	}
	input.Id, input.Revision, input.RequestId = &paper.Paper.Id, &paper.Paper.Revision, "overwrite"
	_, err = papers.SavePaper(ctx, input)
	if err == nil {
		t.Fatal("不能改写已冻结的试卷")
	}
	candidates := NewExamCandidateCase(&biz.BaseCase{}, store)
	var list *adminv1.PageCandidatesResponse
	list, err = candidates.PageCandidates(ctx, &adminv1.PageCandidatesRequest{Id: exam.Id})
	if err != nil || list.Total != 1 {
		t.Fatalf("考生名单错误 %v %v", list, err)
	}
	q := store.Query(ctx)
	candidate := list.Items[0]
	a := &models.AnswerAttempt{TenantID: 1, ActorID: 17, SourceKind: 3, SourceID: candidate.Id, Purpose: 1, Channel: 1, RoundNo: 1, StartedAt: now.Add(-time.Minute), DeadlineAt: new(now.Add(-time.Second)), Status: 1, Revision: 1}
	if err = q.AnswerAttempt.WithContext(ctx).Create(a); err != nil {
		t.Fatal(err)
	}
	if err = q.AnswerItem.WithContext(ctx).Create(&models.AnswerItem{TenantID: 1, AttemptID: a.ID, Seq: 1, Response: `["2"]`, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	// 首批异常答卷使用相同截止时刻，后续有效答卷也要在本轮调度完成收卷。
	broken := make([]*models.AnswerAttempt, 500)
	for i := range broken {
		broken[i] = &models.AnswerAttempt{TenantID: 2, SourceKind: 3, SourceID: int64(i + 1), RoundNo: 1, StartedAt: now.Add(-time.Minute), DeadlineAt: new(now.Add(-2 * time.Second)), Status: 1}
	}
	if err = q.AnswerAttempt.WithContext(ctx).CreateInBatches(broken, 20); err != nil {
		t.Fatal(err)
	}
	if err = assessment.SettleExpired(ctx, store); err == nil {
		t.Fatal("来源缺失的答卷应报告错误")
	}
	attempt := q.AnswerAttempt
	var settled *models.AnswerAttempt
	settled, err = attempt.WithContext(ctx).Where(attempt.ID.Eq(a.ID)).First()
	if err != nil || settled.Status != 3 {
		t.Fatalf("异常批次阻塞了其他租户的正常收卷 %v %v", settled, err)
	}
	_, err = attempt.WithContext(ctx).Where(attempt.TenantID.Eq(2)).Delete()
	if err != nil {
		t.Fatal(err)
	}
	if err = assessment.SettleExpired(ctx, store); err != nil {
		t.Fatal(err)
	}
	attempts := NewAnswerAttemptCase(&biz.BaseCase{}, store)
	var sheet *adminv1.GetGradingSheetResponse
	sheet, err = attempts.GetGradingSheet(ctx, &adminv1.GetGradingSheetRequest{Id: a.ID})
	if err != nil || sheet.Attempt.GetTotalScore() != 100 || len(sheet.History) != 1 {
		t.Fatalf("自动收卷异常 %v %v", sheet, err)
	}
	change := &adminv1.RegradeAttemptRequest{Id: a.ID, RequestId: "change", ExpectedGradingVersion: 1, ChangeReason: "复核", TotalScore: new(int32(0)), ItemResults: []*adminv1.GradingResult{{Seq: 1, Verdict: 2}}}
	for range 2 {
		_, err = g.RegradeAttempt(ctx, change)
		if err != nil {
			t.Fatal(err)
		}
	}
	change.RequestId = "changed"
	_, err = g.RegradeAttempt(ctx, change)
	if err == nil {
		t.Fatal("旧版本不能重复改判")
	}
	sheet, err = attempts.GetGradingSheet(ctx, &adminv1.GetGradingSheetRequest{Id: a.ID})
	if err != nil || sheet.Attempt.TotalScore == nil || sheet.Attempt.GetTotalScore() != 0 || len(sheet.History) != 2 || sheet.History[1].GetTotalScore() != 100 {
		t.Fatalf("评分历史不符 %v %v", sheet, err)
	}
	release := &adminv1.ReleaseExamRequest{Id: exam.Id, RequestId: "release", Revision: published.Revision, ReleaseFlags: []commonv1.ReleaseFlag{1, 2, 4}}
	_, err = c.ReleaseExam(ctx, release)
	if err == nil {
		t.Fatal("考试尚未结束不得开放讲评")
	}
	e := q.ExamSession
	_, err = e.WithContext(ctx).Where(e.ID.Eq(exam.Id)).UpdateSimple(e.EndsAt.Value(now))
	if err != nil {
		t.Fatal(err)
	}
	// 取消资格后遗留的补考窗口不应阻断全班公布成绩。
	err = q.ExamCandidate.WithContext(ctx).Create(&models.ExamCandidate{TenantID: 1, SessionID: exam.Id, RosterID: 2, Status: 6, MakeupStart: &now, MakeupEnd: new(now.Add(time.Hour))})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ReleaseExam(ctx, release)
	if err != nil {
		t.Fatal(err)
	}
	var src *assessment.Source
	src, err = assessment.Load(ctx, q, 1, 3, candidate.Id, false)
	if err != nil {
		t.Fatal(err)
	}
	if !src.FeedbackVisible(&assessment.Scope{}) {
		t.Fatal("家长分享未生效")
	}
	src.Flags = 1
	if src.ScoreVisible(&assessment.Scope{}) || src.FeedbackVisible(&assessment.Scope{Mode: &models.StudentModeSession{}}) {
		t.Fatal("仅开放分数时泄漏讲评")
	}
	src.Candidate.MakeupStart, src.Candidate.MakeupEnd, src.Candidate.ExtraAttempts = &now, new(now.Add(time.Hour)), 1
	var round, purpose int32
	var deadline *time.Time
	round, purpose, deadline, err = src.Round(now, true, []*models.AnswerAttempt{a})
	if err != nil || round != 2 || purpose != 4 || !deadline.Equal(now.Add(90*time.Second)) {
		t.Fatalf("补考资格或限时错误 %v %v %v %v", round, purpose, deadline, err)
	}
}
