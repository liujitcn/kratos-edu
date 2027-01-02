package app

import (
	"context"
	"database/sql"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// ClassroomStudentLinkCase 管理学生班级关联业务。
type ClassroomStudentLinkCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomStudentLinkCase 创建学生班级关联业务实例。
func NewClassroomStudentLinkCase(base *biz.BaseCase, store *data.Data) *ClassroomStudentLinkCase {
	return &ClassroomStudentLinkCase{BaseCase: base, store: store}
}

// ListChildClassrooms 查询本人获授权孩子关联的班级。
func (c *ClassroomStudentLinkCase) ListChildClassrooms(ctx context.Context, req *appv1.ListChildClassroomsRequest) (*appv1.ListChildClassroomsResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	_, err = relations.Guardian(ctx, q, a.TenantId, a.UserId, req.StudentId)
	if err != nil {
		return nil, err
	}
	res := &appv1.ListChildClassroomsResponse{}
	res.Items, err = childClassrooms(ctx, q, a.TenantId, a.UserId, req.StudentId)
	return res, err
}

// childClassrooms 查询该家长实际获批的班级，其他家长授权不可见。
func childClassrooms(ctx context.Context, q *query.Query, tenantID, userID, studentID int64) ([]*appv1.ChildClassroom, error) {
	g, l, r, b, m := q.ClassroomGuardian, q.ClassroomStudentLink, q.ClassroomStudent, q.ClassroomInfo, q.ClassroomMember
	f := q.FamilyGuardian
	active := sql.NullInt64{Valid: true}
	var items []*appv1.ChildClassroom
	var rows []struct {
		ID, ClassroomID, RosterID, HeadTeacherID int64
		ClassroomName, RosterNo, DisplayName     string
	}
	err := g.WithContext(ctx).Select(g.ID, b.ID.As("classroom_id"), b.Name.As("classroom_name"), b.HeadTeacherID, r.ID.As("roster_id"), r.RosterNo, r.DisplayName).
		Join(f, f.TenantID.Eq(tenantID), f.ID.EqCol(g.FamilyGuardianID), f.GuardianID.Eq(userID), f.StudentID.Eq(studentID), f.ActiveSlot.Eq(1), f.RevokedAt.IsNull(), f.DeletedAt.Eq(active)).
		Join(l, l.TenantID.Eq(tenantID), l.ID.EqCol(g.LinkID), l.StudentID.Eq(studentID), l.ActiveSlot.Eq(1), l.EndedAt.IsNull(), l.DeletedAt.Eq(active)).
		Join(r, r.TenantID.Eq(tenantID), r.ID.EqCol(l.RosterID), r.ClassroomID.EqCol(l.ClassroomID), r.Status.Eq(1), r.DeletedAt.Eq(active)).
		Join(b, b.TenantID.Eq(tenantID), b.ID.EqCol(l.ClassroomID), b.Status.Eq(1), b.DeletedAt.Eq(active)).
		Where(g.TenantID.Eq(tenantID), g.GuardianID.Eq(userID), g.ActiveSlot.Eq(1), g.RevokedAt.IsNull()).Order(g.ID).Scan(&rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := &appv1.ChildClassroom{Id: row.ID, ClassroomId: row.ClassroomID, ClassroomName: row.ClassroomName, RosterId: row.RosterID, RosterNo: row.RosterNo, DisplayName: row.DisplayName}
		if row.HeadTeacherID > 0 {
			var head *models.ClassroomMember
			head, err = m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ClassroomID.Eq(row.ClassroomID), m.ActiveSlot.Eq(1), m.ID.Eq(row.HeadTeacherID)).First()
			if err != nil {
				return nil, err
			}
			item.TeacherName, err = relations.AccountName(ctx, q, tenantID, head.TeacherID, false)
			if err != nil {
				return nil, err
			}
		}
		items = append(items, item)
	}
	return items, nil
}
