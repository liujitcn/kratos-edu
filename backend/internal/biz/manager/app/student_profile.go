package app

import (
	"context"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// StudentProfileCase 管理学生档案业务。
type StudentProfileCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewStudentProfileCase 创建学生档案业务实例。
func NewStudentProfileCase(base *biz.BaseCase, store *data.Data) *StudentProfileCase {
	return &StudentProfileCase{BaseCase: base, store: store}
}

// ListChildren 查询家庭内本人当前获授权孩子。
func (c *StudentProfileCase) ListChildren(ctx context.Context, req *appv1.ListChildrenRequest) (*appv1.ListChildrenResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	m := q.FamilyMember
	_, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.FamilyID.Eq(req.FamilyId), m.UserID.Eq(a.UserId), m.Status.Eq(1), m.ActiveSlot.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	res := &appv1.ListChildrenResponse{}
	res.Items, err = listChildren(ctx, q, a.TenantId, a.UserId, req.FamilyId)
	return res, err
}

// CreateChild 创建独立档案并自动授权给家庭创建人。
func (c *StudentProfileCase) CreateChild(ctx context.Context, req *appv1.CreateChildRequest) (*appv1.CreateChildResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.CreateChildResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = ownerFamily(ctx, q, a.TenantId, a.UserId, req.FamilyId)
		if err != nil {
			return err
		}
		m := q.FamilyMember
		var member *models.FamilyMember
		member, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.UserID.Eq(a.UserId), m.FamilyID.Eq(req.FamilyId), m.ActiveSlot.Eq(1), m.Role.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		_, err = relations.GradeName(ctx, q, a.TenantId, req.GradeId, true)
		if err != nil {
			return err
		}
		student := &models.StudentProfile{TenantID: a.TenantId, FamilyID: req.FamilyId, GradeID: req.GradeId, DisplayName: req.DisplayName, Status: 1, Revision: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
		err = q.StudentProfile.WithContext(ctx).Create(student)
		if err != nil {
			return err
		}
		err = q.FamilyGuardian.WithContext(ctx).Create(&models.FamilyGuardian{TenantID: a.TenantId, FamilyID: req.FamilyId, StudentID: student.ID, MemberID: member.ID, GuardianID: a.UserId, GrantedAt: time.Now(), ActiveSlot: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId})
		if err != nil {
			return err
		}
		res.Child, err = childSummary(ctx, q, a.UserId, student)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GetChild 查询本人有权查看的孩子档案和分学科偏好。
func (c *StudentProfileCase) GetChild(ctx context.Context, req *appv1.GetChildRequest) (*appv1.GetChildResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	_, err = relations.Guardian(ctx, q, a.TenantId, a.UserId, req.Id)
	if err != nil {
		return nil, err
	}
	s, p := q.StudentProfile, q.StudentPreference
	var student *models.StudentProfile
	student, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id), s.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	res := &appv1.GetChildResponse{}
	res.Child, err = childSummary(ctx, q, a.UserId, student)
	if err != nil {
		return nil, err
	}
	var prefs []*models.StudentPreference
	prefs, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.StudentID.Eq(req.Id)).Order(p.SubjectID).Find()
	if err != nil {
		return nil, err
	}
	for _, item := range prefs {
		res.Preferences = append(res.Preferences, studyPreference(item))
	}
	return res, nil
}

// UpdateChild 创建人更新档案，不修改班级花名册。
func (c *StudentProfileCase) UpdateChild(ctx context.Context, req *appv1.UpdateChildRequest) (*appv1.UpdateChildResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.UpdateChildResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var student *models.StudentProfile
		student, err = ownedChild(ctx, q, a.TenantId, a.UserId, req.Id, req.Revision)
		if err != nil {
			return err
		}
		_, err = relations.GradeName(ctx, q, a.TenantId, req.GradeId, true)
		if err != nil {
			return err
		}
		if student.GradeID != req.GradeId {
			p := q.StudentPreference
			_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.StudentID.Eq(req.Id)).UpdateSimple(p.TextbookID.Null(), p.Revision.Add(1), p.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
		}
		s := q.StudentProfile
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id)).UpdateSimple(s.DisplayName.Value(req.DisplayName), s.GradeID.Value(req.GradeId), s.Revision.Add(1), s.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		student.DisplayName, student.GradeID, student.Revision = req.DisplayName, req.GradeId, req.Revision+1
		res.Child, err = childSummary(ctx, q, a.UserId, student)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ArchiveChild 归档孩子、撤销依赖关系，并关闭含该孩子的待审和家庭邀请。
func (c *StudentProfileCase) ArchiveChild(ctx context.Context, req *appv1.ArchiveChildRequest) (*appv1.ArchiveChildResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.ArchiveChildResponse{Id: req.Id, Revision: req.Revision + 1}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var child *models.StudentProfile
		child, err = ownedChild(ctx, q, a.TenantId, a.UserId, req.Id, req.Revision)
		if err != nil {
			return err
		}
		s, g, i, p := q.StudentProfile, q.FamilyGuardian, q.FamilyInvite, q.FamilyApplication
		var grants []*models.FamilyGuardian
		grants, err = g.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(g.TenantID.Eq(a.TenantId), g.StudentID.Eq(req.Id), g.ActiveSlot.Eq(1)).Find()
		if err != nil {
			return err
		}
		for _, grant := range grants {
			err = revokeChild(ctx, q, a.UserId, grant)
			if err != nil {
				return err
			}
			res.RevokedCount++
		}
		now := time.Now()
		var invites []*models.FamilyInvite
		invites, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.FamilyID.Eq(child.FamilyID), i.ExpiresAt.Gt(now.Add(-24*time.Hour))).Find()
		if err != nil {
			return err
		}
		for _, invite := range invites {
			var ids []int64
			ids, err = relations.IDs(invite.StudentIds)
			if err != nil {
				return err
			}
			if !slices.Contains(ids, req.Id) {
				continue
			}
			_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(invite.ID), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(now), i.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
			_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.InviteID.Eq(invite.ID), p.ActiveSlot.Eq(1)).UpdateSimple(p.ActiveSlot.Null(), p.Status.Value(6), p.DecidedAt.Value(now), p.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
		}
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id)).UpdateSimple(s.Status.Value(2), s.Revision.Add(1), s.UpdatedBy.Value(a.UserId))
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ownedChild 锁定所属家庭与孩子，确保只有创建人能修改档案。
func ownedChild(ctx context.Context, q *query.Query, tenantID, userID, id int64, revision int32) (*models.StudentProfile, error) {
	grant, err := relations.Guardian(ctx, q, tenantID, userID, id)
	if err != nil {
		return nil, err
	}
	_, err = ownerFamily(ctx, q, tenantID, userID, grant.FamilyID)
	if err != nil {
		return nil, err
	}
	s := q.StudentProfile
	var item *models.StudentProfile
	item, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(tenantID), s.ID.Eq(id), s.FamilyID.Eq(grant.FamilyID), s.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	if item.Revision != revision {
		return nil, relations.Conflict()
	}
	return item, nil
}

// listChildren 按家庭和本人授权返回可见孩子。
func listChildren(ctx context.Context, q *query.Query, tenantID, userID, familyID int64) ([]*appv1.ChildSummary, error) {
	s, g, m, f := q.StudentProfile, q.FamilyGuardian, q.FamilyMember, q.FamilyGroup
	students, err := s.WithContext(ctx).Select(s.ALL).
		Join(g, g.TenantID.Eq(tenantID), g.FamilyID.Eq(familyID), g.StudentID.EqCol(s.ID), g.GuardianID.Eq(userID), g.ActiveSlot.Eq(1), g.RevokedAt.IsNull(), g.DeletedAt.EqCol(s.DeletedAt)).
		Join(m, m.TenantID.Eq(tenantID), m.FamilyID.Eq(familyID), m.ID.EqCol(g.MemberID), m.UserID.Eq(userID), m.Status.Eq(1), m.ActiveSlot.Eq(1), m.DeletedAt.EqCol(s.DeletedAt)).
		Join(f, f.TenantID.Eq(tenantID), f.ID.Eq(familyID), f.Status.Eq(1), f.DeletedAt.EqCol(s.DeletedAt)).
		Where(s.TenantID.Eq(tenantID), s.FamilyID.Eq(familyID), s.Status.Eq(1)).Order(s.ID).Find()
	if err != nil {
		return nil, err
	}
	items := make([]*appv1.ChildSummary, 0, len(students))
	for _, student := range students {
		var item *appv1.ChildSummary
		item, err = childSummary(ctx, q, userID, student)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// childSummary 组合年级名称和当前家长独立的班级授权。
func childSummary(ctx context.Context, q *query.Query, userID int64, s *models.StudentProfile) (*appv1.ChildSummary, error) {
	grade, err := relations.GradeName(ctx, q, s.TenantID, s.GradeID, false)
	if err != nil {
		return nil, err
	}
	res := &appv1.ChildSummary{Id: s.ID, FamilyId: s.FamilyID, DisplayName: s.DisplayName, GradeId: s.GradeID, GradeName: grade, Revision: s.Revision, Status: commonv1.Status(s.Status)}
	res.Classrooms, err = childClassrooms(ctx, q, s.TenantID, userID, s.ID)
	return res, err
}
