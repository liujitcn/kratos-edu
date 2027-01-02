package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/review"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
)

// ReviewMistakeCase 负责错题业务。
type ReviewMistakeCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewReviewMistakeCase 创建错题业务实例。
func NewReviewMistakeCase(base *biz.BaseCase, store *data.Data) *ReviewMistakeCase {
	return &ReviewMistakeCase{BaseCase: base, store: store}
}

// PageMistakes 按授权和公开范围筛选后分页。
func (c *ReviewMistakeCase) PageMistakes(ctx context.Context, req *appv1.PageMistakesRequest) (*appv1.PageMistakesResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var items []*appv1.Mistake
	items, err = visibleMistakes(ctx, s, req, "")
	if err != nil {
		return nil, err
	}
	offset, limit := relations.Page(req.GetPageNum(), req.GetPageSize())
	return &appv1.PageMistakesResponse{Total: int32(len(items)), Items: items[min(len(items), offset):min(len(items), offset+limit)]}, nil
}

// GetMistake 查看原题、原回答和复习历史。
func (c *ReviewMistakeCase) GetMistake(ctx context.Context, req *appv1.GetMistakeRequest) (*appv1.GetMistakeResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var result *appv1.GetMistakeResponse
	result, err = mistakeDetail(ctx, s, req.Id)
	if err != nil {
		return nil, err
	}
	r := s.Q.ReviewRecord
	var rows []*models.ReviewRecord
	rows, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.PlanID.Eq(result.Mistake.PlanId)).Order(r.ReviewedAt.Desc(), r.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result.Records = append(result.Records, &appv1.ReviewRecord{AttemptId: row.AttemptID, Verdict: commonv1.AnswerVerdict(row.Verdict), ReviewedAt: relations.Stamp(row.ReviewedAt), NextDueAt: assessment.Time(row.NextDueAt)})
	}
	return result, nil
}

// SetMistakeCause 记录本人明确标注的错因。
func (c *ReviewMistakeCase) SetMistakeCause(ctx context.Context, req *appv1.SetMistakeCauseRequest) (*appv1.SetMistakeCauseResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var result *appv1.GetMistakeResponse
	result, err = mistakeDetail(ctx, s, req.Id)
	if err != nil {
		return nil, err
	}
	m := s.Q.ReviewMistake
	_, err = m.WithContext(ctx).Where(m.TenantID.Eq(s.TenantID), m.ID.Eq(req.Id), m.Status.Neq(3)).UpdateSimple(m.Cause.Value(int32(req.Cause)), m.CauseBy.Value(s.UserID))
	if err != nil {
		return nil, err
	}
	result.Mistake.Cause = new(req.Cause)
	return &appv1.SetMistakeCauseResponse{Mistake: result.Mistake}, nil
}

// visibleMistakes 仅合并本家长仍持有授权的班级行，撤回分享立即从复习清单消失。
func visibleMistakes(ctx context.Context, s *assessment.Scope, req *appv1.PageMistakesRequest, date string) ([]*appv1.Mistake, error) {
	rosters, err := s.ChildRosters(ctx, req.StudentId)
	if err != nil {
		return nil, err
	}
	m := s.Q.ReviewMistake
	filter := m.WithContext(ctx).Where(m.LearnerKind.Eq(1), m.LearnerID.Eq(req.StudentId))
	if len(rosters) > 0 {
		filter = filter.Or(m.WithContext(ctx).Where(m.LearnerKind.Eq(2), m.LearnerID.In(rosters...)))
	}
	scope := m.WithContext(ctx).Where(m.TenantID.Eq(s.TenantID), m.Status.Neq(3)).Where(filter)
	if req.Status != nil {
		scope = scope.Where(m.Status.Eq(int32(*req.Status)))
	}
	if req.Cause != nil {
		scope = scope.Where(m.Cause.Eq(int32(*req.Cause)))
	}
	if date != "" {
		var loc *time.Location
		loc, err = familyLocation(ctx, s, req.StudentId)
		if err != nil {
			return nil, err
		}
		if date == "today" {
			date = time.Now().In(loc).Format(time.DateOnly)
		}
		var end time.Time
		end, err = time.ParseInLocation(time.DateOnly, date, loc)
		if err != nil {
			return nil, errorsx.InvalidArgument("复习日期格式错误")
		}
		plan := s.Q.ReviewPlan
		scope = scope.Join(plan, plan.MistakeID.EqCol(m.ID), plan.TenantID.Eq(s.TenantID), plan.DeletedAt.EqCol(m.DeletedAt), plan.NextDueAt.Lt(end.AddDate(0, 0, 1).UTC()))
	}
	var ids []int64
	err = scope.Select(m.ID).Order(m.OpenedAt.Desc(), m.ID.Desc()).Scan(&ids)
	if err != nil {
		return nil, err
	}
	var out []*appv1.Mistake
	for _, id := range ids {
		var detail *appv1.GetMistakeResponse
		detail, err = mistakeDetail(ctx, s, id)
		if errors.Is(err, gorm.ErrRecordNotFound) || kerrors.IsForbidden(err) || kerrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		item := detail.Mistake
		if req.SubjectId != nil && item.SubjectId != *req.SubjectId || req.PointId != nil && !slices.Contains(item.PointIds, *req.PointId) {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

// mistakeDetail 每次查看按原答案重验权限和讲评开关。
func mistakeDetail(ctx context.Context, s *assessment.Scope, id int64) (*appv1.GetMistakeResponse, error) {
	q, t := s.Q, s.TenantID
	m, i, p := q.ReviewMistake, q.AnswerItem, q.ReviewPlan
	row, err := m.WithContext(ctx).Where(m.TenantID.Eq(t), m.ID.Eq(id), m.Status.Neq(3)).First()
	if err != nil {
		return nil, err
	}
	var item *models.AnswerItem
	item, err = i.WithContext(ctx).Where(i.TenantID.Eq(t), i.ID.Eq(row.AnswerItemID)).First()
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	var a *models.AnswerAttempt
	src, a, err = assessment.LookupAttempt(ctx, q, s, item.AttemptID, false, false)
	if err != nil {
		return nil, err
	}
	if !src.FeedbackVisible(s) || a.Status != 3 || a.GradingVersion != row.GradingVersion {
		return nil, gorm.ErrRecordNotFound
	}
	var plan *models.ReviewPlan
	plan, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.MistakeID.Eq(id)).First()
	if err != nil {
		return nil, err
	}
	var origin review.Origin
	origin, err = review.Resolve(ctx, q, a)
	if err != nil {
		return nil, err
	}
	var snap question.Snapshot
	var score int32
	snap, score, err = review.Original(ctx, q, t, a.SourceKind, origin.SheetID, item.Seq)
	if err != nil {
		return nil, err
	}
	var response []string
	if item.Response != "" {
		err = json.Unmarshal([]byte(item.Response), &response)
		if err != nil {
			return nil, err
		}
	}
	out := &appv1.Mistake{Id: id, SubjectId: origin.SubjectID, PointIds: snap.PointIDs, Stem: snap.Stem, Status: commonv1.MistakeStatus(row.Status), PlanId: plan.ID, NextDueAt: assessment.Time(plan.NextDueAt), CorrectStreak: plan.CorrectStreak, OpenedAt: relations.Stamp(row.OpenedAt)}
	if row.Cause > 0 {
		out.Cause = new(commonv1.MistakeCause(row.Cause))
	}
	return &appv1.GetMistakeResponse{Mistake: out, Result: &appv1.StudyResult{Seq: item.Seq, Question: question.Study(snap, item.Seq, score, response), AnswerKey: snap.AnswerKey, Explanation: snap.Explanation, Score: new(item.Score), Feedback: item.Feedback, Verdict: commonv1.AnswerVerdict(item.Verdict)}}, nil
}
