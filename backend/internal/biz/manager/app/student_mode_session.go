package app

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// StudentModeSessionCase 管理学生模式业务。
type StudentModeSessionCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewStudentModeSessionCase 创建学生模式业务实例。
func NewStudentModeSessionCase(base *biz.BaseCase, store *data.Data) *StudentModeSessionCase {
	return &StudentModeSessionCase{BaseCase: base, store: store}
}

// OpenStudyMode 绑定当前底座会话与家长选择的孩子或老师指定的任务。
func (c *StudentModeSessionCase) OpenStudyMode(ctx context.Context, req *appv1.OpenStudyModeRequest) (*appv1.OpenStudyModeResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	ref := ""
	ref, err = relations.DeviceRef(ctx, a.UserId)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		return nil, relations.Invalid("必须从已登录设备进入学生模式")
	}
	session := &models.StudentModeSession{TenantID: a.TenantId, ActorID: a.UserId, DeviceSessionRef: ref, ActiveSlot: 1, ExpiresAt: time.Now().Add(2 * time.Hour), CreatedBy: a.UserId, UpdatedBy: a.UserId}
	var display string
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		m := q.StudentModeSession
		_, err = relations.AccountName(ctx, q, a.TenantId, a.UserId, true)
		if err != nil {
			return err
		}
		var count int64
		count, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.ActorID.Eq(a.UserId), m.DeviceSessionRef.Eq(ref)).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return relations.AccessError(nil)
		}
		switch {
		case req.GetStudentId() > 0 && req.TaskRef == nil:
			session.Scope, session.LearnerKind, session.LearnerID = 1, 1, req.GetStudentId()
			_, err = relations.Guardian(ctx, q, a.TenantId, a.UserId, session.LearnerID)
			if err != nil {
				return err
			}
		case req.GetRosterId() > 0 && req.TaskRef != nil:
			session.Scope, session.LearnerKind, session.LearnerID = 2, 2, req.GetRosterId()
			switch {
			case req.TaskRef.GetHomeworkRecipientId() > 0:
				session.TaskKind, session.TaskID = 2, req.TaskRef.GetHomeworkRecipientId()
			case req.TaskRef.GetExamCandidateId() > 0:
				session.TaskKind, session.TaskID = 3, req.TaskRef.GetExamCandidateId()
			default:
				return relations.Invalid("学校设备需选择作业或考试")
			}
			session.ExpiresAt, err = relations.SchoolTask(ctx, q, a.TenantId, a.UserId, session.LearnerID, commonv1.TaskKind(session.TaskKind), session.TaskID)
			if err != nil {
				return err
			}
		default:
			return relations.Invalid("请选择孩子或指定班内学生及单一任务")
		}
		display, err = learnerName(ctx, q, session)
		if err != nil {
			return err
		}
		return m.WithContext(ctx).Create(session)
	})
	if err != nil {
		return nil, err
	}
	return &appv1.OpenStudyModeResponse{Scope: commonv1.StudyScope(session.Scope), LearnerKind: commonv1.LearnerKind(session.LearnerKind), LearnerId: session.LearnerID, TaskRef: req.TaskRef, ExpiresAt: relations.Stamp(session.ExpiresAt), ValidSeconds: int32(time.Until(session.ExpiresAt).Seconds()), DisplayName: display}, nil
}

// GetStudyMode 只返回当前设备允许的学习操作。
func (c *StudentModeSessionCase) GetStudyMode(ctx context.Context, req *appv1.GetStudyModeRequest) (*appv1.GetStudyModeResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var session *models.StudentModeSession
	session, err = relations.Mode(ctx, q, a.TenantId, a.UserId)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return &appv1.GetStudyModeResponse{}, nil
	}
	var display string
	display, err = learnerName(ctx, q, session)
	if err != nil {
		return nil, err
	}
	res := &appv1.GetStudyModeResponse{Active: true, Scope: commonv1.StudyScope(session.Scope), LearnerKind: commonv1.LearnerKind(session.LearnerKind), LearnerId: session.LearnerID, ExpiresAt: relations.Stamp(session.ExpiresAt), ValidSeconds: int32(time.Until(session.ExpiresAt).Seconds()), DisplayName: display, Actions: []string{"answer", "submit"}}
	switch session.TaskKind {
	case 2:
		res.TaskRef = &commonv1.TaskRef{Target: &commonv1.TaskRef_HomeworkRecipientId{HomeworkRecipientId: session.TaskID}}
	case 3:
		res.TaskRef = &commonv1.TaskRef{Target: &commonv1.TaskRef_ExamCandidateId{ExamCandidateId: session.TaskID}}
	default:
		res.Actions = append(res.Actions, "practice", "homework", "exam", "review", "mistake")
	}
	return res, nil
}

// EndStudyMode 主动结束当前设备学生模式并撤销原会话。
func (c *StudentModeSessionCase) EndStudyMode(ctx context.Context, req *appv1.EndStudyModeRequest) (*appv1.EndStudyModeResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var session *models.StudentModeSession
	session, err = relations.Mode(ctx, q, a.TenantId, a.UserId)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, relations.Invalid("未进入学生模式")
	}
	err = relations.FinishMode(ctx, q, a.TenantId, a.UserId, session, commonv1.StudyEndReason_STUDY_END_REASON_MANUAL)
	if err != nil {
		return nil, err
	}
	return &appv1.EndStudyModeResponse{LoginRequired: true}, nil
}

// learnerName 按两种学习者来源获取当前称呼。
func learnerName(ctx context.Context, q *query.Query, m *models.StudentModeSession) (string, error) {
	if m.LearnerKind == 1 {
		s := q.StudentProfile
		p, err := s.WithContext(ctx).Where(s.TenantID.Eq(m.TenantID), s.ID.Eq(m.LearnerID), s.Status.Eq(1)).First()
		if err != nil {
			return "", relations.AccessError(err)
		}
		return p.DisplayName, nil
	}
	r := q.ClassroomStudent
	student, err := r.WithContext(ctx).Where(r.TenantID.Eq(m.TenantID), r.ID.Eq(m.LearnerID), r.Status.Eq(1)).First()
	if err != nil {
		return "", relations.AccessError(err)
	}
	return student.DisplayName, nil
}
