package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// PracticeSessionCase 负责练习题单业务。
type PracticeSessionCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewPracticeSessionCase 创建练习题单业务实例。
func NewPracticeSessionCase(base *biz.BaseCase, store *data.Data) *PracticeSessionCase {
	return &PracticeSessionCase{BaseCase: base, store: store}
}

// GetPracticeSession 按实际学习者返回题面和已提交反馈。
func (c *PracticeSessionCase) GetPracticeSession(ctx context.Context, req *appv1.GetPracticeSessionRequest) (*appv1.GetPracticeSessionResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	src, err = practiceSource(ctx, s, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	out := &appv1.GetPracticeSessionResponse{Session: practiceSession(src.Practice)}
	var items []*assessment.Item
	items, err = src.Sheet(ctx, s.Q, nil)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out.Items = append(out.Items, item.Study(nil))
	}
	if src.Practice.Status == 3 || src.Practice.Status == 4 {
		var attempts []*models.AnswerAttempt
		attempts, err = src.Attempts(ctx, s.Q, false)
		if err != nil {
			return nil, err
		}
		if len(attempts) > 0 {
			var feedback *appv1.AttemptFeedback
			feedback, err = src.Feedback(ctx, s.Q, s, attempts[0])
			if err != nil {
				return nil, err
			}
			out.Results = feedback.Items
			if feedback.Status == 2 {
				out.Session.Status = 4
			}
		}
	}
	return out, nil
}

// PrintPractice 成人核对页和空白练习单分别投影。
func (c *PracticeSessionCase) PrintPractice(ctx context.Context, req *appv1.PrintPracticeRequest) (*appv1.PrintPracticeResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	src, err = practiceSource(ctx, s, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	var items []*assessment.Item
	items, err = src.Sheet(ctx, s.Q, nil)
	if err != nil {
		return nil, err
	}
	out := &appv1.PrintPracticeResponse{}
	for _, item := range items {
		if req.AnswerSheet {
			out.Answers = append(out.Answers, &appv1.StudyResult{Seq: item.Seq, AnswerKey: item.Question.AnswerKey, Explanation: item.Question.Explanation})
		} else {
			out.Items = append(out.Items, item.Study(nil))
		}
	}
	return out, nil
}

// RecordPracticeResult 锁定练习轮次并独立登记自评和家长评价。
func (c *PracticeSessionCase) RecordPracticeResult(ctx context.Context, req *appv1.RecordPracticeResultRequest) (*appv1.RecordPracticeResultResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	if s.Mode != nil && !req.SelfAssessed {
		return nil, assessment.Denied()
	}
	var src *assessment.Source
	var online *models.AnswerAttempt
	var sheet []*assessment.Item
	out := &appv1.RecordPracticeResultResponse{}
	out.AttemptId, _, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, func(q *query.Query) error {
		src, err = practiceSource(ctx, s, q, req.Id, true)
		if err != nil || src.Practice.Status < 3 {
			return err
		}
		// 兼容旧版已标记完成、实际仍待评的在线练习。幂等重放也需返回原自动判题数。
		var attempts []*models.AnswerAttempt
		attempts, err = src.Attempts(ctx, q, true)
		if err != nil || len(attempts) == 0 || attempts[0].Channel != 1 {
			return err
		}
		online = attempts[0]
		sheet, err = src.Sheet(ctx, q, online)
		if err != nil {
			return err
		}
		for _, item := range sheet {
			if item.Question.Kind != 5 {
				out.FormalCount++
			}
		}
		return nil
	}, func(q *query.Query) (int64, int32, error) {
		if src.Practice.Revision != req.Revision {
			return 0, 0, assessment.Conflict()
		}
		a := online
		var results []*adminv1.GradingResult
		if a == nil {
			a, err = src.Receive(ctx, q, s.UserID, 1, req.Revision, 3)
			if err != nil {
				return 0, 0, err
			}
		} else {
			if a.Status != 2 {
				return 0, 0, assessment.Submitted()
			}
			if len(req.Items)+int(out.FormalCount) != len(sheet) {
				return 0, 0, relations.Invalid("请逐题完成主观题评价")
			}
			var saved map[int32]*models.AnswerItem
			saved, _, err = assessment.Responses(ctx, q, a)
			if err != nil {
				return 0, 0, err
			}
			// 自动判分只取服务器记录，Grade 校验题号重复和单题分值。
			for _, item := range sheet {
				if item.Question.Kind == 5 {
					continue
				}
				row := saved[item.Seq]
				if row == nil {
					return 0, 0, assessment.Conflict()
				}
				results = append(results, &adminv1.GradingResult{Seq: item.Seq, Verdict: commonv1.AnswerVerdict(row.Verdict), Score: &row.Score})
			}
		}
		for _, v := range req.Items {
			results = append(results, &adminv1.GradingResult{Seq: v.Seq, Verdict: v.Verdict, Score: v.Score})
			if online == nil && len(v.Response) > 0 {
				var raw []byte
				raw, err = json.Marshal(v.Response)
				if err != nil {
					return 0, 0, err
				}
				err = q.AnswerItem.WithContext(ctx).Create(&models.AnswerItem{TenantID: s.TenantID, AttemptID: a.ID, Seq: v.Seq, Response: string(raw), Revision: 1, CreatedBy: s.UserID, UpdatedBy: s.UserID})
				if err != nil {
					return 0, 0, err
				}
			}
		}
		method := int32(5)
		if req.SelfAssessed {
			method = 4
		}
		_, err = src.Grade(ctx, q, a, s.UserID, method, req.TotalScore, results, "", "")
		return a.ID, a.GradingVersion, err
	})
	if err != nil {
		return nil, err
	}
	if req.SelfAssessed {
		out.SelfCount = int32(len(req.Items))
	} else {
		out.GuardianCount = int32(len(req.Items))
	}
	return out, nil
}

// practiceSource 复用答题的来源、监护和设备校验。
func practiceSource(ctx context.Context, s *assessment.Scope, q *query.Query, id int64, lock bool) (*assessment.Source, error) {
	src, err := assessment.Load(ctx, q, s.TenantID, 1, id, lock)
	if err != nil {
		return nil, err
	}
	return src, src.Authorize(ctx, q, s, false)
}

// practiceSession 转换服务器时间和业务日期。
func practiceSession(r *models.PracticeSession) *appv1.PracticeSession {
	return &appv1.PracticeSession{Id: r.ID, PlanId: r.PlanID, StudyDate: r.StudyDate.Format(time.DateOnly), DueAt: assessment.Time(r.DueAt), CompletedAt: assessment.Time(r.CompletedAt), Status: commonv1.PracticeSessionStatus(r.Status), Revision: r.Revision}
}
