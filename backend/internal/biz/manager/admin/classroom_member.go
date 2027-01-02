package admin

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// ClassroomMemberCase 管理班级成员业务。
type ClassroomMemberCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomMemberCase 创建班级成员业务实例。
func NewClassroomMemberCase(base *biz.BaseCase, store *data.Data) *ClassroomMemberCase {
	return &ClassroomMemberCase{BaseCase: base, store: store}
}

// RemoveTeacher 创建人移除协作老师。
func (c *ClassroomMemberCase) RemoveTeacher(ctx context.Context, req *adminv1.RemoveTeacherRequest) (*adminv1.RemoveTeacherResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	_, err = c.endTeacher(ctx, a.TenantId, a.UserId, req.Id, req.MemberId, false)
	if err != nil {
		return nil, err
	}
	return &adminv1.RemoveTeacherResponse{MemberId: req.MemberId, Status: commonv1.MemberStatus_MEMBER_STATUS_REMOVED}, nil
}

// LeaveClassroomInfo 协作老师退出时同步清空本人担任的班主任。
func (c *ClassroomMemberCase) LeaveClassroomInfo(ctx context.Context, req *adminv1.LeaveClassroomInfoRequest) (*adminv1.LeaveClassroomInfoResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	var id int64
	id, err = c.endTeacher(ctx, a.TenantId, a.UserId, req.Id, 0, true)
	if err != nil {
		return nil, err
	}
	return &adminv1.LeaveClassroomInfoResponse{MemberId: id, Status: commonv1.MemberStatus_MEMBER_STATUS_LEFT}, nil
}

// endTeacher 撤销任教学科和学校设备的学习权限，保留历史教学记录。
func (c *ClassroomMemberCase) endTeacher(ctx context.Context, tenantID, userID, classroomID, memberID int64, self bool) (int64, error) {
	var err error
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var room *models.ClassroomInfo
		var actor *models.ClassroomMember
		room, actor, err = classroomAccess(ctx, q, tenantID, userID, classroomID, true, !self)
		if err != nil {
			return err
		}
		status := int32(3)
		if self {
			memberID = actor.ID
			status = 2
		}
		b, m := q.ClassroomInfo, q.ClassroomMember
		var member *models.ClassroomMember
		member, err = m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(tenantID), m.ID.Eq(memberID), m.ClassroomID.Eq(classroomID), m.Role.Eq(2), m.ActiveSlot.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		if room.HeadTeacherID == member.ID {
			if !self {
				return relations.Invalid("请先撤销或移交班主任职责")
			}
			_, err = b.WithContext(ctx).Where(b.TenantID.Eq(tenantID), b.ID.Eq(classroomID)).UpdateSimple(b.HeadTeacherID.Null(), b.Revision.Add(1), b.UpdatedBy.Value(userID))
			if err != nil {
				return err
			}
		}
		return revokeTeacher(ctx, q, userID, member, status)
	})
	return memberID, err
}

// revokeTeacher 解除老师学科授权和本人在本班开启的学校设备。
func revokeTeacher(ctx context.Context, q *query.Query, actorID int64, member *models.ClassroomMember, status int32) error {
	m, s := q.ClassroomMember, q.ClassroomTeacherSubject
	now := time.Now()
	_, err := s.WithContext(ctx).Where(s.TenantID.Eq(member.TenantID), s.MemberID.Eq(member.ID), s.ActiveSlot.Eq(1)).UpdateSimple(s.ActiveSlot.Null(), s.RevokedAt.Value(now), s.UpdatedBy.Value(actorID))
	if err != nil {
		return err
	}
	_, err = m.WithContext(ctx).Where(m.TenantID.Eq(member.TenantID), m.ID.Eq(member.ID)).UpdateSimple(m.Status.Value(status), m.LeftAt.Value(now), m.ActiveSlot.Null(), m.UpdatedBy.Value(actorID))
	if err != nil {
		return err
	}
	err = endClassroomDevices(ctx, q, actorID, member)
	if err != nil {
		return err
	}
	return task.Event(ctx, q, member.TenantID, actorID, commonv1.TaskEventKind_TASK_EVENT_KIND_VISIBILITY_CHANGED, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_MEMBER, member.ID, 1, member.TeacherID)
}

// endClassroomDevices 按老师与本班学生共同限制结束范围，不影响其他班级。
func endClassroomDevices(ctx context.Context, q *query.Query, actorID int64, member *models.ClassroomMember) error {
	r, m := q.ClassroomStudent, q.StudentModeSession
	var ids []int64
	err := r.WithContext(ctx).Where(r.TenantID.Eq(member.TenantID), r.ClassroomID.Eq(member.ClassroomID)).Pluck(r.ID, &ids)
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = m.WithContext(ctx).Where(m.TenantID.Eq(member.TenantID), m.ActorID.Eq(member.TeacherID), m.Scope.Eq(2), m.LearnerID.In(ids...), m.ActiveSlot.Eq(1)).UpdateSimple(m.EndedAt.Value(time.Now()), m.EndReason.Value(4), m.ActiveSlot.Null(), m.UpdatedBy.Value(actorID))
	return err
}
