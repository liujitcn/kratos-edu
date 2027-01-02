package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assistant"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
)

// AnswerItemCase 逐题作答业务。
type AnswerItemCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewAnswerItemCase 创建逐题作答业务实例。
func NewAnswerItemCase(baseCase *biz.BaseCase, store *data.Data) *AnswerItemCase {
	return &AnswerItemCase{BaseCase: baseCase, store: store}
}

// SaveResponse 使用答卷版本序列化逐题保存。考试和班级作业不返回即时判定。
func (c *AnswerItemCase) SaveResponse(ctx context.Context, req *appv1.SaveResponseRequest) (*appv1.SaveResponseResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	if s.Mode == nil {
		return nil, assessment.Denied()
	}
	out := &appv1.SaveResponseResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var src *assessment.Source
		var a *models.AnswerAttempt
		src, a, err = assessment.LookupAttempt(ctx, q, s, req.Id, false, true)
		if err != nil {
			return err
		}
		if a.ModeSessionID != s.Mode.ID {
			return assessment.Denied()
		}
		if a.Status != 1 {
			return assessment.Submitted()
		}
		if a.Revision != req.Revision {
			return assessment.Conflict()
		}
		if a.DeadlineAt != nil && !time.Now().Before(*a.DeadlineAt) || src.Kind == 2 && src.Home.Status != 2 {
			return assessment.Closed()
		}
		var sheet []*assessment.Item
		sheet, err = src.Sheet(ctx, q, a)
		if err != nil {
			return err
		}
		index := slices.IndexFunc(sheet, func(item *assessment.Item) bool { return item.Seq == req.Seq })
		if index < 0 {
			return relations.Invalid("题序无效")
		}
		item := sheet[index]
		var result *adminv1.GradingResult
		result, err = item.Check(req.Response)
		if err != nil {
			return err
		}
		var raw []byte
		raw, err = json.Marshal(req.Response)
		if err != nil {
			return err
		}
		i := q.AnswerItem
		var saved *models.AnswerItem
		saved, err = i.WithContext(ctx).Where(i.TenantID.Eq(s.TenantID), i.AttemptID.Eq(a.ID), i.Seq.Eq(req.Seq)).First()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = i.WithContext(ctx).Omit(i.Score, i.Verdict).Create(&models.AnswerItem{TenantID: s.TenantID, AttemptID: a.ID, Seq: req.Seq, Response: string(raw), Revision: 1, CreatedBy: s.UserID, UpdatedBy: s.UserID})
		} else if err == nil {
			_, err = i.WithContext(ctx).Where(i.TenantID.Eq(s.TenantID), i.ID.Eq(saved.ID)).UpdateSimple(i.Response.Value(string(raw)), i.Revision.Add(1), i.UpdatedBy.Value(s.UserID))
		}
		if err != nil {
			return err
		}
		t := q.AnswerAttempt
		_, err = t.WithContext(ctx).Where(t.TenantID.Eq(s.TenantID), t.ID.Eq(a.ID)).UpdateSimple(t.Revision.Add(1), t.UpdatedBy.Value(s.UserID))
		if err != nil {
			return err
		}
		out.Revision = a.Revision + 1
		if src.Kind == 1 && len(req.Response) > 0 && result.Verdict != 4 {
			out.Result = &appv1.StudyResult{Seq: req.Seq, Verdict: result.Verdict, Score: result.Score, AnswerKey: item.Question.AnswerKey, Explanation: item.Question.Explanation}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ExplainItem 仅发送已开放的一题，服务不可用时保留原解析。
func (c *AnswerItemCase) ExplainItem(ctx context.Context, req *appv1.ExplainItemRequest) (*appv1.ExplainItemResponse, error) {
	feedback, err := attemptFeedback(ctx, c.BaseCase, c.store, req.Id)
	if err != nil {
		return nil, err
	}
	if !feedback.FeedbackVisible {
		return nil, kerrors.Forbidden("NOT_RELEASED", "当前未开放讲评")
	}
	for _, item := range feedback.Items {
		if item.Seq != req.Seq {
			continue
		}
		var generated struct {
			Explanation string `json:"explanation"`
		}
		err = assistant.Generate(ctx, "请依据这道题目和答案，用适合学生的短句分步讲解，指出容易出错的地方", item, &generated)
		if err == nil && generated.Explanation != "" {
			return &appv1.ExplainItemResponse{Explanation: generated.Explanation, Generated: true}, nil
		}
		if item.Explanation == "" {
			return nil, kerrors.ServiceUnavailable("MODEL_UNAVAILABLE", "本题暂无解析，请稍后重试")
		}
		return &appv1.ExplainItemResponse{Explanation: item.Explanation}, nil
	}
	return nil, relations.Invalid("题序无效")
}
