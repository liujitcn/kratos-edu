package app

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"gorm.io/gorm/clause"
)

// FamilyMemberCase 管理家庭成员业务。
type FamilyMemberCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewFamilyMemberCase 创建家庭成员业务实例。
func NewFamilyMemberCase(base *biz.BaseCase, store *data.Data) *FamilyMemberCase {
	return &FamilyMemberCase{BaseCase: base, store: store}
}

// RemoveFamilyMember 移除受邀家长并释放资格。
func (c *FamilyMemberCase) RemoveFamilyMember(ctx context.Context, req *appv1.RemoveFamilyMemberRequest) (*appv1.RemoveFamilyMemberResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	count := int32(0)
	count, err = c.endMember(ctx, a.TenantId, a.UserId, req.Id, req.MemberId, false)
	if err != nil {
		return nil, err
	}
	return &appv1.RemoveFamilyMemberResponse{RevokedCount: count}, nil
}

// LeaveFamily 受邀家长退出当前家庭。
func (c *FamilyMemberCase) LeaveFamily(ctx context.Context, req *appv1.LeaveFamilyRequest) (*appv1.LeaveFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	var count int32
	count, err = c.endMember(ctx, a.TenantId, a.UserId, req.Id, 0, true)
	if err != nil {
		return nil, err
	}
	return &appv1.LeaveFamilyResponse{RevokedCount: count}, nil
}

// endMember 统一处理退出和移除，创建人不能通过此入口离开。
func (c *FamilyMemberCase) endMember(ctx context.Context, tenantID, userID, familyID, memberID int64, self bool) (int32, error) {
	var count int32
	err := c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		m := q.FamilyMember
		sel := m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(tenantID), m.FamilyID.Eq(familyID), m.ActiveSlot.Eq(1), m.Role.Eq(2))
		status := int32(3)
		if self {
			status = 2
			sel = sel.Where(m.UserID.Eq(userID))
		} else {
			_, err := ownerFamily(ctx, q, tenantID, userID, familyID)
			if err != nil {
				return err
			}
			sel = sel.Where(m.ID.Eq(memberID))
		}
		member, err := sel.First()
		if err != nil {
			return relations.AccessError(err)
		}
		count, err = changeGrants(ctx, q, userID, member, nil)
		if err != nil {
			return err
		}
		_, err = m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ID.Eq(member.ID)).UpdateSimple(m.ActiveSlot.Null(), m.Status.Value(status), m.LeftAt.Value(time.Now()), m.UpdatedBy.Value(userID))
		return err
	})
	return count, err
}
