package app

import (
	"context"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm/clause"
)

// ClassroomApplicationCase 管理本人家校申请业务。
type ClassroomApplicationCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomApplicationCase 创建本人家校申请业务实例。
func NewClassroomApplicationCase(base *biz.BaseCase, store *data.Data) *ClassroomApplicationCase {
	return &ClassroomApplicationCase{BaseCase: base, store: store}
}

// ApplyClassroom 校验本人身份并按孩子、用途分别占用申请版本。
func (c *ClassroomApplicationCase) ApplyClassroom(ctx context.Context, req *appv1.ApplyClassroomRequest) (*appv1.ApplyClassroomResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.ApplyClassroomResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		p, i := q.ClassroomApplication, q.ClassroomInvite
		res.ApplicationId, res.ApplicationVersion, err = task.Once(ctx, q, a.TenantId, a.UserId, req, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_APPLICATION, func() (int64, int32, error) {
			_, err = relations.AccountName(ctx, q, a.TenantId, a.UserId, true)
			if err != nil {
				return 0, 0, err
			}
			var invite *models.ClassroomInvite
			var classroom *models.ClassroomInfo
			invite, classroom, err = validClassroomInvite(ctx, q, a.TenantId, a.UserId, a.RoleCode, req.Token, true)
			if err != nil {
				return 0, 0, err
			}
			now := time.Now()
			row := &models.ClassroomApplication{TenantID: a.TenantId, ClassroomID: classroom.ID, ApplicantID: a.UserId, InviteID: invite.ID, Purpose: invite.Purpose, VersionNo: 1, Status: 1, ActiveSlot: 1, AppliedAt: now, ExpiresAt: now.Add(24 * time.Hour), CreatedBy: a.UserId, UpdatedBy: a.UserId}
			if invite.Purpose == 1 && req.GetChild() != nil {
				child := req.GetChild()
				row.StudentID, row.ClaimedName, row.ClaimedNo = child.StudentId, child.ClaimedName, child.GetClaimedNo()
				if _, err = relations.Guardian(ctx, q, a.TenantId, a.UserId, row.StudentID); err != nil {
					return 0, 0, err
				}
				l, g := q.ClassroomStudentLink, q.ClassroomGuardian
				var n int64
				n, err = l.WithContext(ctx).Join(g, g.TenantID.Eq(a.TenantId), g.LinkID.EqCol(l.ID), g.GuardianID.Eq(a.UserId), g.ActiveSlot.Eq(1)).Where(l.TenantID.Eq(a.TenantId), l.ClassroomID.Eq(classroom.ID), l.StudentID.Eq(row.StudentID), l.ActiveSlot.Eq(1)).Count()
				if err != nil {
					return 0, 0, err
				}
				if n > 0 {
					return 0, 0, errors.Conflict("ROSTER_CONFLICT", "孩子已关联该班级")
				}
			} else if invite.Purpose == 2 && req.GetTeacher() != nil {
				var ids []int64
				ids, err = relations.IDs(invite.SubjectIds)
				if err != nil {
					return 0, 0, err
				}
				if _, err = relations.SubjectNames(ctx, q, a.TenantId, ids); err != nil {
					return 0, 0, err
				}
				_, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(invite.ID)).UpdateSimple(i.ConsumedAt.Value(now), i.UpdatedBy.Value(a.UserId))
				if err != nil {
					return 0, 0, err
				}
			} else {
				return 0, 0, relations.Invalid("申请身份与邀请不一致")
			}
			var previous []*models.ClassroomApplication
			previous, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantId), p.ClassroomID.Eq(classroom.ID), p.ApplicantID.Eq(a.UserId), p.Purpose.Eq(row.Purpose), p.StudentID.Eq(row.StudentID)).Order(p.VersionNo.Desc()).Limit(1).Find()
			if err != nil {
				return 0, 0, err
			}
			if len(previous) > 0 {
				last := previous[0]
				row.VersionNo = last.VersionNo + 1
				if last.ActiveSlot == 1 {
					if last.ExpiresAt.After(now) {
						return 0, 0, errors.Conflict("APPLICATION_PENDING", "已有待审申请")
					}
					_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(last.ID)).UpdateSimple(p.Status.Value(5), p.ActiveSlot.Null(), p.DecidedAt.Value(now))
					if err != nil {
						return 0, 0, err
					}
				}
			}
			if err = p.WithContext(ctx).Create(row); err != nil {
				return 0, 0, err
			}
			err = task.Event(ctx, q, a.TenantId, a.UserId, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_APPLICATION, row.ID, row.VersionNo, classroom.OwnerID)
			if err != nil {
				return 0, 0, err
			}
			if row.Purpose == 1 && classroom.HeadTeacherID > 0 {
				m := q.ClassroomMember
				var head *models.ClassroomMember
				head, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.ID.Eq(classroom.HeadTeacherID), m.ClassroomID.Eq(classroom.ID), m.ActiveSlot.Eq(1)).First()
				if err != nil {
					return 0, 0, err
				}
				if head.TeacherID != classroom.OwnerID {
					err = task.Event(ctx, q, a.TenantId, a.UserId, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_APPLICATION, row.ID, row.VersionNo, head.TeacherID)
				}
			}
			return row.ID, row.VersionNo, err
		})
		if err != nil {
			return err
		}
		var row *models.ClassroomApplication
		row, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ApplicantID.Eq(a.UserId), p.ID.Eq(res.ApplicationId)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		res.ExpiresAt, res.Status = relations.Stamp(row.ExpiresAt), commonv1.ApplicationStatus(row.Status)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// PageMyClassroomApplications 仅列出本人提交的班级申请。
func (c *ClassroomApplicationCase) PageMyClassroomApplications(ctx context.Context, req *appv1.PageMyClassroomApplicationsRequest) (*appv1.PageMyClassroomApplicationsResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	p, i, b := q.ClassroomApplication, q.ClassroomInvite, q.ClassroomInfo
	sel := p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ApplicantID.Eq(a.UserId))
	now := time.Now()
	_, err = sel.WithContext(ctx).Where(p.ActiveSlot.Eq(1), p.ExpiresAt.Lte(now)).UpdateSimple(p.Status.Value(5), p.ActiveSlot.Null(), p.DecidedAt.Value(now), p.UpdatedBy.Value(a.UserId))
	if err != nil {
		return nil, err
	}
	if req.Status != nil {
		sel = sel.Where(p.Status.Eq(int32(req.GetStatus())))
	}
	if req.Purpose != nil {
		sel = sel.Where(p.Purpose.Eq(int32(req.GetPurpose())))
	}
	offset, size := relations.Page(req.GetPageNum(), req.GetPageSize())
	res := &appv1.PageMyClassroomApplicationsResponse{}
	var rows []*models.ClassroomApplication
	rows, res.Total, err = sel.Order(p.ID.Desc()).FindByPage(offset, size)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := &appv1.MyClassroomApplication{Id: row.ID, ClassroomId: row.ClassroomID, Purpose: commonv1.ClassroomInvitePurpose(row.Purpose), StudentId: row.StudentID, ClaimedName: row.ClaimedName, ClaimedNo: row.ClaimedNo, ApplicationVersion: row.VersionNo, Status: commonv1.ApplicationStatus(row.Status), AppliedAt: relations.Stamp(row.AppliedAt), ExpiresAt: relations.Stamp(row.ExpiresAt), Reason: row.Reason}
		var classroom *models.ClassroomInfo
		classroom, err = b.WithContext(ctx).Where(b.TenantID.Eq(a.TenantId), b.ID.Eq(row.ClassroomID)).First()
		if err != nil {
			return nil, err
		}
		item.ClassroomName = classroom.Name
		if row.Purpose == 2 {
			var invite *models.ClassroomInvite
			invite, err = i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantId), i.ID.Eq(row.InviteID)).First()
			if err != nil {
				return nil, err
			}
			item.SubjectIds, err = relations.IDs(invite.SubjectIds)
			if err != nil {
				return nil, err
			}
		}
		res.Items = append(res.Items, item)
	}
	return res, nil
}

// WithdrawClassroomApplication 撤回本人未过期的待审记录。
func (c *ClassroomApplicationCase) WithdrawClassroomApplication(ctx context.Context, req *appv1.WithdrawClassroomApplicationRequest) (*appv1.WithdrawClassroomApplicationResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.WithdrawClassroomApplicationResponse{ApplicationId: req.Id, ApplicationVersion: req.ApplicationVersion, Status: commonv1.ApplicationStatus_APPLICATION_STATUS_WITHDRAWN}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		p := q.ClassroomApplication
		var row *models.ClassroomApplication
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
