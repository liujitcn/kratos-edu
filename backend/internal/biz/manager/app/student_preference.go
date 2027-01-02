package app

import (
	"context"
	"errors"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StudentPreferenceCase 管理学习偏好业务。
type StudentPreferenceCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewStudentPreferenceCase 创建学习偏好业务实例。
func NewStudentPreferenceCase(base *biz.BaseCase, store *data.Data) *StudentPreferenceCase {
	return &StudentPreferenceCase{BaseCase: base, store: store}
}

// SetStudyPreference 按档案当前年级和学科核对教材，保存偏好。
func (c *StudentPreferenceCase) SetStudyPreference(ctx context.Context, req *appv1.SetStudyPreferenceRequest) (*appv1.SetStudyPreferenceResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &appv1.SetStudyPreferenceResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = relations.Guardian(ctx, q, a.TenantId, a.UserId, req.Id)
		if err != nil {
			return err
		}
		s, p, b := q.StudentProfile, q.StudentPreference, q.SubjectTextbook
		var student *models.StudentProfile
		student, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id), s.Status.Eq(1)).First()
		if err != nil {
			return relations.AccessError(err)
		}
		_, err = relations.SubjectNames(ctx, q, a.TenantId, []int64{req.SubjectId})
		if err != nil {
			return err
		}
		if req.TextbookId != nil {
			_, err = b.WithContext(ctx).Where(b.TenantID.Eq(a.TenantId), b.ID.Eq(req.GetTextbookId()), b.GradeID.Eq(student.GradeID), b.SubjectID.Eq(req.SubjectId), b.Enabled.Is(true)).First()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return relations.Invalid("教材不适用当前年级和学科")
			}
			if err != nil {
				return err
			}
		}
		var item *models.StudentPreference
		item, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(a.TenantId), p.StudentID.Eq(req.Id), p.SubjectID.Eq(req.SubjectId)).First()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if req.Revision != nil {
				return relations.Conflict()
			}
			item = &models.StudentPreference{TenantID: a.TenantId, StudentID: req.Id, SubjectID: req.SubjectId, Revision: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
			err = p.WithContext(ctx).Create(item)
			if err != nil {
				return err
			}
		} else {
			if err != nil {
				return err
			}
			if req.Revision != nil && req.GetRevision() != item.Revision {
				return relations.Conflict()
			}
			item.Revision++
		}
		item.TextbookID, item.DailyGoal, item.ReminderTime = req.GetTextbookId(), req.GetDailyGoal(), req.GetReminderTime()
		book, goal, reminder := p.TextbookID.Null(), p.DailyGoal.Null(), p.ReminderTime.Null()
		if req.TextbookId != nil {
			book = p.TextbookID.Value(item.TextbookID)
		}
		if req.DailyGoal != nil {
			goal = p.DailyGoal.Value(item.DailyGoal)
		}
		if req.ReminderTime != nil {
			reminder = p.ReminderTime.Value(item.ReminderTime)
		}
		_, err = p.WithContext(ctx).Where(p.TenantID.Eq(a.TenantId), p.ID.Eq(item.ID)).UpdateSimple(book, goal, reminder, p.Revision.Value(item.Revision), p.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		res.Preference = studyPreference(item)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// studyPreference 转换学习偏好，空教材和提醒不强制补默认值。
func studyPreference(p *models.StudentPreference) *appv1.StudyPreference {
	return &appv1.StudyPreference{SubjectId: p.SubjectID, TextbookId: p.TextbookID, DailyGoal: p.DailyGoal, ReminderTime: p.ReminderTime, Revision: p.Revision}
}
