package admin

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	edudata "github.com/liujitcn/kratos-edu/backend/internal/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
)

// ClassroomInfoCase 管理班级信息业务。
type ClassroomInfoCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomInfoCase 创建班级信息业务实例。
func NewClassroomInfoCase(base *biz.BaseCase, store *data.Data) *ClassroomInfoCase {
	return &ClassroomInfoCase{BaseCase: base, store: store}
}

// PageClassroomInfo 按成员、校区及任教学科收窄结果，并按需返回本校校区选项。
func (c *ClassroomInfoCase) PageClassroomInfo(ctx context.Context, req *adminv1.PageClassroomInfoRequest) (*adminv1.PageClassroomInfoResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	b, m, s := q.ClassroomInfo, q.ClassroomMember, q.ClassroomTeacherSubject
	sel := b.WithContext(ctx).Select(b.ALL).Join(m, m.DeletedAt.EqCol(b.DeletedAt), m.TenantID.Eq(a.TenantId), m.TeacherID.Eq(a.UserId), m.ClassroomID.EqCol(b.ID)).Where(b.TenantID.Eq(a.TenantId))
	if req.GetStatus() == 2 {
		sel = sel.Where(b.Status.Eq(2), m.Status.Eq(4))
	} else {
		sel = sel.Where(b.Status.Eq(1), m.Status.Eq(1), m.ActiveSlot.Eq(1), m.LeftAt.IsNull())
	}
	if req.Keyword != "" {
		sel = sel.Where(b.Name.Like("%" + req.Keyword + "%"))
	}
	if req.GradeId != nil {
		sel = sel.Where(b.GradeID.Eq(req.GetGradeId()))
	}
	if req.ProjectId != nil {
		sel = sel.Where(b.ProjectID.Eq(req.GetProjectId()))
	}
	if req.SubjectId != nil {
		sel = sel.Join(s, s.DeletedAt.EqCol(b.DeletedAt), s.TenantID.Eq(a.TenantId), s.MemberID.EqCol(m.ID), s.SubjectID.Eq(req.GetSubjectId()))
		if req.GetStatus() == 2 {
			// 解散班级时成员与其当时任教的学科同步结束，排除更早已撤销的历史授权。
			sel = sel.Where(s.RevokedAt.EqCol(m.LeftAt))
		} else {
			sel = sel.Where(s.ActiveSlot.Eq(1), s.RevokedAt.IsNull())
		}
	}
	if req.Role != nil {
		sel = sel.Where(m.Role.Eq(int32(req.GetRole())))
	}
	if req.IsHeadTeacher != nil {
		if req.GetIsHeadTeacher() {
			sel = sel.Where(b.HeadTeacherID.EqCol(m.ID))
		} else {
			sel = sel.Where(b.WithContext(ctx).Where(b.HeadTeacherID.NeqCol(m.ID)).Or(b.HeadTeacherID.IsNull()))
		}
	}
	offset, size := relations.Page(req.GetPageNum(), req.GetPageSize())
	res := &adminv1.PageClassroomInfoResponse{}
	if req.GetIncludeCampuses() {
		var campuses []edudata.Campus
		campuses, err = edudata.ListCampuses(ctx, q, a.TenantId, 0, false)
		if err != nil {
			return nil, err
		}
		res.Campuses = make([]*adminv1.ClassroomCampus, 0, len(campuses))
		for _, campus := range campuses {
			res.Campuses = append(res.Campuses, &adminv1.ClassroomCampus{
				Id: campus.ID, Name: campus.Name, Enabled: campus.Status == 1,
			})
		}
	}
	var rows []*models.ClassroomInfo
	rows, res.Total, err = sel.Order(b.ID.Desc()).FindByPage(offset, size)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var info *adminv1.ClassroomInfo
		info, _, err = classroomSummary(ctx, q, a.UserId, row, false)
		if err != nil {
			return nil, err
		}
		res.Items = append(res.Items, info)
	}
	return res, nil
}

// CreateClassroomInfo 校验校区，并在同一事务建立班级、创建人、可选班主任和任教学科。
func (c *ClassroomInfoCase) CreateClassroomInfo(ctx context.Context, req *adminv1.CreateClassroomInfoRequest) (*adminv1.CreateClassroomInfoResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	if a.RoleCode != "teacher" {
		return nil, relations.AccessError(nil)
	}
	res := &adminv1.CreateClassroomInfoResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = relations.GradeName(ctx, q, a.TenantId, req.GradeId, true)
		if err != nil {
			return err
		}
		var campusID int64
		campusID, err = classroomCampusID(ctx, q, a.TenantId, req.GetProjectId())
		if err != nil {
			return err
		}
		b := q.ClassroomInfo
		room := &models.ClassroomInfo{TenantID: a.TenantId, ProjectID: campusID, Name: req.Name, GradeID: req.GradeId, OwnerID: a.UserId, Status: 1, Revision: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
		err = b.WithContext(ctx).Omit(b.HeadTeacherID).Create(room)
		if err != nil {
			return err
		}
		member := &models.ClassroomMember{TenantID: a.TenantId, ClassroomID: room.ID, TeacherID: a.UserId, Role: 1, Status: 1, JoinedAt: time.Now(), ActiveSlot: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
		err = q.ClassroomMember.WithContext(ctx).Create(member)
		if err != nil {
			return err
		}
		err = changeTeacherSubjects(ctx, q, a.UserId, member, req.SubjectIds)
		if err != nil {
			return err
		}
		if req.IsHeadTeacher {
			room.HeadTeacherID = member.ID
			_, err = b.WithContext(ctx).Where(b.TenantID.Eq(a.TenantId), b.ID.Eq(room.ID)).UpdateSimple(b.HeadTeacherID.Value(member.ID))
			if err != nil {
				return err
			}
		}
		res.Classroom, _, err = classroomSummary(ctx, q, a.UserId, room, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GetClassroomInfo 查询本人班级及有效老师职责。
func (c *ClassroomInfoCase) GetClassroomInfo(ctx context.Context, req *adminv1.GetClassroomInfoRequest) (*adminv1.GetClassroomInfoResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var room *models.ClassroomInfo
	room, _, err = classroomAccess(ctx, q, a.TenantId, a.UserId, req.Id, false, false)
	if err != nil {
		return nil, err
	}
	res := &adminv1.GetClassroomInfoResponse{}
	res.Classroom, res.Teachers, err = classroomSummary(ctx, q, a.UserId, room, true)
	return res, err
}

// UpdateClassroomInfo 仅允许创建人变更班级资料、校区和独立班主任职责。
func (c *ClassroomInfoCase) UpdateClassroomInfo(ctx context.Context, req *adminv1.UpdateClassroomInfoRequest) (*adminv1.UpdateClassroomInfoResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &adminv1.UpdateClassroomInfoResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var room *models.ClassroomInfo
		room, _, err = classroomAccess(ctx, q, a.TenantId, a.UserId, req.Id, true, true)
		if err != nil {
			return err
		}
		if room.Revision != req.Revision {
			return relations.Conflict()
		}
		_, err = relations.GradeName(ctx, q, a.TenantId, req.GradeId, true)
		if err != nil {
			return err
		}
		b, m := q.ClassroomInfo, q.ClassroomMember
		if req.HeadTeacherId != nil {
			room.HeadTeacherID = req.GetHeadTeacherId()
			if room.HeadTeacherID > 0 {
				_, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.ClassroomID.Eq(req.Id), m.ID.Eq(room.HeadTeacherID), m.ActiveSlot.Eq(1)).First()
				if err != nil {
					return relations.AccessError(err)
				}
			}
		}
		room.Revision++
		room.Name, room.GradeID = req.Name, req.GradeId
		head := b.HeadTeacherID.Null()
		if room.HeadTeacherID != 0 {
			head = b.HeadTeacherID.Value(room.HeadTeacherID)
		}
		updates := []field.AssignExpr{b.Name.Value(room.Name), b.GradeID.Value(room.GradeID), head, b.Revision.Value(room.Revision), b.UpdatedBy.Value(a.UserId)}
		if req.ProjectId != nil && req.GetProjectId() != room.ProjectID {
			room.ProjectID, err = classroomCampusID(ctx, q, a.TenantId, req.GetProjectId())
			if err != nil {
				return err
			}
			updates = append(updates, b.ProjectID.Value(room.ProjectID))
		}
		_, err = b.WithContext(ctx).Where(b.TenantID.Eq(a.TenantId), b.ID.Eq(req.Id)).UpdateSimple(updates...)
		if err != nil {
			return err
		}
		res.Classroom, _, err = classroomSummary(ctx, q, a.UserId, room, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// DissolveClassroomInfo 核对班名与版本，关闭未决申请、邀请、设备和家校关系。
func (c *ClassroomInfoCase) DissolveClassroomInfo(ctx context.Context, req *adminv1.DissolveClassroomInfoRequest) (*adminv1.DissolveClassroomInfoResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var room *models.ClassroomInfo
		room, _, err = classroomAccess(ctx, q, a.TenantId, a.UserId, req.Id, true, true)
		if err != nil {
			return err
		}
		if room.Name != req.Name || room.Revision != req.Revision {
			return relations.Conflict()
		}
		b, m, i, p, l, g := q.ClassroomInfo, q.ClassroomMember, q.ClassroomInvite, q.ClassroomApplication, q.ClassroomStudentLink, q.ClassroomGuardian
		var members []*models.ClassroomMember
		members, err = m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(a.TenantId), m.ClassroomID.Eq(req.Id), m.ActiveSlot.Eq(1)).Find()
		if err != nil {
			return err
		}
		for _, member := range members {
			err = revokeTeacher(ctx, q, a.UserId, member, 4)
			if err != nil {
				return err
			}
		}
		now := time.Now()
		_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ClassroomID.Eq(req.Id), i.StoppedAt.IsNull()).UpdateSimple(i.StoppedAt.Value(now), i.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ClassroomID.Eq(req.Id), p.ActiveSlot.Eq(1)).UpdateSimple(p.Status.Value(6), p.ActiveSlot.Null(), p.DecidedAt.Value(now), p.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		var grants []*models.ClassroomGuardian
		grants, err = g.WithContext(ctx).Select(g.ALL).Join(l, l.TenantID.Eq(a.TenantId), l.ID.EqCol(g.LinkID), l.ClassroomID.Eq(req.Id), l.ActiveSlot.Eq(1)).Where(g.TenantID.Eq(a.TenantId), g.ActiveSlot.Eq(1)).Find()
		if err != nil {
			return err
		}
		for _, grant := range grants {
			err = relations.RevokeLink(ctx, q, a.TenantId, a.UserId, grant.ID, "班级已解散")
			if err != nil {
				return err
			}
		}
		_, err = b.WithContext(ctx).Where(b.TenantID.Eq(a.TenantId), b.ID.Eq(req.Id)).UpdateSimple(b.Status.Value(2), b.ArchivedAt.Value(now), b.Revision.Add(1), b.UpdatedBy.Value(a.UserId))
		return err
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DissolveClassroomInfoResponse{Id: req.Id, Revision: req.Revision + 1}, nil
}

// classroomAccess 统一校验有效班级、成员和创建人权限。写操作先锁定班级行。
func classroomAccess(ctx context.Context, q *query.Query, tenantID, userID, id int64, lock, owner bool) (*models.ClassroomInfo, *models.ClassroomMember, error) {
	b := q.ClassroomInfo
	sel := b.WithContext(ctx).Where(b.TenantID.Eq(tenantID), b.ID.Eq(id), b.Status.Eq(1))
	if lock {
		sel = sel.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	room, err := sel.First()
	if err != nil || (owner && room.OwnerID != userID) {
		return nil, nil, relations.AccessError(err)
	}
	var member *models.ClassroomMember
	member, err = relations.Teacher(ctx, q, tenantID, userID, id, 0)
	if err != nil {
		return nil, nil, err
	}
	return room, member, nil
}

// classroomManager 名单和家长管理只开放给班级创建人或班主任。
func classroomManager(ctx context.Context, q *query.Query, tenantID, userID, id int64, lock bool) (*models.ClassroomInfo, error) {
	room, member, err := classroomAccess(ctx, q, tenantID, userID, id, lock, false)
	if err != nil {
		return nil, err
	}
	if room.OwnerID != userID && room.HeadTeacherID != member.ID {
		return nil, relations.AccessError(nil)
	}
	return room, nil
}

// classroomSummary 组装本人角色、班主任、在读与关联覆盖人数，按管理权限统计待办。
func classroomSummary(ctx context.Context, q *query.Query, userID int64, room *models.ClassroomInfo, detail bool) (*adminv1.ClassroomInfo, []*adminv1.ClassroomTeacher, error) {
	m, s, r, l, p := q.ClassroomMember, q.ClassroomTeacherSubject, q.ClassroomStudent, q.ClassroomStudentLink, q.ClassroomApplication
	tenantID := room.TenantID
	info := &adminv1.ClassroomInfo{Id: room.ID, TenantId: room.TenantID, ProjectId: room.ProjectID, Name: room.Name, GradeId: room.GradeID, OwnerId: room.OwnerID, HeadTeacherId: room.HeadTeacherID, Status: commonv1.Status(room.Status), Revision: room.Revision}
	if room.ArchivedAt != nil {
		info.ArchivedAt = relations.Stamp(*room.ArchivedAt)
	}
	var err error
	info.GradeName, err = relations.GradeName(ctx, q, tenantID, room.GradeID, false)
	if err != nil {
		return nil, nil, err
	}
	status := int32(1)
	if room.Status == 2 {
		status = 4
	}
	sel := m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ClassroomID.Eq(room.ID), m.Status.Eq(status))
	if !detail {
		sel = sel.Where(m.WithContext(ctx).Where(m.TeacherID.In(userID, room.OwnerID)).Or(m.ID.Eq(room.HeadTeacherID)))
	}
	var members []*models.ClassroomMember
	members, err = sel.Order(m.ID).Find()
	if err != nil {
		return nil, nil, err
	}
	var teachers []*adminv1.ClassroomTeacher
	for _, member := range members {
		item := &adminv1.ClassroomTeacher{MemberId: member.ID, TeacherId: member.TeacherID, Role: commonv1.ClassroomMemberRole(member.Role), IsHeadTeacher: room.HeadTeacherID == member.ID, JoinedAt: relations.Stamp(member.JoinedAt)}
		item.Nickname, err = relations.AccountName(ctx, q, tenantID, member.TeacherID, false)
		if err != nil {
			return nil, nil, err
		}
		if detail || member.TeacherID == userID {
			subjects := s.WithContext(ctx).Where(s.TenantID.Eq(tenantID), s.MemberID.Eq(member.ID))
			if room.Status == 2 && member.LeftAt != nil {
				subjects = subjects.Where(s.RevokedAt.Eq(*member.LeftAt))
			} else {
				subjects = subjects.Where(s.ActiveSlot.Eq(1))
			}
			err = subjects.Order(s.SubjectID).Pluck(s.SubjectID, &item.SubjectIds)
			if err != nil {
				return nil, nil, err
			}
		}
		if member.TeacherID == room.OwnerID {
			info.OwnerName = item.Nickname
		}
		if item.IsHeadTeacher {
			info.HeadTeacherName = item.Nickname
		}
		if member.TeacherID == userID {
			info.MemberId, info.IsHeadTeacher, info.Role, info.SubjectIds = item.MemberId, item.IsHeadTeacher, item.Role, item.SubjectIds
		}
		if detail {
			teachers = append(teachers, item)
		}
	}
	if info.MemberId == 0 {
		return nil, nil, relations.AccessError(nil)
	}
	var count int64
	count, err = r.WithContext(ctx).Where(r.TenantID.Eq(tenantID), r.ClassroomID.Eq(room.ID), r.Status.Eq(1)).Count()
	if err != nil {
		return nil, nil, err
	}
	info.StudentCount = int32(count)
	count, err = l.WithContext(ctx).Where(l.TenantID.Eq(tenantID), l.ClassroomID.Eq(room.ID), l.ActiveSlot.Eq(1)).Count()
	if err != nil {
		return nil, nil, err
	}
	info.LinkedCount = int32(count)
	if room.OwnerID == userID || info.IsHeadTeacher {
		pending := p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.ClassroomID.Eq(room.ID), p.ActiveSlot.Eq(1), p.ExpiresAt.Gt(time.Now()))
		if room.OwnerID != userID {
			pending = pending.Where(p.Purpose.Eq(1))
		}
		count, err = pending.Count()
		if err != nil {
			return nil, nil, err
		}
		info.PendingCount = int32(count)
	}
	return info, teachers, nil
}

// classroomCampusID 校验启用校区的学校归属。省略校区时仅接受唯一启用的校区。
func classroomCampusID(ctx context.Context, q *query.Query, tenantID, projectID int64) (int64, error) {
	campuses, err := edudata.ListCampuses(ctx, q, tenantID, projectID, true)
	if err != nil {
		return 0, err
	}
	switch len(campuses) {
	case 1:
		return campuses[0].ID, nil
	case 0:
		if projectID > 0 {
			return 0, relations.Invalid("校区无效或已停用")
		}
		return 0, relations.Invalid("本校尚未配置启用校区")
	default:
		return 0, relations.Invalid("请选择班级所属校区")
	}
}
