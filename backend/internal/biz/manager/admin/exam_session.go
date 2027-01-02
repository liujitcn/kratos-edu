package admin

import (
	"context"
	"errors"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
)

// ExamSessionCase 考试场次业务。
type ExamSessionCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewExamSessionCase 创建考试场次业务实例。
func NewExamSessionCase(baseCase *biz.BaseCase, store *data.Data) *ExamSessionCase {
	return &ExamSessionCase{BaseCase: baseCase, store: store}
}

// PageExams 根据服务器时间计算每个已发布场次的当前状态。
func (c *ExamSessionCase) PageExams(ctx context.Context, req *adminv1.PageExamsRequest) (*adminv1.PageExamsResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	e, p, m, t, b := s.Q.ExamSession, s.Q.ExamPaper, s.Q.ClassroomMember, s.Q.ClassroomTeacherSubject, s.Q.ClassroomInfo
	d := e.WithContext(ctx).Select(e.ALL).Join(p, p.DeletedAt.EqCol(e.DeletedAt), p.ID.EqCol(e.PaperID), p.TenantID.Eq(s.TenantID)).
		Join(b, b.DeletedAt.EqCol(e.DeletedAt), b.TenantID.Eq(s.TenantID), b.ID.EqCol(e.ClassroomID), b.Status.Eq(1)).
		Join(m, m.DeletedAt.EqCol(e.DeletedAt), m.TenantID.Eq(s.TenantID), m.ClassroomID.EqCol(e.ClassroomID), m.TeacherID.Eq(s.UserID), m.Status.Eq(1), m.ActiveSlot.Eq(1), m.LeftAt.IsNull()).
		Join(t, t.DeletedAt.EqCol(e.DeletedAt), t.TenantID.Eq(s.TenantID), t.MemberID.EqCol(m.ID), t.SubjectID.EqCol(p.SubjectID), t.ActiveSlot.Eq(1), t.RevokedAt.IsNull()).Where(e.TenantID.Eq(s.TenantID))
	if req.ClassroomId != nil {
		d = d.Where(e.ClassroomID.Eq(req.GetClassroomId()))
	}
	if req.SubjectId != nil {
		d = d.Where(p.SubjectID.Eq(req.GetSubjectId()))
	}
	if req.Mode != nil {
		d = d.Where(e.Mode.Eq(int32(req.GetMode())))
	}
	now := time.Now()
	switch req.GetStatus() {
	case 1:
		d = d.Where(e.Status.Eq(1))
	case 2:
		d = d.Where(e.Status.Neq(1), e.StartsAt.Gt(now))
	case 3:
		d = d.Where(e.Status.Neq(1), e.StartsAt.Lte(now), e.EndsAt.Gt(now))
	case 4:
		d = d.Where(e.Status.Neq(1), e.EndsAt.Lte(now))
	}
	if req.Date != nil {
		var start, end time.Time
		start, end, err = assessment.DateRange(req.GetDate(), time.Local)
		if err != nil {
			return nil, err
		}
		d = d.Where(e.StartsAt.Lt(end), e.EndsAt.Gt(start))
	}
	out := &adminv1.PageExamsResponse{}
	var rows []*models.ExamSession
	rows, out.Total, err = d.Order(e.StartsAt.Desc(), e.ID.Desc()).FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var paper *models.ExamPaper
		paper, err = p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.ID.Eq(row.PaperID)).First()
		if err != nil {
			return nil, err
		}
		r := s.Q.ExamCandidate
		var count int64
		count, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.SessionID.Eq(row.ID)).Count()
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, examInfo(row, paper.SubjectID, int32(count)))
	}
	return out, nil
}

// GetExam 查询场次、名单和个人补考设置。
func (c *ExamSessionCase) GetExam(ctx context.Context, req *adminv1.GetExamRequest) (*adminv1.GetExamResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var row *models.ExamSession
	var paper *models.ExamPaper
	row, paper, err = s.Exam(ctx, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	var list *adminv1.PageCandidatesResponse
	list, err = examCandidates(ctx, s, row, &adminv1.PageCandidatesRequest{Id: req.Id}, true)
	if err != nil {
		return nil, err
	}
	return &adminv1.GetExamResponse{Exam: examInfo(row, paper.SubjectID, int32(list.Total)), Candidates: list.Items}, nil
}

// SaveExam 校验时窗、限时、考生所在年级及试卷所有权。
func (c *ExamSessionCase) SaveExam(ctx context.Context, req *adminv1.SaveExamRequest) (*adminv1.SaveExamResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var start, end time.Time
	start, err = time.Parse(time.RFC3339, req.StartsAt)
	if err != nil {
		return nil, relations.Invalid("开始时间无效")
	}
	end, err = time.Parse(time.RFC3339, req.EndsAt)
	if err != nil || !start.Before(end) || req.Mode == 2 && req.DurationSeconds <= 0 || req.MaxAttempts < 1 {
		return nil, relations.Invalid("场次时段、时长或次数无效")
	}
	var row *models.ExamSession
	out := &adminv1.SaveExamResponse{Status: 1}
	out.Id, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_EXAM_SESSION, func(q *query.Query) error {
		if req.Id != nil {
			row, _, err = s.Exam(ctx, q, req.GetId(), true)
			if err != nil {
				return err
			}
		}
		var paper *models.ExamPaper
		paper, err = ownedPaper(ctx, q, s, req.PaperId, true)
		if err != nil {
			return err
		}
		_, err = relations.Teacher(ctx, q, s.TenantID, s.UserID, req.ClassroomId, paper.SubjectID)
		if err != nil {
			return err
		}
		b := q.ClassroomInfo
		_, err = b.WithContext(ctx).Where(b.TenantID.Eq(s.TenantID), b.ID.Eq(req.ClassroomId), b.GradeID.Eq(paper.GradeID)).First()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return relations.Invalid("试卷年级与班级不符")
		}
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if row == nil {
			row = &models.ExamSession{TenantID: s.TenantID, TeacherID: s.UserID, CreatedBy: s.UserID, Status: 1}
		} else if row.Status != 1 || row.Revision != req.GetRevision() {
			return 0, 0, assessment.Conflict()
		}
		row.PaperID, row.ClassroomID, row.Title, row.Mode = req.PaperId, req.ClassroomId, req.Title, int32(req.Mode)
		row.StartsAt, row.EndsAt, row.DurationSeconds, row.MaxAttempts = start.UTC(), end.UTC(), req.DurationSeconds, req.MaxAttempts
		row.Revision++
		row.UpdatedBy = s.UserID
		if row.ID == 0 {
			err = q.ExamSession.WithContext(ctx).Create(row)
		} else {
			err = q.ExamSession.WithContext(ctx).Save(row)
		}
		return row.ID, row.Revision, err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PublishExam 固定考生资格和试卷题面，已冻结的试卷可跨场次复用。
func (c *ExamSessionCase) PublishExam(ctx context.Context, req *adminv1.PublishExamRequest) (*adminv1.PublishExamResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var row *models.ExamSession
	var paper *models.ExamPaper
	out := &adminv1.PublishExamResponse{Status: 2}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_EXAM_SESSION, func(q *query.Query) error {
		row, paper, err = s.Exam(ctx, q, req.Id, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if row.Status != 1 || row.Revision != req.Revision {
			return 0, 0, assessment.Conflict()
		}
		now := time.Now().UTC()
		if !now.Before(row.EndsAt) {
			return 0, 0, assessment.Closed()
		}
		b := q.ClassroomInfo
		_, err = b.WithContext(ctx).Where(b.TenantID.Eq(s.TenantID), b.ID.Eq(row.ClassroomID), b.GradeID.Eq(paper.GradeID)).First()
		if err != nil {
			return 0, 0, assessment.Found(err)
		}
		var roster []*models.ClassroomStudent
		roster, err = s.Rosters(ctx, q, row.ClassroomID, req.RosterIds)
		if err != nil {
			return 0, 0, err
		}
		if paper.Status == 1 {
			paper.Status, paper.FrozenAt, paper.UpdatedBy = 2, &now, s.UserID
			paper.Revision++
			if err = q.ExamPaper.WithContext(ctx).Save(paper); err != nil {
				return 0, 0, err
			}
		}
		row.Status, row.PublishedAt, row.UpdatedBy = 2, &now, s.UserID
		row.Revision++
		if err = q.ExamSession.WithContext(ctx).Save(row); err != nil {
			return 0, 0, err
		}
		var rows []*models.ExamCandidate
		for _, r := range roster {
			rows = append(rows, &models.ExamCandidate{TenantID: s.TenantID, SessionID: row.ID, RosterID: r.ID, Status: 1, Revision: 1, CreatedBy: s.UserID, UpdatedBy: s.UserID})
		}
		if err = q.ExamCandidate.WithContext(ctx).Create(rows...); err != nil {
			return 0, 0, err
		}
		ids := make(map[int64]int64, len(rows))
		for _, r := range rows {
			ids[r.RosterID] = r.ID
		}
		out.Count = int32(len(rows))
		out.NotifyCount, out.OfflineCount, err = s.Notify(ctx, q, commonv1.ResourceKind_RESOURCE_KIND_EXAM_CANDIDATE, ids, 1, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION)
		return row.ID, row.Revision, err
	})
	if err != nil {
		return nil, err
	}
	if out.Count == 0 {
		r := s.Q.ExamCandidate
		var rows []*models.ExamCandidate
		rows, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.SessionID.Eq(req.Id)).Find()
		if err != nil {
			return nil, err
		}
		ids := make(map[int64]int64, len(rows))
		for _, item := range rows {
			ids[item.RosterID] = item.ID
		}
		out.Count = int32(len(rows))
		out.NotifyCount, out.OfflineCount, err = s.Notify(ctx, s.Q, commonv1.ResourceKind_RESOURCE_KIND_EXAM_CANDIDATE, ids, 1, 0)
	}
	out.Status = examInfo(row, paper.SubjectID, out.Count).Status
	return out, err
}

// ReleaseExam 发布前核对未评答卷和正在进行的考试，关闭权限始终允许。
func (c *ExamSessionCase) ReleaseExam(ctx context.Context, req *adminv1.ReleaseExamRequest) (*adminv1.ReleaseExamResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var bits int32
	bits, err = assessment.Release(req.ReleaseFlags)
	if err != nil {
		return nil, err
	}
	var e *models.ExamSession
	out := &adminv1.ReleaseExamResponse{}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_EXAM_SESSION, func(q *query.Query) error {
		e, _, err = s.Exam(ctx, q, req.Id, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if e.Revision != req.Revision || e.Status == 1 {
			return 0, 0, assessment.Conflict()
		}
		if bits != 0 {
			r, a := q.ExamCandidate, q.AnswerAttempt
			var count int64
			count, err = a.WithContext(ctx).Join(r, r.TenantID.Eq(s.TenantID), r.ID.EqCol(a.SourceID), r.SessionID.Eq(e.ID)).Where(a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(3), a.Status.In(1, 2)).Count()
			if err != nil {
				return 0, 0, err
			}
			if count != 0 {
				return 0, 0, errorsx.Conflict("存在作答中或尚未评阅的答卷")
			}
			if e.Mode == 2 {
				now := time.Now()
				count, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.SessionID.Eq(e.ID), r.Status.Neq(6), r.MakeupEnd.Gt(now)).Count()
				if err != nil {
					return 0, 0, err
				}
				if now.Before(e.EndsAt) || count > 0 {
					return 0, 0, errorsx.Conflict("考试或补考尚未结束")
				}
			}
		}
		e.ReleaseFlags, e.UpdatedBy = bits, s.UserID
		e.Revision++
		if err = q.ExamSession.WithContext(ctx).Save(e); err != nil {
			return 0, 0, err
		}
		err = task.Event(ctx, q, s.TenantID, s.UserID, commonv1.TaskEventKind_TASK_EVENT_KIND_VISIBILITY_CHANGED, commonv1.ResourceKind_RESOURCE_KIND_EXAM_SESSION, e.ID, e.Revision, 0)
		return e.ID, e.Revision, err
	})
	if err != nil {
		return nil, err
	}
	out.ReleaseFlags = assessment.Flags(e.ReleaseFlags)
	return out, nil
}

// examInfo 按考试窗口输出当前场次状态。
func examInfo(e *models.ExamSession, subjectID int64, count int32) *adminv1.ExamSession {
	status := commonv1.ExamSessionStatus(e.Status)
	now := time.Now()
	if status != 1 {
		if !now.Before(e.EndsAt) {
			status = 4
		} else if !now.Before(e.StartsAt) {
			status = 3
		} else {
			status = 2
		}
	}
	return &adminv1.ExamSession{Id: e.ID, PaperId: e.PaperID, ClassroomId: e.ClassroomID, TeacherId: e.TeacherID, Title: e.Title, Mode: commonv1.ExamMode(e.Mode), StartsAt: assessment.Time(&e.StartsAt), EndsAt: assessment.Time(&e.EndsAt), DurationSeconds: e.DurationSeconds, MaxAttempts: e.MaxAttempts, Status: status, PublishedAt: assessment.Time(e.PublishedAt), ReleaseFlags: assessment.Flags(e.ReleaseFlags), Revision: e.Revision, SubjectId: subjectID, CandidateCount: count}
}
