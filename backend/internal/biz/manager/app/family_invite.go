package app

import (
	"context"
	"errors"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FamilyInviteCase 管理家庭邀请业务。
type FamilyInviteCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewFamilyInviteCase 创建家庭邀请业务实例。
func NewFamilyInviteCase(base *biz.BaseCase, store *data.Data) *FamilyInviteCase {
	return &FamilyInviteCase{BaseCase: base, store: store}
}

// GetFamilyInviteQr 相同范围复用未核销的最新版本，刷新时终止旧码。
func (c *FamilyInviteCase) GetFamilyInviteQr(ctx context.Context, req *appv1.GetFamilyInviteQrRequest) (*appv1.GetFamilyInviteQrResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.GetFamilyInviteQrResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.Id)
		if err != nil {
			return err
		}
		err = checkChildren(ctx, q, a.TenantId, req.Id, req.StudentIds)
		if err != nil {
			return err
		}
		var scope string
		scope, err = relations.Snapshot(req.StudentIds)
		if err != nil {
			return err
		}
		i := q.FamilyInvite
		var invite *models.FamilyInvite
		invite, err = i.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(i.TenantID.Eq(a.TenantId), i.FamilyID.Eq(req.Id)).Order(i.VersionNo.Desc()).First()
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := time.Now()
		version := int32(1)
		if invite != nil {
			version = invite.VersionNo + 1
			var ids []int64
			ids, err = relations.IDs(invite.StudentIds)
			if err != nil {
				return err
			}
			var old string
			old, err = relations.Snapshot(ids)
			if err != nil {
				return err
			}
			if req.Refresh || old != scope || invite.ConsumedAt != nil || invite.StoppedAt != nil || !invite.ExpiresAt.After(now) {
				_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(invite.ID), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(now))
				if err != nil {
					return err
				}
				invite = nil
			}
		}
		if invite == nil {
			invite = &models.FamilyInvite{TenantID: a.TenantId, FamilyID: req.Id, IssuerID: a.UserId, StudentIds: scope, VersionNo: version, ExpiresAt: now.Add(5 * time.Minute), CreatedBy: a.UserId, UpdatedBy: a.UserId}
			err = i.WithContext(ctx).Create(invite)
			if err != nil {
				return err
			}
		}
		res.InviteId, res.VersionNo, res.ExpiresAt, res.ValidSeconds = invite.ID, invite.VersionNo, relations.Stamp(invite.ExpiresAt), int32(invite.ExpiresAt.Sub(now).Seconds())
		res.Token, err = relations.SignInvite(ctx, a.TenantId, "family", invite.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// StopFamilyInvite 停用指定版本，保留已提交的申请。
func (c *FamilyInviteCase) StopFamilyInvite(ctx context.Context, req *appv1.StopFamilyInviteRequest) (*appv1.StopFamilyInviteResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.Id)
		if err != nil {
			return err
		}
		i := q.FamilyInvite
		var result gen.ResultInfo
		result, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.FamilyID.Eq(req.Id), i.ID.Eq(req.InviteId), i.VersionNo.Eq(req.VersionNo), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(time.Now()), i.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		if result.RowsAffected != 1 {
			return relations.Conflict()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &appv1.StopFamilyInviteResponse{InviteId: req.InviteId, VersionNo: req.VersionNo}, nil
}

// PreviewFamilyInvite 预览家庭名称和授权数量，不暴露孩子档案。
func (c *FamilyInviteCase) PreviewFamilyInvite(ctx context.Context, req *appv1.PreviewFamilyInviteRequest) (*appv1.PreviewFamilyInviteResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	err = freeAccount(ctx, q, a.TenantId, a.UserId, 0, false)
	if err != nil {
		return nil, err
	}
	var invite *models.FamilyInvite
	var family *models.FamilyGroup
	invite, family, err = validFamilyInvite(ctx, q, a.TenantId, req.Token, false)
	if err != nil {
		return nil, err
	}
	var ids []int64
	ids, err = relations.IDs(invite.StudentIds)
	if err != nil {
		return nil, err
	}
	res := &appv1.PreviewFamilyInviteResponse{FamilyName: family.Name, StudentCount: int32(len(ids)), ExpiresAt: relations.Stamp(invite.ExpiresAt)}
	res.OwnerName, err = relations.AccountName(ctx, q, a.TenantId, family.OwnerID, false)
	return res, err
}

// validFamilyInvite 只承认可用单人码；申请提交时加锁，预览时不核销。
func validFamilyInvite(ctx context.Context, q *query.Query, tenantID int64, token string, lock bool) (*models.FamilyInvite, *models.FamilyGroup, error) {
	id, err := relations.VerifyInvite(ctx, tenantID, "family", token)
	if err != nil {
		return nil, nil, err
	}
	i, f := q.FamilyInvite, q.FamilyGroup
	sel := i.WithContext(ctx)
	if lock {
		sel = sel.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var invite *models.FamilyInvite
	invite, err = sel.Where(i.TenantID.Eq(tenantID), i.ID.Eq(id), i.StoppedAt.IsNull(), i.ConsumedAt.IsNull(), i.ExpiresAt.Gt(time.Now())).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, relations.InviteError()
	}
	if err != nil {
		return nil, nil, err
	}
	var family *models.FamilyGroup
	family, err = f.WithContext(ctx).Where(f.TenantID.Eq(tenantID), f.ID.Eq(invite.FamilyID), f.OwnerID.Eq(invite.IssuerID), f.Status.Eq(1)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, relations.InviteError()
	}
	return invite, family, err
}
