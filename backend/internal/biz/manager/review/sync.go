package review

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Sync 在评分事务内按最终判定归集错题，改判与重试都保留原始复习历史。
func Sync(ctx context.Context, q *query.Query, a *models.AnswerAttempt) error {
	i := q.AnswerItem
	items, err := i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantID), i.AttemptID.Eq(a.ID)).Order(i.Seq).Find()
	if err != nil {
		return err
	}
	if a.SourceKind == 4 {
		if len(items) != 1 {
			return errorsx.Conflict("复习记录必须对应一道原题")
		}
		return settle(ctx, q, a, items[0].Verdict)
	}
	if a.Purpose == 3 {
		return nil
	}
	var origin Origin
	origin, err = Resolve(ctx, q, a)
	if err != nil {
		return err
	}
	for _, item := range items {
		err = updateMistake(ctx, q, a, item, origin)
		if err != nil {
			return err
		}
	}
	return nil
}

// updateMistake 跳过旧版本，对再次改错的题目重启复习间隔。
func updateMistake(ctx context.Context, q *query.Query, a *models.AnswerAttempt, item *models.AnswerItem, o Origin) error {
	m, p := q.ReviewMistake, q.ReviewPlan
	row, err := m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(a.TenantID), m.AnswerItemID.Eq(item.ID)).First()
	wrong := item.Verdict == 2 || item.Verdict == 3
	now := time.Now().UTC()
	due := now.AddDate(0, 0, 1)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if !wrong {
			return nil
		}
		row = &models.ReviewMistake{TenantID: a.TenantID, LearnerKind: o.LearnerKind, LearnerID: o.LearnerID, AnswerItemID: item.ID, GradingVersion: a.GradingVersion, Status: 1, OpenedAt: now, CreatedBy: a.ActorID, UpdatedBy: a.ActorID}
		err = m.WithContext(ctx).Omit(m.Cause, m.CauseBy).Create(row)
		if err != nil {
			return err
		}
		return p.WithContext(ctx).Create(&models.ReviewPlan{TenantID: a.TenantID, MistakeID: row.ID, NextDueAt: &due, IntervalDays: 1, Revision: 1, Status: 1, CreatedBy: a.ActorID, UpdatedBy: a.ActorID})
	}
	if err != nil {
		return err
	}
	if row.GradingVersion >= a.GradingVersion {
		return nil
	}
	mistake := m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantID), m.ID.Eq(row.ID))
	plan := p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantID), p.MistakeID.Eq(row.ID))
	switch {
	case !wrong:
		_, err = mistake.UpdateSimple(m.GradingVersion.Value(a.GradingVersion), m.Status.Value(3), m.ResolvedAt.Value(now))
		if err != nil {
			return err
		}
		_, err = plan.UpdateSimple(p.Status.Value(3), p.NextDueAt.Null(), p.Revision.Add(1))
	case row.Status == 3:
		_, err = mistake.UpdateSimple(m.GradingVersion.Value(a.GradingVersion), m.Status.Value(1), m.ResolvedAt.Null(), m.OpenedAt.Value(now))
		if err != nil {
			return err
		}
		_, err = plan.UpdateSimple(p.Status.Value(1), p.NextDueAt.Value(due), p.CorrectStreak.Value(0), p.IntervalDays.Value(1), p.Revision.Add(1))
	default:
		_, err = mistake.UpdateSimple(m.GradingVersion.Value(a.GradingVersion))
	}
	return err
}

// settle 锁定计划后去重，错误从一天重新开始，连续四次正确后掌握。
func settle(ctx context.Context, q *query.Query, a *models.AnswerAttempt, verdict int32) error {
	if verdict < 1 || verdict > 3 {
		return nil
	}
	p, r, m := q.ReviewPlan, q.ReviewRecord, q.ReviewMistake
	plan, err := p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantID), p.ID.Eq(a.SourceID)).First()
	if err != nil {
		return err
	}
	var count int64
	count, err = r.WithContext(ctx).Where(r.TenantID.Eq(a.TenantID), r.AttemptID.Eq(a.ID)).Count()
	if err != nil || count > 0 {
		return err
	}
	if plan.Status != 1 || plan.NextDueAt == nil {
		return errorsx.Conflict("该复习计划已结束")
	}
	now := time.Now().UTC()
	record := &models.ReviewRecord{TenantID: a.TenantID, PlanID: plan.ID, AttemptID: a.ID, Verdict: verdict, PreviousDueAt: *plan.NextDueAt, ReviewedAt: now, CreatedBy: a.ActorID, UpdatedBy: a.ActorID}
	plan.CorrectStreak++
	if verdict != 1 {
		plan.CorrectStreak = 0
	}
	plan.Revision++
	if plan.CorrectStreak >= 4 {
		plan.Status = 2
		plan.NextDueAt = nil
		_, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantID), m.ID.Eq(plan.MistakeID), m.Status.Eq(1)).UpdateSimple(m.Status.Value(2), m.ResolvedAt.Value(now))
		if err != nil {
			return err
		}
	} else {
		plan.IntervalDays = []int32{1, 3, 7, 14}[plan.CorrectStreak]
		plan.NextDueAt = new(now.AddDate(0, 0, int(plan.IntervalDays)))
		record.NextDueAt = plan.NextDueAt
	}
	_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantID), p.ID.Eq(plan.ID)).Select(p.Status, p.Revision, p.NextDueAt, p.CorrectStreak, p.IntervalDays).Updates(plan)
	if err != nil {
		return err
	}
	return r.WithContext(ctx).Create(record)
}

// Origin 记录答卷所属的学习者、学科、题单与当前公开范围。
type Origin struct {
	LearnerKind int32
	LearnerID   int64
	SubjectID   int64
	SheetID     int64
	Flags       int32
	Similar     bool
	// Recipient 保留作业接收记录上的最新订正要求。
	Recipient *models.HomeworkRecipient
}

// Resolve 按答卷来源追溯家庭计划或班级任务，个人资格与整份试卷不混用。
func Resolve(ctx context.Context, q *query.Query, a *models.AnswerAttempt) (Origin, error) {
	o := Origin{LearnerKind: 2}
	t := a.TenantID
	switch a.SourceKind {
	case 1:
		s, p := q.PracticeSession, q.PracticePlan
		session, err := s.WithContext(ctx).Where(s.TenantID.Eq(t), s.ID.Eq(a.SourceID)).First()
		if err != nil {
			return o, err
		}
		var plan *models.PracticePlan
		plan, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.ID.Eq(session.PlanID)).First()
		if err != nil {
			return o, err
		}
		o = Origin{LearnerKind: 1, LearnerID: plan.StudentID, SubjectID: plan.SubjectID, SheetID: session.ID, Flags: 7, Similar: plan.Source == 3}
	case 2:
		r, h := q.HomeworkRecipient, q.HomeworkTask
		row, err := r.WithContext(ctx).Where(r.TenantID.Eq(t), r.ID.Eq(a.SourceID)).First()
		if err != nil {
			return o, err
		}
		var task *models.HomeworkTask
		task, err = h.WithContext(ctx).Where(h.TenantID.Eq(t), h.ID.Eq(row.HomeworkID)).First()
		if err != nil {
			return o, err
		}
		o.LearnerID, o.SubjectID, o.SheetID, o.Flags = row.RosterID, task.SubjectID, task.ID, task.ReleaseFlags
		o.Recipient = row
	case 3:
		c, s, p := q.ExamCandidate, q.ExamSession, q.ExamPaper
		row, err := c.WithContext(ctx).Where(c.TenantID.Eq(t), c.ID.Eq(a.SourceID)).First()
		if err != nil {
			return o, err
		}
		var session *models.ExamSession
		session, err = s.WithContext(ctx).Where(s.TenantID.Eq(t), s.ID.Eq(row.SessionID)).First()
		if err != nil {
			return o, err
		}
		var paper *models.ExamPaper
		paper, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.ID.Eq(session.PaperID)).First()
		if err != nil {
			return o, err
		}
		o.LearnerID, o.SubjectID, o.SheetID, o.Flags = row.RosterID, paper.SubjectID, paper.ID, session.ReleaseFlags
	default:
		return o, errorsx.InvalidArgument("答卷来源无效")
	}
	return o, nil
}

// Original 在授权后按原始题序还原冻结题面。
func Original(ctx context.Context, q *query.Query, t int64, kind int32, sheetID int64, seq int32) (question.Snapshot, int32, error) {
	var snap question.Snapshot
	var raw string
	var score int32
	switch kind {
	case 1:
		i := q.PracticeItem
		row, err := i.WithContext(ctx).Where(i.TenantID.Eq(t), i.SessionID.Eq(sheetID), i.Seq.Eq(seq)).First()
		if err != nil {
			return snap, 0, err
		}
		raw, score = row.Snapshot, row.MaxScore
	case 2:
		i := q.HomeworkItem
		row, err := i.WithContext(ctx).Where(i.TenantID.Eq(t), i.HomeworkID.Eq(sheetID), i.Seq.Eq(seq)).First()
		if err != nil {
			return snap, 0, err
		}
		raw, score = row.Snapshot, row.MaxScore
	case 3:
		i := q.ExamPaperItem
		row, err := i.WithContext(ctx).Where(i.TenantID.Eq(t), i.PaperID.Eq(sheetID), i.Seq.Eq(seq)).First()
		if err != nil {
			return snap, 0, err
		}
		raw, score = row.Snapshot, row.MaxScore
	default:
		return snap, 0, errorsx.InvalidArgument("未知的题单来源")
	}
	err := json.Unmarshal([]byte(raw), &snap)
	return snap, score, err
}
