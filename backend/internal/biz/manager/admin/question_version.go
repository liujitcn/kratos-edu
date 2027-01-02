package admin

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm/clause"
)

// QuestionVersionCase 负责题目版本业务。
type QuestionVersionCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewQuestionVersionCase 创建题目版本业务实例。
func NewQuestionVersionCase(base *biz.BaseCase, store *data.Data) *QuestionVersionCase {
	return &QuestionVersionCase{BaseCase: base, store: store}
}

// ReviewQuestionVersion 串行审核最新版本并切换选用指针。
func (c *QuestionVersionCase) ReviewQuestionVersion(ctx context.Context, req *adminv1.ReviewQuestionVersionRequest) (*adminv1.ReviewQuestionVersionResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	if !req.Approve && req.Reason == "" {
		return nil, errorsx.InvalidArgument("退回时需填写原因")
	}
	t, u, manage := actor.TenantId, actor.UserId, sharedWriter(actor.RoleCode)
	var id int64
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		i, v := q.QuestionItem, q.QuestionVersion
		var version *models.QuestionVersion
		version, err = v.WithContext(ctx).Where(v.TenantID.Eq(t), v.ID.Eq(req.Id)).First()
		if err != nil {
			return err
		}
		var item *models.QuestionItem
		item, err = i.WithContext(ctx).Where(i.TenantID.Eq(t), i.ID.Eq(version.QuestionID)).First()
		if err != nil {
			return err
		}
		_, err = question.Bank(ctx, q, t, u, item.BankID, manage, true)
		if err != nil {
			return err
		}
		id, _, err = task.Once(ctx, q, t, u, req, commonv1.ResourceKind_RESOURCE_KIND_QUESTION_ITEM, func() (int64, int32, error) {
			item, err = i.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(i.TenantID.Eq(t), i.ID.Eq(version.QuestionID)).First()
			if err != nil {
				return 0, 0, err
			}
			var latest *models.QuestionVersion
			latest, err = v.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(v.TenantID.Eq(t), v.QuestionID.Eq(item.ID)).Order(v.VersionNo.Desc()).First()
			if err != nil {
				return 0, 0, err
			}
			if item.Revision != req.Revision || item.Status == 3 || latest.ID != req.Id || latest.Status > 2 {
				return 0, 0, relations.Conflict()
			}
			next := int32(4)
			if req.Approve {
				next = 3
				item.Status = 2
				item.CurrentVersionID = req.Id
			}
			_, err = v.WithContext(ctx).Where(v.TenantID.Eq(t), v.ID.Eq(req.Id)).UpdateSimple(v.Status.Value(next), v.ReviewerID.Value(u), v.ReviewedAt.Value(time.Now().UTC()), v.Reason.Value(req.Reason))
			if err != nil {
				return 0, 0, err
			}
			_, err = i.WithContext(ctx).Where(i.TenantID.Eq(t), i.ID.Eq(item.ID)).UpdateSimple(i.Status.Value(item.Status), i.CurrentVersionID.Value(item.CurrentVersionID), i.Revision.Add(1))
			return item.ID, item.Revision + 1, err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	var detail *adminv1.GetQuestionResponse
	detail, err = questionDetail(ctx, c.store.Query(ctx), t, u, id, req.Id, manage, false)
	if err != nil {
		return nil, err
	}
	return &adminv1.ReviewQuestionVersionResponse{Question: detail.Question}, nil
}

// versionDTO 生成教师可查看的题目及审核记录。
func versionDTO(v *models.QuestionVersion, s question.Snapshot) *adminv1.VersionDetail {
	out := &adminv1.VersionDetail{Id: v.ID, QuestionId: v.QuestionID, VersionNo: v.VersionNo, Kind: commonv1.QuestionKind(s.Kind), Difficulty: commonv1.QuestionDifficulty(s.Difficulty), Stem: s.Stem, Material: s.Material, AnswerKey: s.AnswerKey, Rubric: s.Rubric, Explanation: s.Explanation, PointIds: s.PointIDs, Status: commonv1.QuestionVersionStatus(v.Status), Reason: v.Reason, ReviewerId: v.ReviewerID}
	for _, o := range s.Options {
		out.Options = append(out.Options, &adminv1.QuestionOption{Id: o.ID, Content: o.Content})
	}
	if v.ReviewedAt != nil {
		out.ReviewedAt = relations.Stamp(*v.ReviewedAt)
	}
	return out
}
