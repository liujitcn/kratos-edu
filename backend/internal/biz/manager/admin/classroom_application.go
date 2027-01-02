package admin

import (
	"context"
	"errors"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ClassroomApplicationCase 管理家校申请业务。
type ClassroomApplicationCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomApplicationCase 创建家校申请业务实例。
func NewClassroomApplicationCase(base *biz.BaseCase, store *data.Data) *ClassroomApplicationCase {
	return &ClassroomApplicationCase{BaseCase: base, store: store}
}

// PageClassroomApplications 只向创建人显示老师申请，班主任仅见家长申请。
func (c *ClassroomApplicationCase) PageClassroomApplications(ctx context.Context, req *adminv1.PageClassroomApplicationsRequest) (*adminv1.PageClassroomApplicationsResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var room *models.ClassroomInfo
	room, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, false)
	if err != nil {
		return nil, err
	}
	p, i := q.ClassroomApplication, q.ClassroomInvite
	sel := p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ClassroomID.Eq(req.Id))
	if room.OwnerID != a.UserId {
		sel = sel.Where(p.Purpose.Eq(1))
	}
	if req.Purpose != nil {
		sel = sel.Where(p.Purpose.Eq(int32(req.GetPurpose())))
	}
	if req.ApplicationId != nil {
		sel = sel.Where(p.ID.Eq(req.GetApplicationId()))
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
	res := &adminv1.PageClassroomApplicationsResponse{}
	var rows []*models.ClassroomApplication
	rows, res.Total, err = sel.Order(p.ID.Desc()).FindByPage(offset, size)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := &adminv1.ClassroomApplication{Id: row.ID, ClassroomId: req.Id, Purpose: commonv1.ClassroomInvitePurpose(row.Purpose), ApplicantId: row.ApplicantID, StudentId: row.StudentID, ClaimedName: row.ClaimedName, ClaimedNo: row.ClaimedNo, RosterId: row.RosterID, ApplicationVersion: row.VersionNo, Status: commonv1.ApplicationStatus(row.Status), AppliedAt: relations.Stamp(row.AppliedAt), ExpiresAt: relations.Stamp(row.ExpiresAt), Reason: row.Reason}
		item.ApplicantName, err = relations.AccountName(ctx, q, a.TenantId, row.ApplicantID, false)
		if err != nil {
			return nil, err
		}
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

// ReviewClassroomApplications 每项独立提交，按请求顺序保留失败原因。
func (c *ClassroomApplicationCase) ReviewClassroomApplications(ctx context.Context, req *adminv1.ReviewClassroomApplicationsRequest) (*adminv1.ReviewClassroomApplicationsResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	_, err = classroomManager(ctx, c.store.Query(ctx), a.TenantId, a.UserId, req.Id, false)
	if err != nil {
		return nil, err
	}
	res := &adminv1.ReviewClassroomApplicationsResponse{}
	for _, decision := range req.Decisions {
		item := &adminv1.ApplicationResult{ApplicationId: decision.ApplicationId, ApplicationVersion: decision.ApplicationVersion}
		err = c.store.Transaction(ctx, func(ctx context.Context) error {
			q := c.store.Query(ctx)
			var room *models.ClassroomInfo
			room, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, true)
			if err != nil {
				return err
			}
			p := q.ClassroomApplication
			var row *models.ClassroomApplication
			row, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantId), p.ClassroomID.Eq(req.Id), p.ID.Eq(decision.ApplicationId)).First()
			if err != nil {
				return relations.AccessError(err)
			}
			if row.Purpose == 2 && room.OwnerID != a.UserId {
				return relations.AccessError(nil)
			}
			item.Status, item.ApplicationVersion = commonv1.ApplicationStatus(row.Status), row.VersionNo
			_, _, err = task.Once(ctx, q, a.TenantId, a.UserId, decision, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_APPLICATION, func() (int64, int32, error) {
				if err = relations.ValidateReview(row.Status, row.VersionNo, decision.ApplicationVersion, row.ExpiresAt); err != nil {
					return 0, 0, err
				}
				if decision.RosterId != nil && (row.Purpose != 1 || !decision.GetApprove()) {
					return 0, 0, relations.Invalid("此申请不允许指定花名册记录")
				}
				status := int32(3)
				roster := p.RosterID.Null()
				if decision.GetApprove() {
					status = 2
					if row.Purpose == 1 {
						if decision.GetRosterId() == 0 {
							return 0, 0, relations.Invalid("请人工核对并选择班内学生")
						}
						roster = p.RosterID.Value(decision.GetRosterId())
						err = approveGuardian(ctx, q, a.UserId, row, decision.GetRosterId())
					} else {
						err = approveTeacher(ctx, q, a.UserId, row)
					}
					if err != nil {
						return 0, 0, err
					}
				}
				_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(row.ID)).UpdateSimple(p.Status.Value(status), roster, p.DecidedAt.Value(time.Now()), p.DecidedBy.Value(a.UserId), p.ActiveSlot.Null(), p.Reason.Value(decision.Reason), p.UpdatedBy.Value(a.UserId))
				if err != nil {
					return 0, 0, err
				}
				err = task.Event(ctx, q, a.TenantId, a.UserId, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_APPLICATION, row.ID, row.VersionNo, row.ApplicantID)
				return row.ID, row.VersionNo, err
			})
			if err != nil {
				return err
			}
			if decision.GetApprove() {
				if row.Purpose == 1 {
					g := q.ClassroomGuardian
					var grant *models.ClassroomGuardian
					grant, err = g.WithContext(ctx).Where(g.TenantID.Eq(a.TenantId), g.ApplicationID.Eq(row.ID), g.ActiveSlot.Eq(1)).First()
					if err != nil {
						return relations.AccessError(err)
					}
					item.LinkId = grant.ID
				} else {
					m := q.ClassroomMember
					var member *models.ClassroomMember
					member, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.ApplicationID.Eq(row.ID), m.ActiveSlot.Eq(1)).First()
					if err != nil {
						return relations.AccessError(err)
					}
					item.LinkId = member.ID
				}
				item.Status = commonv1.ApplicationStatus_APPLICATION_STATUS_APPROVED
			} else {
				item.Status = commonv1.ApplicationStatus_APPLICATION_STATUS_REJECTED
			}
			return nil
		})
		if err != nil {
			item.LinkId = 0
			e := kerrors.FromError(rosterError(err))
			if e.Code >= 500 {
				return nil, err
			}
			item.ErrorReason, item.ErrorMessage = e.Reason, e.Message
		}
		res.Items = append(res.Items, item)
	}
	return res, nil
}

// approveGuardian 同一孩子和花名册记录必须双向一致，第二名家长复用原对应行。
func approveGuardian(ctx context.Context, q *query.Query, actorID int64, row *models.ClassroomApplication, rosterID int64) error {
	family, err := relations.Guardian(ctx, q, row.TenantID, row.ApplicantID, row.StudentID)
	if err != nil {
		return err
	}
	s, l, g, f := q.ClassroomStudent, q.ClassroomStudentLink, q.ClassroomGuardian, q.FamilyGuardian
	_, err = f.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(f.TenantID.Eq(row.TenantID), f.ID.Eq(family.ID), f.ActiveSlot.Eq(1)).First()
	if err != nil {
		return relations.AccessError(err)
	}
	_, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(row.TenantID), s.ID.Eq(rosterID), s.ClassroomID.Eq(row.ClassroomID), s.Status.Eq(1)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return kerrors.Conflict("ROSTER_CONFLICT", "请选择本班在读学生")
	}
	if err != nil {
		return err
	}
	var links []*models.ClassroomStudentLink
	links, err = l.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(l.TenantID.Eq(row.TenantID), l.ClassroomID.Eq(row.ClassroomID), l.ActiveSlot.Eq(1)).Where(l.WithContext(ctx).Where(l.RosterID.Eq(rosterID)).Or(l.StudentID.Eq(row.StudentID))).Find()
	if err != nil {
		return err
	}
	var link *models.ClassroomStudentLink
	if len(links) > 0 {
		link = links[0]
		if len(links) > 1 || link.StudentID != row.StudentID || link.RosterID != rosterID {
			return kerrors.Conflict("ROSTER_CONFLICT", "孩子或该编号已有其他对应关系，请人工核对")
		}
	} else {
		link = &models.ClassroomStudentLink{TenantID: row.TenantID, ClassroomID: row.ClassroomID, StudentID: row.StudentID, RosterID: rosterID, ConfirmedBy: actorID, ConfirmedAt: time.Now(), ActiveSlot: 1, CreatedBy: actorID, UpdatedBy: actorID}
		err = l.WithContext(ctx).Create(link)
		if err != nil {
			return err
		}
	}
	return g.WithContext(ctx).Create(&models.ClassroomGuardian{TenantID: row.TenantID, LinkID: link.ID, FamilyGuardianID: family.ID, GuardianID: row.ApplicantID, ApplicationID: row.ID, GrantedAt: time.Now(), ActiveSlot: 1, CreatedBy: actorID, UpdatedBy: actorID})
}

// approveTeacher 复核教师邀请快照，创建本班成员和独立任教授权。
func approveTeacher(ctx context.Context, q *query.Query, actorID int64, row *models.ClassroomApplication) error {
	i, m := q.ClassroomInvite, q.ClassroomMember
	invite, err := i.WithContext(ctx).Where(i.TenantID.Eq(row.TenantID), i.ID.Eq(row.InviteID), i.ClassroomID.Eq(row.ClassroomID), i.Purpose.Eq(2), i.IssuerID.Eq(actorID)).First()
	if err != nil {
		return relations.AccessError(err)
	}
	var ids []int64
	ids, err = relations.IDs(invite.SubjectIds)
	if err != nil {
		return err
	}
	member := &models.ClassroomMember{TenantID: row.TenantID, ClassroomID: row.ClassroomID, TeacherID: row.ApplicantID, ApplicationID: row.ID, Role: 2, Status: 1, JoinedAt: time.Now(), ActiveSlot: 1, CreatedBy: actorID, UpdatedBy: actorID}
	err = m.WithContext(ctx).Create(member)
	if err != nil {
		return err
	}
	return changeTeacherSubjects(ctx, q, actorID, member, ids)
}
