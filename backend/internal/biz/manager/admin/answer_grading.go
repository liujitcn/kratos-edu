package admin

import (
	"context"
	"strings"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assistant"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"google.golang.org/protobuf/proto"
)

// AnswerGradingCase 答卷评分业务。
type AnswerGradingCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewAnswerGradingCase 创建答卷评分业务实例。
func NewAnswerGradingCase(baseCase *biz.BaseCase, store *data.Data) *AnswerGradingCase {
	return &AnswerGradingCase{BaseCase: baseCase, store: store}
}

// SuggestGrading 仅发送题面、原作答和评分标准，附件、身份与原始成绩不会发送给模型。
func (c *AnswerGradingCase) SuggestGrading(ctx context.Context, req *adminv1.SuggestGradingRequest) (*adminv1.SuggestGradingResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	var a *models.AnswerAttempt
	src, a, err = assessment.LookupAttempt(ctx, s.Q, s, req.Id, true, false)
	if err != nil {
		return nil, err
	}
	if a.Status != 2 {
		return nil, assessment.Conflict()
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
	out := &adminv1.SuggestGradingResponse{}
	var comments []string
	for _, item := range sheet {
		if len(answers[item.Seq]) == 0 {
			out.ReviewSeqs = append(out.ReviewSeqs, item.Seq)
			continue
		}
		var suggestion struct {
			Score   int32  `json:"score"`
			Comment string `json:"comment"`
			Review  bool   `json:"review"`
		}
		err = assistant.Generate(ctx, "根据标准答案和评分要点提供单题建议。score 为百分之一分，不能超过满分。给出简短可编辑评语，存在歧义请将 review 设为 true", map[string]any{"question": item.Study(answers[item.Seq]), "rubric": item.Question.Rubric, "answer": item.Question.AnswerKey}, &suggestion)
		if err != nil {
			return nil, err
		}
		if suggestion.Score < 0 || suggestion.Score > item.MaxScore || suggestion.Review {
			out.ReviewSeqs = append(out.ReviewSeqs, item.Seq)
			continue
		}
		result := &adminv1.GradingResult{Seq: item.Seq, Score: &suggestion.Score, Feedback: suggestion.Comment, Verdict: 3}
		switch suggestion.Score {
		case 0:
			result.Verdict = 2
		case item.MaxScore:
			result.Verdict = 1
		}
		out.Items = append(out.Items, result)
		comments = append(comments, suggestion.Comment)
	}
	out.Comment = strings.Join(comments, "\n")
	if len(out.Items) == 0 {
		out.Comment = "缺少可核对的逐题作答，请老师核对原卷。"
	}
	return out, nil
}

// GradeAttempt 首次终判，已有评分须走改判。
func (c *AnswerGradingCase) GradeAttempt(ctx context.Context, req *adminv1.GradeAttemptRequest) (*adminv1.GradeAttemptResponse, error) {
	return c.grade(ctx, req, req.Id, req.ExpectedGradingVersion, req.TotalScore, req.ItemResults, req.Comment, "")
}

// RegradeAttempt 改判必须保留原判并提供依据。
func (c *AnswerGradingCase) RegradeAttempt(ctx context.Context, req *adminv1.RegradeAttemptRequest) (*adminv1.RegradeAttemptResponse, error) {
	if req.ChangeReason == "" || req.ExpectedGradingVersion < 1 {
		return nil, relations.Invalid("请填写改判依据并提供原判版本")
	}
	out, err := c.grade(ctx, req, req.Id, req.ExpectedGradingVersion, req.TotalScore, req.ItemResults, req.Comment, req.ChangeReason)
	if err != nil {
		return nil, err
	}
	return &adminv1.RegradeAttemptResponse{AttemptId: out.AttemptId, GradingVersion: out.GradingVersion, CorrectionSeqs: out.CorrectionSeqs}, nil
}

// grade 在来源与答卷锁内核对评分版本，幂等重试按原始评分版本恢复结果。
func (c *AnswerGradingCase) grade(ctx context.Context, req proto.Message, id int64, version int32, total *int32, results []*adminv1.GradingResult, comment, reason string) (*adminv1.GradeAttemptResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	var a *models.AnswerAttempt
	out := &adminv1.GradeAttemptResponse{}
	out.AttemptId, out.GradingVersion, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, func(q *query.Query) error {
		src, a, err = assessment.LookupAttempt(ctx, q, s, id, true, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if a.GradingVersion != version || a.Purpose == 3 || src.Kind == 2 && src.Home.Status == 4 {
			return 0, 0, assessment.Conflict()
		}
		method := int32(2)
		if reason != "" {
			method = 3
		}
		if method == 2 && a.Status != 2 || method == 3 && a.Status != 3 {
			return 0, 0, assessment.Conflict()
		}
		_, err = src.Grade(ctx, q, a, s.UserID, method, total, results, comment, reason)
		return a.ID, a.GradingVersion, err
	})
	if err != nil {
		return nil, err
	}
	for _, result := range results {
		if result.Verdict == 2 || result.Verdict == 3 {
			out.CorrectionSeqs = append(out.CorrectionSeqs, result.Seq)
		}
	}
	return out, nil
}
