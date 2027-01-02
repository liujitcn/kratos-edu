package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
)

// ReviewPlanCase 负责复习计划业务。
type ReviewPlanCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewReviewPlanCase 创建复习计划业务实例。
func NewReviewPlanCase(base *biz.BaseCase, store *data.Data) *ReviewPlanCase {
	return &ReviewPlanCase{BaseCase: base, store: store}
}

// ListDueReviews 按家庭日期汇总可复习原题。
func (c *ReviewPlanCase) ListDueReviews(ctx context.Context, req *appv1.ListDueReviewsRequest) (*appv1.ListDueReviewsResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	date := req.Date
	if date == "" {
		date = "today"
	}
	items := &appv1.ListDueReviewsResponse{}
	items.Items, err = visibleMistakes(ctx, s, &appv1.PageMistakesRequest{StudentId: req.StudentId, SubjectId: req.SubjectId, Status: new(commonv1.MistakeStatus_MISTAKE_STATUS_PENDING)}, date)
	return items, err
}
