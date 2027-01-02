package admin

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gen"
	"gorm.io/gorm/clause"
)

// ClassroomInviteCase 管理班级邀请业务。
type ClassroomInviteCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomInviteCase 创建班级邀请业务实例。
func NewClassroomInviteCase(base *biz.BaseCase, store *data.Data) *ClassroomInviteCase {
	return &ClassroomInviteCase{BaseCase: base, store: store}
}

// GetClassroomInviteQr 按班级和用途串行签发或复用有效二维码。
func (c *ClassroomInviteCase) GetClassroomInviteQr(ctx context.Context, req *adminv1.GetClassroomInviteQrRequest) (*adminv1.GetClassroomInviteQrResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &adminv1.GetClassroomInviteQrResponse{Purpose: req.Purpose}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var room *models.ClassroomInfo
		room, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, true)
		if err != nil {
			return err
		}
		if req.Purpose == 2 {
			if room.OwnerID != a.UserId {
				return relations.AccessError(nil)
			}
			_, err = relations.SubjectNames(ctx, q, a.TenantId, req.SubjectIds)
			if err != nil {
				return err
			}
		} else if req.Purpose != 1 || len(req.SubjectIds) > 0 {
			return relations.Invalid("家长邀请不应包含任教学科")
		}
		var scope string
		scope, err = relations.Snapshot(req.SubjectIds)
		if err != nil {
			return err
		}
		i := q.ClassroomInvite
		var invites []*models.ClassroomInvite
		invites, err = i.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(i.TenantID.Eq(a.TenantId), i.ClassroomID.Eq(req.Id), i.Purpose.Eq(int32(req.Purpose))).Order(i.VersionNo.Desc()).Limit(1).Find()
		if err != nil {
			return err
		}
		version := int32(1)
		now := time.Now()
		var invite *models.ClassroomInvite
		if len(invites) > 0 {
			last := invites[0]
			version = last.VersionNo + 1
			var ids []int64
			ids, err = relations.IDs(last.SubjectIds)
			if err != nil {
				return err
			}
			var old string
			old, err = relations.Snapshot(ids)
			if err != nil {
				return err
			}
			if !req.Refresh && last.IssuerID == a.UserId && old == scope && last.ConsumedAt == nil && last.StoppedAt == nil && last.ExpiresAt.After(now) {
				invite = last
			} else {
				_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(last.ID), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(now), i.UpdatedBy.Value(a.UserId))
				if err != nil {
					return err
				}
			}
		}
		if invite == nil {
			invite = &models.ClassroomInvite{TenantID: a.TenantId, ClassroomID: req.Id, IssuerID: a.UserId, Purpose: int32(req.Purpose), SubjectIds: scope, VersionNo: version, ExpiresAt: now.Add(5 * time.Minute), CreatedBy: a.UserId, UpdatedBy: a.UserId}
			err = i.WithContext(ctx).Create(invite)
			if err != nil {
				return err
			}
		}
		res.InviteId, res.VersionNo, res.ExpiresAt, res.ValidSeconds = invite.ID, invite.VersionNo, relations.Stamp(invite.ExpiresAt), int32(invite.ExpiresAt.Sub(now).Seconds())
		res.Token, err = relations.SignInvite(ctx, a.TenantId, "classroom", invite.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// StopClassroomInvite 校验用途、签发范围和邀请版本后停止扫码。
func (c *ClassroomInviteCase) StopClassroomInvite(ctx context.Context, req *adminv1.StopClassroomInviteRequest) (*adminv1.StopClassroomInviteResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var room *models.ClassroomInfo
		room, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, true)
		if err != nil {
			return err
		}
		if req.Purpose == 2 && room.OwnerID != a.UserId {
			return relations.AccessError(nil)
		}
		i := q.ClassroomInvite
		var result gen.ResultInfo
		result, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(req.InviteId), i.ClassroomID.Eq(req.Id), i.Purpose.Eq(int32(req.Purpose)), i.VersionNo.Eq(req.VersionNo), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(time.Now()), i.UpdatedBy.Value(a.UserId))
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
	return &adminv1.StopClassroomInviteResponse{InviteId: req.InviteId, VersionNo: req.VersionNo}, nil
}
