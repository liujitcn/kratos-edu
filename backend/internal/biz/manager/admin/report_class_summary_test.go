//go:build cgo

package admin

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestTeachingDeskSubjects 聚合当前任教学科，保留暂无学科的负责人并排除已退班成员。
func TestTeachingDeskSubjects(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	now := time.Now().UTC()
	err := q.ClassroomInfo.WithContext(ctx).Create(
		&models.ClassroomInfo{ID: 2, TenantID: 1, Name: "无任教学科", OwnerID: 17, Status: 1},
		&models.ClassroomInfo{ID: 3, TenantID: 1, Name: "已退班", Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ClassroomMember.WithContext(ctx).Create(
		&models.ClassroomMember{ID: 2, TenantID: 1, ClassroomID: 2, TeacherID: 17, JoinedAt: now, Status: 1, ActiveSlot: 1},
		&models.ClassroomMember{ID: 3, TenantID: 1, ClassroomID: 3, TeacherID: 17, JoinedAt: now, Status: 1, ActiveSlot: 1, LeftAt: &now})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ClassroomTeacherSubject.WithContext(ctx).Create(
		&models.ClassroomTeacherSubject{TenantID: 1, MemberID: 1, SubjectID: 3, GrantedAt: now, ActiveSlot: 1},
		&models.ClassroomTeacherSubject{TenantID: 1, MemberID: 1, SubjectID: 2, GrantedAt: now, ActiveSlot: 1, RevokedAt: &now})
	if err != nil {
		t.Fatal(err)
	}
	var desk *adminv1.GetTeachingDeskResponse
	desk, err = NewReportClassSummaryCase(&biz.BaseCase{}, store).GetTeachingDesk(ctx, &adminv1.GetTeachingDeskRequest{})
	if err != nil || len(desk.Classes) != 2 || !slices.Equal(desk.Classes[0].SubjectIds, []int64{1, 3}) || !desk.Classes[1].IsOwner || len(desk.Classes[1].SubjectIds) != 0 {
		t.Fatalf("任教班级或学科范围错误 %v %v", desk, err)
	}
}

// TestClassWeeklyScope 仅允许在任班主任主动请求全科周报，无任务和普通报表均不得发送数据。
func TestClassWeeklyScope(t *testing.T) {
	ctx, store := teachingStore(t)
	c := NewReportClassSummaryCase(&biz.BaseCase{}, store)
	c.suggest = func(context.Context, string, any, *weeklyAdvice) error {
		t.Fatal("不应在普通报表或越权请求中调用模型")
		return nil
	}
	q := store.Query(ctx)
	b := q.ClassroomInfo
	_, err := b.WithContext(ctx).Where(b.ID.Eq(1)).UpdateSimple(b.OwnerID.Value(17))
	if err != nil {
		t.Fatal(err)
	}
	req := &adminv1.GetClassReportRequest{Id: 1, AiWeekly: new(true)}
	_, err = c.GetClassReport(ctx, req)
	if !kerrors.IsForbidden(err) {
		t.Fatalf("创建人和任课老师不得生成班主任周报 %v", err)
	}
	_, err = b.WithContext(ctx).Where(b.ID.Eq(1)).UpdateSimple(b.HeadTeacherID.Value(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []*adminv1.GetClassReportRequest{
		{Id: 1, AiWeekly: new(true), SubjectId: new(int64(1))},
		{Id: 1, AiWeekly: new(true), TargetKind: new(commonv1.ReportTargetKind_REPORT_TARGET_KIND_HOMEWORK)},
		{Id: 1, AiWeekly: new(true), TargetId: new(int64(1))},
	} {
		_, err = c.GetClassReport(ctx, input)
		if !kerrors.IsForbidden(err) {
			t.Fatalf("学科或任务筛选不应触发周报 %v %v", input, err)
		}
	}
	var empty *adminv1.GetClassReportResponse
	empty, err = c.GetClassReport(ctx, req)
	if err != nil || !strings.Contains(empty.Narrative, "暂无作业或测验") {
		t.Fatalf("空班级应保留无数据说明 %v %v", empty, err)
	}
	now := time.Now().UTC()
	err = q.HomeworkTask.WithContext(ctx).Create(&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: now, Status: 2})
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkRecipient.WithContext(ctx).Create(&models.HomeworkRecipient{TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 3, CorrectionSeqs: "[]"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetClassReport(ctx, &adminv1.GetClassReportRequest{Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ExportClassReport(ctx, &adminv1.ExportClassReportRequest{Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetClassReport(catalogContext(t, 2), req)
	if !kerrors.IsForbidden(err) {
		t.Fatalf("不得跨租户生成周报 %v", err)
	}
}

// TestWeeklyNarrativeLocale 检查周报的无任务、无建议和成功生成三种状态。
func TestWeeklyNarrativeLocale(t *testing.T) {
	ctx := biz.WithLocale(t.Context(), "en-US")
	c := &ReportClassSummaryCase{}
	week := &adminv1.GetClassReportRequest{StartDate: "2026-12-01", EndDate: "2026-12-07"}
	result := &adminv1.GetClassReportResponse{Metrics: &adminv1.Metrics{}}
	if text := c.weeklyNarrative(ctx, week, result); !strings.Contains(text, "no assignments or tests") {
		t.Fatalf("空周报未使用请求语言 %q", text)
	}
	result.Tasks = []*adminv1.TaskSummary{{TargetKind: 1, AssignedCount: 3, SubmittedCount: 2}}
	result.EstimatedMinutes = 15
	c.suggest = func(_ context.Context, prompt string, _ any, out *weeklyAdvice) error {
		if !strings.Contains(prompt, "English") {
			t.Fatalf("生成指令缺少语言要求 %q", prompt)
		}
		return nil
	}
	text := c.weeklyNarrative(ctx, week, result)
	for _, part := range []string{"2026-12-01 – 2026-12-07", "expected: 3, received: 2", "15 minutes", "AI suggestions are unavailable"} {
		if !strings.Contains(text, part) {
			t.Fatalf("周报缺少 %q，实际 %q", part, text)
		}
	}
	c.suggest = func(_ context.Context, _ string, _ any, out *weeklyAdvice) error {
		out.Advice = "提出状況を確認してください。"
		return nil
	}
	text = c.weeklyNarrative(biz.WithLocale(ctx, "ja-JP"), week, result)
	if !strings.Contains(text, "AIの提案（参考情報）　提出状況を確認してください。") {
		t.Fatalf("周报建议异常 %q", text)
	}
}

// TestClassReportCharts 核对分科估时、分段成绩与连续退步只使用授权班级及实际终评。
func TestClassReportCharts(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	c := NewReportClassSummaryCase(&biz.BaseCase{}, store)
	start := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	err := q.ExamPaper.WithContext(ctx).Create(&models.ExamPaper{ID: 1, TenantID: 1, SubjectID: 2, TotalScore: 20000})
	if err != nil {
		t.Fatal(err)
	}
	for i, raw := range []int32{18000, 14000, 0, 20000} {
		id := int64(i + 1)
		at := start.AddDate(0, 0, i)
		status := int32(4)
		if i == 3 {
			status = 5
		}
		err = q.ExamSession.WithContext(ctx).Create(&models.ExamSession{ID: id, TenantID: 1, ClassroomID: 1, PaperID: 1, Status: 4, StartsAt: at, EndsAt: at.Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		err = q.ExamCandidate.WithContext(ctx).Create(&models.ExamCandidate{ID: id, TenantID: 1, RosterID: 1, SessionID: id, Status: status})
		if err != nil {
			t.Fatal(err)
		}
		err = q.AnswerAttempt.WithContext(ctx).Create(&models.AnswerAttempt{ID: id, TenantID: 1, SourceKind: 3, SourceID: id, RoundNo: 1, Purpose: 1, Status: 3, StartedAt: at, SubmittedAt: &at, TotalScore: raw, GradingVersion: 1})
		if err != nil {
			t.Fatal(err)
		}
		err = q.AnswerGrading.WithContext(ctx).Create(&models.AnswerGrading{TenantID: 1, AttemptID: id, VersionNo: 1, Method: 2, ItemResults: "[]", GradedAt: at})
		if err != nil {
			t.Fatal(err)
		}
	}
	early := start.Add(-time.Hour)
	err = q.ExamCandidate.WithContext(ctx).Create(&models.ExamCandidate{ID: 5, TenantID: 1, RosterID: 2, SessionID: 1, Status: 4})
	if err != nil {
		t.Fatal(err)
	}
	err = q.AnswerAttempt.WithContext(ctx).Create(&models.AnswerAttempt{ID: 5, TenantID: 1, SourceKind: 3, SourceID: 5, RoundNo: 1, Purpose: 1, Status: 3, StartedAt: early, SubmittedAt: &early, TotalScore: 20000, GradingVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.AnswerGrading.WithContext(ctx).Create(&models.AnswerGrading{TenantID: 1, AttemptID: 5, VersionNo: 1, Method: 2, ItemResults: "[]", GradedAt: early})
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkTask.WithContext(ctx).Create(
		&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: start.AddDate(0, 0, 1), Status: 2, EstimatedMinutes: 14},
		&models.HomeworkTask{ID: 2, TenantID: 1, ClassroomID: 1, SubjectID: 2, DueAt: start.AddDate(0, 0, 7), Status: 2},
		&models.HomeworkTask{ID: 3, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: start, Status: 2, EstimatedMinutes: 20},
	)
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(1); i <= 3; i++ {
		err = q.HomeworkRecipient.WithContext(ctx).Create(&models.HomeworkRecipient{TenantID: 1, HomeworkID: i, RosterID: 1, Status: 3, CorrectionSeqs: "[]"})
		if err != nil {
			t.Fatal(err)
		}
	}
	req := &adminv1.GetClassReportRequest{Id: 1, StartDate: "2026-12-01", EndDate: "2026-12-08"}
	var ordinary *adminv1.GetClassReportResponse
	ordinary, err = c.GetClassReport(ctx, req)
	if err != nil || len(ordinary.GetWorkload().GetSubjects()) != 1 || len(ordinary.GetLearners()[0].GetDeclines()) != 0 {
		t.Fatalf("任课教师不应读到其他学科的负担和连续退步 %v %v", ordinary, err)
	}
	b := q.ClassroomInfo
	_, err = b.WithContext(ctx).Where(b.ID.Eq(1)).UpdateSimple(b.HeadTeacherID.Value(1))
	if err != nil {
		t.Fatal(err)
	}
	var full *adminv1.GetClassReportResponse
	full, err = c.GetClassReport(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	load := full.GetWorkload()
	bySubject := load.GetSubjects()
	if load.GetStartDate() != "2026-12-02" || load.GetEndDate() != req.EndDate ||
		len(bySubject) != 2 || bySubject[0].GetDailyMinutes() != 1 || bySubject[0].TaskCount != 1 ||
		bySubject[1].TaskCount != 1 || bySubject[1].DailyMinutes != nil {
		t.Fatalf("估时应排除超出末尾七日的作业并区分未估时 %v", load)
	}
	focus := full.Learners[0].Declines
	if len(focus) != 1 || focus[0].SubjectId != 2 || !slices.Equal(focus[0].Scores, []int32{9000, 7000, 0}) ||
		len(full.Learners[1].Declines) != 0 {
		t.Fatalf("有效零分应保留在最近三次成绩中，没有成绩的学生不预警 %v", full.Learners)
	}
	var bands []int32
	for _, band := range full.Distribution {
		bands = append(bands, band.Count)
	}
	if !slices.Equal(bands, []int32{1, 1, 0, 2}) {
		t.Fatalf("成绩占比仅包含有效终评，缺考不计入 %v", bands)
	}
	if len(full.Trends) != 1 || full.Trends[0].Date != "2026-11-30" || full.Trends[0].Metrics.GetTotalScore() != 5333 {
		t.Fatalf("首个不满一周的成绩趋势不得混入起始日之前的交卷 %v", full.Trends)
	}
	individual := NewReportMasteryCase(&biz.BaseCase{}, store)
	var learner *adminv1.GetLearnerReportResponse
	learner, err = individual.GetLearnerReport(ctx, &adminv1.GetLearnerReportRequest{Id: 1, StartDate: req.StartDate, EndDate: req.EndDate})
	if err != nil || len(learner.GetWorkload().GetSubjects()) != 2 || learner.Workload.Subjects[0].GetDailyMinutes() != 2 {
		t.Fatalf("单生下钻使用一名学生作为估时分母 %v %v", learner, err)
	}
}

// TestClassWeeklyAdvice 核对七日边界、模型输入脱敏、服务不可用时的规则提示与生成期间的撤权。
func TestClassWeeklyAdvice(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	b := q.ClassroomInfo
	_, err := b.WithContext(ctx).Where(b.ID.Eq(1)).UpdateSimple(b.HeadTeacherID.Value(1), b.Name.Value("保密班级"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	first := now.Truncate(24*time.Hour).AddDate(0, 0, -6)
	err = q.HomeworkTask.WithContext(ctx).Create(
		&models.HomeworkTask{ID: 888111, TenantID: 1, ClassroomID: 1, SubjectID: 777222, DueAt: first, Title: "保密标题", EstimatedMinutes: 14, Status: 2},
		&models.HomeworkTask{ID: 888112, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: first.Add(-time.Second), Title: "上周任务", Status: 2},
		&models.HomeworkTask{ID: 888113, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: first.AddDate(0, 0, 7), Title: "明天任务", Status: 2},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkRecipient.WithContext(ctx).Create(
		&models.HomeworkRecipient{ID: 1, TenantID: 1, HomeworkID: 888111, RosterID: 1, FirstSubmittedAt: &first, Status: 6, CorrectionSeqs: "[]"},
		&models.HomeworkRecipient{ID: 2, TenantID: 1, HomeworkID: 888111, RosterID: 2, Status: 3, CorrectionSeqs: "[]"},
		&models.HomeworkRecipient{ID: 3, TenantID: 1, HomeworkID: 888112, RosterID: 2, Status: 3, CorrectionSeqs: "[]"},
		&models.HomeworkRecipient{ID: 4, TenantID: 1, HomeworkID: 888113, RosterID: 2, Status: 3, CorrectionSeqs: "[]"},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkItem.WithContext(ctx).Create(&models.HomeworkItem{ID: 1, TenantID: 1, HomeworkID: 888111, Seq: 1, Snapshot: `{"point_ids":[1],"stem":"保密题干","answer_key":["保密答案"]}`})
	if err != nil {
		t.Fatal(err)
	}
	err = q.AnswerAttempt.WithContext(ctx).Create(&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 2, SourceID: 1, RoundNo: 1, Purpose: 1, Status: 3, StartedAt: first, SubmittedAt: &first, GradingVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.AnswerGrading.WithContext(ctx).Create(&models.AnswerGrading{TenantID: 1, AttemptID: 1, VersionNo: 1, Method: 2, ItemResults: "[]", GradedAt: first})
	if err != nil {
		t.Fatal(err)
	}
	err = q.AnswerItem.WithContext(ctx).Create(&models.AnswerItem{TenantID: 1, AttemptID: 1, Seq: 1, Verdict: 2, Response: `["保密作答"]`})
	if err != nil {
		t.Fatal(err)
	}
	c := NewReportClassSummaryCase(&biz.BaseCase{}, store)
	req := &adminv1.GetClassReportRequest{Id: 1, StartDate: "2000-01-01", EndDate: "2000-02-01", AiWeekly: new(true)}
	t.Setenv("EDU_AI_MODEL", "")
	var result *adminv1.GetClassReportResponse
	result, err = c.GetClassReport(ctx, req)
	if err != nil || len(result.Tasks) != 1 || result.Tasks[0].TargetId != 888111 || result.Metrics.SampleCount != 1 || result.EstimatedMinutes != 2 || !strings.Contains(result.Narrative, first.Format(time.DateOnly)+" 至 "+now.Format(time.DateOnly)) || !strings.Contains(result.Narrative, "暂未生成 AI 建议") {
		t.Fatalf("模型不可用时应保留七日真实统计 %v %v", result, err)
	}
	if len(result.Trends) != 1 || result.Trends[0].Date != first.Format(time.DateOnly) {
		t.Fatalf("七日趋势应保留提交日期 %v", result.Trends)
	}
	calls := 0
	c.suggest = func(_ context.Context, _ string, input any, out *weeklyAdvice) error {
		calls++
		var raw []byte
		raw, err = json.Marshal(input)
		if err != nil {
			return err
		}
		payload := string(raw)
		for _, value := range []string{"保密", "小安", "小宁", "777222", "888111", "roster", "student", "learner", "task_id", "classroom"} {
			if strings.Contains(payload, value) {
				t.Fatalf("模型输入包含不应外发的字段 %s", value)
			}
		}
		for _, value := range []string{`"首次作答样本":1`, `"有未交或缺考记录人数":1`, `"已交人次":1`, `"应交人次":2`} {
			if !strings.Contains(payload, value) {
				t.Fatalf("模型未收到真实统计 %s", value)
			}
		}
		out.Advice = "请先核实未交情况。"
		return nil
	}
	result, err = c.GetClassReport(ctx, req)
	if err != nil || calls != 1 || len(result.Learners) != 2 || !strings.Contains(result.Narrative, "AI 建议（仅供参考）") || !strings.Contains(result.Narrative, "请先核实未交情况。") || !strings.Contains(result.Narrative, "已交 1 人次") {
		t.Fatalf("建议和确定统计应同时展示 %v %v", result, err)
	}
	c.suggest = func(ctx context.Context, _ string, _ any, _ *weeklyAdvice) error {
		_, err = b.WithContext(ctx).Where(b.ID.Eq(1)).UpdateSimple(b.HeadTeacherID.Value(0))
		return err
	}
	result, err = c.GetClassReport(ctx, req)
	if !kerrors.IsForbidden(err) || result != nil {
		t.Fatalf("生成期间班主任已移交，不应再返回全科周报 %v %v", result, err)
	}
}
