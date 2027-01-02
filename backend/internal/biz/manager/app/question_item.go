package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
)

// QuestionItemCase 负责练习选题业务。
type QuestionItemCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewQuestionItemCase 创建练习选题业务实例。
func NewQuestionItemCase(base *biz.BaseCase, store *data.Data) *QuestionItemCase {
	return &QuestionItemCase{BaseCase: base, store: store}
}

// ListPracticeChoices 按题型和难度汇总共享题量。
func (c *QuestionItemCase) ListPracticeChoices(ctx context.Context, req *appv1.ListPracticeChoicesRequest) (*appv1.ListPracticeChoicesResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var choices []*appv1.PracticeChoice
	var ids []int64
	choices, ids, err = question.Available(ctx, q, actor.TenantId, req.GradeId, req.SubjectId, req.PointIds)
	if err != nil {
		return nil, err
	}
	result := &appv1.ListPracticeChoicesResponse{Total: int32(len(ids))}
	groups := map[[2]int32]*appv1.PracticeChoice{}
	for _, choice := range choices {
		if choice.RuleId != nil {
			result.Items = append(result.Items, choice)
			continue
		}
		key := [2]int32{int32(choice.Kind), int32(choice.Difficulty)}
		if group := groups[key]; group != nil {
			group.Count++
			continue
		}
		choice.PointIds = req.PointIds
		groups[key] = choice
		result.Items = append(result.Items, choice)
	}
	return result, nil
}
