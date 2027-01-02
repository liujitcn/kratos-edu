package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// QuestionBankCase 负责题库业务。
type QuestionBankCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewQuestionBankCase 创建题库业务实例。
func NewQuestionBankCase(base *biz.BaseCase, store *data.Data) *QuestionBankCase {
	return &QuestionBankCase{BaseCase: base, store: store}
}

// PageQuestionBanks 按账号和共享范围查询题库。
func (c *QuestionBankCase) PageQuestionBanks(ctx context.Context, req *adminv1.PageQuestionBanksRequest) (*adminv1.PageQuestionBanksResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	b := c.store.Query(ctx).QuestionBank
	scope := b.WithContext(ctx).Where(b.TenantID.Eq(actor.TenantId)).Where(b.WithContext(ctx).Where(b.OwnerID.Eq(actor.UserId)).Or(b.Visibility.Eq(2)))
	if req.SubjectId != nil {
		scope = scope.Where(b.SubjectID.Eq(*req.SubjectId))
	}
	if req.Status != nil {
		scope = scope.Where(b.Status.Eq(int32(*req.Status)))
	}
	if req.Visibility != nil {
		scope = scope.Where(b.Visibility.Eq(int32(*req.Visibility)))
	}
	if req.Keyword != "" {
		scope = scope.Where(b.Name.Like("%" + req.Keyword + "%"))
	}
	var rows []*models.QuestionBank
	var count int64
	rows, count, err = scope.Order(b.ID.Desc()).FindByPage(relations.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	result := &adminv1.PageQuestionBanksResponse{Total: int32(count)}
	for _, row := range rows {
		result.Items = append(result.Items, bankDTO(row, sharedWriter(actor.RoleCode)))
	}
	return result, nil
}

// SaveQuestionBank 创建题库或按修订号更新且不改变学科与归属。
func (c *QuestionBankCase) SaveQuestionBank(ctx context.Context, req *adminv1.SaveQuestionBankRequest) (*adminv1.SaveQuestionBankResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	manage := sharedWriter(actor.RoleCode)
	if req.Visibility == 2 && !manage {
		return nil, errorsx.PermissionDenied("没有共享题库维护权限")
	}
	row := &models.QuestionBank{ID: req.GetId(), TenantID: actor.TenantId, OwnerID: actor.UserId, SubjectID: req.SubjectId, Name: req.Name, Visibility: int32(req.Visibility), Status: int32(req.Status), Revision: 1, CreatedBy: actor.UserId, UpdatedBy: actor.UserId}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		b, s := q.QuestionBank, q.SubjectInfo
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(actor.TenantId), s.ID.Eq(req.SubjectId), s.Enabled.Is(true)).First()
		if err != nil {
			return err
		}
		if row.ID == 0 {
			return b.WithContext(ctx).Create(row)
		}
		var old *models.QuestionBank
		old, err = question.Bank(ctx, q, actor.TenantId, actor.UserId, row.ID, manage, true)
		if err != nil {
			return err
		}
		if old.Revision != req.Revision || old.SubjectID != row.SubjectID || old.Visibility != row.Visibility && old.OwnerID != actor.UserId {
			return relations.Conflict()
		}
		row.OwnerID = old.OwnerID
		row.Revision = old.Revision + 1
		_, err = b.WithContext(ctx).Where(b.TenantID.Eq(actor.TenantId), b.ID.Eq(row.ID)).Select(b.Name, b.Status, b.Visibility, b.Revision, b.UpdatedBy, b.UpdatedAt).Updates(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.SaveQuestionBankResponse{Bank: bankDTO(row, manage)}, nil
}

// sharedWriter 共享内容维护需独立角色。
func sharedWriter(code string) bool { return code == "catalog_manager" || code == "question_manager" }

// bankDTO 返回题库的实际操作范围。
func bankDTO(row *models.QuestionBank, manage bool) *adminv1.QuestionBank {
	return &adminv1.QuestionBank{Id: row.ID, SubjectId: row.SubjectID, Name: row.Name, Visibility: commonv1.QuestionBankVisibility(row.Visibility), OwnerId: row.OwnerID, Status: commonv1.QuestionBankStatus(row.Status), Revision: row.Revision, Writable: row.Visibility == 1 || manage}
}
