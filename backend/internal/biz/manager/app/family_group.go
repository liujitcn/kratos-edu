package app

import (
	"context"
	"errors"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FamilyGroupCase 管理家庭业务。
type FamilyGroupCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewFamilyGroupCase 创建家庭业务实例。
func NewFamilyGroupCase(base *biz.BaseCase, store *data.Data) *FamilyGroupCase {
	return &FamilyGroupCase{BaseCase: base, store: store}
}

// GetCurrentFamily 获取本人的唯一有效家庭或待审记录。
func (c *FamilyGroupCase) GetCurrentFamily(ctx context.Context, req *appv1.GetCurrentFamilyRequest) (*appv1.GetCurrentFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	res := &appv1.GetCurrentFamilyResponse{IsTeacher: a.RoleCode == "teacher"}
	m := q.FamilyMember
	var member *models.FamilyMember
	member, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.UserID.Eq(a.UserId), m.ActiveSlot.Eq(1)).First()
	if err == nil {
		var family *appv1.FamilySummary
		family, err = familySummary(ctx, q, a.TenantId, a.UserId, member.FamilyID)
		if err != nil {
			return nil, err
		}
		res.Result = &appv1.GetCurrentFamilyResponse_Family{Family: family}
		return res, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	p := q.FamilyApplication
	var pending *models.FamilyApplication
	pending, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ApplicantID.Eq(a.UserId), p.ActiveSlot.Eq(1), p.ExpiresAt.Gt(time.Now())).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	var item *appv1.FamilyApplication
	item, err = familyApplication(ctx, q, pending, false)
	if err != nil {
		return nil, err
	}
	res.Result = &appv1.GetCurrentFamilyResponse_PendingApplication{PendingApplication: item}
	return res, nil
}

// CreateFamily 按账号互斥新建家庭与创建人成员。
func (c *FamilyGroupCase) CreateFamily(ctx context.Context, req *appv1.CreateFamilyRequest) (*appv1.CreateFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	if _, err = time.LoadLocation(req.Timezone); err != nil || req.Timezone == "" {
		return nil, relations.Invalid("请选择有效时区")
	}
	res := &appv1.CreateFamilyResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var id int64
		id, _, err = task.Once(ctx, q, a.TenantId, a.UserId, req, commonv1.ResourceKind_RESOURCE_KIND_FAMILY_GROUP, func() (int64, int32, error) {
			if err = freeAccount(ctx, q, a.TenantId, a.UserId, 0, true); err != nil {
				return 0, 0, err
			}
			family := &models.FamilyGroup{TenantID: a.TenantId, Name: req.Name, Timezone: req.Timezone, OwnerID: a.UserId, Status: 1, Revision: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
			if err = q.FamilyGroup.WithContext(ctx).Create(family); err != nil {
				return 0, 0, err
			}
			member := &models.FamilyMember{TenantID: a.TenantId, FamilyID: family.ID, UserID: a.UserId, Role: 1, Status: 1, ActiveSlot: 1, JoinedAt: time.Now(), CreatedBy: a.UserId, UpdatedBy: a.UserId}
			err = q.FamilyMember.WithContext(ctx).Create(member)
			return family.ID, 1, err
		})
		if err != nil {
			return err
		}
		res.Family, err = familySummary(ctx, q, a.TenantId, a.UserId, id)
		if err != nil {
			return err
		}
		res.MemberId = res.Family.MemberId
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GetFamily 仅对创建人展示全体成员及待审数。
func (c *FamilyGroupCase) GetFamily(ctx context.Context, req *appv1.GetFamilyRequest) (*appv1.GetFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	res := &appv1.GetFamilyResponse{}
	res.Family, err = familySummary(ctx, q, a.TenantId, a.UserId, req.Id)
	if err != nil {
		return nil, err
	}
	if res.Family.OwnerId != a.UserId {
		return res, nil
	}
	m, g, p := q.FamilyMember, q.FamilyGuardian, q.FamilyApplication
	var members []*models.FamilyMember
	members, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.FamilyID.Eq(req.Id), m.ActiveSlot.Eq(1)).Order(m.ID).Find()
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		item := &appv1.FamilyMember{MemberId: member.ID, UserId: member.UserID, Role: commonv1.FamilyMemberRole(member.Role), JoinedAt: relations.Stamp(member.JoinedAt)}
		item.Nickname, err = relations.AccountName(ctx, q, a.TenantId, member.UserID, false)
		if err != nil {
			return nil, err
		}
		err = g.WithContext(ctx).Where(g.TenantID.Eq(a.TenantId), g.MemberID.Eq(member.ID), g.ActiveSlot.Eq(1)).Pluck(g.StudentID, &item.StudentIds)
		if err != nil {
			return nil, err
		}
		res.Members = append(res.Members, item)
	}
	var total int64
	total, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.FamilyID.Eq(req.Id), p.ActiveSlot.Eq(1), p.ExpiresAt.Gt(time.Now())).Count()
	if err != nil {
		return nil, err
	}
	res.PendingCount = int32(total)
	return res, nil
}

// UpdateFamily 按家庭版本修改名称与时区。
func (c *FamilyGroupCase) UpdateFamily(ctx context.Context, req *appv1.UpdateFamilyRequest) (*appv1.UpdateFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	if _, err = time.LoadLocation(req.Timezone); err != nil || req.Timezone == "" {
		return nil, relations.Invalid("请选择有效时区")
	}
	res := &appv1.UpdateFamilyResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var family *models.FamilyGroup
		family, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.Id)
		if err != nil {
			return err
		}
		if family.Revision != req.Revision {
			return relations.Conflict()
		}
		f := q.FamilyGroup
		_, err = f.WithContext(ctx).Where(f.TenantID.Eq(a.TenantId), f.ID.Eq(req.Id)).UpdateSimple(f.Name.Value(req.Name), f.Timezone.Value(req.Timezone), f.Revision.Value(req.Revision+1), f.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		res.Family, err = familySummary(ctx, q, a.TenantId, a.UserId, req.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// DissolveFamily 核对名称与版本并归档家庭及所有依赖授权。
func (c *FamilyGroupCase) DissolveFamily(ctx context.Context, req *appv1.DissolveFamilyRequest) (*appv1.DissolveFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.DissolveFamilyResponse{Id: req.Id, Revision: req.Revision + 1}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var family *models.FamilyGroup
		family, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.Id)
		if err != nil {
			return err
		}
		if family.Revision != req.Revision || family.Name != req.Name {
			return relations.Conflict()
		}
		f, m, i, p, s := q.FamilyGroup, q.FamilyMember, q.FamilyInvite, q.FamilyApplication, q.StudentProfile
		var members []*models.FamilyMember
		members, err = m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(a.TenantId), m.FamilyID.Eq(req.Id), m.ActiveSlot.Eq(1)).Find()
		if err != nil {
			return err
		}
		for _, member := range members {
			var count int32
			count, err = changeGrants(ctx, q, a.UserId, member, nil)
			if err != nil {
				return err
			}
			res.RevokedCount += count
		}
		now := time.Now()
		_, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.FamilyID.Eq(req.Id), m.ActiveSlot.Eq(1)).UpdateSimple(m.ActiveSlot.Null(), m.Status.Value(4), m.LeftAt.Value(now), m.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.FamilyID.Eq(req.Id), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(now), i.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.FamilyID.Eq(req.Id), p.ActiveSlot.Eq(1)).UpdateSimple(p.ActiveSlot.Null(), p.Status.Value(6), p.DecidedAt.Value(now), p.DecidedBy.Value(a.UserId), p.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.FamilyID.Eq(req.Id), s.Status.Eq(1)).UpdateSimple(s.Status.Value(2), s.Revision.Add(1), s.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		_, err = f.WithContext(ctx).Where(f.TenantID.Eq(a.TenantId), f.ID.Eq(req.Id)).UpdateSimple(f.Status.Value(2), f.Revision.Value(res.Revision), f.ArchivedAt.Value(now), f.UpdatedBy.Value(a.UserId))
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// familySummary 按本人授权返回当前家庭，不向其他成员泄漏孩子。
func familySummary(ctx context.Context, q *query.Query, tenantID, userID, familyID int64) (*appv1.FamilySummary, error) {
	f, m := q.FamilyGroup, q.FamilyMember
	member, err := m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.FamilyID.Eq(familyID), m.UserID.Eq(userID), m.ActiveSlot.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	var family *models.FamilyGroup
	family, err = f.WithContext(ctx).Where(f.TenantID.Eq(tenantID), f.ID.Eq(familyID), f.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	res := &appv1.FamilySummary{Id: familyID, Name: family.Name, OwnerId: family.OwnerID, Timezone: family.Timezone, Status: commonv1.Status(family.Status), Revision: family.Revision, MemberId: member.ID, Role: commonv1.FamilyMemberRole(member.Role)}
	res.OwnerName, err = relations.AccountName(ctx, q, tenantID, family.OwnerID, false)
	if err != nil {
		return nil, err
	}
	res.Children, err = listChildren(ctx, q, tenantID, userID, familyID)
	return res, err
}

// ownerFamily 在修改前锁定创建人当前有效家庭。
func ownerFamily(ctx context.Context, q *query.Query, tenantID, userID, id int64) (*models.FamilyGroup, error) {
	f := q.FamilyGroup
	group, err := f.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(f.TenantID.Eq(tenantID), f.ID.Eq(id), f.OwnerID.Eq(userID), f.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	return group, nil
}

// freeAccount 资格变更时锁住同一底座账号，复查跨表成员及申请互斥条件。
func freeAccount(ctx context.Context, q *query.Query, tenantID, userID, allowedID int64, lock bool) error {
	m, p := q.FamilyMember, q.FamilyApplication
	member := m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.UserID.Eq(userID), m.ActiveSlot.Eq(1))
	pending := p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.ApplicantID.Eq(userID), p.ActiveSlot.Eq(1))
	now := time.Now()
	var err error
	if lock {
		_, err = relations.AccountName(ctx, q, tenantID, userID, true)
		if err != nil {
			return err
		}
		_, err = pending.WithContext(ctx).Where(p.ExpiresAt.Lte(now)).UpdateSimple(p.Status.Value(5), p.ActiveSlot.Null(), p.DecidedAt.Value(now), p.UpdatedBy.Value(userID))
		if err != nil {
			return err
		}
		member = member.Clauses(clause.Locking{Strength: "UPDATE"})
		pending = pending.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var members []*models.FamilyMember
	members, err = member.Limit(1).Find()
	if err != nil {
		return err
	}
	if len(members) > 0 {
		return kerrors.Conflict("FAMILY_ALREADY_JOINED", "已加入家庭")
	}
	var applications []*models.FamilyApplication
	applications, err = pending.Where(p.ExpiresAt.Gt(now)).Limit(1).Find()
	if err != nil {
		return err
	}
	if len(applications) > 0 && applications[0].ID != allowedID {
		return kerrors.Conflict("FAMILY_APPLICATION_PENDING", "已有待审核的家庭申请")
	}
	if allowedID > 0 && len(applications) == 0 {
		return relations.Conflict()
	}
	return nil
}
