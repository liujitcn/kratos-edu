package assessment

import (
	"context"
	"slices"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// Source 从个人资格追溯实际的学习者与题单。
type Source struct {
	// Kind 任务类型。
	Kind int32
	// ID 个人资格ID。
	ID int64
	// TenantID 任务租户。
	TenantID int64
	// ClassroomID 来源班级。
	ClassroomID int64
	// SubjectID 来源学科。
	SubjectID int64
	// RosterID 班内学生。
	RosterID int64
	// StudentID 家庭孩子。
	StudentID int64
	// Flags 原任务的开放范围。
	Flags int32
	// Home 作业信息。
	Home *models.HomeworkTask
	// Recipient 个人接收进度。
	Recipient *models.HomeworkRecipient
	// Exam 考试信息。
	Exam *models.ExamSession
	// Candidate 个人考试资格。
	Candidate *models.ExamCandidate
	// Practice 个人练习。
	Practice *models.PracticeSession
	// Review 复习调度。
	Review   *models.ReviewPlan
	original *Source
	seq      int32
}

// Reference 将任务资格还原为答卷来源类型与主键。
func Reference(ref *commonv1.TaskRef) (int32, int64) {
	switch ref.GetTarget().(type) {
	case *commonv1.TaskRef_PracticeSessionId:
		return 1, ref.GetPracticeSessionId()
	case *commonv1.TaskRef_HomeworkRecipientId:
		return 2, ref.GetHomeworkRecipientId()
	case *commonv1.TaskRef_ExamCandidateId:
		return 3, ref.GetExamCandidateId()
	case *commonv1.TaskRef_ReviewPlanId:
		return 4, ref.GetReviewPlanId()
	}
	return 0, 0
}

// Load 加载来源。交卷及评分统一按任务、个人资格、答卷的顺序锁定。
func Load(ctx context.Context, q *query.Query, tenantID int64, kind int32, id int64, lock bool) (*Source, error) {
	s := &Source{Kind: kind, ID: id, TenantID: tenantID, Flags: 7}
	w := clause.Locking{Strength: "UPDATE"}
	var err error
	switch kind {
	case 1:
		p, t := q.PracticeSession, q.PracticePlan
		d := p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.ID.Eq(id))
		if lock {
			d = d.Clauses(w)
		}
		s.Practice, err = d.First()
		if err != nil {
			return nil, Found(err)
		}
		var plan *models.PracticePlan
		plan, err = t.WithContext(ctx).Where(t.TenantID.Eq(tenantID), t.ID.Eq(s.Practice.PlanID)).First()
		if err != nil {
			return nil, Found(err)
		}
		s.StudentID, s.SubjectID = plan.StudentID, plan.SubjectID
	case 2:
		h, r := q.HomeworkTask, q.HomeworkRecipient
		d := r.WithContext(ctx).Where(r.TenantID.Eq(tenantID), r.ID.Eq(id))
		s.Recipient, err = d.First()
		if err != nil {
			return nil, Found(err)
		}
		hd := h.WithContext(ctx).Where(h.TenantID.Eq(tenantID), h.ID.Eq(s.Recipient.HomeworkID))
		if lock {
			hd = hd.Clauses(w)
		}
		s.Home, err = hd.First()
		if err != nil {
			return nil, Found(err)
		}
		if lock {
			s.Recipient, err = d.Clauses(w).First()
			if err != nil {
				return nil, Found(err)
			}
		}
		s.RosterID, s.ClassroomID, s.SubjectID, s.Flags = s.Recipient.RosterID, s.Home.ClassroomID, s.Home.SubjectID, s.Home.ReleaseFlags
	case 3:
		e, c, p := q.ExamSession, q.ExamCandidate, q.ExamPaper
		d := c.WithContext(ctx).Where(c.TenantID.Eq(tenantID), c.ID.Eq(id))
		s.Candidate, err = d.First()
		if err != nil {
			return nil, Found(err)
		}
		ed := e.WithContext(ctx).Where(e.TenantID.Eq(tenantID), e.ID.Eq(s.Candidate.SessionID))
		if lock {
			ed = ed.Clauses(w)
		}
		s.Exam, err = ed.First()
		if err != nil {
			return nil, Found(err)
		}
		if lock {
			s.Candidate, err = d.Clauses(w).First()
			if err != nil {
				return nil, Found(err)
			}
		}
		var paper *models.ExamPaper
		paper, err = p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.ID.Eq(s.Exam.PaperID)).First()
		if err != nil {
			return nil, Found(err)
		}
		s.RosterID, s.ClassroomID, s.SubjectID, s.Flags = s.Candidate.RosterID, s.Exam.ClassroomID, paper.SubjectID, s.Exam.ReleaseFlags
	case 4:
		p, m, i, a := q.ReviewPlan, q.ReviewMistake, q.AnswerItem, q.AnswerAttempt
		d := p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.ID.Eq(id))
		if lock {
			d = d.Clauses(w)
		}
		s.Review, err = d.First()
		if err != nil {
			return nil, Found(err)
		}
		var original struct {
			SourceKind int32
			SourceID   int64
			Seq        int32
		}
		err = m.WithContext(ctx).Select(a.SourceKind, a.SourceID, i.Seq).Join(i, i.ID.EqCol(m.AnswerItemID), i.TenantID.Eq(tenantID), i.DeletedAt.EqCol(m.DeletedAt)).Join(a, a.ID.EqCol(i.AttemptID), a.TenantID.Eq(tenantID), a.DeletedAt.EqCol(m.DeletedAt)).Where(m.TenantID.Eq(tenantID), m.ID.Eq(s.Review.MistakeID), m.Status.Neq(3)).Scan(&original)
		if err != nil {
			return nil, err
		}
		if original.SourceKind < 1 || original.SourceKind > 3 {
			return nil, Denied()
		}
		s.original, err = Load(ctx, q, tenantID, original.SourceKind, original.SourceID, false)
		if err != nil {
			return nil, err
		}
		s.seq = original.Seq
		s.RosterID, s.StudentID, s.ClassroomID, s.SubjectID, s.Flags = s.original.RosterID, s.original.StudentID, s.original.ClassroomID, s.original.SubjectID, s.original.Flags
	default:
		return nil, relations.Invalid("请指定个人任务资格")
	}
	return s, nil
}

// Authorize 校验提交、讲评或教师批改范围，学校设备不能借用其他学生或任务。
func (src *Source) Authorize(ctx context.Context, q *query.Query, s *Scope, teacher bool) error {
	var err error
	if teacher {
		if s.Mode != nil || src.Kind != 2 && src.Kind != 3 {
			return Denied()
		}
		_, err = relations.Teacher(ctx, q, s.TenantID, s.UserID, src.ClassroomID, src.SubjectID)
		return err
	}
	// 复习引用原资格，取消接收或撤销考生后也要同步关闭历史详情与讲评。
	origin := src
	if src.Kind == 4 {
		origin = src.original
	}
	if origin.Kind == 2 && (origin.Home.Status == 1 || origin.Recipient.Status == 7) ||
		origin.Kind == 3 && (origin.Exam.Status == 1 || origin.Candidate.Status == 6) {
		return Denied()
	}
	if src.Kind == 4 && !src.FeedbackVisible(s) {
		return errors.Forbidden("NOT_RELEASED", "原题尚未开放讲评")
	}
	if s.Mode != nil && s.Mode.Scope == 2 {
		if s.Mode.TaskKind != src.Kind || s.Mode.TaskID != src.ID || s.Mode.LearnerID != src.RosterID {
			return Denied()
		}
		_, err = relations.Teacher(ctx, q, s.TenantID, s.UserID, src.ClassroomID, src.SubjectID)
		if err != nil {
			return err
		}
		r := q.ClassroomStudent
		_, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.ClassroomID.Eq(src.ClassroomID), r.ID.Eq(src.RosterID), r.Status.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		return nil
	}
	if src.StudentID != 0 {
		if s.Mode != nil && s.Mode.LearnerID != src.StudentID {
			return Denied()
		}
		_, err = relations.Guardian(ctx, q, s.TenantID, s.UserID, src.StudentID)
		return err
	}
	var grant *models.ClassroomGuardian
	grant, err = relations.LinkedGuardian(ctx, q, s.TenantID, s.UserID, src.RosterID)
	if err != nil {
		return err
	}
	if s.Mode != nil {
		l := q.ClassroomStudentLink
		_, err = l.WithContext(ctx).Where(l.TenantID.Eq(s.TenantID), l.ID.Eq(grant.LinkID), l.StudentID.Eq(s.Mode.LearnerID), l.ActiveSlot.Eq(1), l.EndedAt.IsNull()).First()
		if err != nil {
			return relations.AccessError(err)
		}
	}
	return nil
}

// ScoreVisible 允许查看本人已开放的成绩。家长还需单独分享。
func (src *Source) ScoreVisible(s *Scope) bool {
	return src.Flags&1 != 0 && (s.Mode != nil && s.Mode.Scope == 1 || s.Mode == nil && src.Flags&4 != 0)
}

// FeedbackVisible 逐题结果、解析、AI 和复习必须同时满足成绩与讲评权限。
func (src *Source) FeedbackVisible(s *Scope) bool { return src.ScoreVisible(s) && src.Flags&2 != 0 }

// Round 根据当前资格确定允许的新轮次、用途和服务器收卷时间。
func (src *Source) Round(now time.Time, online bool, attempts []*models.AnswerAttempt) (int32, int32, *time.Time, error) {
	switch src.Kind {
	case 1:
		if src.Practice.Status >= 3 || len(attempts) > 0 {
			return 0, 0, nil, Submitted()
		}
		return 1, 1, nil, nil
	case 2:
		h, r := src.Home, src.Recipient
		if !slices.Contains([]int32{3, 4, 5}, r.Status) {
			return 0, 0, nil, Submitted()
		}
		if h.Status != 2 {
			return 0, 0, nil, Closed()
		}
		var due *time.Time
		if !h.AllowLate && r.RoundNo == 1 {
			due = &h.DueAt
			if !now.Before(*due) {
				return 0, 0, nil, Closed()
			}
		}
		purpose := int32(1)
		switch r.Status {
		case 4:
			purpose = 2
		case 5:
			purpose = 3
		}
		return r.RoundNo, purpose, due, nil
	case 3:
		e, c := src.Exam, src.Candidate
		if e.Status == 1 || c.Status == 6 || online != (e.Mode == 2) || c.UsedAttempts >= e.MaxAttempts+c.ExtraAttempts {
			return 0, 0, nil, Closed()
		}
		purpose := int32(1)
		end := e.EndsAt
		if !now.Before(e.EndsAt) && c.MakeupStart != nil && c.MakeupEnd != nil && !now.Before(*c.MakeupStart) && now.Before(*c.MakeupEnd) {
			// 缺考或提前结束的普通考试次数不能转为补考次数。
			remaining := c.ExtraAttempts
			for _, attempt := range attempts {
				if attempt.Purpose == 4 {
					remaining--
				}
			}
			if remaining <= 0 {
				return 0, 0, nil, Closed()
			}
			purpose, end = 4, *c.MakeupEnd
		} else if c.UsedAttempts >= e.MaxAttempts || online && (now.Before(e.StartsAt) || !now.Before(e.EndsAt)) {
			return 0, 0, nil, Closed()
		}
		if d := now.Add(time.Duration(e.DurationSeconds) * time.Second); online && d.Before(end) {
			end = d
		}
		return c.UsedAttempts + 1, purpose, &end, nil
	case 4:
		if src.Review.Status != 1 || src.Review.NextDueAt == nil || now.Before(*src.Review.NextDueAt) {
			return 0, 0, nil, Closed()
		}
		return 1, 5, nil, nil
	}
	return 0, 0, nil, Denied()
}

// CandidateStatus 普通考试与个人补考都已结束时，将未作答的考生标为缺考。
func CandidateStatus(now time.Time, e *models.ExamSession, c *models.ExamCandidate) int32 {
	if c.Status == 1 && !now.Before(e.EndsAt) && (c.MakeupEnd == nil || !now.Before(*c.MakeupEnd)) {
		return 5
	}
	return c.Status
}

// Attempts 查询已保存的历次答卷，按轮次倒序。
func (src *Source) Attempts(ctx context.Context, q *query.Query, lock bool) ([]*models.AnswerAttempt, error) {
	a := q.AnswerAttempt
	d := a.WithContext(ctx).Where(a.TenantID.Eq(src.TenantID), a.SourceKind.Eq(src.Kind), a.SourceID.Eq(src.ID)).Order(a.RoundNo.Desc())
	if lock {
		d = d.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return d.Find()
}

// LookupAttempt 先校验答卷归属，再按统一顺序锁定来源及答卷。
func LookupAttempt(ctx context.Context, q *query.Query, s *Scope, id int64, teacher, lock bool) (*Source, *models.AnswerAttempt, error) {
	a := q.AnswerAttempt
	d := a.WithContext(ctx).Where(a.TenantID.Eq(s.TenantID), a.ID.Eq(id))
	attempt, err := d.First()
	if err != nil {
		return nil, nil, Found(err)
	}
	var src *Source
	src, err = Load(ctx, q, s.TenantID, attempt.SourceKind, attempt.SourceID, lock)
	if err != nil {
		return nil, nil, err
	}
	if err = src.Authorize(ctx, q, s, teacher); err != nil {
		return nil, nil, err
	}
	if lock {
		attempt, err = d.Clauses(clause.Locking{Strength: "UPDATE"}).First()
		if err != nil {
			return nil, nil, Found(err)
		}
	}
	return src, attempt, nil
}
