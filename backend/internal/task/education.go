package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-admin/backend/pkg/notification"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/app"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/report"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kit/transport/cron"
	"gorm.io/gen"
	"gorm.io/gorm"
)

// EducationTask 由底座持久化调度器驱动收卷和事务事件处理。
type EducationTask struct {
	store          *data.Data
	practiceWindow atomic.Int64
}

// noticeAction 只携带重新加载授权对象所需的标识，不向历史消息复制学生资料。
type noticeAction struct {
	TargetKind  string `json:"target_kind"`
	TargetID    int64  `json:"target_id,string"`
	Version     int32  `json:"version"`
	ClassroomID int64  `json:"classroom_id,string,omitempty"`
}

// NewEducationTask 在宿主使用同一数据库连接池创建教育任务。
func NewEducationTask(store *data.Data) *cron.Task {
	return &cron.Task{Name: "manager.Education", Exec: &EducationTask{store: store}}
}

// Exec 自动收卷并按租户内唯一事件键投递，固定通知由收件端按阅读时的语言解析。
func (t *EducationTask) Exec(ctx context.Context, _ map[string]string) ([]string, error) {
	var failures []error
	err := assessment.SettleExpired(ctx, t.store)
	if err != nil {
		failures = append(failures, err)
	}
	e := t.store.Query(ctx).TaskEvent
	now := time.Now().UTC()
	// 每个本地自然日按时区生成题单，调度重启和多实例由计划行锁和唯一键去重。
	window := now.Unix() / 900
	if previous := t.practiceWindow.Load(); previous < window && t.practiceWindow.CompareAndSwap(previous, window) {
		if err = app.GenerateDailyPractices(ctx, t.store); err != nil {
			t.practiceWindow.CompareAndSwap(window, previous)
			failures = append(failures, err)
		}
	}
	var rows []*models.TaskEvent
	rows, err = e.WithContext(ctx).Where(e.Status.In(1, 2, 4), e.NextRunAt.Lte(now)).Order(e.NextRunAt, e.ID).Limit(100).Find()
	if err != nil {
		return nil, err
	}
	processed := 0
	for _, row := range rows {
		// 每条事件从实际领取时刻计算租期，避免批次末尾的事件提前过期。
		claimedAt := time.Now().UTC()
		entry := e.WithContext(ctx).Where(e.TenantID.Eq(row.TenantID), e.ID.Eq(row.ID))
		var result gen.ResultInfo
		result, err = entry.Where(e.Status.In(1, 2, 4), e.NextRunAt.Lte(claimedAt), e.Attempts.Eq(row.Attempts)).UpdateSimple(e.Status.Value(2), e.NextRunAt.Value(claimedAt.Add(5*time.Minute)), e.Attempts.Add(1))
		if err != nil {
			return nil, err
		}
		if result.RowsAffected == 0 {
			continue
		}
		processed++
		status := int32(3)
		reason := ""
		switch commonv1.TaskEventKind(row.Kind) {
		case commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.TaskEventKind_TASK_EVENT_KIND_HOMEWORK_REMINDER:
			action := noticeAction{TargetKind: row.TargetKind, TargetID: row.TargetID, Version: row.TargetVersion}
			var valid bool
			valid, err = t.authorize(ctx, row, &action)
			if errors.Is(err, gorm.ErrRecordNotFound) || kerrors.IsForbidden(err) || kerrors.IsNotFound(err) {
				valid, err = false, nil
			}
			if !valid {
				status = 5
			} else if err == nil {
				var params []byte
				params, err = json.Marshal(action)
				if err == nil {
					_, err = notification.Publish(ctx, notification.Message{
						TenantID: row.TenantID, CategoryCode: "TASK", Title: "__I18N__:manager.notice.taskTitle",
						Content: "__I18N__:manager.notice.taskContent", ContentFormat: 1, Priority: 1,
						ActionType: 1, ActionTarget: "EDU_DETAIL", ActionParams: string(params),
						Source: "kratos-edu", IdempotencyKey: row.EventKey, SenderName: "学习中心",
						Audiences: []notification.Audience{{Type: 1, ID: row.RecipientID}},
					})
				}
			}
			if err != nil {
				reason = "通知暂时无法投递"
			}
		case commonv1.TaskEventKind_TASK_EVENT_KIND_RECOMPUTE:
			err = report.Recompute(ctx, t.store, row)
			if err != nil {
				reason = "学情暂时无法重算"
			}
		case commonv1.TaskEventKind_TASK_EVENT_KIND_VISIBILITY_CHANGED:
			// 报告和消息入口实时重验权限，无需按旧授权重放。
		default:
			status = 5
			reason = "未知教育事件类型"
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("处理教育事件 %d: %w", row.ID, err))
			status = 4
		}
		// 只有持有当前领取次数的实例可以写回，过期领取者不能覆盖重试结果。
		_, err = e.WithContext(ctx).Where(e.TenantID.Eq(row.TenantID), e.ID.Eq(row.ID), e.Status.Eq(2), e.Attempts.Eq(row.Attempts+1)).UpdateSimple(e.Status.Value(status), e.LastError.Value(reason), e.NextRunAt.Value(time.Now().UTC().Add(time.Minute<<min(row.Attempts, 6))))
		if err != nil {
			return nil, err
		}
	}
	return []string{fmt.Sprintf("处理教育事件 %d 条", processed)}, errors.Join(failures...)
}

// authorize 延迟投递前重验接收人的实时家校关系、申请状态或任教学科。
func (t *EducationTask) authorize(ctx context.Context, event *models.TaskEvent, action *noticeAction) (bool, error) {
	q := t.store.Query(ctx)
	tenant, user, id := event.TenantID, event.RecipientID, event.TargetID
	var err error
	switch event.TargetKind {
	case "homework_recipient", "exam_candidate":
		kind := int32(2)
		if event.TargetKind == "exam_candidate" {
			kind = 3
		}
		var src *assessment.Source
		src, err = assessment.Load(ctx, q, tenant, kind, id, false)
		if err != nil {
			return false, err
		}
		if kind == 2 && (src.Home.Status != 2 || src.Recipient.Status == 7) || kind == 3 && (src.Exam.Status == 1 || src.Candidate.Status == 6) {
			return false, nil
		}
		_, err = relations.LinkedGuardian(ctx, q, tenant, user, src.RosterID)
		return err == nil, err
	case "answer_attempt":
		var src *assessment.Source
		var a *models.AnswerAttempt
		src, a, err = assessment.LookupAttempt(ctx, q, &assessment.Scope{TenantID: tenant, UserID: user, Q: q}, id, true, false)
		if err != nil {
			return false, err
		}
		return src.Kind == 2 && a.Revision == event.TargetVersion && a.Status == 2, nil
	case "family_application":
		a, f := q.FamilyApplication, q.FamilyGroup
		var row *models.FamilyApplication
		row, err = a.WithContext(ctx).Where(a.TenantID.Eq(tenant), a.ID.Eq(id), a.VersionNo.Eq(event.TargetVersion)).First()
		if err != nil {
			return false, err
		}
		if row.ApplicantID == user {
			return row.Status != 1, nil
		}
		if row.Status != 1 || time.Now().After(row.ExpiresAt) {
			return false, nil
		}
		_, err = f.WithContext(ctx).Where(f.TenantID.Eq(tenant), f.ID.Eq(row.FamilyID), f.Status.Eq(1), f.OwnerID.Eq(user)).First()
		return err == nil, err
	case "classroom_application":
		a, b := q.ClassroomApplication, q.ClassroomInfo
		var row *models.ClassroomApplication
		row, err = a.WithContext(ctx).Where(a.TenantID.Eq(tenant), a.ID.Eq(id), a.VersionNo.Eq(event.TargetVersion)).First()
		if err != nil {
			return false, err
		}
		if row.ApplicantID == user {
			return row.Status != 1, nil
		}
		if row.Status != 1 || time.Now().After(row.ExpiresAt) {
			return false, nil
		}
		var member *models.ClassroomMember
		member, err = relations.Teacher(ctx, q, tenant, user, row.ClassroomID, 0)
		if err != nil {
			return false, err
		}
		var cls *models.ClassroomInfo
		cls, err = b.WithContext(ctx).Where(b.TenantID.Eq(tenant), b.ID.Eq(row.ClassroomID), b.Status.Eq(1)).First()
		if err != nil {
			return false, err
		}
		action.ClassroomID = cls.ID
		return cls.OwnerID == user || row.Purpose == 1 && cls.HeadTeacherID == member.ID, nil
	}
	return false, nil
}
