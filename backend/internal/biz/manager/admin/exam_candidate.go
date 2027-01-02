package admin

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen/field"
)

// ExamCandidateCase 考生资格业务。
type ExamCandidateCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewExamCandidateCase 创建考生资格业务实例。
func NewExamCandidateCase(baseCase *biz.BaseCase, store *data.Data) *ExamCandidateCase {
	return &ExamCandidateCase{BaseCase: baseCase, store: store}
}

// PageCandidates 查询当前场次的个人进度与末次有效成绩。
func (c *ExamCandidateCase) PageCandidates(ctx context.Context, req *adminv1.PageCandidatesRequest) (*adminv1.PageCandidatesResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var row *models.ExamSession
	row, _, err = s.Exam(ctx, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	return examCandidates(ctx, s, row, req, false)
}

// GrantMakeup 为选中的考生增加机会，禁止在讲评已经公开时开始补考。
func (c *ExamCandidateCase) GrantMakeup(ctx context.Context, req *adminv1.GrantMakeupRequest) (*adminv1.GrantMakeupResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var start, end time.Time
	start, err = time.Parse(time.RFC3339, req.MakeupStart)
	if err != nil {
		return nil, relations.Invalid("补考开始时间无效")
	}
	end, err = time.Parse(time.RFC3339, req.MakeupEnd)
	if err != nil || !start.Before(end) || req.ExtraAttempts < 1 {
		return nil, relations.Invalid("补考时段或次数无效")
	}
	var src *assessment.Source
	out := &adminv1.GrantMakeupResponse{Id: req.Id}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_EXAM_CANDIDATE, func(q *query.Query) error {
		src, err = assessment.Load(ctx, q, s.TenantID, 3, req.Id, true)
		if err != nil {
			return err
		}
		return src.Authorize(ctx, q, s, true)
	}, func(q *query.Query) (int64, int32, error) {
		row := src.Candidate
		if row.Revision != req.Revision || row.Status == 2 || row.Status == 6 {
			return 0, 0, assessment.Conflict()
		}
		if start.Before(src.Exam.EndsAt) || !end.After(time.Now()) || src.Flags&2 != 0 {
			return 0, 0, relations.Invalid("补考须在正常考试结束后且讲评关闭时安排")
		}
		row.ExtraAttempts += req.ExtraAttempts
		row.MakeupStart, row.MakeupEnd, row.MakeupReason = new(start.UTC()), new(end.UTC()), req.Reason
		row.Revision++
		row.UpdatedBy = s.UserID
		if row.Status == 5 {
			row.Status = 1
		}
		if err = q.ExamCandidate.WithContext(ctx).Save(row); err != nil {
			return 0, 0, err
		}
		_, _, err = s.Notify(ctx, q, commonv1.ResourceKind_RESOURCE_KIND_EXAM_CANDIDATE, map[int64]int64{row.RosterID: row.ID}, row.Revision, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION)
		return row.ID, row.Revision, err
	})
	if err != nil {
		return nil, err
	}
	out.ExtraAttempts = src.Candidate.ExtraAttempts
	return out, nil
}

// examCandidates 公开考生历次答卷，未到正常开考时间不判断缺考。
func examCandidates(ctx context.Context, s *assessment.Scope, e *models.ExamSession, req *adminv1.PageCandidatesRequest, all bool) (*adminv1.PageCandidatesResponse, error) {
	r, u := s.Q.ExamCandidate, s.Q.ClassroomStudent
	d := r.WithContext(ctx).Select(r.ALL).Join(u, u.TenantID.Eq(s.TenantID), u.ID.EqCol(r.RosterID), u.ClassroomID.Eq(e.ClassroomID), u.DeletedAt.EqCol(r.DeletedAt)).Where(r.TenantID.Eq(s.TenantID), r.SessionID.Eq(e.ID))
	if req.Name != "" {
		d = d.Where(u.DisplayName.Like("%" + req.Name + "%"))
	}
	now := time.Now().UTC()
	if req.Status != nil {
		// 截止后尚未开卷且无待补考窗口的考生在分页前计入缺考。
		switch {
		case !now.Before(e.EndsAt) && req.GetStatus() == 1:
			d = d.Where(r.Status.Eq(1), r.MakeupEnd.Gt(now))
		case !now.Before(e.EndsAt) && req.GetStatus() == 5:
			d = d.Where(field.Or(r.Status.Eq(5), field.And(r.Status.Eq(1), field.Or(r.MakeupEnd.IsNull(), r.MakeupEnd.Lte(now)))))
		default:
			d = d.Where(r.Status.Eq(int32(req.GetStatus())))
		}
	}
	out := &adminv1.PageCandidatesResponse{}
	d = d.Order(u.RosterNo, r.ID)
	var rows []*models.ExamCandidate
	var err error
	if all {
		rows, err = d.Find()
		out.Total = int64(len(rows))
	} else {
		rows, out.Total, err = d.FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	}
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(rows))
	rosters := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		rosters = append(rosters, row.RosterID)
	}
	var students []*models.ClassroomStudent
	students, err = u.WithContext(ctx).Select(u.ID, u.DisplayName, u.RosterNo, u.Status).
		Where(u.TenantID.Eq(s.TenantID), u.ClassroomID.Eq(e.ClassroomID), u.ID.In(rosters...)).Find()
	if err != nil {
		return nil, err
	}
	byRoster := make(map[int64]*models.ClassroomStudent, len(students))
	for _, student := range students {
		byRoster[student.ID] = student
	}
	a := s.Q.AnswerAttempt
	var history []*models.AnswerAttempt
	history, err = a.WithContext(ctx).Select(a.ID, a.SourceID, a.Status, a.Purpose, a.DeadlineAt, a.TotalScore).
		Where(a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(3), a.SourceID.In(ids...)).Order(a.SourceID, a.RoundNo.Desc()).Find()
	if err != nil {
		return nil, err
	}
	byCandidate := make(map[int64][]*models.AnswerAttempt, len(rows))
	for _, attempt := range history {
		byCandidate[attempt.SourceID] = append(byCandidate[attempt.SourceID], attempt)
	}
	for _, row := range rows {
		student := byRoster[row.RosterID]
		if student == nil {
			return nil, assessment.Conflict()
		}
		row.Status = assessment.CandidateStatus(now, e, row)
		entry := &adminv1.ExamCandidate{Id: row.ID, SessionId: e.ID, RosterId: row.RosterID, Status: commonv1.ExamCandidateStatus(row.Status), ExtraAttempts: row.ExtraAttempts, UsedAttempts: row.UsedAttempts, MakeupStart: assessment.Time(row.MakeupStart), MakeupEnd: assessment.Time(row.MakeupEnd), MakeupReason: row.MakeupReason, Revision: row.Revision, Name: student.DisplayName, StudentNo: student.RosterNo}
		src := &assessment.Source{TenantID: s.TenantID, Kind: 3, ID: row.ID, Exam: e, Candidate: row}
		attempts := byCandidate[row.ID]
		if e.Mode == 2 && student.Status == 1 {
			if row.Status == 2 {
				entry.CanHandoff = len(attempts) > 0 && attempts[0].Status == 1 && attempts[0].DeadlineAt != nil && now.Before(*attempts[0].DeadlineAt)
			} else {
				_, _, _, err = src.Round(now, true, attempts)
				entry.CanHandoff = err == nil
			}
		}
		for _, a := range attempts {
			entry.AttemptIds = append(entry.AttemptIds, a.ID)
			if entry.GradingAttemptId == nil && (a.Status == 2 || a.Status == 3) {
				entry.GradingAttemptId = &a.ID
			}
			if a.Status == 3 && entry.TotalScore == nil {
				entry.TotalScore = &a.TotalScore
			}
		}
		out.Items = append(out.Items, entry)
	}
	return out, nil
}
