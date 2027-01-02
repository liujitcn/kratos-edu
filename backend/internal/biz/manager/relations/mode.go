package relations

import (
	"context"
	"errors"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/liujitcn/kratos-core/errorsx"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	"github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/sdk"
	"gorm.io/gorm"
)

// DeviceRef 只使用底座服务器端会话 ID，令牌刷新期间的两个访问令牌归入同一设备。
func DeviceRef(ctx context.Context, userID int64) (string, error) {
	token, err := engine.AuthFromMD(ctx, engine.BearerWord, engine.ContextTypeKratosMetaData)
	if err != nil {
		token, err = engine.AuthFromMD(ctx, engine.BearerWord, engine.ContextTypeGrpc)
	}
	if err != nil {
		if _, ok := transport.FromServerContext(ctx); !ok {
			return "", nil
		}
		return "", errorsx.Unauthenticated("请重新登录")
	}
	manager := sessionManager()
	if manager == nil {
		return "", errorsx.Unauthenticated("登录会话不可用")
	}
	var sessions []data.TokenSession
	sessions, err = manager.GetTokenSessions(userID)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixNano()
	for _, s := range sessions {
		if s.AccessToken == token && s.AccessExpiresAt > now || s.PreviousAccessToken == token && s.PreviousAccessExpiresAt > now {
			return s.SessionID, nil
		}
	}
	return "", errorsx.Unauthenticated("请重新登录")
}

// Mode 校验设备及授权。已结束的会话必须重新登录，不能因清除有效占位恢复原成人权限。
func Mode(ctx context.Context, q *query.Query, tenantID, userID int64) (*models.StudentModeSession, error) {
	ref, err := DeviceRef(ctx, userID)
	if err != nil || ref == "" {
		return nil, err
	}
	m := q.StudentModeSession
	var session *models.StudentModeSession
	session, err = m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ActorID.Eq(userID), m.DeviceSessionRef.Eq(ref)).Order(m.ID.Desc()).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if session.ActiveSlot != 1 || !session.ExpiresAt.After(time.Now()) {
		if session.ActiveSlot == 1 {
			err = FinishMode(ctx, q, tenantID, userID, session, commonv1.StudyEndReason_STUDY_END_REASON_EXPIRED)
		} else {
			err = sessionManager().RemoveTokenForSession(userID, ref, "", "")
		}
		if err != nil {
			return nil, err
		}
		return nil, errorsx.Unauthenticated("学生模式已结束，请重新登录")
	}
	if session.Scope == int32(commonv1.StudyScope_STUDY_SCOPE_FAMILY_CHILD) {
		_, err = Guardian(ctx, q, tenantID, userID, session.LearnerID)
	} else {
		_, err = SchoolTask(ctx, q, tenantID, userID, session.LearnerID, commonv1.TaskKind(session.TaskKind), session.TaskID)
	}
	if kerrors.IsForbidden(err) || kerrors.IsBadRequest(err) {
		// 任务被收回或关联失效后，设备必须重新登录。数据库等暂时性故障不能导致用户被注销。
		err = FinishMode(ctx, q, tenantID, userID, session, commonv1.StudyEndReason_STUDY_END_REASON_REVOKED)
		if err != nil {
			return nil, err
		}
		return nil, errorsx.Unauthenticated("学习授权已失效，请重新登录")
	}
	if err != nil {
		return nil, err
	}
	return session, nil
}

// EndSchoolMode 在指定任务正式收取后结束当前设备的单任务会话。
func EndSchoolMode(ctx context.Context, q *query.Query, tenantID, userID int64, kind commonv1.TaskKind, taskID int64) error {
	ref, err := DeviceRef(ctx, userID)
	if err != nil || ref == "" {
		return err
	}
	m := q.StudentModeSession
	var session *models.StudentModeSession
	session, err = m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ActorID.Eq(userID), m.DeviceSessionRef.Eq(ref), m.ActiveSlot.Eq(1), m.Scope.Eq(2), m.TaskKind.Eq(int32(kind)), m.TaskID.Eq(taskID)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return FinishMode(ctx, q, tenantID, userID, session, commonv1.StudyEndReason_STUDY_END_REASON_SUBMITTED)
}

// FinishMode 关闭指定设备的学生模式，撤销底座对应登录会话，保留其他设备登录。
func FinishMode(ctx context.Context, q *query.Query, tenantID, userID int64, session *models.StudentModeSession, reason commonv1.StudyEndReason) error {
	m := q.StudentModeSession
	_, err := m.WithContext(ctx).Where(m.TenantID.Eq(tenantID), m.ActorID.Eq(userID), m.ID.Eq(session.ID), m.ActiveSlot.Eq(1)).
		UpdateSimple(m.EndedAt.Value(time.Now()), m.EndReason.Value(int32(reason)), m.ActiveSlot.Null(), m.UpdatedBy.Value(userID))
	if err != nil {
		return err
	}
	if session.DeviceSessionRef == "" {
		return errorsx.Unauthenticated("请重新登录")
	}
	return sessionManager().RemoveTokenForSession(userID, session.DeviceSessionRef, "", "")
}

// SchoolTask 校验学校设备指定的单个在读学生、任务和老师任教学科，并返回实际截止时间。
func SchoolTask(ctx context.Context, q *query.Query, tenantID, userID, rosterID int64, kind commonv1.TaskKind, taskID int64) (time.Time, error) {
	now := time.Now()
	deadline := now.Add(2 * time.Hour)
	s := q.ClassroomStudent
	student, err := s.WithContext(ctx).Where(s.TenantID.Eq(tenantID), s.ID.Eq(rosterID), s.Status.Eq(1)).First()
	if err != nil {
		return time.Time{}, AccessError(err)
	}
	var subjectID int64
	switch kind {
	case commonv1.TaskKind_TASK_KIND_HOMEWORK:
		r, h := q.HomeworkRecipient, q.HomeworkTask
		var recipient *models.HomeworkRecipient
		recipient, err = r.WithContext(ctx).Where(r.TenantID.Eq(tenantID), r.ID.Eq(taskID), r.RosterID.Eq(rosterID), r.Status.In(3, 4, 5)).First()
		if err != nil {
			return time.Time{}, AccessError(err)
		}
		var item *models.HomeworkTask
		item, err = h.WithContext(ctx).Where(h.ID.Eq(recipient.HomeworkID)).
			Where(h.TenantID.Eq(tenantID), h.ClassroomID.Eq(student.ClassroomID), h.Status.Eq(2)).First()
		if err != nil {
			return time.Time{}, AccessError(err)
		}
		if recipient.RoundNo == 1 && !item.AllowLate && item.DueAt.Before(deadline) {
			deadline = item.DueAt
		}
		subjectID = item.SubjectID
	case commonv1.TaskKind_TASK_KIND_EXAM:
		a, e, p := q.ExamCandidate, q.ExamSession, q.ExamPaper
		var candidate *models.ExamCandidate
		candidate, err = a.WithContext(ctx).Where(a.TenantID.Eq(tenantID), a.ID.Eq(taskID), a.RosterID.Eq(rosterID), a.Status.Neq(6)).First()
		if err != nil {
			return time.Time{}, AccessError(err)
		}
		var session *models.ExamSession
		session, err = e.WithContext(ctx).Where(e.TenantID.Eq(tenantID), e.ID.Eq(candidate.SessionID), e.ClassroomID.Eq(student.ClassroomID), e.Mode.Eq(2), e.Status.In(2, 3, 4)).First()
		if err != nil {
			return time.Time{}, AccessError(err)
		}
		deadline = session.EndsAt
		ongoing := candidate.Status == int32(commonv1.ExamCandidateStatus_EXAM_CANDIDATE_STATUS_IN_PROGRESS)
		if now.Before(session.StartsAt) || !ongoing && candidate.UsedAttempts >= session.MaxAttempts+candidate.ExtraAttempts {
			return time.Time{}, AccessError(nil)
		}
		// 提前授权补考不能改变当前考试窗口，未用的普通次数也不能挪作补考。
		if now.Before(session.EndsAt) {
			if !ongoing && candidate.UsedAttempts >= session.MaxAttempts {
				return time.Time{}, AccessError(nil)
			}
		} else {
			if candidate.MakeupStart == nil || candidate.MakeupEnd == nil || now.Before(*candidate.MakeupStart) || !now.Before(*candidate.MakeupEnd) || candidate.ExtraAttempts <= 0 {
				return time.Time{}, AccessError(nil)
			}
			deadline = *candidate.MakeupEnd
			if !ongoing {
				t := q.AnswerAttempt
				var used int64
				used, err = t.WithContext(ctx).Where(t.TenantID.Eq(tenantID), t.SourceKind.Eq(int32(kind)), t.SourceID.Eq(candidate.ID), t.Purpose.Eq(int32(commonv1.AttemptPurpose_ATTEMPT_PURPOSE_MAKEUP))).Count()
				if err != nil {
					return time.Time{}, err
				}
				if used >= int64(candidate.ExtraAttempts) {
					return time.Time{}, AccessError(nil)
				}
			}
		}
		var paper *models.ExamPaper
		paper, err = p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.ID.Eq(session.PaperID)).First()
		if err != nil {
			return time.Time{}, AccessError(err)
		}
		subjectID = paper.SubjectID
	default:
		return time.Time{}, Invalid("学校设备需指定作业或考试")
	}
	if !deadline.After(now) {
		return time.Time{}, Invalid("任务窗口已结束")
	}
	_, err = Teacher(ctx, q, tenantID, userID, student.ClassroomID, subjectID)
	return deadline, err
}

// sessionManager 沿用 kratos-core/biz.NewUserToken 的会话前缀，只读取和撤销已有会话。
func sessionManager() *data.UserToken {
	cache := sdk.Runtime.GetCache()
	if cache == nil {
		return nil
	}
	return data.NewUserToken(cache, nil, "uat_", "urt_", 0, 0)
}
