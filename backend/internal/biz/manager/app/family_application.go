package app

import (
	"context"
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

// FamilyApplicationCase 管理家庭申请业务。
type FamilyApplicationCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewFamilyApplicationCase 创建家庭申请业务实例。
func NewFamilyApplicationCase(base *biz.BaseCase, store *data.Data) *FamilyApplicationCase {
	return &FamilyApplicationCase{BaseCase: base, store: store}
}

// ApplyFamily 在同一事务中占用申请资格并核销单人邀请。
func (c *FamilyApplicationCase) ApplyFamily(ctx context.Context, req *appv1.ApplyFamilyRequest) (*appv1.ApplyFamilyResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.ApplyFamilyResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		res.ApplicationId, res.ApplicationVersion, err = task.Once(ctx, q, a.TenantId, a.UserId, req, commonv1.ResourceKind_RESOURCE_KIND_FAMILY_APPLICATION, func() (int64, int32, error) {
			if err = freeAccount(ctx, q, a.TenantId, a.UserId, 0, true); err != nil {
				return 0, 0, err
			}
			var invite *models.FamilyInvite
			var family *models.FamilyGroup
			invite, family, err = validFamilyInvite(ctx, q, a.TenantId, req.Token, true)
			if err != nil {
				return 0, 0, err
			}
			i, p := q.FamilyInvite, q.FamilyApplication
			var previous []*models.FamilyApplication
			previous, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantId), p.FamilyID.Eq(invite.FamilyID), p.ApplicantID.Eq(a.UserId)).Order(p.VersionNo.Desc()).Limit(1).Find()
			if err != nil {
				return 0, 0, err
			}
			version := int32(1)
			if len(previous) > 0 {
				version = previous[0].VersionNo + 1
			}
			now := time.Now()
			item := &models.FamilyApplication{TenantID: a.TenantId, FamilyID: invite.FamilyID, InviteID: invite.ID, ApplicantID: a.UserId, VersionNo: version, Status: 1, AppliedAt: now, ExpiresAt: now.Add(24 * time.Hour), ActiveSlot: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
			if err = p.WithContext(ctx).Create(item); err != nil {
				return 0, 0, err
			}
			_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(invite.ID)).UpdateSimple(i.ConsumedAt.Value(now), i.UpdatedBy.Value(a.UserId))
			if err != nil {
				return 0, 0, err
			}
			err = task.Event(ctx, q, a.TenantId, a.UserId, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.ResourceKind_RESOURCE_KIND_FAMILY_APPLICATION, item.ID, version, family.OwnerID)
			return item.ID, version, err
		})
		if err != nil {
			return err
		}
		p := q.FamilyApplication
		var item *models.FamilyApplication
		item, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(res.ApplicationId), p.ApplicantID.Eq(a.UserId)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		res.Status, res.ExpiresAt = commonv1.ApplicationStatus(item.Status), relations.Stamp(item.ExpiresAt)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// PageFamilyApplications 按本人申请或本人创建的家庭分页，超时自动释放占位。
func (c *FamilyApplicationCase) PageFamilyApplications(ctx context.Context, req *appv1.PageFamilyApplicationsRequest) (*appv1.PageFamilyApplicationsResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	p := q.FamilyApplication
	owner := req.GetFamilyId() > 0
	sel := p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId))
	if owner {
		_, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.GetFamilyId())
		if err != nil {
			return nil, err
		}
		sel = sel.Where(p.FamilyID.Eq(req.GetFamilyId()))
	} else {
		sel = sel.Where(p.ApplicantID.Eq(a.UserId))
	}
	now := time.Now()
	_, err = sel.WithContext(ctx).Where(p.ActiveSlot.Eq(1), p.ExpiresAt.Lte(now)).UpdateSimple(p.Status.Value(5), p.ActiveSlot.Null(), p.DecidedAt.Value(now), p.UpdatedBy.Value(a.UserId))
	if err != nil {
		return nil, err
	}
	if req.Status != nil {
		sel = sel.Where(p.Status.Eq(int32(req.GetStatus())))
	}
	offset, size := relations.Page(req.GetPageNum(), req.GetPageSize())
	res := &appv1.PageFamilyApplicationsResponse{}
	var rows []*models.FamilyApplication
	rows, res.Total, err = sel.Order(p.ID.Desc()).FindByPage(offset, size)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var item *appv1.FamilyApplication
		item, err = familyApplication(ctx, q, row, owner)
		if err != nil {
			return nil, err
		}
		res.Items = append(res.Items, item)
	}
	return res, nil
}

// ReviewFamilyApplication 复核申请人资格，按邀请快照原子创建成员和授权。
func (c *FamilyApplicationCase) ReviewFamilyApplication(ctx context.Context, req *appv1.ReviewFamilyApplicationRequest) (*appv1.ReviewFamilyApplicationResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.ReviewFamilyApplicationResponse{ApplicationId: req.Id, ApplicationVersion: req.ApplicationVersion}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		p, m, i := q.FamilyApplication, q.FamilyMember, q.FamilyInvite
		var row *models.FamilyApplication
		row, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(req.Id)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		_, err = ownerFamily(ctx, q, a.TenantId, a.UserId, row.FamilyID)
		if err != nil {
			return err
		}
		_, _, err = task.Once(ctx, q, a.TenantId, a.UserId, req, commonv1.ResourceKind_RESOURCE_KIND_FAMILY_APPLICATION, func() (int64, int32, error) {
			row, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(req.Id)).First()
			if err != nil {
				return 0, 0, err
			}
			if err = relations.ValidateReview(row.Status, row.VersionNo, req.ApplicationVersion, row.ExpiresAt); err != nil {
				return 0, 0, err
			}
			status := int32(3)
			now := time.Now()
			if req.GetApprove() {
				if err = freeAccount(ctx, q, a.TenantId, row.ApplicantID, row.ID, true); err != nil {
					return 0, 0, err
				}
				status = 2
			}
			_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(row.ID)).UpdateSimple(p.Status.Value(status), p.DecidedAt.Value(now), p.DecidedBy.Value(a.UserId), p.ActiveSlot.Null(), p.Reason.Value(req.Reason), p.UpdatedBy.Value(a.UserId))
			if err != nil {
				return 0, 0, err
			}
			if status == 2 {
				var invite *models.FamilyInvite
				invite, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.FamilyID.Eq(row.FamilyID), i.ID.Eq(row.InviteID)).First()
				if err != nil {
					return 0, 0, err
				}
				var ids []int64
				ids, err = relations.IDs(invite.StudentIds)
				if err != nil {
					return 0, 0, err
				}
				member := &models.FamilyMember{TenantID: a.TenantId, UserID: row.ApplicantID, FamilyID: row.FamilyID, Role: 2, Status: 1, ApplicationID: row.ID, JoinedAt: now, ActiveSlot: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
				if err = m.WithContext(ctx).Create(member); err != nil {
					return 0, 0, err
				}
				_, err = changeGrants(ctx, q, a.UserId, member, ids)
				if err != nil {
					return 0, 0, err
				}
			}
			err = task.Event(ctx, q, a.TenantId, a.UserId, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.ResourceKind_RESOURCE_KIND_FAMILY_APPLICATION, row.ID, row.VersionNo, row.ApplicantID)
			return row.ID, row.VersionNo, err
		})
		if err != nil {
			return err
		}
		res.ExpiresAt = relations.Stamp(row.ExpiresAt)
		res.Status = commonv1.ApplicationStatus_APPLICATION_STATUS_REJECTED
		if req.GetApprove() {
			res.Status = commonv1.ApplicationStatus_APPLICATION_STATUS_APPROVED
			var member *models.FamilyMember
			member, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.ApplicationID.Eq(row.ID), m.ActiveSlot.Eq(1)).First()
			if err != nil {
				return relations.AccessError(err)
			}
			res.MemberId = member.ID
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// WithdrawFamilyApplication 仅撤回本人未过期待审记录。
func (c *FamilyApplicationCase) WithdrawFamilyApplication(ctx context.Context, req *appv1.WithdrawFamilyApplicationRequest) (*appv1.WithdrawFamilyApplicationResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.WithdrawFamilyApplicationResponse{ApplicationId: req.Id, ApplicationVersion: req.ApplicationVersion, Status: commonv1.ApplicationStatus_APPLICATION_STATUS_WITHDRAWN}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		p := q.FamilyApplication
		var row *models.FamilyApplication
		row, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(req.Id), p.ApplicantID.Eq(a.UserId)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		err = relations.ValidateReview(row.Status, row.VersionNo, req.ApplicationVersion, row.ExpiresAt)
		if err != nil {
			return err
		}
		res.ExpiresAt = relations.Stamp(row.ExpiresAt)
		_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(req.Id)).UpdateSimple(p.Status.Value(4), p.ActiveSlot.Null(), p.DecidedAt.Value(time.Now()), p.DecidedBy.Value(a.UserId), p.UpdatedBy.Value(a.UserId))
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// familyApplication 申请人只获知授权数量，家庭创建人可复核邀请范围。
func familyApplication(ctx context.Context, q *query.Query, row *models.FamilyApplication, owner bool) (*appv1.FamilyApplication, error) {
	f, i := q.FamilyGroup, q.FamilyInvite
	family, err := f.WithContext(ctx).Where(f.TenantID.Eq(row.TenantID), f.ID.Eq(row.FamilyID)).First()
	if err != nil {
		return nil, err
	}
	var invite *models.FamilyInvite
	invite, err = i.WithContext(ctx).Where(i.TenantID.Eq(row.TenantID), i.ID.Eq(row.InviteID)).First()
	if err != nil {
		return nil, err
	}
	var ids []int64
	ids, err = relations.IDs(invite.StudentIds)
	if err != nil {
		return nil, err
	}
	res := &appv1.FamilyApplication{Id: row.ID, FamilyId: row.FamilyID, ApplicantId: row.ApplicantID, ApplicationVersion: row.VersionNo, Status: commonv1.ApplicationStatus(row.Status), AppliedAt: relations.Stamp(row.AppliedAt), ExpiresAt: relations.Stamp(row.ExpiresAt), Reason: row.Reason, FamilyName: family.Name, StudentCount: int32(len(ids))}
	res.OwnerName, err = relations.AccountName(ctx, q, row.TenantID, family.OwnerID, false)
	if err != nil {
		return nil, err
	}
	if owner {
		res.StudentIds = ids
		res.ApplicantName, err = relations.AccountName(ctx, q, row.TenantID, row.ApplicantID, false)
	}
	return res, err
}
