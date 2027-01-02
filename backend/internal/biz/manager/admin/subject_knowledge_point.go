package admin

import (
	"context"
	"errors"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/catalog"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SubjectKnowledgePointCase 管理知识点业务。
type SubjectKnowledgePointCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewSubjectKnowledgePointCase 创建知识点业务实例。
func NewSubjectKnowledgePointCase(base *biz.BaseCase, store *data.Data) *SubjectKnowledgePointCase {
	return &SubjectKnowledgePointCase{BaseCase: base, store: store}
}

// SaveKnowledgePoint 维护知识点并检查引用范围。
func (c *SubjectKnowledgePointCase) SaveKnowledgePoint(ctx context.Context, req *adminv1.SaveKnowledgePointRequest) (*adminv1.SaveKnowledgePointResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	t := actor.TenantId
	row := &models.SubjectKnowledgePoint{ID: req.GetId(), TenantID: t, CreatedBy: actor.UserId, UpdatedBy: actor.UserId, SubjectID: req.SubjectId, ParentID: req.ParentId, Code: req.Code, Name: req.Name, SortNo: req.SortNo, Enabled: req.Enabled}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		x := q.SubjectKnowledgePoint
		s := q.SubjectInfo
		_, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(t), s.ID.Eq(req.SubjectId), s.Enabled.Is(true)).First()
		if err != nil {
			return err
		}
		scope := x.WithContext(ctx).Where(x.TenantID.Eq(t), x.SubjectID.Eq(req.SubjectId))
		if req.SortNo < 0 || req.ParentId < 0 {
			return errorsx.InvalidArgument("排序和父节点不能为负数")
		}
		var nodes []*models.SubjectKnowledgePoint
		nodes, err = scope.WithContext(ctx).Find()
		if err != nil {
			return err
		}
		parents := make(map[int64]int64, len(nodes))
		for _, v := range nodes {
			if v.Enabled || !req.Enabled {
				parents[v.ID] = v.ParentID
			}
		}
		err = catalog.CheckParent(parents, row.ID, req.ParentId)
		if err != nil {
			return err
		}
		if row.ID == 0 {
			err = x.WithContext(ctx).Create(row)
		} else {
			_, err = scope.WithContext(ctx).Where(x.ID.Eq(row.ID)).First()
			if err != nil {
				return err
			}
			_, err = scope.Where(x.ID.Eq(row.ID)).Select(x.ParentID, x.Code, x.Name, x.SortNo, x.Enabled, x.UpdatedBy, x.UpdatedAt).Updates(row)
		}
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		if errorsx.IsDuplicateKey(err) || errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorsx.Conflict("知识点重复")
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.InvalidArgument("知识点或引用的目录不存在或已停用")
		}
		return nil, err
	}
	return &adminv1.SaveKnowledgePointResponse{Point: &adminv1.KnowledgePoint{Id: row.ID, SubjectId: req.SubjectId, ParentId: req.ParentId, Code: req.Code, Name: req.Name, SortNo: req.SortNo, Enabled: req.Enabled, UpdatedAt: relations.Stamp(row.UpdatedAt)}}, nil
}
