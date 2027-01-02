package admin

import (
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assistant"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/report"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/i18n"
)

// ReportClassSummaryCase 负责班级学情业务。
type ReportClassSummaryCase struct {
	*biz.BaseCase
	store   *data.Data
	suggest func(context.Context, string, any, *weeklyAdvice) error
}

// weeklyAdvice 只允许模型补充教学建议，统计事实由本班任务生成。
type weeklyAdvice struct {
	// Advice 班主任可核对的跟进建议。
	Advice string `json:"advice"`
}

// NewReportClassSummaryCase 创建班级学情业务实例。
func NewReportClassSummaryCase(base *biz.BaseCase, store *data.Data) *ReportClassSummaryCase {
	return &ReportClassSummaryCase{BaseCase: base, store: store, suggest: assistant.Generate[weeklyAdvice]}
}

// GetTeachingDesk 统计实际任教学科的待办与审批。
func (c *ReportClassSummaryCase) GetTeachingDesk(ctx context.Context, req *adminv1.GetTeachingDeskRequest) (*adminv1.GetTeachingDeskResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	q := s.Q
	m, b, g := q.ClassroomMember, q.ClassroomInfo, q.ClassroomTeacherSubject
	var rows []struct {
		ID, ClassroomID, OwnerID, HeadTeacherID int64
		Name                                    string
		SubjectID                               *int64
	}
	// 保留暂未分配学科的班级负责人，同时一次读取所有有效任教学科。
	err = m.WithContext(ctx).Select(m.ID, m.ClassroomID, b.Name, b.OwnerID, b.HeadTeacherID, g.SubjectID).
		Join(b, b.TenantID.Eq(s.TenantID), b.ID.EqCol(m.ClassroomID), b.Status.Eq(1), b.DeletedAt.EqCol(m.DeletedAt)).
		LeftJoin(g, g.TenantID.Eq(s.TenantID), g.MemberID.EqCol(m.ID), g.ActiveSlot.Eq(1), g.RevokedAt.IsNull(), g.DeletedAt.EqCol(m.DeletedAt)).
		Where(m.TenantID.Eq(s.TenantID), m.TeacherID.Eq(s.UserID), m.ActiveSlot.Eq(1), m.Status.Eq(1), m.LeftAt.IsNull()).
		Order(m.ID, g.SubjectID).Scan(&rows)
	if err != nil {
		return nil, err
	}
	out := &adminv1.GetTeachingDeskResponse{}
	var cls *adminv1.DeskClass
	for _, row := range rows {
		if cls == nil || cls.Id != row.ClassroomID {
			cls = &adminv1.DeskClass{Id: row.ClassroomID, Name: row.Name, IsOwner: row.OwnerID == s.UserID, IsHeadTeacher: row.HeadTeacherID == row.ID}
			out.Classes = append(out.Classes, cls)
		}
		if row.SubjectID != nil {
			cls.SubjectIds = append(cls.SubjectIds, *row.SubjectID)
		}
	}
	now := time.Now().UTC()
	for _, cls := range out.Classes {
		if req.ClassroomId != nil && req.GetClassroomId() != cls.Id {
			continue
		}
		if req.SubjectId != nil && !slices.Contains(cls.SubjectIds, *req.SubjectId) {
			continue
		}
		if cls.IsOwner || cls.IsHeadTeacher {
			a := q.ClassroomApplication
			scope := a.WithContext(ctx).Where(a.TenantID.Eq(s.TenantID), a.ClassroomID.Eq(cls.Id), a.Status.Eq(1), a.ExpiresAt.Gt(now))
			if !cls.IsOwner {
				scope = scope.Where(a.Purpose.Eq(1))
			}
			var count int64
			count, err = scope.Count()
			if err != nil {
				return nil, err
			}
			out.PendingCount += int32(count)
		}
		if len(cls.SubjectIds) == 0 {
			continue
		}
		var result *adminv1.GetClassReportResponse
		result, err = collectClassReport(ctx, s, &adminv1.GetClassReportRequest{Id: cls.Id, SubjectId: req.SubjectId, EndDate: now.AddDate(1, 0, 0).Format(time.DateOnly), StartDate: now.AddDate(0, 0, -42).Format(time.DateOnly)}, 0, out)
		if err != nil {
			return nil, err
		}
		out.Tasks = append(out.Tasks, result.Tasks...)
		out.HighFrequency = append(out.HighFrequency, result.HighFrequency...)
	}
	return out, nil
}

// GetClassReport 按当前任教范围统计，只有班主任主动请求全科周报才调用教学模型。
func (c *ReportClassSummaryCase) GetClassReport(ctx context.Context, req *adminv1.GetClassReportRequest) (*adminv1.GetClassReportResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	if !req.GetAiWeekly() {
		return collectClassReport(ctx, s, req, 0, nil)
	}
	if req.SubjectId != nil || req.TargetKind != nil || req.TargetId != nil {
		return nil, assessment.Denied()
	}
	// 周报始终使用班级统一的七个自然日，和页面的自定义日期筛选互不影响。
	now := time.Now().UTC()
	week := &adminv1.GetClassReportRequest{Id: req.Id, AiWeekly: new(true), StartDate: now.AddDate(0, 0, -6).Format(time.DateOnly), EndDate: now.Format(time.DateOnly)}
	var result *adminv1.GetClassReportResponse
	result, err = collectClassReport(ctx, s, week, 0, nil)
	if err != nil {
		return nil, err
	}
	result.Narrative = c.weeklyNarrative(ctx, week, result)
	// 生成期间可能发生班主任移交或退班，返回全科数据前复核一次。
	b, m := s.Q.ClassroomInfo, s.Q.ClassroomMember
	_, err = b.WithContext(ctx).Select(b.ID).
		Join(m, m.ID.EqCol(b.HeadTeacherID), m.TenantID.Eq(s.TenantID), m.ClassroomID.EqCol(b.ID), m.DeletedAt.EqCol(b.DeletedAt), m.TeacherID.Eq(s.UserID), m.ActiveSlot.Eq(1), m.Status.Eq(1), m.LeftAt.IsNull()).
		Where(b.ID.Eq(req.Id), b.TenantID.Eq(s.TenantID), b.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	return result, nil
}

// weeklyNarrative 按请求语言呈现周报，只向模型提供汇总数字，保留无模型时的统计事实。
func (c *ReportClassSummaryCase) weeklyNarrative(ctx context.Context, week *adminv1.GetClassReportRequest, result *adminv1.GetClassReportResponse) string {
	dates := i18n.Text(ctx, "manager.report.week_dates", map[string]any{"Start": week.StartDate, "End": week.EndDate})
	if len(result.Tasks) == 0 {
		return dates + "\n" + i18n.Text(ctx, "manager.report.week_empty", nil)
	}
	homeworkByDay := map[string]int{}
	var homework, exams, assigned, submitted, graded, missing int
	for _, task := range result.Tasks {
		if task.TargetKind == 1 {
			homework++
			day, _, _ := strings.Cut(task.DueAt, "T")
			homeworkByDay[day]++
		} else {
			exams++
		}
		assigned += int(task.AssignedCount)
		submitted += int(task.SubmittedCount)
		graded += int(task.GradedCount)
	}
	for _, learner := range result.Learners {
		if learner.MissingCount > 0 {
			missing++
		}
	}
	facts := dates + "\n" + i18n.Text(ctx, "manager.report.week_tasks", map[string]any{
		"Homework": homework, "Exams": exams, "Assigned": assigned, "Submitted": submitted, "Graded": graded,
	})
	if result.EstimatedMinutes > 0 {
		facts += i18n.Text(ctx, "manager.report.week_minutes", map[string]any{"Minutes": result.EstimatedMinutes})
	}
	facts += "\n" + result.Narrative
	// 仅用本次报告内的顺序区分学科，避免外发业务主键、班级名称、题干或学生记录。
	subjects := map[int64]int{}
	trends := make([]map[string]any, 0, len(result.Trends))
	for _, trend := range result.Trends {
		if _, ok := subjects[trend.SubjectId]; !ok {
			subjects[trend.SubjectId] = len(subjects) + 1
		}
		trends = append(trends, map[string]any{
			"学科序号": subjects[trend.SubjectId], "提交日期": trend.Date,
			"首次作答样本": trend.Metrics.SampleCount, "首次正确": trend.Metrics.CorrectCount, "测验百分制均分乘以一百": trend.Metrics.TotalScore,
		})
	}
	input := map[string]any{
		"开始日期": week.StartDate, "结束日期": week.EndDate, "各截止日作业份数": homeworkByDay, "测验场数": exams,
		"应交人次": assigned, "已交人次": submitted, "已评人次": graded, "有未交或缺考记录人数": missing,
		"订正题次": result.Metrics.CorrectionCount, "各科统计": trends,
	}
	if result.EstimatedMinutes > 0 {
		input["按已填用时估算的日均作业分钟"] = result.EstimatedMinutes
	}
	// 预留返回统计和复核授权的时间，模型超时也能展示原报告。
	until := time.Now().Add(20 * time.Second)
	if deadline, ok := ctx.Deadline(); ok && deadline.Add(-time.Second).Before(until) {
		until = deadline.Add(-time.Second)
	}
	modelCtx, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	var advice weeklyAdvice
	instruction := "仅根据本班匿名汇总给班主任一至两条可执行的作业安排或教学跟进建议，限一百五十字。不要复述或估算数字，不猜测学科名、题目、个人表现或原因。缺少成绩时只建议核对收取和批改情况。"
	err := c.suggest(modelCtx, instruction+i18n.Text(ctx, "manager.report.week_prompt", nil), input, &advice)
	if err != nil || strings.TrimSpace(advice.Advice) == "" || utf8.RuneCountInString(advice.Advice) > 300 {
		return facts + "\n" + i18n.Text(ctx, "manager.report.week_unavailable", nil)
	}
	return facts + "\n" + i18n.Text(ctx, "manager.report.week_advice", map[string]any{"Advice": advice.Advice})
}

// ExportClassReport 每次导出都重验实时范围，表头和文件名跟随请求语言。
func (c *ReportClassSummaryCase) ExportClassReport(ctx context.Context, req *adminv1.ExportClassReportRequest) (*adminv1.ExportClassReportResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var result *adminv1.GetClassReportResponse
	result, err = collectClassReport(ctx, s, &adminv1.GetClassReportRequest{Id: req.Id, SubjectId: req.SubjectId, StartDate: req.StartDate, EndDate: req.EndDate, TargetKind: req.TargetKind, TargetId: req.TargetId}, 0, nil)
	if err != nil {
		return nil, err
	}
	var buf strings.Builder
	buf.WriteString("\ufeff")
	writer := csv.NewWriter(&buf)
	err = writer.Write(strings.Split(i18n.Text(ctx, "manager.report.csv_header", nil), ","))
	if err != nil {
		return nil, err
	}
	for _, row := range result.Learners {
		m := row.Metrics
		err = writer.Write([]string{
			csvText(row.RosterNo), csvText(row.DisplayName), fmt.Sprint(m.SampleCount), fmt.Sprint(m.CorrectCount),
			fmt.Sprint(row.MissingCount), fmt.Sprint(m.CorrectionCount), fmt.Sprint(m.CorrectionAssignedCount),
			fmt.Sprint(m.CorrectionCompletedCount), fmt.Sprint(m.SimilarCount), fmt.Sprint(m.SimilarCorrectCount),
		})
		if err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err = writer.Error(); err != nil {
		return nil, err
	}
	return &adminv1.ExportClassReportResponse{FileName: i18n.Text(ctx, "manager.report.csv_name", map[string]any{"ID": req.Id}), Content: buf.String(), Count: int32(len(result.Learners))}, nil
}

// collectClassReport 先限定班级与学科，再按实际发布资格统计，班主任只读权限不加入工作台待办。
func collectClassReport(ctx context.Context, s *assessment.Scope, req *adminv1.GetClassReportRequest, rosterID int64, desk *adminv1.GetTeachingDeskResponse) (*adminv1.GetClassReportResponse, error) {
	q, t := s.Q, s.TenantID
	member, err := relations.Teacher(ctx, q, t, s.UserID, req.Id, 0)
	if err != nil {
		return nil, err
	}
	b, g, r := q.ClassroomInfo, q.ClassroomTeacherSubject, q.ClassroomStudent
	var cls *models.ClassroomInfo
	cls, err = b.WithContext(ctx).Where(b.TenantID.Eq(t), b.ID.Eq(req.Id), b.Status.Eq(1)).First()
	if err != nil {
		return nil, err
	}
	var subjects []int64
	err = g.WithContext(ctx).Where(g.TenantID.Eq(t), g.MemberID.Eq(member.ID), g.ActiveSlot.Eq(1), g.RevokedAt.IsNull()).Pluck(g.SubjectID, &subjects)
	if err != nil {
		return nil, err
	}
	all := desk == nil && cls.HeadTeacherID == member.ID
	if req.GetAiWeekly() && (!all || rosterID != 0) {
		return nil, assessment.Denied()
	}
	if !all && (len(subjects) == 0 || req.SubjectId != nil && !slices.Contains(subjects, *req.SubjectId)) {
		return nil, assessment.Denied()
	}
	if req.SubjectId != nil {
		subjects = []int64{*req.SubjectId}
		all = false
	}
	var summary *report.Summary
	summary, err = report.New(req.StartDate, req.EndDate, time.UTC)
	if err != nil {
		return nil, err
	}
	since, until := summary.Bounds()
	result := summary.Class
	students := r.WithContext(ctx).Where(r.TenantID.Eq(t), r.ClassroomID.Eq(req.Id))
	if rosterID != 0 {
		students = students.Where(r.ID.Eq(rosterID))
	}
	var rows []*models.ClassroomStudent
	rows, err = students.Order(r.RosterNo, r.ID).Find()
	if err != nil {
		return nil, err
	}
	learners := map[int64]*adminv1.LearnerSummary{}
	for _, v := range rows {
		learner := &adminv1.LearnerSummary{RosterId: v.ID, RosterNo: v.RosterNo, DisplayName: v.DisplayName, Metrics: &adminv1.Metrics{}}
		result.Learners = append(result.Learners, learner)
		learners[v.ID] = learner
	}
	if req.TargetKind == nil || req.GetTargetKind() == 1 {
		h, x := q.HomeworkTask, q.HomeworkRecipient
		tasks := h.WithContext(ctx).Where(h.TenantID.Eq(t), h.ClassroomID.Eq(req.Id), h.Status.Neq(1), h.DueAt.Gte(since), h.DueAt.Lt(until))
		if !all {
			tasks = tasks.Where(h.SubjectID.In(subjects...))
		}
		if req.TargetId != nil {
			tasks = tasks.Where(h.ID.Eq(*req.TargetId))
		}
		var homework []*models.HomeworkTask
		homework, err = tasks.Order(h.DueAt.Desc(), h.ID.Desc()).Find()
		if err != nil {
			return nil, err
		}
		for _, task := range homework {
			var recipients []*models.HomeworkRecipient
			recipients, err = x.WithContext(ctx).Where(x.TenantID.Eq(t), x.HomeworkID.Eq(task.ID), x.Status.Neq(7)).Find()
			if err != nil {
				return nil, err
			}
			v := &adminv1.TaskSummary{TargetKind: 1, TargetId: task.ID, Title: task.Title, SubjectId: task.SubjectID, DueAt: relations.Stamp(task.DueAt)}
			for _, row := range recipients {
				l := learners[row.RosterID]
				if l == nil {
					continue
				}
				v.AssignedCount++
				if row.FirstSubmittedAt != nil {
					v.SubmittedCount++
				} else {
					l.MissingCount++
				}
				if desk != nil && (task.Status == 2 || task.Status == 3 && (row.Status == 1 || row.Status == 2)) {
					switch row.Status {
					case 1:
						desk.GradingCount++
					case 2:
						desk.CheckCount++
					case 3, 4:
						desk.MissingCount++
						if task.DueAt.Before(time.Now()) {
							desk.OverdueCount++
						}
					case 5:
						desk.CorrectionCount++
					}
				}
				err = summary.Add(ctx, s, 2, row.ID, task.SubjectID, v, l, nil)
				if err != nil {
					return nil, err
				}
			}
			if v.AssignedCount > 0 {
				result.Tasks = append(result.Tasks, v)
				if desk == nil {
					summary.AddWorkload(task, v.AssignedCount)
				}
			}
		}
	}
	if req.TargetKind == nil || req.GetTargetKind() == 2 {
		e, p, x := q.ExamSession, q.ExamPaper, q.ExamCandidate
		scope := e.WithContext(ctx).Select(e.ID, e.Title, e.EndsAt, p.SubjectID).
			Join(p, p.ID.EqCol(e.PaperID), p.TenantID.Eq(t), p.DeletedAt.EqCol(e.DeletedAt)).
			Where(e.TenantID.Eq(t), e.ClassroomID.Eq(req.Id), e.Status.Neq(1), e.StartsAt.Gte(since), e.StartsAt.Lt(until))
		if !all {
			scope = scope.Where(p.SubjectID.In(subjects...))
		}
		if req.TargetId != nil {
			scope = scope.Where(e.ID.Eq(*req.TargetId))
		}
		var sessions []struct {
			ID, SubjectID int64
			Title         string
			EndsAt        time.Time
		}
		err = scope.Order(e.StartsAt.Desc(), e.ID.Desc()).Scan(&sessions)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		distribution := make([]int32, 4)
		for _, exam := range sessions {
			var candidates []*models.ExamCandidate
			candidates, err = x.WithContext(ctx).Where(x.TenantID.Eq(t), x.SessionID.Eq(exam.ID), x.Status.Neq(6)).Find()
			if err != nil {
				return nil, err
			}
			session := &models.ExamSession{EndsAt: exam.EndsAt}
			v := &adminv1.TaskSummary{TargetKind: 2, TargetId: exam.ID, Title: exam.Title, SubjectId: exam.SubjectID, DueAt: relations.Stamp(exam.EndsAt)}
			for _, row := range candidates {
				l := learners[row.RosterID]
				if l == nil {
					continue
				}
				v.AssignedCount++
				switch assessment.CandidateStatus(now, session, row) {
				case 3, 4:
					v.SubmittedCount++
					err = summary.Add(ctx, s, 3, row.ID, exam.SubjectID, v, l, distribution)
					if err != nil {
						return nil, err
					}
				case 5:
					l.MissingCount++
				}
				if desk != nil && row.Status == 3 {
					desk.GradingCount++
				}
			}
			if v.AssignedCount > 0 {
				result.Tasks = append(result.Tasks, v)
			}
		}
		for i, label := range []string{"<60", "60–74", "75–89", "90–100"} {
			result.Distribution = append(result.Distribution, &adminv1.ScoreBand{Name: label, Count: distribution[i]})
		}
	}
	err = summary.Finish(ctx, s)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// csvText 避免表格程序把姓名或编号识别成公式。
func csvText(value string) string {
	if v := strings.TrimSpace(value); v != "" && strings.ContainsAny(v[:1], "=+-@") {
		return "'" + value
	}
	return value
}
