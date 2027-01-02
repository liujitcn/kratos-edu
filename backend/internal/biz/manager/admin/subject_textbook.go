package admin

import (
	"context"
	"errors"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SubjectTextbookCase 管理教材业务。
type SubjectTextbookCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewSubjectTextbookCase 创建教材业务实例。
func NewSubjectTextbookCase(base *biz.BaseCase, store *data.Data) *SubjectTextbookCase {
	return &SubjectTextbookCase{BaseCase: base, store: store}
}

// SaveTextbook 维护教材并检查引用范围。
func (c *SubjectTextbookCase) SaveTextbook(ctx context.Context, req *adminv1.SaveTextbookRequest) (*adminv1.SaveTextbookResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	t := actor.TenantId
	row := &models.SubjectTextbook{ID: req.GetId(), TenantID: t, CreatedBy: actor.UserId, UpdatedBy: actor.UserId, SubjectID: req.SubjectId, GradeID: req.GradeId, Name: req.Name, Edition: req.Edition, Volume: req.Volume, Enabled: req.Enabled}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		x := q.SubjectTextbook
		s, g := q.SubjectInfo, q.SubjectGrade
		_, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(t), s.ID.Eq(req.SubjectId), s.Enabled.Is(true)).First()
		if err != nil {
			return err
		}
		_, err = g.WithContext(ctx).Where(g.TenantID.Eq(t), g.ID.Eq(req.GradeId), g.Enabled.Is(true)).First()
		if err != nil {
			return err
		}
		scope := x.WithContext(ctx).Where(x.TenantID.Eq(t), x.SubjectID.Eq(req.SubjectId), x.GradeID.Eq(req.GradeId))

		if row.ID == 0 {
			err = x.WithContext(ctx).Create(row)
		} else {
			_, err = scope.WithContext(ctx).Where(x.ID.Eq(row.ID)).First()
			if err != nil {
				return err
			}
			_, err = scope.Where(x.ID.Eq(row.ID)).Select(x.Name, x.Edition, x.Volume, x.Enabled, x.UpdatedBy, x.UpdatedAt).Updates(row)
		}
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		if errorsx.IsDuplicateKey(err) || errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorsx.Conflict("教材重复")
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.InvalidArgument("教材或引用的目录不存在或已停用")
		}
		return nil, err
	}
	return &adminv1.SaveTextbookResponse{Textbook: &adminv1.Textbook{Id: row.ID, SubjectId: req.SubjectId, GradeId: req.GradeId, Name: req.Name, Edition: req.Edition, Volume: req.Volume, Enabled: req.Enabled, UpdatedAt: relations.Stamp(row.UpdatedAt)}}, nil
}
