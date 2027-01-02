package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"gorm.io/gorm/clause"
)

// ClassroomGuardianCase 管理家长授权业务。
type ClassroomGuardianCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomGuardianCase 创建家长授权业务实例。
func NewClassroomGuardianCase(base *biz.BaseCase, store *data.Data) *ClassroomGuardianCase {
	return &ClassroomGuardianCase{BaseCase: base, store: store}
}

// UnlinkClassroom 只解除本人的指定家校授权。
func (c *ClassroomGuardianCase) UnlinkClassroom(ctx context.Context, req *appv1.UnlinkClassroomRequest) (*appv1.UnlinkClassroomResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		g := q.ClassroomGuardian
		_, err = g.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(g.TenantID.Eq(a.TenantId), g.ID.Eq(req.Id), g.GuardianID.Eq(a.UserId), g.ActiveSlot.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		return relations.RevokeLink(ctx, q, a.TenantId, a.UserId, req.Id, req.Reason)
	})
	if err != nil {
		return nil, err
	}
	return &appv1.UnlinkClassroomResponse{RevokedCount: 1}, nil
}
