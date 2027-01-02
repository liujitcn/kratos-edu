package report

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/review"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/i18n"
)

// Summary 只接收调用者核验过的个人资格，家庭与班级分别生成。
type Summary struct {
	Class      *adminv1.GetClassReportResponse
	start, end time.Time
	points     map[int64]*adminv1.Mastery
	trends     map[string]*adminv1.Trend
	scores     map[string][]int32
	errors     map[[3]int64]*adminv1.ErrorSummary
	recent     map[int64]map[int64][]int32
	workload   map[int64]*subjectWorkload
}

// subjectWorkload 同时保留原始的估时分钟数和未填写估时的作业份数。
type subjectWorkload struct {
	stats   *adminv1.SubjectWorkload
	minutes int64
}

// New 验证日期窗口，统计截止日包含整天。
func New(start, end string, loc *time.Location) (*Summary, error) {
	now := time.Now().In(loc)
	if end == "" {
		end = now.Format(time.DateOnly)
	}
	until, err := time.ParseInLocation(time.DateOnly, end, loc)
	if err != nil {
		return nil, errorsx.InvalidArgument("截止日期不正确")
	}
	if start == "" {
		start = until.AddDate(0, 0, -41).Format(time.DateOnly)
	}
	var since time.Time
	since, err = time.ParseInLocation(time.DateOnly, start, loc)
	if err != nil || since.After(until) {
		return nil, errorsx.InvalidArgument("起止日期不正确")
	}
	return &Summary{
		Class: &adminv1.GetClassReportResponse{Metrics: &adminv1.Metrics{}},
		start: since, end: until.AddDate(0, 0, 1),
		points: map[int64]*adminv1.Mastery{}, trends: map[string]*adminv1.Trend{}, errors: map[[3]int64]*adminv1.ErrorSummary{},
		scores: map[string][]int32{}, recent: map[int64]map[int64][]int32{}, workload: map[int64]*subjectWorkload{},
	}, nil
}

// Bounds 将统计日期转换为供数据库筛选的 UTC 半开区间。
func (s *Summary) Bounds() (time.Time, time.Time) {
	return s.start.UTC(), s.end.UTC()
}

// Include 判断时间是否在本次统计范围内。
func (s *Summary) Include(t time.Time) bool { return !t.Before(s.start) && t.Before(s.end) }

// AddWorkload 按所选日期末尾最多七天内实际发给名单的作业累加估时。
func (s *Summary) AddWorkload(task *models.HomeworkTask, assigned int32) {
	if assigned == 0 || task.DueAt.Before(s.end.AddDate(0, 0, -7)) || !s.Include(task.DueAt) {
		return
	}
	row := s.workload[task.SubjectID]
	if row == nil {
		row = &subjectWorkload{stats: &adminv1.SubjectWorkload{SubjectId: task.SubjectID}}
		s.workload[task.SubjectID] = row
	}
	row.stats.TaskCount++
	if task.EstimatedMinutes > 0 {
		row.stats.EstimatedCount++
		row.minutes += int64(task.EstimatedMinutes) * int64(assigned)
	}
}

// Add 统计指定任务的一份个人资格，最新有效终评用于分数，首轮明确判定用于正确率。
func (s *Summary) Add(ctx context.Context, scope *assessment.Scope, kind int32, id int64, subjectID int64, task *adminv1.TaskSummary, learner *adminv1.LearnerSummary, distribution []int32) error {
	q, t := scope.Q, scope.TenantID
	a, g, i := q.AnswerAttempt, q.AnswerGrading, q.AnswerItem
	rows, err := a.WithContext(ctx).Where(a.TenantID.Eq(t), a.SourceKind.Eq(kind), a.SourceID.Eq(id), a.Status.Eq(3)).Order(a.RoundNo.Desc()).Find()
	if err != nil || len(rows) == 0 {
		return err
	}
	var origin review.Origin
	origin, err = review.Resolve(ctx, q, rows[0])
	if err != nil {
		return err
	}
	if subjectID != 0 && origin.SubjectID != subjectID {
		return nil
	}
	if task == nil && origin.Flags&5 != 5 {
		return nil
	}
	totals := []*adminv1.Metrics{s.Class.Metrics}
	if learner != nil {
		totals = append(totals, learner.Metrics)
	}
	var assigned map[int32]struct{}
	recipient := origin.Recipient
	if recipient != nil && recipient.Status != 7 &&
		(task != nil || origin.Flags&2 != 0 && recipient.FirstSubmittedAt != nil && s.Include(*recipient.FirstSubmittedAt)) {
		var seqs []int32
		seqs, err = assessment.Corrections(recipient)
		if err != nil {
			return err
		}
		if len(seqs) > 0 {
			assigned = make(map[int32]struct{}, len(seqs))
			for _, seq := range seqs {
				assigned[seq] = struct{}{}
			}
			for _, metric := range totals {
				metric.CorrectionAssignedCount += int32(len(assigned))
			}
		}
	}
	scored := false
	for _, row := range rows {
		currentCorrection := len(assigned) > 0 && recipient.Status == 6 && row.Purpose == 3 && row.RoundNo == recipient.RoundNo
		if row.SubmittedAt == nil || task == nil && !s.Include(*row.SubmittedAt) && !currentCorrection {
			continue
		}
		metrics := totals
		if task == nil && !s.Include(*row.SubmittedAt) {
			// 家庭以原作业首交日期选入订正，跨期复核只更新该作业的完成率。
			metrics = nil
		}
		var key string
		if s.Include(*row.SubmittedAt) {
			date := row.SubmittedAt.In(s.start.Location())
			// 先核对交卷日期再聚合，首个不完整自然周不得纳入筛选起点之前的交卷。
			if task != nil && s.end.After(s.start.AddDate(0, 0, 7)) {
				date = date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
			}
			key = fmt.Sprintf("%s/%d", date.Format(time.DateOnly), origin.SubjectID)
			trend := s.trends[key]
			if trend == nil {
				trend = &adminv1.Trend{Date: date.Format(time.DateOnly), SubjectId: origin.SubjectID, Metrics: &adminv1.Metrics{}}
				s.trends[key] = trend
			}
			metrics = append(metrics, trend.Metrics)
		}
		var grade *models.AnswerGrading
		grade, err = g.WithContext(ctx).Where(g.TenantID.Eq(t), g.AttemptID.Eq(row.ID), g.VersionNo.Eq(row.GradingVersion)).First()
		if err != nil {
			return err
		}
		formal := grade.Method >= 1 && grade.Method <= 3
		if formal && !scored && row.Purpose != 3 {
			scored = true
			score := row.TotalScore
			if task != nil {
				task.GradedCount++
				if task.AverageScore == nil {
					task.AverageScore = new(int32)
				}
				*task.AverageScore += score
			}
			if kind == 3 {
				p := q.ExamPaper
				var paper *models.ExamPaper
				paper, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.ID.Eq(origin.SheetID)).First()
				if err != nil {
					return err
				}
				score = int32(int64(score) * 10000 / max(1, int64(paper.TotalScore)))
				if distribution != nil {
					index := 0
					for _, limit := range []int32{6000, 7500, 9000} {
						if score >= limit {
							index++
						}
					}
					distribution[index]++
				}
				if learner != nil {
					s.recordExamScore(learner.RosterId, origin.SubjectID, score)
				}
			}
			if key != "" && (kind == 3 || task == nil) {
				s.scores[key] = append(s.scores[key], score)
			}
			if learner != nil {
				learner.Metrics.TotalScore = new(score)
			}
		}
		if task == nil && origin.Flags&2 == 0 {
			continue
		}
		var items []*models.AnswerItem
		items, err = i.WithContext(ctx).Where(i.TenantID.Eq(t), i.AttemptID.Eq(row.ID), i.Verdict.In(1, 2, 3)).Find()
		if err != nil {
			return err
		}
		for _, item := range items {
			if row.Purpose == 3 {
				for _, metric := range metrics {
					metric.CorrectionCount++
				}
				if _, required := assigned[item.Seq]; currentCorrection && required && item.Verdict == 1 {
					for _, metric := range totals {
						metric.CorrectionCompletedCount++
					}
				}
				continue
			}
			if row.RoundNo != 1 {
				continue
			}
			// 在线混合练习只将人工评价的主观题单列，客观题仍按系统判定统计。
			var snap question.Snapshot
			mixed := !formal && kind == 1 && row.Channel == 1
			if formal || mixed {
				snap, _, err = review.Original(ctx, q, t, kind, origin.SheetID, item.Seq)
				if err != nil {
					return err
				}
			}
			if !formal && (!mixed || snap.Kind == 5) {
				for _, metric := range metrics {
					metric.SelfCount++
				}
				continue
			}
			for _, metric := range metrics {
				if origin.Similar || snap.Followup != nil {
					metric.SimilarCount++
					if item.Verdict == 1 {
						metric.SimilarCorrectCount++
					}
				} else {
					metric.SampleCount++
					if item.Verdict == 1 {
						metric.CorrectCount++
					}
				}
			}
			if !row.SubmittedAt.Before(s.end.AddDate(0, 0, -30)) {
				for _, point := range snap.PointIDs {
					v := s.points[point]
					if v == nil {
						v = &adminv1.Mastery{PointId: point}
						s.points[point] = v
					}
					v.SampleCount++
					if item.Verdict == 1 {
						v.CorrectCount++
					}
				}
			}
			if task != nil {
				k := [3]int64{int64(kind), task.TargetId, int64(item.Seq)}
				v := s.errors[k]
				if v == nil {
					v = &adminv1.ErrorSummary{TargetKind: task.TargetKind, TargetId: task.TargetId, Seq: item.Seq, Stem: snap.Stem, PointIds: snap.PointIDs}
					s.errors[k] = v
				}
				v.SampleCount++
				if item.Verdict != 1 {
					v.IncorrectCount++
				}
			}
		}
	}
	return nil
}

// recordExamScore 按调用方的测验开场时间倒序收集同一学生每科的最近三次有效终评。
func (s *Summary) recordExamScore(rosterID, subjectID int64, score int32) {
	subjects := s.recent[rosterID]
	if subjects == nil {
		subjects = map[int64][]int32{}
		s.recent[rosterID] = subjects
	}
	if len(subjects[subjectID]) < 3 {
		subjects[subjectID] = append(subjects[subjectID], score)
	}
}

// Finish 计算有分母的指标、成绩变化与分科估时，按请求语言生成摘要。
func (s *Summary) Finish(ctx context.Context, scope *assessment.Scope) error {
	var ids []int64
	for id := range s.points {
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		p := scope.Q.SubjectKnowledgePoint
		points, err := p.WithContext(ctx).Where(p.TenantID.Eq(scope.TenantID), p.ID.In(ids...)).Order(p.ID).Find()
		if err != nil {
			return err
		}
		for _, point := range points {
			v := s.points[point.ID]
			v.Name, v.SubjectId = point.Name, point.SubjectID
			v.RateBp = new(int32(int64(v.CorrectCount) * 10000 / int64(v.SampleCount)))
			s.Class.Points = append(s.Class.Points, v)
		}
	}
	slices.SortStableFunc(s.Class.Points, func(a, b *adminv1.Mastery) int { return cmp.Compare(a.GetRateBp(), b.GetRateBp()) })
	for _, v := range s.errors {
		if v.IncorrectCount > 0 {
			s.Class.HighFrequency = append(s.Class.HighFrequency, v)
		}
	}
	slices.SortFunc(s.Class.HighFrequency, func(a, b *adminv1.ErrorSummary) int {
		return cmp.Or(cmp.Compare(b.IncorrectCount, a.IncorrectCount), cmp.Compare(a.TargetKind, b.TargetKind), cmp.Compare(a.TargetId, b.TargetId), cmp.Compare(a.Seq, b.Seq))
	})
	metrics := []*adminv1.Metrics{s.Class.Metrics}
	for key, v := range s.trends {
		if scores := s.scores[key]; len(scores) > 0 {
			var total int64
			for _, score := range scores {
				total += int64(score)
			}
			v.Metrics.TotalScore = new(int32(total / int64(len(scores))))
		}
		s.Class.Trends = append(s.Class.Trends, v)
		metrics = append(metrics, v.Metrics)
	}
	slices.SortFunc(s.Class.Trends, func(a, b *adminv1.Trend) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.SubjectId, b.SubjectId))
	})
	for _, v := range s.Class.Learners {
		metrics = append(metrics, v.Metrics)
		for subjectID, scores := range s.recent[v.RosterId] {
			if len(scores) == 3 && scores[0] < scores[1] && scores[1] < scores[2] {
				v.Declines = append(v.Declines, &adminv1.ScoreDecline{SubjectId: subjectID, Scores: []int32{scores[2], scores[1], scores[0]}})
			}
		}
		slices.SortFunc(v.Declines, func(a, b *adminv1.ScoreDecline) int { return cmp.Compare(a.SubjectId, b.SubjectId) })
	}
	if len(s.workload) > 0 {
		s.finishWorkload()
	}
	for _, v := range metrics {
		if v.SampleCount > 0 {
			v.RateBp = new(int32(int64(v.CorrectCount) * 10000 / int64(v.SampleCount)))
		}
		if v.CorrectionAssignedCount > 0 {
			v.CorrectionRateBp = new(int32(int64(v.CorrectionCompletedCount) * 10000 / int64(v.CorrectionAssignedCount)))
		}
		if v.SimilarCount > 0 {
			v.SimilarRateBp = new(int32(int64(v.SimilarCorrectCount) * 10000 / int64(v.SimilarCount)))
		}
	}
	for _, v := range s.Class.Tasks {
		if v.AverageScore != nil && v.GradedCount > 0 {
			*v.AverageScore /= v.GradedCount
		}
	}
	m := s.Class.Metrics
	if m.SampleCount == 0 {
		s.Class.Narrative = i18n.Text(ctx, "manager.report.no_attempts", nil)
	} else {
		s.Class.Narrative = i18n.Text(ctx, "manager.report.first_attempts", map[string]any{"Total": m.SampleCount, "Correct": m.CorrectCount})
		if len(s.Class.Points) > 0 && s.Class.Points[0].GetRateBp() < 10000 {
			s.Class.Narrative += i18n.Text(ctx, "manager.report.review_first", map[string]any{"Point": s.Class.Points[0].Name})
		}
	}
	return nil
}

// finishWorkload 使用在本次报告名单中的学生和自然日计算日均估时。
func (s *Summary) finishWorkload() {
	since := s.end.AddDate(0, 0, -7)
	if since.Before(s.start) {
		since = s.start
	}
	days := 0
	for day := since; day.Before(s.end); day = day.AddDate(0, 0, 1) {
		days++
	}
	denominator := int64(len(s.Class.Learners)) * int64(days)
	result := &adminv1.Workload{StartDate: since.Format(time.DateOnly), EndDate: s.end.AddDate(0, 0, -1).Format(time.DateOnly)}
	var minutes int64
	for _, row := range s.workload {
		if row.stats.EstimatedCount > 0 {
			row.stats.DailyMinutes = new(float64(row.minutes) / float64(denominator))
			minutes += row.minutes
		}
		result.Subjects = append(result.Subjects, row.stats)
	}
	slices.SortFunc(result.Subjects, func(a, b *adminv1.SubjectWorkload) int { return cmp.Compare(a.SubjectId, b.SubjectId) })
	s.Class.Workload = result
	s.Class.EstimatedMinutes = int32(minutes / denominator)
}
