//go:build cgo

package app

import (
	"sync"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// TestPracticeReview 验证同日幂等、纸质练习、个人自评、错题及授权内的学情。
func TestPracticeReview(t *testing.T) {
	store := relationStore(t)
	ctx, other := relationContext(t, 1), relationContext(t, 2)
	base := &biz.BaseCase{}
	family := NewFamilyGroupCase(base, store)
	student := NewStudentProfileCase(base, store)
	session := NewPracticeSessionCase(base, store)
	practice := NewPracticePlanCase(base, store)
	duePlans := NewReviewPlanCase(base, store)
	review := NewReviewMistakeCase(base, store)
	reports := NewReportMasteryCase(base, store, practice, duePlans)
	weeklyReports := NewReportWeeklyCase(base, store)
	home, err := family.CreateFamily(ctx, &appv1.CreateFamilyRequest{Name: "练习家庭", Timezone: "Asia/Shanghai", RequestId: "home"})
	if err != nil {
		t.Fatal(err)
	}
	var kid *appv1.CreateChildResponse
	kid, err = student.CreateChild(ctx, &appv1.CreateChildRequest{FamilyId: home.Family.Id, DisplayName: "同学", GradeId: 1})
	if err != nil {
		t.Fatal(err)
	}
	id := kid.Child.Id
	q := store.Query(ctx)
	seedPracticeRule(t, q)
	var choices *appv1.ListPracticeChoicesResponse
	choices, err = NewQuestionItemCase(base, store).ListPracticeChoices(ctx, &appv1.ListPracticeChoicesRequest{GradeId: 1, SubjectId: 1})
	if err != nil || len(choices.Items) != 1 || choices.Items[0].GetRuleId() != 1 || choices.Items[0].Count != 100 {
		t.Fatalf("动态题量范围错误 %v %v", choices, err)
	}
	var loc *time.Location
	loc, err = time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().In(loc)
	req := &appv1.CreatePracticePlanRequest{StudentId: id, SubjectId: 1, PointIds: []int64{1}, RuleId: new(int64(1)), Source: 1, ItemCount: 1, Recurrence: 2, StartDate: day.Format(time.DateOnly), RequestId: "daily"}
	var plan *appv1.CreatePracticePlanResponse
	plan, err = practice.CreatePracticePlan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		var today *appv1.GetTodayResponse
		today, err = reports.GetToday(ctx, &appv1.GetTodayRequest{StudentId: id})
		if err != nil || len(today.Items) != 1 || today.Items[0].Task.GetPracticeSessionId() != plan.SessionId {
			t.Fatalf("当日重复或遗漏 %v %v", today, err)
		}
	}
	printReq := &appv1.PrintPracticeRequest{Id: plan.SessionId}
	var blank *appv1.PrintPracticeResponse
	blank, err = session.PrintPractice(ctx, printReq)
	if err != nil || len(blank.Items) != 1 || len(blank.Answers) != 0 {
		t.Fatalf("空白卷异常 %v %v", blank, err)
	}
	printReq.AnswerSheet = true
	_, err = session.PrintPractice(other, printReq)
	if err == nil {
		t.Fatal("其他家庭不能获取答案页")
	}
	var key *appv1.PrintPracticeResponse
	key, err = session.PrintPractice(ctx, printReq)
	if err != nil || len(key.Answers) != 1 || len(key.Items) != 0 {
		t.Fatalf("核对页异常 %v %v", key, err)
	}
	mark := &appv1.RecordPracticeResultRequest{Id: plan.SessionId, Revision: 1, SelfAssessed: true, TotalScore: new(int32(0)), RequestId: "record", Items: []*appv1.PracticeMark{{Seq: 1, Response: []string{"0"}, Verdict: 2, Score: new(int32(0))}}}
	for range 2 {
		var saved *appv1.RecordPracticeResultResponse
		saved, err = session.RecordPracticeResult(ctx, mark)
		if err != nil || saved.SelfCount != 1 || saved.FormalCount != 0 {
			t.Fatalf("登记结果异常 %v %v", saved, err)
		}
	}
	var mistakes *appv1.PageMistakesResponse
	mistakes, err = review.PageMistakes(ctx, &appv1.PageMistakesRequest{StudentId: id})
	if err != nil || mistakes.Total != 1 {
		t.Fatalf("错题未归集 %v %v", mistakes, err)
	}
	var due *appv1.ListDueReviewsResponse
	due, err = duePlans.ListDueReviews(ctx, &appv1.ListDueReviewsRequest{StudentId: id, Date: day.AddDate(0, 0, 1).Format(time.DateOnly)})
	if err != nil || len(due.Items) != 1 {
		t.Fatalf("次日复习异常 %v %v", due, err)
	}
	_, err = review.GetMistake(other, &appv1.GetMistakeRequest{Id: mistakes.Items[0].Id})
	if err == nil {
		t.Fatal("其他家长不能查看错题")
	}
	for range 2 {
		var weekly *appv1.GetWeeklyReportResponse
		weekly, err = weeklyReports.GetWeeklyReport(ctx, &appv1.GetWeeklyReportRequest{StudentId: id})
		if err != nil || weekly.Metrics.SelfCount != 1 || weekly.Metrics.SampleCount != 0 {
			t.Fatalf("自评混入正式成绩 %v %v", weekly, err)
		}
	}
	_, err = weeklyReports.GetWeeklyReport(other, &appv1.GetWeeklyReportRequest{StudentId: id})
	if err == nil {
		t.Fatal("其他家长不能复用周报")
	}
	// 另一个每日计划在次日缺题，已有练习和计划维护入口都应保留。
	req.StartDate, req.RequestId = day.AddDate(0, 0, -1).Format(time.DateOnly), "yesterday"
	var previous *appv1.CreatePracticePlanResponse
	previous, err = practice.CreatePracticePlan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	// 有一道固定题同时关联有效和停用的知识点，固定题与规则都应从候选集移除。
	point := q.SubjectKnowledgePoint
	err = point.WithContext(ctx).Create(&models.SubjectKnowledgePoint{ID: 2, TenantID: 1, SubjectID: 1, Code: "second", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionItem.WithContext(ctx).Create(&models.QuestionItem{ID: 1, TenantID: 1, BankID: 1, GradeID: 1, CurrentVersionID: 1, Status: 2})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionVersion.WithContext(ctx).Create(&models.QuestionVersion{ID: 1, TenantID: 1, QuestionID: 1, Kind: 4, Difficulty: 1, Status: 3, Material: "null", Options: "[]", AnswerKey: "[\"2\"]", Rubric: "null"})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionVersionPoint.WithContext(ctx).Create(
		&models.QuestionVersionPoint{TenantID: 1, QuestionVersionID: 1, PointID: 1},
		&models.QuestionVersionPoint{TenantID: 1, QuestionVersionID: 1, PointID: 2})
	if err != nil {
		t.Fatal(err)
	}
	choices, err = NewQuestionItemCase(base, store).ListPracticeChoices(ctx, &appv1.ListPracticeChoicesRequest{GradeId: 1, SubjectId: 1})
	if err != nil || len(choices.Items) != 2 || choices.Total != 1 {
		t.Fatalf("启用的固定题和规则均应可选 %v %v", choices, err)
	}
	_, err = point.WithContext(ctx).Where(point.ID.Eq(1)).UpdateSimple(point.Enabled.Value(false))
	if err != nil {
		t.Fatal(err)
	}
	choices, err = NewQuestionItemCase(base, store).ListPracticeChoices(ctx, &appv1.ListPracticeChoicesRequest{GradeId: 1, SubjectId: 1})
	if err != nil || len(choices.Items) != 0 {
		t.Fatalf("停用知识点后仍返回候选题 %v %v", choices, err)
	}
	var plans *appv1.PagePracticePlansResponse
	plans, err = practice.PagePracticePlans(ctx, &appv1.PagePracticePlansRequest{StudentId: id})
	if err != nil || len(plans.Items) != 2 || !plans.Items[0].InsufficientQuestions || plans.Items[1].InsufficientQuestions {
		t.Fatalf("缺题应只标记单个计划 %v %v", plans, err)
	}
	var today *appv1.GetTodayResponse
	today, err = reports.GetToday(ctx, &appv1.GetTodayRequest{StudentId: id})
	if err != nil || len(today.Items) != 1 || today.Items[0].Task.GetPracticeSessionId() != plan.SessionId {
		t.Fatalf("缺题阻断今日任务 %v %v", today, err)
	}
	_, err = point.WithContext(ctx).Where(point.ID.Eq(1)).UpdateSimple(point.Enabled.Value(true))
	if err != nil {
		t.Fatal(err)
	}
	r := q.QuestionRule
	_, err = r.WithContext(ctx).Where(r.ID.Eq(1)).UpdateSimple(r.Enabled.Value(false))
	if err != nil {
		t.Fatal(err)
	}
	today, err = reports.GetToday(ctx, &appv1.GetTodayRequest{StudentId: id})
	if err != nil || len(today.Items) != 1 || today.Items[0].Task.GetPracticeSessionId() != plan.SessionId {
		t.Fatalf("停用规则阻断今日任务 %v %v", today, err)
	}
	_, err = practice.UpdatePracticePlan(ctx, &appv1.UpdatePracticePlanRequest{Id: previous.Plan.Id, Revision: previous.Plan.Revision, Stop: true, ItemCount: 1, Recurrence: 2})
	if err != nil {
		t.Fatal(err)
	}
}

// TestGenerateDailyPractices 同时触发多个任务，检查跨时区日期、到期边界、撤销和每份题单的唯一性。
func TestGenerateDailyPractices(t *testing.T) {
	store := relationStore(t)
	ctx := t.Context()
	q := store.Query(ctx)
	seedPracticeRule(t, q)
	err := q.StudentProfile.WithContext(ctx).Create(
		&models.StudentProfile{ID: 1, TenantID: 1, GradeID: 1, Status: 1},
		&models.StudentProfile{ID: 2, TenantID: 1, GradeID: 1, Status: 2},
	)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 16, 5, 0, 0, time.UTC)
	today := time.Date(2026, 12, 29, 0, 0, 0, 0, time.Local)
	tomorrow := today.AddDate(0, 0, 1)
	plans := make([]*models.PracticePlan, 8)
	for i := range plans {
		plans[i] = &models.PracticePlan{
			ID: int64(i + 1), TenantID: 1, StudentID: 1, SubjectID: 1, Status: 1, Recurrence: 2,
			StartDate: today, Timezone: "Asia/Shanghai", DueTime: "19:00", ItemCount: 1,
			PointIds: "[1]", Selection: "{\"rule_id\":1}",
		}
	}
	plans[0].EndDate = &tomorrow
	plans[1].Timezone = "America/Los_Angeles"
	plans[2].StudentID = 2
	plans[3].StartDate = tomorrow.AddDate(0, 0, 1)
	plans[4].EndDate = &today
	plans[5].Status = 3
	plans[6].Recurrence = 1
	plans[7].TenantID = 2
	err = q.PracticePlan.WithContext(ctx).Create(plans...)
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	results := make(chan error, 4)
	for range cap(results) {
		workers.Go(func() { results <- generateDailyPractices(ctx, store, now) })
	}
	workers.Wait()
	close(results)
	for err = range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	s := q.PracticeSession
	var rows []*models.PracticeSession
	rows, err = s.WithContext(ctx).Order(s.PlanID).Find()
	if err != nil || len(rows) != 2 {
		t.Fatalf("仅两个当地有效计划应有题单，实际 %d: %v", len(rows), err)
	}
	for i, day := range []time.Time{tomorrow, today} {
		if rows[i].PlanID != plans[i].ID || !rows[i].StudyDate.Equal(day) || rows[i].DueAt == nil {
			t.Fatalf("学习日错误 %+v", rows[i])
		}
	}
	utcTomorrow := now.Truncate(24*time.Hour).AddDate(0, 0, 1)
	if !rows[0].DueAt.Equal(utcTomorrow.Add(11*time.Hour)) || !rows[1].DueAt.Equal(utcTomorrow.Add(3*time.Hour)) {
		t.Fatalf("当地截止时间错误 %v %v", rows[0].DueAt, rows[1].DueAt)
	}
	var count int64
	count, err = q.PracticeItem.WithContext(ctx).Count()
	if err != nil || count != 2 {
		t.Fatalf("冻结题目数 %d: %v", count, err)
	}
	// 预筛后孩子被归档，事务内必须再次核对。
	err = materializeDaily(ctx, store, plans[2], tomorrow)
	if err != nil {
		t.Fatal(err)
	}
	count, err = s.WithContext(ctx).Count()
	if err != nil || count != 2 {
		t.Fatalf("归档孩子意外生成题单 %d: %v", count, err)
	}
}

// TestGenerateDailyPracticesRetry 验证前一批缺题不阻塞后续计划，补足题库后仅重试失败计划。
func TestGenerateDailyPracticesRetry(t *testing.T) {
	store := relationStore(t)
	ctx := t.Context()
	q := store.Query(ctx)
	seedPracticeRule(t, q)
	err := q.StudentProfile.WithContext(ctx).Create(&models.StudentProfile{ID: 1, TenantID: 1, GradeID: 1, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 0, 5, 0, 0, time.UTC)
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.Local)
	plans := make([]*models.PracticePlan, 101)
	for i := range plans {
		plans[i] = &models.PracticePlan{
			ID: int64(i + 1), TenantID: 1, StudentID: 1, SubjectID: 1, Status: 1, Recurrence: 2,
			StartDate: start, Timezone: "UTC", ItemCount: 1,
			PointIds: "[1]", Selection: "{\"rule_id\":1}",
		}
	}
	plans[0].Selection = "{\"rule_id\":9}"
	p := q.PracticePlan
	err = p.WithContext(ctx).Create(plans...)
	if err != nil {
		t.Fatal(err)
	}
	err = generateDailyPractices(ctx, store, now)
	if err == nil {
		t.Fatal("首个计划缺题应向调度器报告失败")
	}
	var count int64
	count, err = q.PracticeSession.WithContext(ctx).Count()
	if err != nil || count != 100 {
		t.Fatalf("其他计划应完成出题，实际 %d: %v", count, err)
	}
	_, err = p.WithContext(ctx).Where(p.TenantID.Eq(1), p.ID.Eq(1)).UpdateSimple(p.Selection.Value(plans[1].Selection))
	if err != nil {
		t.Fatal(err)
	}
	err = generateDailyPractices(ctx, store, now)
	if err != nil {
		t.Fatal(err)
	}
	count, err = q.PracticeSession.WithContext(ctx).Count()
	if err != nil || count != 101 {
		t.Fatalf("重试后应仅新增一次，实际 %d: %v", count, err)
	}
}

// seedPracticeRule 准备家庭练习共享题库和一条可冻结的出题规则。
func seedPracticeRule(t *testing.T, q *query.Query) {
	t.Helper()
	ctx := t.Context()
	err := q.SubjectKnowledgePoint.WithContext(ctx).Create(&models.SubjectKnowledgePoint{ID: 1, TenantID: 1, SubjectID: 1, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionBank.WithContext(ctx).Create(&models.QuestionBank{ID: 1, TenantID: 1, SubjectID: 1, OwnerID: 4, Visibility: 2, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionRule.WithContext(ctx).Create(&models.QuestionRule{ID: 1, TenantID: 1, BankID: 1, GradeID: 1, Kind: 4, PointID: 1, Parameters: `{"minimum":1,"maximum":10,"operator":"+","difficulty":2}`, Enabled: true, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
}
