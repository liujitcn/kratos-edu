package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// ClassroomGuardianCase 管理家长关联业务。
type ClassroomGuardianCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomGuardianCase 创建家长关联业务实例。
func NewClassroomGuardianCase(base *biz.BaseCase, store *data.Data) *ClassroomGuardianCase {
	return &ClassroomGuardianCase{BaseCase: base, store: store}
}

// ListClassroomGuardians 仅展示指定花名册记录关联的家长。
func (c *ClassroomGuardianCase) ListClassroomGuardians(ctx context.Context, req *adminv1.ListClassroomGuardiansRequest) (*adminv1.ListClassroomGuardiansResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	s, l, g := q.ClassroomStudent, q.ClassroomStudentLink, q.ClassroomGuardian
	var student *models.ClassroomStudent
	student, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	_, err = classroomManager(ctx, q, a.TenantId, a.UserId, student.ClassroomID, false)
	if err != nil {
		return nil, err
	}
	var grants []*models.ClassroomGuardian
	grants, err = g.WithContext(ctx).Select(g.ALL).Join(l, l.ID.EqCol(g.LinkID), l.TenantID.Eq(a.TenantId), l.RosterID.Eq(req.Id)).Where(g.TenantID.Eq(a.TenantId)).Order(g.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	res := &adminv1.ListClassroomGuardiansResponse{}
	for _, grant := range grants {
		item := &adminv1.ClassroomGuardian{Id: grant.ID, GuardianId: grant.GuardianID, ApplicationId: grant.ApplicationID, GrantedAt: relations.Stamp(grant.GrantedAt), Active: grant.ActiveSlot == 1, RevokeReason: grant.RevokeReason}
		if grant.RevokedAt != nil {
			item.RevokedAt = relations.Stamp(*grant.RevokedAt)
		}
		item.Nickname, err = relations.AccountName(ctx, q, a.TenantId, grant.GuardianID, false)
		if err != nil {
			return nil, err
		}
		res.Items = append(res.Items, item)
	}
	return res, nil
}

// RevokeClassroomGuardian 校验本班审批权后仅撤销指定家长。
func (c *ClassroomGuardianCase) RevokeClassroomGuardian(ctx context.Context, req *adminv1.RevokeClassroomGuardianRequest) (*adminv1.RevokeClassroomGuardianResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	if req.Reason == "" {
		return nil, relations.Invalid("请填写解除原因")
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		g, l := q.ClassroomGuardian, q.ClassroomStudentLink
		var link *models.ClassroomStudentLink
		link, err = l.WithContext(ctx).Select(l.ALL).Join(g, g.TenantID.Eq(a.TenantId), g.ID.Eq(req.Id), g.LinkID.EqCol(l.ID), g.ActiveSlot.Eq(1)).Where(l.TenantID.Eq(a.TenantId), l.ActiveSlot.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		_, err = classroomManager(ctx, q, a.TenantId, a.UserId, link.ClassroomID, true)
		if err != nil {
			return err
		}
		return relations.RevokeLink(ctx, q, a.TenantId, a.UserId, req.Id, req.Reason)
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.RevokeClassroomGuardianResponse{RevokedCount: 1}, nil
}
