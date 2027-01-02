package admin

import (
	"context"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// ClassroomTeacherSubjectCase 管理老师任教学科业务。
type ClassroomTeacherSubjectCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomTeacherSubjectCase 创建老师任教学科业务实例。
func NewClassroomTeacherSubjectCase(base *biz.BaseCase, store *data.Data) *ClassroomTeacherSubjectCase {
	return &ClassroomTeacherSubjectCase{BaseCase: base, store: store}
}

// SetTeacherSubjects 替换有效老师任教学科，不改变班主任职责。
func (c *ClassroomTeacherSubjectCase) SetTeacherSubjects(ctx context.Context, req *adminv1.SetTeacherSubjectsRequest) (*adminv1.SetTeacherSubjectsResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, _, err = classroomAccess(ctx, q, a.TenantId, a.UserId, req.Id, true, true)
		if err != nil {
			return err
		}
		m := q.ClassroomMember
		var member *models.ClassroomMember
		member, err = m.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(m.TenantID.Eq(a.TenantId), m.ClassroomID.Eq(req.Id), m.ID.Eq(req.MemberId), m.ActiveSlot.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		return changeTeacherSubjects(ctx, q, a.UserId, member, req.SubjectIds)
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.SetTeacherSubjectsResponse{MemberId: req.MemberId, SubjectIds: req.SubjectIds}, nil
}

// changeTeacherSubjects 只创建新增授权，撤销被移除学科并结束本班原设备学习范围。
func changeTeacherSubjects(ctx context.Context, q *query.Query, actorID int64, member *models.ClassroomMember, ids []int64) error {
	_, err := relations.SubjectNames(ctx, q, member.TenantID, ids)
	if err != nil {
		return err
	}
	s := q.ClassroomTeacherSubject
	var old []*models.ClassroomTeacherSubject
	old, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(member.TenantID), s.MemberID.Eq(member.ID), s.ActiveSlot.Eq(1)).Find()
	if err != nil {
		return err
	}
	kept := map[int64]bool{}
	var removed []int64
	for _, item := range old {
		if slices.Contains(ids, item.SubjectID) {
			kept[item.SubjectID] = true
		} else {
			removed = append(removed, item.ID)
		}
	}
	if len(removed) > 0 {
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(member.TenantID), s.ID.In(removed...)).UpdateSimple(s.RevokedAt.Value(time.Now()), s.ActiveSlot.Null(), s.UpdatedBy.Value(actorID))
		if err != nil {
			return err
		}
		err = endClassroomDevices(ctx, q, actorID, member)
		if err != nil {
			return err
		}
	}
	for _, id := range ids {
		if kept[id] {
			continue
		}
		err = s.WithContext(ctx).Create(&models.ClassroomTeacherSubject{TenantID: member.TenantID, MemberID: member.ID, SubjectID: id, GrantedAt: time.Now(), ActiveSlot: 1, CreatedBy: actorID, UpdatedBy: actorID})
		if err != nil {
			return err
		}
	}
	return nil
}
