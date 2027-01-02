package report

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// classSnapshot 只保存教师端的整份任务统计，不包含个人身份或答题内容。
type classSnapshot struct {
	// Metrics 区分首轮、订正和自评。
	Metrics *adminv1.Metrics `json:"metrics"`
	// AverageScore 按学生最近一次正式成绩计算。
	AverageScore *int32 `json:"average_score"`
	// Items 按题序排列的有效判定统计。
	Items []*adminv1.ErrorSummary `json:"items"`
	// HighFrequency 按错误人数排序的错题。
	HighFrequency []*adminv1.ErrorSummary `json:"high_frequency"`
	// Distribution 考试的分数区间。
	Distribution []*adminv1.ScoreBand `json:"distribution"`
}

// Recompute 从答卷定位不可变的个人资格，迟到的事件也按当前有效明细重算，不以评分人身份发起业务操作。
func Recompute(ctx context.Context, store *data.Data, event *models.TaskEvent) error {
	if event.Kind != int32(commonv1.TaskEventKind_TASK_EVENT_KIND_RECOMPUTE) || event.TargetKind != "answer_attempt" {
		return errorsx.InvalidArgument("无效的教育事件")
	}
	q, tenant := store.Query(ctx), event.TenantID
	a := q.AnswerAttempt
	attempt, err := a.WithContext(ctx).Where(a.TenantID.Eq(tenant), a.ID.Eq(event.TargetID)).First()
	if err != nil {
		return err
	}
	if attempt.SourceKind == int32(commonv1.TaskKind_TASK_KIND_REVIEW) {
		return nil
	}
	var src *assessment.Source
	src, err = assessment.Load(ctx, q, tenant, attempt.SourceKind, attempt.SourceID, false)
	if err != nil {
		return err
	}
	return store.Transaction(ctx, func(tx context.Context) error {
		db := store.Query(tx)
		// 在首次一致性读前锁住共同的统计对象，避免并发重算用较旧快照覆盖新结果。
		lock := clause.Locking{Strength: "UPDATE"}
		if src.Kind == 1 {
			p, f := db.StudentProfile, db.FamilyGroup
			var profile *models.StudentProfile
			profile, err = p.WithContext(tx).Clauses(lock).Where(p.TenantID.Eq(tenant), p.ID.Eq(src.StudentID)).First()
			if err != nil {
				return err
			}
			var family *models.FamilyGroup
			family, err = f.WithContext(tx).Where(f.TenantID.Eq(tenant), f.ID.Eq(profile.FamilyID)).First()
			if err != nil {
				return err
			}
			var loc *time.Location
			loc, err = time.LoadLocation(family.Timezone)
			if err != nil {
				return err
			}
			return recomputeMastery(tx, db, tenant, 1, src.StudentID, loc, event.CreatedBy)
		}
		r := db.ClassroomStudent
		_, err = r.WithContext(tx).Clauses(lock).Where(r.TenantID.Eq(tenant), r.ID.Eq(src.RosterID), r.ClassroomID.Eq(src.ClassroomID)).First()
		if err != nil {
			return err
		}
		if err = recomputeClass(tx, db, src, event.CreatedBy); err != nil {
			return err
		}
		return recomputeMastery(tx, db, tenant, 2, src.RosterID, time.UTC, event.CreatedBy)
	})
}

// recomputeClass 只写作业或场次的教师统计，家庭报告仍按家长实时授权从明细生成。
func recomputeClass(ctx context.Context, q *query.Query, src *assessment.Source, actor int64) error {
	t := src.TenantID
	task := &adminv1.TaskSummary{SubjectId: src.SubjectID}
	lock := clause.Locking{Strength: "UPDATE"}
	var ids []int64
	var distribution []int32
	var err error
	if src.Kind == 2 {
		h, r := q.HomeworkTask, q.HomeworkRecipient
		task.TargetKind, task.TargetId = 1, src.Home.ID
		_, err = h.WithContext(ctx).Clauses(lock).Where(h.TenantID.Eq(t), h.ID.Eq(task.TargetId)).First()
		if err != nil {
			return err
		}
		var rows []*models.HomeworkRecipient
		rows, err = r.WithContext(ctx).Where(r.TenantID.Eq(t), r.HomeworkID.Eq(task.TargetId), r.Status.Neq(7)).Find()
		if err != nil {
			return err
		}
		for _, row := range rows {
			ids = append(ids, row.ID)
			if row.FirstSubmittedAt != nil {
				task.SubmittedCount++
			}
		}
	} else {
		e, c := q.ExamSession, q.ExamCandidate
		task.TargetKind, task.TargetId = 2, src.Exam.ID
		_, err = e.WithContext(ctx).Clauses(lock).Where(e.TenantID.Eq(t), e.ID.Eq(task.TargetId)).First()
		if err != nil {
			return err
		}
		var rows []*models.ExamCandidate
		rows, err = c.WithContext(ctx).Where(c.TenantID.Eq(t), c.SessionID.Eq(task.TargetId), c.Status.Neq(6)).Find()
		if err != nil {
			return err
		}
		for _, row := range rows {
			ids = append(ids, row.ID)
			if row.Status == 3 || row.Status == 4 {
				task.SubmittedCount++
			}
		}
		distribution = make([]int32, 4)
	}
	var summary *Summary
	summary, err = New("", "", time.UTC)
	if err != nil {
		return err
	}
	scope := &assessment.Scope{TenantID: t, Q: q}
	for _, id := range ids {
		task.AssignedCount++
		if err = summary.Add(ctx, scope, src.Kind, id, src.SubjectID, task, nil, distribution); err != nil {
			return err
		}
	}
	summary.Class.Tasks = []*adminv1.TaskSummary{task}
	if err = summary.Finish(ctx, scope); err != nil {
		return err
	}
	items := make([]*adminv1.ErrorSummary, 0, len(summary.errors))
	for _, item := range summary.errors {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b *adminv1.ErrorSummary) int { return cmp.Compare(a.Seq, b.Seq) })
	labels := []string{"<60", "60–74", "75–89", "90–100"}
	for i, count := range distribution {
		summary.Class.Distribution = append(summary.Class.Distribution, &adminv1.ScoreBand{Name: labels[i], Count: count})
	}
	var raw []byte
	raw, err = json.Marshal(classSnapshot{Metrics: summary.Class.Metrics, AverageScore: task.AverageScore, Items: items, HighFrequency: summary.Class.HighFrequency, Distribution: summary.Class.Distribution})
	if err != nil {
		return err
	}
	row := &models.ReportClassSummary{TenantID: t, ClassroomID: src.ClassroomID, SubjectID: src.SubjectID, TargetKind: int32(task.TargetKind), TargetID: task.TargetId,
		AssignedCount: task.AssignedCount, SubmittedCount: task.SubmittedCount, GradedCount: task.GradedCount, Summary: string(raw), ComputedAt: time.Now().UTC(), CreatedBy: actor, UpdatedBy: actor}
	return q.ReportClassSummary.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "target_kind"}, {Name: "target_id"}, {Name: "deleted_at"}},
		DoUpdates: clause.AssignmentColumns([]string{"assigned_count", "submitted_count", "graded_count", "summary", "computed_at", "updated_by", "updated_at"}),
	}).Create(row)
}

// recomputeMastery 按学习者所在时区取最近三十个自然日，仅汇总当前评分版本的首轮有效判定。
func recomputeMastery(ctx context.Context, q *query.Query, t int64, learnerKind int32, learnerID int64, loc *time.Location, actor int64) error {
	now := time.Now().UTC()
	year, month, day := now.In(loc).Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, loc)
	// MySQL 的 DATE 列按连接的 Local 零点绑定，避免时区换算影响去重和过期清理。
	windowEnd := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
	kinds := []int32{2, 3}
	if learnerKind == 1 {
		kinds = []int32{1}
	}
	points := map[int64]*models.ReportMastery{}
	var err error
	for _, kind := range kinds {
		a, g, i := q.AnswerAttempt, q.AnswerGrading, q.AnswerItem
		rows := i.WithContext(ctx).
			Join(a, a.TenantID.Eq(t), a.ID.EqCol(i.AttemptID), a.DeletedAt.EqCol(i.DeletedAt), a.SourceKind.Eq(kind), a.Status.Eq(3), a.RoundNo.Eq(1), a.Purpose.Neq(3),
				a.SubmittedAt.Gte(today.AddDate(0, 0, -29).UTC()), a.SubmittedAt.Lt(today.AddDate(0, 0, 1).UTC())).
			Join(g, g.TenantID.Eq(t), g.DeletedAt.EqCol(i.DeletedAt), g.AttemptID.EqCol(a.ID), g.VersionNo.EqCol(a.GradingVersion), g.Method.In(1, 2, 3)).
			Where(i.TenantID.Eq(t), i.Verdict.In(1, 2, 3))
		switch kind {
		case 1:
			s, p, item := q.PracticeSession, q.PracticePlan, q.PracticeItem
			rows = rows.Select(i.Verdict, item.Snapshot).
				Join(s, s.TenantID.Eq(t), s.DeletedAt.EqCol(i.DeletedAt), s.ID.EqCol(a.SourceID), s.Status.Eq(3)).
				Join(p, p.TenantID.Eq(t), p.DeletedAt.EqCol(i.DeletedAt), p.ID.EqCol(s.PlanID), p.StudentID.Eq(learnerID)).
				Join(item, item.TenantID.Eq(t), item.DeletedAt.EqCol(i.DeletedAt), item.SessionID.EqCol(s.ID), item.Seq.EqCol(i.Seq))
		case 2:
			r, h, item := q.HomeworkRecipient, q.HomeworkTask, q.HomeworkItem
			rows = rows.Select(i.Verdict, item.Snapshot).
				Join(r, r.TenantID.Eq(t), r.DeletedAt.EqCol(i.DeletedAt), r.ID.EqCol(a.SourceID), r.RosterID.Eq(learnerID), r.Status.Neq(7)).
				Join(h, h.TenantID.Eq(t), h.DeletedAt.EqCol(i.DeletedAt), h.ID.EqCol(r.HomeworkID), h.Status.Neq(1)).
				Join(item, item.TenantID.Eq(t), item.DeletedAt.EqCol(i.DeletedAt), item.HomeworkID.EqCol(r.HomeworkID), item.Seq.EqCol(i.Seq))
		case 3:
			c, e, item := q.ExamCandidate, q.ExamSession, q.ExamPaperItem
			rows = rows.Select(i.Verdict, item.Snapshot).
				Join(c, c.TenantID.Eq(t), c.DeletedAt.EqCol(i.DeletedAt), c.ID.EqCol(a.SourceID), c.RosterID.Eq(learnerID), c.Status.Neq(6)).
				Join(e, e.TenantID.Eq(t), e.DeletedAt.EqCol(i.DeletedAt), e.ID.EqCol(c.SessionID), e.Status.Neq(1)).
				Join(item, item.TenantID.Eq(t), item.DeletedAt.EqCol(i.DeletedAt), item.PaperID.EqCol(e.PaperID), item.Seq.EqCol(i.Seq))
		}
		var samples []struct {
			Verdict  int32
			Snapshot string
		}
		err = rows.Scan(&samples)
		if err != nil {
			return err
		}
		for _, sample := range samples {
			var snap question.Snapshot
			if err = json.Unmarshal([]byte(sample.Snapshot), &snap); err != nil {
				return err
			}
			slices.Sort(snap.PointIDs)
			for _, id := range slices.Compact(snap.PointIDs) {
				if points[id] == nil {
					points[id] = &models.ReportMastery{TenantID: t, LearnerKind: learnerKind, LearnerID: learnerID, PointID: id, WindowEnd: windowEnd, ComputedAt: now, CreatedBy: actor, UpdatedBy: actor}
				}
				points[id].SampleCount++
				if sample.Verdict == 1 {
					points[id].CorrectCount++
				}
			}
		}
	}
	m := q.ReportMastery
	stale := m.WithContext(ctx).Where(m.TenantID.Eq(t), m.LearnerKind.Eq(learnerKind), m.LearnerID.Eq(learnerID), m.WindowEnd.Eq(windowEnd))
	if len(points) > 0 {
		ids := make([]int64, 0, len(points))
		updates := make([]*models.ReportMastery, 0, len(points))
		for id, point := range points {
			point.RateBp = int32(int64(point.CorrectCount) * 10000 / int64(point.SampleCount))
			updates = append(updates, point)
			ids = append(ids, id)
		}
		err = m.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "learner_kind"}, {Name: "learner_id"}, {Name: "point_id"}, {Name: "window_end"}, {Name: "deleted_at"}},
			DoUpdates: clause.AssignmentColumns([]string{"sample_count", "correct_count", "rate_bp", "computed_at", "updated_by", "updated_at"}),
		}).Create(updates...)
		if err != nil {
			return err
		}
		stale = stale.Where(m.PointID.NotIn(ids...))
	}
	// 改判可撤销最后一个样本，空比例与全部答错的零比例含义不同。
	_, err = stale.UpdateSimple(m.SampleCount.Value(0), m.CorrectCount.Value(0), m.RateBp.Null(), m.ComputedAt.Value(now), m.UpdatedBy.Value(actor))
	return err
}
