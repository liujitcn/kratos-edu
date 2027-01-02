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
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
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

// PreviewClassroomInvite 校验用途，只返回可公开的邀请与学科信息。
func (c *ClassroomInviteCase) PreviewClassroomInvite(ctx context.Context, req *appv1.PreviewClassroomInviteRequest) (*appv1.PreviewClassroomInviteResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var invite *models.ClassroomInvite
	var classroom *models.ClassroomInfo
	invite, classroom, err = validClassroomInvite(ctx, q, a.TenantId, a.UserId, a.RoleCode, req.Token, false)
	if err != nil {
		return nil, err
	}
	res := &appv1.PreviewClassroomInviteResponse{ClassroomName: classroom.Name, Purpose: commonv1.ClassroomInvitePurpose(invite.Purpose), ExpiresAt: relations.Stamp(invite.ExpiresAt)}
	res.IssuerName, err = relations.AccountName(ctx, q, a.TenantId, invite.IssuerID, false)
	if err != nil {
		return nil, err
	}
	if invite.Purpose == 2 {
		res.SubjectIds, err = relations.IDs(invite.SubjectIds)
		if err != nil {
			return nil, err
		}
		res.SubjectNames, err = relations.SubjectNames(ctx, q, a.TenantId, res.SubjectIds)
		if err != nil {
			return nil, err
		}
	}
	return res, err
}

// validClassroomInvite 复核签发人当前身份，单人教师码只允许未入班的老师使用。
func validClassroomInvite(ctx context.Context, q *query.Query, tenantID, userID int64, role, token string, lock bool) (*models.ClassroomInvite, *models.ClassroomInfo, error) {
	id, err := relations.VerifyInvite(ctx, tenantID, "classroom", token)
	if err != nil {
		return nil, nil, err
	}
	i, b, m := q.ClassroomInvite, q.ClassroomInfo, q.ClassroomMember
	sel := i.WithContext(ctx)
	if lock {
		sel = sel.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var invite *models.ClassroomInvite
	invite, err = sel.Where(i.TenantID.Eq(tenantID), i.ID.Eq(id), i.ConsumedAt.IsNull(), i.StoppedAt.IsNull(), i.ExpiresAt.Gt(time.Now())).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, relations.InviteError()
	}
	if err != nil {
		return nil, nil, err
	}
	var classroom *models.ClassroomInfo
	classroom, err = b.WithContext(ctx).Where(b.TenantID.Eq(tenantID), b.ID.Eq(invite.ClassroomID), b.Status.Eq(1)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, relations.InviteError()
	}
	if err != nil {
		return nil, nil, err
	}
	if classroom.OwnerID != invite.IssuerID {
		if invite.Purpose != 1 {
			return nil, nil, relations.InviteError()
		}
		_, err = m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ClassroomID.Eq(classroom.ID), m.ID.Eq(classroom.HeadTeacherID), m.TeacherID.Eq(invite.IssuerID), m.ActiveSlot.Eq(1)).First()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, relations.InviteError()
		}
		if err != nil {
			return nil, nil, err
		}
	}
	if invite.Purpose == 2 {
		if role != "teacher" {
			return nil, nil, relations.AccessError(nil)
		}
		var count int64
		count, err = m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ClassroomID.Eq(classroom.ID), m.TeacherID.Eq(userID), m.ActiveSlot.Eq(1)).Count()
		if err != nil {
			return nil, nil, err
		}
		if count > 0 {
			return nil, nil, kerrors.Conflict("ALREADY_JOINED", "已加入该班级")
		}
	}
	return invite, classroom, nil
}
