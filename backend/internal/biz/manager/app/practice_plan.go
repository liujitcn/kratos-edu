package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const insufficientQuestions = "manager.practice.error.insufficient_questions"

// PracticePlanCase 负责练习计划业务。
type PracticePlanCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewPracticePlanCase 创建练习计划业务实例。
func NewPracticePlanCase(base *biz.BaseCase, store *data.Data) *PracticePlanCase {
	return &PracticePlanCase{BaseCase: base, store: store}
}

// CreatePracticePlan 按家庭时区创建计划与首份固定题单。
func (c *PracticePlanCase) CreatePracticePlan(ctx context.Context, req *appv1.CreatePracticePlanRequest) (*appv1.CreatePracticePlanResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	if s.Mode != nil && (s.Mode.Scope != 1 || s.Mode.LearnerID != req.StudentId || req.Source == 1 || req.Recurrence != 1) {
		return nil, assessment.Denied()
	}
	var guardian *models.FamilyGuardian
	var planID int64
	planID, _, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_PRACTICE_PLAN, func(q *query.Query) error {
		guardian, err = relations.Guardian(ctx, q, s.TenantID, s.UserID, req.StudentId)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		f := q.FamilyGroup
		var family *models.FamilyGroup
		family, err = f.WithContext(ctx).Where(f.TenantID.Eq(s.TenantID), f.ID.Eq(guardian.FamilyID), f.Status.Eq(1)).First()
		if err != nil {
			return 0, 0, err
		}
		plan := &models.PracticePlan{TenantID: s.TenantID, StudentID: req.StudentId, SubjectID: req.SubjectId, Source: int32(req.Source), ItemCount: req.ItemCount, Recurrence: int32(req.Recurrence), DueTime: req.DueTime, Timezone: family.Timezone, Status: 1, Revision: 1, CreatedBy: s.UserID, UpdatedBy: s.UserID}
		plan.StartDate, err = time.ParseInLocation(time.DateOnly, req.StartDate, time.Local)
		if err != nil {
			return 0, 0, errorsx.InvalidArgument("开始日期不正确")
		}
		err = validateSchedule(plan, req.EndDate)
		if err != nil {
			return 0, 0, err
		}
		var points, selection []byte
		points, err = json.Marshal(req.PointIds)
		if err != nil {
			return 0, 0, err
		}
		selection, err = json.Marshal(req)
		if err != nil {
			return 0, 0, err
		}
		plan.PointIds, plan.Selection = string(points), string(selection)
		err = q.PracticePlan.WithContext(ctx).Create(plan)
		if err != nil {
			return 0, 0, err
		}
		err = materialize(ctx, q, plan, plan.StartDate)
		return plan.ID, plan.Revision, err
	})
	if err != nil {
		return nil, err
	}
	var out *appv1.PracticePlan
	out, err = c.plan(ctx, s, planID)
	if err != nil {
		return nil, err
	}
	return &appv1.CreatePracticePlanResponse{Plan: out, SessionId: out.Sessions[0].Id}, nil
}

// PagePracticePlans 按学习日查询并补齐当日练习。
func (c *PracticePlanCase) PagePracticePlans(ctx context.Context, req *appv1.PagePracticePlansRequest) (*appv1.PagePracticePlansResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	_, err = s.ChildRosters(ctx, req.StudentId)
	if err != nil {
		return nil, err
	}
	p := s.Q.PracticePlan
	scope := p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.StudentID.Eq(req.StudentId))
	if req.SubjectId != nil {
		scope = scope.Where(p.SubjectID.Eq(*req.SubjectId))
	}
	if req.Status != nil {
		scope = scope.Where(p.Status.Eq(int32(*req.Status)))
	}
	var day time.Time
	if req.Date != "" {
		day, err = time.ParseInLocation(time.DateOnly, req.Date, time.Local)
		if err != nil {
			return nil, errorsx.InvalidArgument("日期不正确")
		}
		scope = scope.Where(p.StartDate.Lte(day)).Where(p.WithContext(ctx).Where(p.EndDate.IsNull()).Or(p.EndDate.Gte(day))).Where(p.WithContext(ctx).Where(p.Recurrence.Eq(2)).Or(p.StartDate.Eq(day)))
	}
	var rows []*models.PracticePlan
	var total int64
	rows, total, err = scope.Order(p.ID.Desc()).FindByPage(relations.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := &appv1.PagePracticePlansResponse{Total: int32(total)}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(rows))
	plans := make(map[int64]*appv1.PracticePlan, len(rows))
	now := time.Now()
	for _, row := range rows {
		shortage := false
		if row.Status == 1 && row.Recurrence == 2 {
			var today time.Time
			today, err = practiceDay(now, row.Timezone)
			if err != nil {
				return nil, err
			}
			if req.Date == "" || req.Date == today.Format(time.DateOnly) {
				err = materializeDaily(ctx, c.store, row, today)
				if err != nil {
					// 仅隔离单份计划的缺题错误，保留停用和调整入口。
					failure, ok := errors.AsType[*kerrors.Error](err)
					if !ok || failure.Metadata[errorsx.METADATA_KEY_MESSAGE_KEY] != insufficientQuestions {
						return nil, err
					}
					shortage = true
				}
			}
		}
		var plan *appv1.PracticePlan
		plan, err = practicePlanDTO(row)
		if err != nil {
			return nil, err
		}
		plan.InsufficientQuestions = shortage
		ids = append(ids, row.ID)
		plans[row.ID] = plan
		out.Items = append(out.Items, plan)
	}
	// 只取本页计划及所选学习日的题单，保留缺题但可调整的计划。
	r := s.Q.PracticeSession
	querySessions := r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.PlanID.In(ids...))
	if req.Date != "" {
		querySessions = querySessions.Where(r.StudyDate.Eq(day))
	}
	var sessions []*models.PracticeSession
	sessions, err = querySessions.Order(r.PlanID, r.StudyDate).Find()
	if err != nil {
		return nil, err
	}
	for _, session := range sessions {
		plan := plans[session.PlanID]
		plan.Sessions = append(plan.Sessions, practiceSession(session))
	}
	return out, nil
}

// UpdatePracticePlan 调整计划，已生成题目保持原样。
func (c *PracticePlanCase) UpdatePracticePlan(ctx context.Context, req *appv1.UpdatePracticePlanRequest) (*appv1.UpdatePracticePlanResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		p := q.PracticePlan
		var row *models.PracticePlan
		row, err = p.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(p.TenantID.Eq(s.TenantID), p.ID.Eq(req.Id)).First()
		if err != nil {
			return err
		}
		_, err = relations.Guardian(ctx, q, s.TenantID, s.UserID, row.StudentID)
		if err != nil {
			return err
		}
		if row.Revision != req.Revision || row.Status != 1 {
			return assessment.Conflict()
		}
		row.Revision++
		row.UpdatedBy = s.UserID
		if req.Stop {
			row.Status = 3
		} else {
			row.ItemCount, row.Recurrence, row.DueTime = req.ItemCount, int32(req.Recurrence), req.DueTime
			err = validateSchedule(row, req.EndDate)
			if err != nil {
				return err
			}
		}
		_, err = p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.ID.Eq(row.ID)).Select(p.ItemCount, p.DueTime, p.Recurrence, p.EndDate, p.Status, p.Revision, p.UpdatedBy, p.UpdatedAt).Updates(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &appv1.UpdatePracticePlanResponse{}
	out.Plan, err = c.plan(ctx, s, req.Id)
	return out, err
}

// plan 返回本人可访问的练习计划和实际生成进度。
func (c *PracticePlanCase) plan(ctx context.Context, s *assessment.Scope, id int64) (*appv1.PracticePlan, error) {
	p, r := s.Q.PracticePlan, s.Q.PracticeSession
	row, err := p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.ID.Eq(id)).First()
	if err != nil {
		return nil, err
	}
	if s.Mode != nil && (s.Mode.Scope != 1 || s.Mode.LearnerID != row.StudentID) {
		return nil, assessment.Denied()
	}
	_, err = relations.Guardian(ctx, s.Q, s.TenantID, s.UserID, row.StudentID)
	if err != nil {
		return nil, err
	}
	var out *appv1.PracticePlan
	out, err = practicePlanDTO(row)
	if err != nil {
		return nil, err
	}
	var sessions []*models.PracticeSession
	sessions, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.PlanID.Eq(id)).Order(r.StudyDate).Find()
	if err != nil {
		return nil, err
	}
	for _, v := range sessions {
		out.Sessions = append(out.Sessions, practiceSession(v))
	}
	return out, nil
}

// practicePlanDTO 将计划的日历日期和知识点转换为接口字段。
func practicePlanDTO(row *models.PracticePlan) (*appv1.PracticePlan, error) {
	out := &appv1.PracticePlan{Id: row.ID, StudentId: row.StudentID, SubjectId: row.SubjectID, Source: commonv1.PracticeSource(row.Source), ItemCount: row.ItemCount, StartDate: row.StartDate.Format(time.DateOnly), DueTime: row.DueTime, Status: commonv1.PracticePlanStatus(row.Status), Recurrence: commonv1.PracticeRecurrence(row.Recurrence), Revision: row.Revision}
	if row.EndDate != nil {
		out.EndDate = row.EndDate.Format(time.DateOnly)
	}
	err := json.Unmarshal([]byte(row.PointIds), &out.PointIds)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GenerateDailyPractices 按计划时区生成当天缺失的练习题单。
func GenerateDailyPractices(ctx context.Context, store *data.Data) error {
	return generateDailyPractices(ctx, store, time.Now())
}

// generateDailyPractices 同一时刻最多对应三个学习日，按日归并时区后仅分页拉取缺题单的计划。
func generateDailyPractices(ctx context.Context, store *data.Data, now time.Time) error {
	q := store.Query(ctx)
	p, s, child := q.PracticePlan, q.PracticeSession, q.StudentProfile
	active := []gen.Condition{p.Status.Eq(1), p.Recurrence.Eq(2)}
	utc := now.UTC()
	pivot := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.Local)
	var zones []string
	err := p.WithContext(ctx).Where(active...).Where(p.StartDate.Lte(pivot.AddDate(0, 0, 1))).
		Where(p.WithContext(ctx).Where(p.EndDate.IsNull()).Or(p.EndDate.Gte(pivot.AddDate(0, 0, -1)))).
		Distinct(p.Timezone).Pluck(p.Timezone, &zones)
	if err != nil {
		return err
	}
	days := make(map[time.Time][]string)
	var failures []error
	for _, zone := range zones {
		var day time.Time
		day, err = practiceDay(now, zone)
		if err != nil {
			failures = append(failures, fmt.Errorf("练习计划时区 %q: %w", zone, err))
			continue
		}
		days[day] = append(days[day], zone)
	}
	const batchSize = 100
	for day, group := range days {
		eligible := gen.Exists(child.WithContext(ctx).Select(child.ID).Where(child.ID.EqCol(p.StudentID), child.TenantID.EqCol(p.TenantID), child.Status.Eq(1)))
		generated := gen.Exists(s.WithContext(ctx).Select(s.ID).Where(s.PlanID.EqCol(p.ID), s.TenantID.EqCol(p.TenantID), s.StudyDate.Eq(day)))
		var after int64
		for {
			var plans []*models.PracticePlan
			plans, err = p.WithContext(ctx).Select(p.ID, p.TenantID, p.Timezone).Where(active...).
				Where(p.Timezone.In(group...), p.StartDate.Lte(day), p.ID.Gt(after), eligible).
				Where(p.WithContext(ctx).Where(p.EndDate.IsNull()).Or(p.EndDate.Gte(day))).
				Not(generated).Order(p.ID).Limit(batchSize).Find()
			if err != nil {
				return err
			}
			for _, plan := range plans {
				err = materializeDaily(ctx, store, plan, day)
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					// 单个计划缺题不影响同批其他家庭，下一轮仍可重试。
					failures = append(failures, fmt.Errorf("生成练习计划 %d 的当日题单: %w", plan.ID, err))
				}
				after = plan.ID
			}
			if len(plans) < batchSize {
				break
			}
		}
	}
	return errors.Join(failures...)
}

// practiceDay 用计划时区确定日历日，按数据库连接的 loc=Local 绑定 DATE，避免转换后跨日。
func practiceDay(now time.Time, zone string) (time.Time, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, err
	}
	year, month, day := now.In(loc).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.Local), nil
}

// materializeDaily 与按需生成共用计划行锁，重新核对尚未停用或归档后再检查题单。
func materializeDaily(ctx context.Context, store *data.Data, plan *models.PracticePlan, day time.Time) error {
	return store.Transaction(ctx, func(tx context.Context) error {
		q := store.Query(tx)
		p, child := q.PracticePlan, q.StudentProfile
		locked, err := p.WithContext(tx).Clauses(clause.Locking{Strength: "UPDATE"}).Select(p.ALL).
			Join(child, child.TenantID.Eq(plan.TenantID), child.ID.EqCol(p.StudentID), child.Status.Eq(1)).
			Where(p.TenantID.Eq(plan.TenantID), p.ID.Eq(plan.ID), p.Timezone.Eq(plan.Timezone), p.Status.Eq(1), p.Recurrence.Eq(2)).First()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return materialize(tx, q, locked, day)
	})
}

// validateSchedule 校验首末日期和家庭当地的截止时刻。
func validateSchedule(row *models.PracticePlan, end string) error {
	row.EndDate = nil
	var err error
	if end != "" {
		var day time.Time
		day, err = time.ParseInLocation(time.DateOnly, end, time.Local)
		if err != nil || day.Before(row.StartDate) {
			return errorsx.InvalidArgument("结束日期不能早于开始日期")
		}
		row.EndDate = &day
	}
	if row.DueTime != "" {
		if _, err = time.Parse("15:04", row.DueTime); err != nil {
			return errorsx.InvalidArgument("截止时间应为时分")
		}
	}
	return nil
}

// materialize 在已锁定的计划内按学习日生成一次，库存不足不替换难度或重复固定题。
func materialize(ctx context.Context, q *query.Query, row *models.PracticePlan, day time.Time) error {
	date := day.Format(time.DateOnly)
	if row.Status != 1 || date < row.StartDate.Format(time.DateOnly) || row.EndDate != nil && date > row.EndDate.Format(time.DateOnly) {
		return nil
	}
	s, p := q.PracticeSession, q.StudentProfile
	count, err := s.WithContext(ctx).Where(s.TenantID.Eq(row.TenantID), s.PlanID.Eq(row.ID), s.StudyDate.Eq(day)).Count()
	if err != nil || count > 0 {
		return err
	}
	var child *models.StudentProfile
	child, err = p.WithContext(ctx).Where(p.TenantID.Eq(row.TenantID), p.ID.Eq(row.StudentID), p.Status.Eq(1)).First()
	if err != nil {
		return err
	}
	var filter appv1.CreatePracticePlanRequest
	err = json.Unmarshal([]byte(row.Selection), &filter)
	if err != nil {
		return err
	}
	var choices []*appv1.PracticeChoice
	var ids []int64
	choices, ids, err = question.Available(ctx, q, row.TenantID, child.GradeID, row.SubjectID, filter.PointIds)
	if err != nil {
		return err
	}
	var pool []int64
	for index, v := range choices {
		if filter.GetRuleId() != v.GetRuleId() || filter.Kind != nil && v.Kind != *filter.Kind || filter.Difficulty != nil && v.Difficulty != *filter.Difficulty {
			continue
		}
		if v.RuleId != nil {
			pool = make([]int64, row.ItemCount)
			break
		}
		pool = append(pool, ids[index])
	}
	if len(pool) < int(row.ItemCount) {
		count := strconv.Itoa(int(row.ItemCount) - len(pool))
		return errorsx.WithMessageKey(errorsx.Conflict("符合筛选条件的题目不足，还缺 "+count+" 道"), insufficientQuestions, map[string]string{"Count": count})
	}
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	session := &models.PracticeSession{TenantID: row.TenantID, PlanID: row.ID, StudyDate: day, Status: 1, Revision: 1, CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy}
	if row.DueTime != "" {
		var loc *time.Location
		loc, err = time.LoadLocation(row.Timezone)
		if err != nil {
			return err
		}
		var due time.Time
		due, err = time.ParseInLocation("2006-01-02 15:04", day.Format(time.DateOnly)+" "+row.DueTime, loc)
		if err != nil {
			return err
		}
		session.DueAt = new(due.UTC())
	}
	err = s.WithContext(ctx).Create(session)
	if err != nil {
		return err
	}
	for seq, id := range pool[:row.ItemCount] {
		item := &models.PracticeItem{TenantID: row.TenantID, SessionID: session.ID, Seq: int32(seq + 1), QuestionVersionID: id, RuleID: filter.GetRuleId(), MaxScore: 100, CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy}
		item.Snapshot, err = question.Freeze(ctx, q, row.TenantID, 0, row.SubjectID, child.GradeID, id, item.RuleID)
		if err != nil {
			return err
		}
		i := q.PracticeItem
		if id == 0 {
			err = i.WithContext(ctx).Omit(i.QuestionVersionID).Create(item)
		} else {
			err = i.WithContext(ctx).Omit(i.RuleID).Create(item)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
