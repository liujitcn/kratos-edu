package app

import (
	"context"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// FamilyGuardianCase 管理监护授权业务。
type FamilyGuardianCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewFamilyGuardianCase 创建监护授权业务实例。
func NewFamilyGuardianCase(base *biz.BaseCase, store *data.Data) *FamilyGuardianCase {
	return &FamilyGuardianCase{BaseCase: base, store: store}
}

// SetGuardianChildren 调整受邀成员的孩子授权，保留未变的家校关系。
func (c *FamilyGuardianCase) SetGuardianChildren(ctx context.Context, req *appv1.SetGuardianChildrenRequest) (*appv1.SetGuardianChildrenResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.SetGuardianChildrenResponse{MemberId: req.MemberId, StudentIds: req.StudentIds}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.Id)
		if err != nil {
			return err
		}
		m := q.FamilyMember
		var member *models.FamilyMember
		member, err = m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(a.TenantId), m.FamilyID.Eq(req.Id), m.ID.Eq(req.MemberId), m.Role.Eq(2), m.ActiveSlot.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		res.RevokedCount, err = changeGrants(ctx, q, a.UserId, member, req.StudentIds)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// changeGrants 比较授权集合，只撤销不再允许的孩子及其关联班级。
func changeGrants(ctx context.Context, q *query.Query, actorID int64, member *models.FamilyMember, ids []int64) (int32, error) {
	g := q.FamilyGuardian
	if len(ids) > 0 {
		if err := checkChildren(ctx, q, member.TenantID, member.FamilyID, ids); err != nil {
			return 0, err
		}
	}
	grants, err := g.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(g.TenantID.Eq(member.TenantID), g.MemberID.Eq(member.ID), g.ActiveSlot.Eq(1)).Find()
	if err != nil {
		return 0, err
	}
	var count int32
	kept := map[int64]bool{}
	for _, grant := range grants {
		if slices.Contains(ids, grant.StudentID) {
			kept[grant.StudentID] = true
			continue
		}
		if err = revokeChild(ctx, q, actorID, grant); err != nil {
			return 0, err
		}
		count++
	}
	for _, id := range ids {
		if kept[id] {
			continue
		}
		err = g.WithContext(ctx).Create(&models.FamilyGuardian{TenantID: member.TenantID, FamilyID: member.FamilyID, MemberID: member.ID, StudentID: id, GuardianID: member.UserID, GrantedAt: time.Now(), ActiveSlot: 1, CreatedBy: actorID, UpdatedBy: actorID})
		if err != nil {
			return 0, err
		}
	}
	return count, nil
}

// checkChildren 要求本次授权的每个孩子属于同一有效家庭。
func checkChildren(ctx context.Context, q *query.Query, tenantID, familyID int64, ids []int64) error {
	s := q.StudentProfile
	n, err := s.WithContext(ctx).Where(s.TenantID.Eq(tenantID), s.FamilyID.Eq(familyID), s.Status.Eq(1), s.ID.In(ids...)).Count()
	if err != nil {
		return err
	}
	if n == 0 || int(n) != len(ids) {
		return relations.Invalid("请选择本家庭有效的孩子")
	}
	return nil
}

// revokeChild 联动关闭该家长的待审、家校授权和家庭设备学生模式。
func revokeChild(ctx context.Context, q *query.Query, actorID int64, grant *models.FamilyGuardian) error {
	g, h, p, m := q.FamilyGuardian, q.ClassroomGuardian, q.ClassroomApplication, q.StudentModeSession
	now := time.Now()
	_, err := g.WithContext(ctx).Where(g.TenantID.Eq(grant.TenantID), g.ID.Eq(grant.ID)).UpdateSimple(g.RevokedAt.Value(now), g.ActiveSlot.Null(), g.UpdatedBy.Value(actorID))
	if err != nil {
		return err
	}
	_, err = p.WithContext(ctx).Where(p.TenantID.Eq(grant.TenantID), p.ApplicantID.Eq(grant.GuardianID), p.StudentID.Eq(grant.StudentID), p.ActiveSlot.Eq(1)).UpdateSimple(p.ActiveSlot.Null(), p.Status.Value(6), p.DecidedAt.Value(now), p.UpdatedBy.Value(actorID))
	if err != nil {
		return err
	}
	_, err = m.WithContext(ctx).Where(m.TenantID.Eq(grant.TenantID), m.ActorID.Eq(grant.GuardianID), m.LearnerKind.Eq(1), m.LearnerID.Eq(grant.StudentID), m.ActiveSlot.Eq(1)).UpdateSimple(m.EndedAt.Value(now), m.ActiveSlot.Null(), m.EndReason.Value(4), m.UpdatedBy.Value(actorID))
	if err != nil {
		return err
	}
	var links []*models.ClassroomGuardian
	links, err = h.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(h.TenantID.Eq(grant.TenantID), h.FamilyGuardianID.Eq(grant.ID), h.ActiveSlot.Eq(1)).Find()
	if err != nil {
		return err
	}
	for _, link := range links {
		err = relations.RevokeLink(ctx, q, grant.TenantID, actorID, link.ID, "家庭授权已撤销")
		if err != nil {
			return err
		}
	}
	return task.Event(ctx, q, grant.TenantID, actorID, commonv1.TaskEventKind_TASK_EVENT_KIND_VISIBILITY_CHANGED, commonv1.ResourceKind_RESOURCE_KIND_FAMILY_GUARDIAN, grant.ID, 1, grant.GuardianID)
}
