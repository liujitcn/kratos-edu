package app

import (
	"context"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gen/field"
)

// ExamCandidateCase 学生考试业务。
type ExamCandidateCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewExamCandidateCase 创建学生考试业务实例。
func NewExamCandidateCase(baseCase *biz.BaseCase, store *data.Data) *ExamCandidateCase {
	return &ExamCandidateCase{BaseCase: baseCase, store: store}
}

// PageChildExams 按当前学生的有效家校关联查询考试日历。
func (c *ExamCandidateCase) PageChildExams(ctx context.Context, req *appv1.PageChildExamsRequest) (*appv1.PageChildExamsResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var ids []int64
	ids, err = s.ChildRosters(ctx, req.StudentId)
	if err != nil {
		return nil, err
	}
	out := &appv1.PageChildExamsResponse{}
	if len(ids) == 0 {
		return out, nil
	}
	r, e, p := s.Q.ExamCandidate, s.Q.ExamSession, s.Q.ExamPaper
	d := r.WithContext(ctx).Select(r.ALL).Join(e, e.DeletedAt.EqCol(r.DeletedAt), e.ID.EqCol(r.SessionID), e.TenantID.Eq(s.TenantID), e.Status.Neq(1)).Join(p, p.DeletedAt.EqCol(r.DeletedAt), p.ID.EqCol(e.PaperID), p.TenantID.Eq(s.TenantID)).Where(r.TenantID.Eq(s.TenantID), r.RosterID.In(ids...), r.Status.Neq(6))
	if req.SubjectId != nil {
		d = d.Where(p.SubjectID.Eq(req.GetSubjectId()))
	}
	if req.ClassroomId != nil {
		d = d.Where(e.ClassroomID.Eq(req.GetClassroomId()))
	}
	if req.Date != nil {
		var loc *time.Location
		loc, err = familyLocation(ctx, s, req.StudentId)
		if err != nil {
			return nil, err
		}
		var start, end time.Time
		start, end, err = assessment.DateRange(req.GetDate(), loc)
		if err != nil {
			return nil, err
		}
		d = d.Where(field.Or(field.And(e.StartsAt.Lt(end), e.EndsAt.Gt(start)), field.And(r.MakeupStart.Lt(end), r.MakeupEnd.Gt(start))))
	}
	var rows []*models.ExamCandidate
	rows, out.Total, err = d.Order(e.StartsAt.Desc(), r.ID).FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var info *appv1.GetExamFeedbackResponse
		info, err = c.feedback(ctx, s, row.ID, false)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, info.Exam)
	}
	return out, nil
}

// GetExamFeedback 仅查询指定考生已开放的成绩与讲评。
func (c *ExamCandidateCase) GetExamFeedback(ctx context.Context, req *appv1.GetExamFeedbackRequest) (*appv1.GetExamFeedbackResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	return c.feedback(ctx, s, req.Id, true)
}

// feedback 多次考试展示最后一次有效终评，未发布时仅返回交卷进度。
func (c *ExamCandidateCase) feedback(ctx context.Context, s *assessment.Scope, id int64, detail bool) (*appv1.GetExamFeedbackResponse, error) {
	src, err := assessment.Load(ctx, s.Q, s.TenantID, 3, id, false)
	if err != nil {
		return nil, err
	}
	if err = src.Authorize(ctx, s.Q, s, false); err != nil {
		return nil, err
	}
	e, r := src.Exam, src.Candidate
	r.Status = assessment.CandidateStatus(time.Now(), e, r)
	info := &appv1.ChildExam{Id: r.ID, SessionId: e.ID, ClassroomId: e.ClassroomID, SubjectId: src.SubjectID, Title: e.Title, Mode: commonv1.ExamMode(e.Mode), StartsAt: assessment.Time(&e.StartsAt), EndsAt: assessment.Time(&e.EndsAt), DurationSeconds: e.DurationSeconds, Status: commonv1.ExamCandidateStatus(r.Status), MakeupStart: assessment.Time(r.MakeupStart), MakeupEnd: assessment.Time(r.MakeupEnd)}
	out := &appv1.GetExamFeedbackResponse{Exam: info}
	var rows []*models.AnswerAttempt
	rows, err = src.Attempts(ctx, s.Q, false)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		if info.SubmittedAt == "" && a.SubmittedAt != nil {
			info.SubmittedAt = assessment.Time(a.SubmittedAt)
		}
		if a.Status != 3 || !src.ScoreVisible(s) {
			continue
		}
		info.TotalScore = &a.TotalScore
		if detail {
			out.Feedback, err = src.Feedback(ctx, s.Q, s, a)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(out.Feedback.Items, func(i *appv1.StudyResult) bool { return i.Verdict == 2 || i.Verdict == 3 }) {
				out.Suggestion = "先核对错题讲评，再到错题本完成复习。"
			}
		}
		break
	}
	return out, nil
}
