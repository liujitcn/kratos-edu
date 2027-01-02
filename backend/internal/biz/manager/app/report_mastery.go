package app

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/report"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gen/field"
)

// ReportMasteryCase 负责家庭学情业务。
type ReportMasteryCase struct {
	*biz.BaseCase
	store    *data.Data
	practice *PracticePlanCase
	review   *ReviewPlanCase
}

// NewReportMasteryCase 创建家庭学情业务实例。
func NewReportMasteryCase(base *biz.BaseCase, store *data.Data, practice *PracticePlanCase, review *ReviewPlanCase) *ReportMasteryCase {
	return &ReportMasteryCase{BaseCase: base, store: store, practice: practice, review: review}
}

// GetToday 按家庭学习日合并四类在办任务。
func (c *ReportMasteryCase) GetToday(ctx context.Context, req *appv1.GetTodayRequest) (*appv1.GetTodayResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var loc *time.Location
	loc, err = familyLocation(ctx, s, req.StudentId)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	date := req.Date
	if date == "" {
		date = now.In(loc).Format(time.DateOnly)
	}
	var day time.Time
	day, err = time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return nil, errorsx.InvalidArgument("学习日期错误")
	}
	out := &appv1.GetTodayResponse{}
	var plans *appv1.PagePracticePlansResponse
	for page := int32(1); ; page++ {
		plans, err = c.practice.PagePracticePlans(ctx, &appv1.PagePracticePlansRequest{StudentId: req.StudentId, Date: date, PageNum: new(page), PageSize: new(int32(100))})
		if err != nil {
			return nil, err
		}
		for _, plan := range plans.Items {
			for _, session := range plan.Sessions {
				out.Items = append(out.Items, &appv1.TodayItem{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_PracticeSessionId{PracticeSessionId: session.Id}}, Kind: 1, Title: "家庭练习", SubjectId: plan.SubjectId, DueAt: session.DueAt, Status: int32(session.Status), Completed: session.Status == 3})
			}
		}
		if page*100 >= plans.Total {
			break
		}
	}
	var ids []int64
	ids, err = s.ChildRosters(ctx, req.StudentId)
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		start, end := day.UTC(), day.AddDate(0, 0, 1).UTC()
		r, h := s.Q.HomeworkRecipient, s.Q.HomeworkTask
		var rows []struct {
			ID, SubjectID, ClassroomID int64
			Status                     int32
			Title                      string
			DueAt                      time.Time
		}
		err = r.WithContext(ctx).Select(r.ID, r.Status, h.SubjectID, h.ClassroomID, h.Title, h.DueAt).
			Join(h, h.ID.EqCol(r.HomeworkID), h.TenantID.Eq(s.TenantID), h.DeletedAt.EqCol(r.DeletedAt), h.Status.In(2, 3), h.PublishedAt.Lt(end)).
			Where(r.TenantID.Eq(s.TenantID), r.RosterID.In(ids...), r.Status.Neq(7), field.Or(h.DueAt.Gte(start), r.Status.In(3, 4, 5))).
			Order(h.DueAt, r.ID).Scan(&rows)
		if err != nil {
			return nil, err
		}
		for _, v := range rows {
			out.Items = append(out.Items, &appv1.TodayItem{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_HomeworkRecipientId{HomeworkRecipientId: v.ID}}, Kind: 2, Title: v.Title, SubjectId: v.SubjectID, ClassroomId: v.ClassroomID, DueAt: relations.Stamp(v.DueAt), Status: v.Status, Completed: v.Status == 6 || v.Status == 1 || v.Status == 2})
		}
		// 先按两个考试窗口过滤，避免为历史上每一场考试单独加载考生、场次和试卷。
		c, e, p := s.Q.ExamCandidate, s.Q.ExamSession, s.Q.ExamPaper
		var exams []struct {
			ID, ClassroomID, SubjectID int64
			Status, ExamStatus         int32
			Title                      string
			StartsAt, EndsAt           time.Time
			MakeupStart, MakeupEnd     *time.Time
		}
		err = c.WithContext(ctx).Select(c.ID, c.Status, c.MakeupStart, c.MakeupEnd, e.Status.As("exam_status"), e.Title, e.ClassroomID, e.StartsAt, e.EndsAt, p.SubjectID).
			Join(e, e.ID.EqCol(c.SessionID), e.TenantID.Eq(s.TenantID), e.DeletedAt.EqCol(c.DeletedAt), e.Status.Neq(1)).
			Join(p, p.ID.EqCol(e.PaperID), p.TenantID.Eq(s.TenantID), p.DeletedAt.EqCol(c.DeletedAt)).
			Where(c.TenantID.Eq(s.TenantID), c.RosterID.In(ids...), c.Status.Neq(6),
				field.Or(field.And(e.StartsAt.Lt(end), e.EndsAt.Gt(start)), field.And(c.MakeupStart.Lt(end), c.MakeupEnd.Gt(start)))).
			Order(e.StartsAt, c.ID).Scan(&exams)
		if err != nil {
			return nil, err
		}
		for _, v := range exams {
			src := &assessment.Source{
				TenantID: s.TenantID, Kind: 3, ID: v.ID, SubjectID: v.SubjectID,
				Exam:      &models.ExamSession{Status: v.ExamStatus, ClassroomID: v.ClassroomID, Title: v.Title, StartsAt: v.StartsAt, EndsAt: v.EndsAt},
				Candidate: &models.ExamCandidate{ID: v.ID, Status: v.Status, MakeupStart: v.MakeupStart, MakeupEnd: v.MakeupEnd},
			}
			var exam *appv1.TodayItem
			exam, err = examForDay(ctx, s, src, day, now)
			if err != nil {
				return nil, err
			}
			if exam != nil {
				out.Items = append(out.Items, exam)
			}
		}
	}
	var due *appv1.ListDueReviewsResponse
	due, err = c.review.ListDueReviews(ctx, &appv1.ListDueReviewsRequest{StudentId: req.StudentId, Date: date})
	if err != nil {
		return nil, err
	}
	for _, v := range due.Items {
		out.Items = append(out.Items, &appv1.TodayItem{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_ReviewPlanId{ReviewPlanId: v.PlanId}}, Kind: 4, Title: v.Stem, SubjectId: v.SubjectId, DueAt: v.NextDueAt, Status: int32(v.Status)})
	}
	return out, nil
}

// GetChildReport 从当前授权重新计算家庭学情。
func (c *ReportMasteryCase) GetChildReport(ctx context.Context, req *appv1.GetChildReportRequest) (*appv1.GetChildReportResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	return collectLearnerReport(ctx, s, req.StudentId, req.GetSubjectId(), req.StartDate, req.EndDate)
}

// collectLearnerReport 在授权集合内分别查询每种资格，禁止按相同数字 ID 跨源合并。
func collectLearnerReport(ctx context.Context, s *assessment.Scope, studentID, subjectID int64, start, end string) (*appv1.GetChildReportResponse, error) {
	ids, err := s.ChildRosters(ctx, studentID)
	if err != nil {
		return nil, err
	}
	var loc *time.Location
	loc, err = familyLocation(ctx, s, studentID)
	if err != nil {
		return nil, err
	}
	var summary *report.Summary
	summary, err = report.New(start, end, loc)
	if err != nil {
		return nil, err
	}
	since, until := summary.Bounds()
	p, r, h, e, a := s.Q.PracticePlan, s.Q.PracticeSession, s.Q.HomeworkRecipient, s.Q.ExamCandidate, s.Q.AnswerAttempt
	var sources [3][]int64
	err = r.WithContext(ctx).Distinct(r.ID).
		Join(p, p.TenantID.Eq(s.TenantID), p.ID.EqCol(r.PlanID), p.StudentID.Eq(studentID), p.DeletedAt.EqCol(r.DeletedAt)).
		Join(a, a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(1), a.SourceID.EqCol(r.ID), a.DeletedAt.EqCol(r.DeletedAt), a.Status.Eq(3)).
		Where(r.TenantID.Eq(s.TenantID), r.Status.Eq(3), a.SubmittedAt.Gte(since), a.SubmittedAt.Lt(until)).Order(r.ID).Scan(&sources[0])
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		// 首交落在报告期内的作业需要保留，跨期复核仍会更新其订正完成率。
		work, exam := s.Q.HomeworkTask, s.Q.ExamSession
		err = h.WithContext(ctx).Distinct(h.ID).
			Join(work, work.TenantID.Eq(s.TenantID), work.ID.EqCol(h.HomeworkID), work.DeletedAt.EqCol(h.DeletedAt), work.Status.Neq(1)).
			Join(a, a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(2), a.SourceID.EqCol(h.ID), a.DeletedAt.EqCol(h.DeletedAt), a.Status.Eq(3)).
			Where(h.TenantID.Eq(s.TenantID), h.RosterID.In(ids...), h.Status.Neq(7),
				field.Or(field.And(a.SubmittedAt.Gte(since), a.SubmittedAt.Lt(until)), field.And(h.FirstSubmittedAt.Gte(since), h.FirstSubmittedAt.Lt(until)))).Order(h.ID).Scan(&sources[1])
		if err != nil {
			return nil, err
		}
		err = e.WithContext(ctx).Distinct(e.ID).
			Join(exam, exam.TenantID.Eq(s.TenantID), exam.ID.EqCol(e.SessionID), exam.DeletedAt.EqCol(e.DeletedAt), exam.Status.Neq(1)).
			Join(a, a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(3), a.SourceID.EqCol(e.ID), a.DeletedAt.EqCol(e.DeletedAt), a.Status.Eq(3)).
			Where(e.TenantID.Eq(s.TenantID), e.RosterID.In(ids...), e.Status.Neq(6), a.SubmittedAt.Gte(since), a.SubmittedAt.Lt(until)).Order(e.ID).Scan(&sources[2])
		if err != nil {
			return nil, err
		}
	}
	for kind, set := range sources {
		for _, id := range set {
			err = summary.Add(ctx, s, int32(kind+1), id, subjectID, nil, nil, nil)
			if err != nil {
				return nil, err
			}
		}
	}
	err = summary.Finish(ctx, s)
	if err != nil {
		return nil, err
	}
	data := summary.Class
	out := &appv1.GetChildReportResponse{Metrics: familyMetrics(data.Metrics), Narrative: data.Narrative}
	for _, v := range data.Points {
		out.Points = append(out.Points, &appv1.Mastery{PointId: v.PointId, SubjectId: v.SubjectId, Name: v.Name, CorrectCount: v.CorrectCount, SampleCount: v.SampleCount, RateBp: v.RateBp})
	}
	for _, v := range data.Trends {
		out.Trends = append(out.Trends, &appv1.Trend{Date: v.Date, SubjectId: v.SubjectId, Metrics: familyMetrics(v.Metrics)})
	}
	return out, nil
}

// familyMetrics 仅投影该孩子的可见统计，不包含班级、排名或其他孩子。
func familyMetrics(v *adminv1.Metrics) *appv1.Metrics {
	return &appv1.Metrics{
		SampleCount: v.SampleCount, CorrectCount: v.CorrectCount, RateBp: v.RateBp,
		CorrectionCount: v.CorrectionCount, SimilarCount: v.SimilarCount, SelfCount: v.SelfCount, TotalScore: v.TotalScore,
		CorrectionAssignedCount: v.CorrectionAssignedCount, CorrectionCompletedCount: v.CorrectionCompletedCount,
		CorrectionRateBp: v.CorrectionRateBp, SimilarCorrectCount: v.SimilarCorrectCount, SimilarRateBp: v.SimilarRateBp,
	}
}

// familyLocation 按当前孩子所属家庭确定业务日期。
func familyLocation(ctx context.Context, s *assessment.Scope, studentID int64) (*time.Location, error) {
	g, err := relations.Guardian(ctx, s.Q, s.TenantID, s.UserID, studentID)
	if err != nil {
		return nil, err
	}
	f := s.Q.FamilyGroup
	var family *models.FamilyGroup
	family, err = f.WithContext(ctx).Where(f.TenantID.Eq(s.TenantID), f.ID.Eq(g.FamilyID), f.Status.Eq(1)).First()
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(family.Timezone)
}

// examForDay 按家庭时区匹配考试窗口，同日先展示正常考试，结束后再显示补考。
func examForDay(ctx context.Context, s *assessment.Scope, src *assessment.Source, day, now time.Time) (*appv1.TodayItem, error) {
	e, c := src.Exam, src.Candidate
	next := day.AddDate(0, 0, 1)
	normal := e.StartsAt.Before(next) && e.EndsAt.After(day)
	makeup := c.MakeupStart != nil && c.MakeupEnd != nil && c.MakeupStart.Before(next) && c.MakeupEnd.After(day)
	if !normal && !makeup || e.Status == 1 || c.Status == 6 {
		return nil, nil
	}
	end := e.EndsAt
	status := assessment.CandidateStatus(now, e, c)
	if c.MakeupStart != nil && c.MakeupEnd != nil {
		// 同一考生的普通考试和补考共用资格，需按轮次用途区分交卷状态。
		useMakeup := makeup && (!normal || !now.Before(end))
		if useMakeup {
			end = *c.MakeupEnd
		}
		status = 1
		if !now.Before(end) {
			status = 5
		}
		attempts, err := src.Attempts(ctx, s.Q, false)
		if err != nil {
			return nil, err
		}
		for _, attempt := range attempts {
			if (attempt.Purpose == 4) != useMakeup || attempt.Status == 4 {
				continue
			}
			switch attempt.Status {
			case 1:
				status = 2
			case 2:
				status = 3
			case 3:
				status = 4
			}
			break
		}
	}
	return &appv1.TodayItem{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_ExamCandidateId{ExamCandidateId: c.ID}}, Kind: 3, Title: e.Title, SubjectId: src.SubjectID, ClassroomId: e.ClassroomID, DueAt: relations.Stamp(end), Status: status, Completed: status == 3 || status == 4}, nil
}
