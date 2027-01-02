package assessment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/review"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"google.golang.org/protobuf/proto"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
)

// Receive 登记纸质或照片答卷，重复渠道共用同一资格和轮次。
func (src *Source) Receive(ctx context.Context, q *query.Query, actorID int64, round, revision, channel int32) (*models.AnswerAttempt, error) {
	existing, err := src.Attempts(ctx, q, true)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var next, purpose int32
	next, purpose, _, err = src.Round(now, false, existing)
	if err != nil {
		return nil, err
	}
	if next != round || src.Kind == 2 && src.Recipient.Revision != revision || src.Kind == 3 && src.Candidate.Revision != revision {
		return nil, Conflict()
	}
	if len(existing) > 0 && existing[0].RoundNo >= round {
		return nil, Submitted()
	}
	a := &models.AnswerAttempt{TenantID: src.TenantID, SourceKind: src.Kind, SourceID: src.ID, RoundNo: round, Purpose: purpose, Channel: channel, ActorID: actorID, Status: 2, StartedAt: now, SubmittedAt: &now, Revision: 1, CreatedBy: actorID, UpdatedBy: actorID}
	t := q.AnswerAttempt
	if err = t.WithContext(ctx).Omit(t.TotalScore, t.ModeSessionID).Create(a); err != nil {
		return nil, err
	}
	if err = src.Progress(ctx, q, a, actorID); err != nil {
		return nil, err
	}
	return a, nil
}

// Progress 同步来源的交卷及评分状态，只允许最新一轮推进当前状态。
func (src *Source) Progress(ctx context.Context, q *query.Query, a *models.AnswerAttempt, userID int64) error {
	var err error
	switch src.Kind {
	case 1:
		p := q.PracticeSession
		session := p.WithContext(ctx).Where(p.TenantID.Eq(src.TenantID), p.ID.Eq(src.ID))
		if a.Status == 3 {
			_, err = session.UpdateSimple(p.Status.Value(3), p.CompletedAt.Value(*a.SubmittedAt), p.Revision.Add(1), p.UpdatedBy.Value(userID))
		} else if a.Channel == 1 {
			_, err = session.UpdateSimple(p.Status.Value(4), p.Revision.Add(1), p.UpdatedBy.Value(userID))
		}
	case 2:
		r := src.Recipient
		if a.RoundNo != r.RoundNo {
			return nil
		}
		if a.Status == 3 {
			r.Status = 6
		} else if a.Purpose == 3 {
			r.Status = 2
		} else {
			r.Status = 1
		}
		if r.FirstSubmittedAt == nil {
			r.FirstSubmittedAt = a.SubmittedAt
		}
		r.LastSubmittedAt = a.SubmittedAt
		r.Revision++
		r.UpdatedBy = userID
		err = q.HomeworkRecipient.WithContext(ctx).Save(r)
	case 3:
		c := src.Candidate
		if a.RoundNo < c.UsedAttempts {
			return nil
		}
		c.UsedAttempts = a.RoundNo
		if a.Status == 3 {
			c.Status = 4
		} else {
			c.Status = 3
		}
		c.UpdatedBy = userID
		c.Revision++
		err = q.ExamCandidate.WithContext(ctx).Save(c)
	}
	return err
}

// ValidateResults 检查题号与分值。部分勾错时只记录明确标注的题目。
func ValidateResults(sheet []*Item, total *int32, results []*adminv1.GradingResult) (int32, []int32, error) {
	limits := make(map[int32]int32, len(sheet))
	var maximum int32
	for _, item := range sheet {
		limits[item.Seq] = item.MaxScore
		maximum += item.MaxScore
	}
	var sum int32
	var missed []int32
	for _, result := range results {
		limit, ok := limits[result.Seq]
		if !ok || result.Verdict < 1 || result.Verdict > 3 {
			return 0, nil, relations.Invalid("判定无效、题序重复或超出范围")
		}
		delete(limits, result.Seq)
		if result.Score == nil {
			if result.Verdict == 3 {
				return 0, nil, relations.Invalid("部分正确须填写得分")
			}
			score := int32(0)
			if result.Verdict == 1 {
				score = limit
			}
			result.Score = &score
		}
		score := result.GetScore()
		if score < 0 || score > limit || result.Verdict == 1 && score != limit || result.Verdict == 2 && score != 0 || result.Verdict == 3 && (score == 0 || score == limit) {
			return 0, nil, relations.Invalid("单题分数与判定不一致")
		}
		if result.Verdict != 1 {
			missed = append(missed, result.Seq)
		}
		sum += score
		maximum -= limit
	}
	if total == nil {
		if len(limits) != 0 {
			return 0, nil, relations.Invalid("仅录入部分题目时须另填总分")
		}
		return sum, missed, nil
	}
	if *total < sum || *total > sum+maximum {
		return 0, nil, relations.Invalid("总分与题目分值不一致")
	}
	return *total, missed, nil
}

// Grade 追加不可变的评分版本并更新当前明细、错题、统计与任务状态。
func (src *Source) Grade(ctx context.Context, q *query.Query, a *models.AnswerAttempt, grader int64, method int32, total *int32, results []*adminv1.GradingResult, comment, reason string) ([]int32, error) {
	sheet, err := src.Sheet(ctx, q, a)
	if err != nil {
		return nil, err
	}
	results = slices.Clone(results)
	for i, result := range results {
		results[i] = proto.CloneOf(result)
	}
	var score int32
	var missed []int32
	score, missed, err = ValidateResults(sheet, total, results)
	if err != nil {
		return nil, err
	}
	var raw []byte
	if results == nil {
		results = []*adminv1.GradingResult{}
	}
	raw, err = json.Marshal(results)
	if err != nil {
		return nil, err
	}
	a.Status = 3
	a.TotalScore = score
	a.GradingVersion++
	a.Revision++
	a.UpdatedBy = grader
	history := &models.AnswerGrading{TenantID: a.TenantID, AttemptID: a.ID, VersionNo: a.GradingVersion, Method: method, GraderID: grader, TotalScore: score, ItemResults: string(raw), Comment: comment, ChangeReason: reason, GradedAt: time.Now().UTC(), CreatedBy: grader, UpdatedBy: grader}
	if err = q.AnswerGrading.WithContext(ctx).Create(history); err != nil {
		return nil, err
	}
	if err = q.AnswerAttempt.WithContext(ctx).Save(a); err != nil {
		return nil, err
	}
	var saved map[int32]*models.AnswerItem
	saved, _, err = Responses(ctx, q, a)
	if err != nil {
		return nil, err
	}
	i := q.AnswerItem
	for _, result := range results {
		row := saved[result.Seq]
		if row == nil {
			row = &models.AnswerItem{TenantID: a.TenantID, AttemptID: a.ID, Seq: result.Seq, Response: "[]", CreatedBy: grader}
		}
		row.Verdict, row.Score, row.Feedback, row.UpdatedBy = int32(result.Verdict), result.GetScore(), result.Feedback, grader
		row.Revision++
		if err = i.WithContext(ctx).Save(row); err != nil {
			return nil, err
		}
		delete(saved, result.Seq)
	}
	for _, old := range saved {
		_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantID), i.ID.Eq(old.ID)).UpdateSimple(i.Verdict.Null(), i.Score.Null(), i.Feedback.Null(), i.Revision.Add(1), i.UpdatedBy.Value(grader))
		if err != nil {
			return nil, err
		}
	}
	if err = src.Progress(ctx, q, a, grader); err != nil {
		return nil, err
	}
	if err = review.Sync(ctx, q, a); err != nil {
		return nil, err
	}
	err = task.Event(ctx, q, a.TenantID, grader, commonv1.TaskEventKind_TASK_EVENT_KIND_RECOMPUTE, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, a.ID, a.GradingVersion, 0)
	return missed, err
}

// Settle 根据最后一次成功保存的答案结算，客观题自动判分，含主观题的班级任务待教师终判。
func (src *Source) Settle(ctx context.Context, q *query.Query, a *models.AnswerAttempt, now time.Time) error {
	if a.Status != 1 {
		return nil
	}
	sheet, err := src.Sheet(ctx, q, a)
	if err != nil {
		return err
	}
	var saved map[int32]*models.AnswerItem
	var answers map[int32][]string
	saved, answers, err = Responses(ctx, q, a)
	if err != nil {
		return err
	}
	var results []*adminv1.GradingResult
	for _, item := range sheet {
		var result *adminv1.GradingResult
		result, err = item.Check(answers[item.Seq])
		if err != nil {
			return err
		}
		if result.Verdict != 4 {
			results = append(results, result)
		}
	}
	if a.DeadlineAt != nil && now.After(*a.DeadlineAt) {
		now = *a.DeadlineAt
	}
	a.SubmittedAt = &now
	if len(results) == len(sheet) && a.Purpose != 3 {
		_, err = src.Grade(ctx, q, a, a.ActorID, 1, nil, results, "", "")
	} else {
		a.Status = 2
		a.Revision++
		i := q.AnswerItem
		for _, result := range results {
			row := saved[result.Seq]
			if row == nil {
				row = &models.AnswerItem{TenantID: a.TenantID, AttemptID: a.ID, Seq: result.Seq, CreatedBy: a.ActorID, Response: "[]"}
			}
			row.Verdict, row.Score, row.UpdatedBy = int32(result.Verdict), result.GetScore(), a.ActorID
			row.Revision++
			if err = i.WithContext(ctx).Save(row); err != nil {
				return err
			}
		}
		x := q.AnswerAttempt
		_, err = x.WithContext(ctx).Where(x.TenantID.Eq(a.TenantID), x.ID.Eq(a.ID)).UpdateSimple(x.SubmittedAt.Value(now), x.Status.Value(2), x.Revision.Value(a.Revision))
		if err != nil {
			return err
		}
		err = src.Progress(ctx, q, a, a.ActorID)
	}
	if err != nil {
		return err
	}
	if a.ModeSessionID != 0 {
		m := q.StudentModeSession
		_, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantID), m.ID.Eq(a.ModeSessionID), m.Scope.Eq(2), m.ActiveSlot.Eq(1)).UpdateSimple(m.EndedAt.Value(now), m.EndReason.Value(2), m.ActiveSlot.Null())
	}
	return err
}

// SettleExpired 按截止时间和答卷编号向后处理，单卷失败不阻塞其他租户的收卷。
func SettleExpired(ctx context.Context, store *data.Data) error {
	a := store.Query(ctx).AnswerAttempt
	now := time.Now().UTC()
	const batchSize = 500
	var failures []error
	var after *models.AnswerAttempt
	processed := 0
	for processed < batchSize {
		pending := a.WithContext(ctx).Select(a.ID, a.TenantID, a.SourceKind, a.SourceID, a.DeadlineAt).
			Where(a.Status.Eq(1), a.DeadlineAt.Lte(now))
		if after != nil {
			pending = pending.Where(field.Or(a.DeadlineAt.Gt(*after.DeadlineAt), field.And(a.DeadlineAt.Eq(*after.DeadlineAt), a.ID.Gt(after.ID))))
		}
		due, err := pending.Order(a.DeadlineAt, a.ID).Limit(batchSize).Find()
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, row := range due {
			if err = ctx.Err(); err != nil {
				return errors.Join(append(failures, err)...)
			}
			err = settleAttempt(ctx, store, row, now)
			if err != nil {
				failures = append(failures, fmt.Errorf("租户 %d 答卷 %d 自动收卷: %w", row.TenantID, row.ID, err))
				continue
			}
			processed++
			if processed == batchSize {
				break
			}
		}
		if len(due) < batchSize {
			break
		}
		after = due[len(due)-1]
	}
	return errors.Join(failures...)
}

// settleAttempt 在同一事务内锁定来源和答卷，再复查状态及截止时间。
func settleAttempt(ctx context.Context, store *data.Data, row *models.AnswerAttempt, now time.Time) error {
	var err error
	return store.Transaction(ctx, func(ctx context.Context) error {
		q := store.Query(ctx)
		var src *Source
		src, err = Load(ctx, q, row.TenantID, row.SourceKind, row.SourceID, true)
		if err != nil {
			return err
		}
		t := q.AnswerAttempt
		var current *models.AnswerAttempt
		current, err = t.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(t.TenantID.Eq(row.TenantID), t.ID.Eq(row.ID)).First()
		if err != nil {
			return err
		}
		if current.Status != 1 || current.DeadlineAt == nil || current.DeadlineAt.After(now) {
			return nil
		}
		return src.Settle(ctx, q, current, now)
	})
}
