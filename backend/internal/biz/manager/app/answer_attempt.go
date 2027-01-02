package app

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// AnswerAttemptCase 学生答卷业务。
type AnswerAttemptCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewAnswerAttemptCase 创建学生答卷业务实例。
func NewAnswerAttemptCase(baseCase *biz.BaseCase, store *data.Data) *AnswerAttemptCase {
	return &AnswerAttemptCase{BaseCase: baseCase, store: store}
}

// StartAttempt 开始新一轮或恢复当前学生会话内的作答。
func (c *AnswerAttemptCase) StartAttempt(ctx context.Context, req *appv1.StartAttemptRequest) (*appv1.StartAttemptResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	kind, id := assessment.Reference(req.Task)
	if s.Mode == nil || kind == 3 && s.Mode.Scope != 2 {
		return nil, assessment.Denied()
	}
	var src *assessment.Source
	var attemptID int64
	attemptID, _, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, func(q *query.Query) error {
		src, err = assessment.Load(ctx, q, s.TenantID, kind, id, true)
		if err != nil {
			return err
		}
		return src.Authorize(ctx, q, s, false)
	}, func(q *query.Query) (int64, int32, error) {
		var rows []*models.AnswerAttempt
		rows, err = src.Attempts(ctx, q, true)
		if err != nil {
			return 0, 0, err
		}
		now := time.Now().UTC()
		// 已提交的主观错题仍使用原答卷自评，避免重复开卷。
		if len(rows) > 0 && (rows[0].Status == 1 || kind == 4 && rows[0].Status == 2) {
			current := rows[0]
			if current.DeadlineAt != nil && !now.Before(*current.DeadlineAt) {
				return 0, 0, assessment.Closed()
			}
			if current.ModeSessionID != s.Mode.ID {
				m := q.StudentModeSession
				var count int64
				count, err = m.WithContext(ctx).Where(m.TenantID.Eq(s.TenantID), m.ID.Eq(current.ModeSessionID), m.ActiveSlot.Eq(1), m.ExpiresAt.Gt(now)).Count()
				if err != nil {
					return 0, 0, err
				}
				if count != 0 {
					return 0, 0, assessment.Conflict()
				}
				t := q.AnswerAttempt
				current.Revision++
				_, err = t.WithContext(ctx).Where(t.TenantID.Eq(s.TenantID), t.ID.Eq(current.ID)).UpdateSimple(t.ModeSessionID.Value(s.Mode.ID), t.ActorID.Value(s.UserID), t.Revision.Value(current.Revision))
				if err != nil {
					return 0, 0, err
				}
			}
			return current.ID, current.Revision, nil
		}
		var round, purpose int32
		var due *time.Time
		round, purpose, due, err = src.Round(now, true, rows)
		if err != nil {
			return 0, 0, err
		}
		if kind == 4 && len(rows) > 0 {
			round = rows[0].RoundNo + 1
		}
		a := &models.AnswerAttempt{TenantID: s.TenantID, SourceKind: kind, SourceID: id, RoundNo: round, Purpose: purpose, Channel: 1, ActorID: s.UserID, ModeSessionID: s.Mode.ID, Status: 1, StartedAt: now, DeadlineAt: due, Revision: 1, CreatedBy: s.UserID, UpdatedBy: s.UserID}
		t := q.AnswerAttempt
		if err = t.WithContext(ctx).Omit(t.TotalScore).Create(a); err != nil {
			return 0, 0, err
		}
		switch kind {
		case 1:
			p := q.PracticeSession
			_, err = p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.ID.Eq(id)).UpdateSimple(p.Status.Value(2), p.Revision.Add(1), p.UpdatedBy.Value(s.UserID))
		case 3:
			e := q.ExamCandidate
			_, err = e.WithContext(ctx).Where(e.TenantID.Eq(s.TenantID), e.ID.Eq(id)).UpdateSimple(e.Status.Value(2), e.UsedAttempts.Value(round), e.Revision.Add(1), e.UpdatedBy.Value(s.UserID))
		}
		return a.ID, 1, err
	})
	if err != nil {
		return nil, err
	}
	var a *models.AnswerAttempt
	src, a, err = assessment.LookupAttempt(ctx, s.Q, s, attemptID, false, false)
	if err != nil {
		return nil, err
	}
	if a.ModeSessionID != s.Mode.ID {
		return nil, assessment.Denied()
	}
	out := &appv1.StartAttemptResponse{AttemptId: a.ID, Revision: a.Revision, RoundNo: a.RoundNo, ServerTime: assessment.Time(new(time.Now().UTC()))}
	if src.Kind == 4 && a.Status == 2 {
		out.PendingReview = true
		return out, nil
	}
	if a.Status != 1 {
		return nil, assessment.Submitted()
	}
	var sheet []*assessment.Item
	sheet, err = src.Sheet(ctx, s.Q, a)
	if err != nil {
		return nil, err
	}
	var answers map[int32][]string
	_, answers, err = assessment.Responses(ctx, s.Q, a)
	if err != nil {
		return nil, err
	}
	if a.DeadlineAt != nil {
		out.DeadlineAt = new(assessment.Time(a.DeadlineAt))
	}
	for _, item := range sheet {
		out.Items = append(out.Items, item.Study(answers[item.Seq]))
	}
	return out, nil
}

// SubmitAttempt 结算最后保存的答案，或对已交的主观错题复习补评。
func (c *AnswerAttemptCase) SubmitAttempt(ctx context.Context, req *appv1.SubmitAttemptRequest) (*appv1.SubmitAttemptResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	if s.Mode == nil {
		return nil, assessment.Denied()
	}
	var src *assessment.Source
	var a *models.AnswerAttempt
	_, _, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, func(q *query.Query) error {
		src, a, err = assessment.LookupAttempt(ctx, q, s, req.Id, false, true)
		if err != nil {
			return err
		}
		if a.ModeSessionID != s.Mode.ID {
			return assessment.Denied()
		}
		return nil
	}, func(q *query.Query) (int64, int32, error) {
		if a.Revision != req.Revision {
			return 0, 0, assessment.Conflict()
		}
		if req.ReviewVerdict != nil || req.ReviewScore != nil {
			// 只有家庭学生本人能为最近一次已交、待评的单题复习补评。
			if s.Mode.Scope != 1 || src.Kind != 4 || a.Status != 2 || req.ReviewVerdict == nil {
				return 0, 0, assessment.Denied()
			}
			var rows []*models.AnswerAttempt
			rows, err = src.Attempts(ctx, q, true)
			if err != nil {
				return 0, 0, err
			}
			if len(rows) == 0 || rows[0].ID != a.ID {
				return 0, 0, assessment.Conflict()
			}
			results := []*adminv1.GradingResult{{Seq: 1, Verdict: req.GetReviewVerdict(), Score: req.ReviewScore}}
			_, err = src.Grade(ctx, q, a, s.UserID, 4, nil, results, "", "")
			return a.ID, a.Revision, err
		}
		if a.Status != 1 {
			return 0, 0, assessment.Submitted()
		}
		if src.Kind == 2 && src.Home.Status != 2 {
			return 0, 0, assessment.Closed()
		}
		err = src.Settle(ctx, q, a, time.Now().UTC())
		return a.ID, a.Revision, err
	})
	if err != nil {
		return nil, err
	}
	if s.Mode.Scope == 2 {
		return &appv1.SubmitAttemptResponse{Feedback: &appv1.AttemptFeedback{AttemptId: a.ID, RoundNo: a.RoundNo, Status: commonv1.AttemptStatus(a.Status), SubmittedAt: assessment.Time(a.SubmittedAt)}}, nil
	}
	var feedback *appv1.AttemptFeedback
	feedback, err = src.Feedback(ctx, s.Q, s, a)
	if err != nil {
		return nil, err
	}
	return &appv1.SubmitAttemptResponse{Feedback: feedback}, nil
}

// GetAttemptFeedback 每次访问都重新检查授权和成绩可见范围。
func (c *AnswerAttemptCase) GetAttemptFeedback(ctx context.Context, req *appv1.GetAttemptFeedbackRequest) (*appv1.GetAttemptFeedbackResponse, error) {
	feedback, err := attemptFeedback(ctx, c.BaseCase, c.store, req.Id)
	if err != nil {
		return nil, err
	}
	return &appv1.GetAttemptFeedbackResponse{Feedback: feedback}, nil
}

// attemptFeedback 讲评与单题讲解均按最新授权过滤，学校设备只允许当前作答。
func attemptFeedback(ctx context.Context, base *biz.BaseCase, store *data.Data, id int64) (*appv1.AttemptFeedback, error) {
	s, err := assessment.Open(ctx, base, store, false)
	if err != nil {
		return nil, err
	}
	if s.Mode != nil && s.Mode.Scope == 2 {
		return nil, assessment.Denied()
	}
	var src *assessment.Source
	var a *models.AnswerAttempt
	src, a, err = assessment.LookupAttempt(ctx, s.Q, s, id, false, false)
	if err != nil {
		return nil, err
	}
	return src.Feedback(ctx, s.Q, s, a)
}
