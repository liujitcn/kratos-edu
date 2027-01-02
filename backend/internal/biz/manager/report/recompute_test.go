//go:build cgo

package report

import (
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// TestRecomputeHomework 验证重复事件、订正和迟到事件不会覆盖当前有效评分。
func TestRecomputeHomework(t *testing.T) {
	ctx := t.Context()
	now := time.Now().UTC()
	store, db := reportStore(t)
	insertRecords(t, db,
		&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 8, Status: 2},
		&models.HomeworkRecipient{ID: 1, TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 6, RoundNo: 2, FirstSubmittedAt: &now, CorrectionSeqs: "[1,1]"},
		&models.HomeworkRecipient{ID: 2, TenantID: 1, HomeworkID: 1, RosterID: 2, Status: 3},
		&models.HomeworkRecipient{ID: 3, TenantID: 1, HomeworkID: 1, RosterID: 3, Status: 7},
		&models.HomeworkRecipient{ID: 4, TenantID: 2, HomeworkID: 1, RosterID: 1, Status: 6, FirstSubmittedAt: &now},
		&models.HomeworkItem{ID: 1, TenantID: 1, HomeworkID: 1, Seq: 1, Snapshot: `{"point_ids":[5,5],"stem":"原题"}`},
		&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 2, SourceID: 1, RoundNo: 1, Purpose: 1, Status: 3, SubmittedAt: &now, GradingVersion: 1},
		&models.AnswerAttempt{ID: 2, TenantID: 1, SourceKind: 2, SourceID: 1, RoundNo: 2, Purpose: 3, Status: 3, SubmittedAt: &now, GradingVersion: 1, TotalScore: 100},
		&models.AnswerGrading{TenantID: 1, AttemptID: 1, VersionNo: 1, Method: 2},
		&models.AnswerGrading{TenantID: 1, AttemptID: 2, VersionNo: 1, Method: 2},
		&models.AnswerItem{TenantID: 1, AttemptID: 1, Seq: 1, Verdict: 2},
		&models.AnswerItem{TenantID: 1, AttemptID: 2, Seq: 1, Verdict: 1},
	)
	event := &models.TaskEvent{TenantID: 1, TargetID: 1, TargetVersion: 1, TargetKind: "answer_attempt", Kind: int32(commonv1.TaskEventKind_TASK_EVENT_KIND_RECOMPUTE)}
	var err error
	for range 2 {
		if err = Recompute(ctx, store, event); err != nil {
			t.Fatal(err)
		}
	}
	q := store.Query(ctx)
	var rows []*models.ReportClassSummary
	rows, err = q.ReportClassSummary.WithContext(ctx).Find()
	if err != nil || len(rows) != 1 || rows[0].AssignedCount != 2 || rows[0].SubmittedCount != 1 || rows[0].GradedCount != 1 || rows[0].SubjectID != 8 || rows[0].TargetKind != 1 {
		t.Fatalf("应交、已交、已评统计异常 %v %v", rows, err)
	}
	var stats classSnapshot
	if err = json.Unmarshal([]byte(rows[0].Summary), &stats); err != nil || stats.AverageScore == nil || *stats.AverageScore != 0 || stats.Metrics.GetCorrectionCount() != 1 ||
		stats.Metrics.GetCorrectionAssignedCount() != 1 || stats.Metrics.GetCorrectionCompletedCount() != 1 || stats.Metrics.GetCorrectionRateBp() != 10000 ||
		len(stats.Items) != 1 || len(stats.HighFrequency) != 1 || stats.HighFrequency[0].IncorrectCount != 1 {
		t.Fatalf("订正或高频错题统计异常 %s %v", rows[0].Summary, err)
	}
	m, a, i := q.ReportMastery, q.AnswerAttempt, q.AnswerItem
	var count int64
	count, err = m.WithContext(ctx).Where(m.LearnerKind.Eq(2), m.LearnerID.Eq(1), m.PointID.Eq(5), m.SampleCount.Eq(1), m.RateBp.Eq(0)).Count()
	if err != nil || count != 1 {
		t.Fatalf("原题判错应有一个零正确率样本 %d %v", count, err)
	}
	insertRecords(t, db, &models.AnswerGrading{TenantID: 1, AttemptID: 1, VersionNo: 2, Method: 3})
	_, err = a.WithContext(ctx).Where(a.ID.Eq(1)).UpdateSimple(a.GradingVersion.Value(2), a.TotalScore.Value(100))
	if err != nil {
		t.Fatal(err)
	}
	_, err = i.WithContext(ctx).Where(i.AttemptID.Eq(1)).UpdateSimple(i.Verdict.Value(1))
	if err != nil {
		t.Fatal(err)
	}
	if err = Recompute(ctx, store, event); err != nil {
		t.Fatal(err)
	}
	var point *models.ReportMastery
	point, err = m.WithContext(ctx).First()
	if err != nil || point.CorrectCount != 1 || point.SampleCount != 1 || point.RateBp != 10000 {
		t.Fatalf("迟到的旧版本未读取有效改判 %v %v", point, err)
	}
	var latest *models.ReportClassSummary
	latest, err = q.ReportClassSummary.WithContext(ctx).First()
	if err != nil {
		t.Fatal(err)
	}
	var current classSnapshot
	if err = json.Unmarshal([]byte(latest.Summary), &current); err != nil || len(current.HighFrequency) != 0 || current.AverageScore == nil || *current.AverageScore != 100 || len(current.Items) != 1 || current.Items[0].IncorrectCount != 0 {
		t.Fatalf("改判未消除高频错题 %s %v", latest.Summary, err)
	}
	r := q.HomeworkRecipient
	_, err = r.WithContext(ctx).Where(r.TenantID.Eq(1), r.ID.Eq(1)).UpdateSimple(r.Status.Value(5), r.RoundNo.Value(3))
	if err != nil {
		t.Fatal(err)
	}
	if err = Recompute(ctx, store, event); err != nil {
		t.Fatal(err)
	}
	latest, err = q.ReportClassSummary.WithContext(ctx).First()
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(latest.Summary), &current); err != nil ||
		current.Metrics.CorrectionRateBp == nil || *current.Metrics.CorrectionRateBp != 0 || current.Metrics.GetCorrectionAssignedCount() != 1 ||
		current.Metrics.GetCorrectionCount() != 1 {
		t.Fatalf("再次指定订正后须保留历史题次，但不能把以前的通过计给本轮 %s %v", latest.Summary, err)
	}
	_, err = i.WithContext(ctx).Where(i.AttemptID.Eq(1)).UpdateSimple(i.Verdict.Null())
	if err != nil {
		t.Fatal(err)
	}
	if err = Recompute(ctx, store, event); err != nil {
		t.Fatal(err)
	}
	count, err = m.WithContext(ctx).Where(m.SampleCount.Eq(0), m.CorrectCount.Eq(0), m.RateBp.IsNull()).Count()
	if err != nil || count != 1 {
		t.Fatalf("无样本时应保留空正确率 %d %v", count, err)
	}
	event.TenantID = 2
	if err = Recompute(ctx, store, event); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("跨租户访问应拒绝 %v", err)
	}
}

// TestRecomputeExamAndPractice 验证仅总分、补考、家庭时区、同号学习者和自评的统计边界。
func TestRecomputeExamAndPractice(t *testing.T) {
	ctx := t.Context()
	store, db := reportStore(t)
	now := time.Now().UTC()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	year, month, day := now.In(loc).Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, loc)
	start := today.AddDate(0, 0, -29).UTC()
	insertRecords(t, db,
		&models.FamilyGroup{ID: 1, TenantID: 1, Timezone: loc.String()},
		&models.StudentProfile{ID: 1, TenantID: 1, FamilyID: 1},
		&models.PracticePlan{ID: 1, TenantID: 1, StudentID: 1, SubjectID: 8, Source: 3},
		&models.ExamPaper{ID: 9, TenantID: 1, SubjectID: 8, TotalScore: 100},
		&models.ExamSession{ID: 1, TenantID: 1, PaperID: 9, ClassroomID: 1, Status: 4},
		&models.ExamPaperItem{ID: 1, TenantID: 1, PaperID: 9, Seq: 1, Snapshot: `{"point_ids":[5]}`},
		&models.ExamCandidate{ID: 1, TenantID: 1, SessionID: 1, RosterID: 1, Status: 4},
		&models.ExamCandidate{ID: 2, TenantID: 1, SessionID: 1, RosterID: 2, Status: 4},
		&models.ExamCandidate{ID: 3, TenantID: 1, SessionID: 1, RosterID: 3, Status: 5},
		&models.ExamCandidate{ID: 4, TenantID: 1, SessionID: 1, RosterID: 4, Status: 6},
		&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 3, SourceID: 1, RoundNo: 1, Purpose: 1, Status: 3, SubmittedAt: &now, GradingVersion: 1, TotalScore: 0},
		&models.AnswerAttempt{ID: 2, TenantID: 1, SourceKind: 3, SourceID: 1, RoundNo: 2, Purpose: 4, Status: 3, SubmittedAt: &now, GradingVersion: 1, TotalScore: 95},
		&models.AnswerAttempt{ID: 3, TenantID: 1, SourceKind: 3, SourceID: 2, RoundNo: 1, Purpose: 1, Status: 3, SubmittedAt: &now, GradingVersion: 1, TotalScore: 60},
		&models.AnswerGrading{TenantID: 1, AttemptID: 1, VersionNo: 1, Method: 2},
		&models.AnswerGrading{TenantID: 1, AttemptID: 2, VersionNo: 1, Method: 2},
		&models.AnswerGrading{TenantID: 1, AttemptID: 3, VersionNo: 1, Method: 2},
		&models.AnswerItem{TenantID: 1, AttemptID: 1, Seq: 1, Verdict: 2},
		&models.AnswerItem{TenantID: 1, AttemptID: 2, Seq: 1, Verdict: 1},
		&models.AnswerAttempt{ID: 4, TenantID: 1, SourceKind: 4, SourceID: 1, RoundNo: 1, Purpose: 5, Status: 3, SubmittedAt: &now, GradingVersion: 1},
	)
	for idx, date := range []time.Time{start, start.Add(-time.Second), today.AddDate(0, 0, 1).UTC(), now} {
		id := int64(idx + 1)
		method := int32(1)
		verdict := int32(2)
		if idx == 0 {
			verdict = 1
		}
		if idx == 3 {
			method = 4
		}
		insertRecords(t, db,
			&models.PracticeSession{ID: id, TenantID: 1, PlanID: 1, Status: 3, StudyDate: date},
			&models.PracticeItem{ID: id, TenantID: 1, SessionID: id, Seq: 1, Snapshot: `{"point_ids":[5]}`},
			&models.AnswerAttempt{ID: id + 4, TenantID: 1, SourceKind: 1, SourceID: id, RoundNo: 1, Purpose: 1, Status: 3, SubmittedAt: &date, GradingVersion: 1},
			&models.AnswerGrading{TenantID: 1, AttemptID: id + 4, VersionNo: 1, Method: method},
			&models.AnswerItem{TenantID: 1, AttemptID: id + 4, Seq: 1, Verdict: verdict},
		)
	}
	for _, id := range []int64{1, 4, 5} {
		err = Recompute(ctx, store, &models.TaskEvent{TenantID: 1, TargetID: id, Kind: int32(commonv1.TaskEventKind_TASK_EVENT_KIND_RECOMPUTE), TargetKind: "answer_attempt"})
		if err != nil {
			t.Fatal(err)
		}
	}
	q := store.Query(ctx)
	var summary *models.ReportClassSummary
	summary, err = q.ReportClassSummary.WithContext(ctx).First()
	if err != nil || summary.TargetKind != 2 || summary.TargetID != 1 || summary.AssignedCount != 3 || summary.SubmittedCount != 2 || summary.GradedCount != 2 {
		t.Fatalf("考试汇总异常 %v %v", summary, err)
	}
	var result classSnapshot
	if err = json.Unmarshal([]byte(summary.Summary), &result); err != nil || result.Metrics.GetSampleCount() != 1 || len(result.Distribution) != 4 || result.Distribution[1].Count != 1 || result.Distribution[3].Count != 1 {
		t.Fatalf("总分和补考应只取每位考生最后一次有效得分 %s %v", summary.Summary, err)
	}
	m := q.ReportMastery
	var points []*models.ReportMastery
	points, err = m.WithContext(ctx).Order(m.LearnerKind).Find()
	if err != nil || len(points) != 2 || points[0].LearnerKind != 1 || points[1].LearnerKind != 2 || points[0].SampleCount != 1 || points[1].SampleCount != 1 || points[0].RateBp != 10000 || points[1].RateBp != 0 || points[0].WindowEnd.Format(time.DateOnly) != today.Format(time.DateOnly) {
		t.Fatalf("家庭和班内同号身份应独立按三十天窗口计算 %+v %v", points, err)
	}
	var n int64
	n, err = q.ReportWeekly.WithContext(ctx).Count()
	if err != nil || n != 0 {
		t.Fatalf("不应向家长写入班级统计 %d %v", n, err)
	}
	var family *Summary
	family, err = New(today.AddDate(0, 0, -29).Format(time.DateOnly), today.Format(time.DateOnly), loc)
	if err != nil {
		t.Fatal(err)
	}
	scope := &assessment.Scope{Q: q, TenantID: 1}
	for id := range 4 {
		if err = family.Add(ctx, scope, 1, int64(id+1), 8, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err = family.Finish(ctx, scope); err != nil {
		t.Fatal(err)
	}
	stats := family.Class.Metrics
	if stats.RateBp != nil || stats.CorrectionRateBp != nil || stats.SimilarCount != 1 || stats.SimilarCorrectCount != 1 ||
		stats.GetSimilarRateBp() != 10000 || stats.SelfCount != 1 {
		t.Fatalf("家庭同类新题应按时区过滤、自评独立统计 %v", stats)
	}
}

// TestRecomputeRetry 验证历史题单异常时回滚班级汇总，修复后重试会重读该生多个任务。
func TestRecomputeRetry(t *testing.T) {
	ctx := t.Context()
	store, db := reportStore(t)
	now := time.Now().UTC()
	for _, id := range []int64{1, 2} {
		snapshot := `{"point_ids":[5]}`
		if id == 2 {
			snapshot = `{"point_ids":"异常字段"}`
		}
		insertRecords(t, db,
			&models.HomeworkTask{ID: id, TenantID: 1, ClassroomID: 1, SubjectID: 8, Status: 2},
			&models.HomeworkRecipient{ID: id, TenantID: 1, HomeworkID: id, RosterID: 1, Status: 6, FirstSubmittedAt: &now},
			&models.HomeworkItem{ID: id, TenantID: 1, HomeworkID: id, Seq: 1, Snapshot: snapshot},
			&models.AnswerAttempt{ID: id, TenantID: 1, SourceKind: 2, SourceID: id, RoundNo: 1, Purpose: 1, Status: 3, SubmittedAt: &now, GradingVersion: 1},
			&models.AnswerGrading{TenantID: 1, AttemptID: id, VersionNo: 1, Method: 2},
			&models.AnswerItem{TenantID: 1, AttemptID: id, Seq: 1, Verdict: int32(id)},
		)
	}
	event := &models.TaskEvent{TenantID: 1, TargetID: 1, TargetKind: "answer_attempt", Kind: int32(commonv1.TaskEventKind_TASK_EVENT_KIND_RECOMPUTE)}
	err := Recompute(ctx, store, event)
	if _, ok := errors.AsType[*json.UnmarshalTypeError](err); !ok {
		t.Fatalf("历史题单缺陷应上报重试 %v", err)
	}
	q := store.Query(ctx)
	var n int64
	n, err = q.ReportClassSummary.WithContext(ctx).Count()
	if err != nil || n != 0 {
		t.Fatalf("掌握度失败时不应提交班级汇总 %d %v", n, err)
	}
	h := q.HomeworkItem
	_, err = h.WithContext(ctx).Where(h.ID.Eq(2)).UpdateSimple(h.Snapshot.Value(`{"point_ids":[5]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = Recompute(ctx, store, event); err != nil {
		t.Fatal(err)
	}
	var point *models.ReportMastery
	point, err = q.ReportMastery.WithContext(ctx).First()
	if err != nil || point.SampleCount != 2 || point.CorrectCount != 1 || point.RateBp != 5000 {
		t.Fatalf("修复后应重新汇总同一学生不同任务的有效判定 %v %v", point, err)
	}
}

// reportStore 以独立内存库核对事务和空值行为。
func reportStore(t *testing.T) (*data.Data, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var pool *sql.DB
	pool, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if closeErr := pool.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	for _, model := range data.Models() {
		stmt := &gorm.Statement{DB: db}
		if err = stmt.Parse(model); err != nil {
			t.Fatal(err)
		}
		stmt.Schema.FieldsByName["ID"].DataType = schema.Int
	}
	if err = db.AutoMigrate(data.Models()...); err != nil {
		t.Fatal(err)
	}
	insertRecords(t, db, &models.ClassroomStudent{ID: 1, TenantID: 1, ClassroomID: 1}, &models.SubjectKnowledgePoint{ID: 5, TenantID: 1, SubjectID: 8})
	var store *data.Data
	store, err = data.NewData(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	if err != nil {
		t.Fatal(err)
	}
	return store, db
}

// insertRecords 创建场景记录，保留业务表的唯一索引约束。
func insertRecords(t *testing.T, db *gorm.DB, values ...any) {
	t.Helper()
	for _, value := range values {
		if err := db.Create(value).Error; err != nil {
			t.Fatalf("创建记录失败 %T %v", value, err)
		}
	}
}
