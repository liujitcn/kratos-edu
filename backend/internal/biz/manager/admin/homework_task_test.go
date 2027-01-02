//go:build cgo

package admin

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// TestHomeworkFollowup 验证布置再练必须来自同班同科的一道原题，且必须使用同知识点的新题。
func TestHomeworkFollowup(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	err := q.HomeworkTask.WithContext(ctx).Create(&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, Status: 2, DueAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkItem.WithContext(ctx).Create(&models.HomeworkItem{ID: 1, TenantID: 1, HomeworkID: 1, Seq: 1, QuestionVersionID: 1, Snapshot: `{"point_ids":[1],"stem":"1+1"}`})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionItem.WithContext(ctx).Create(&models.QuestionItem{ID: 2, TenantID: 1, BankID: 1, GradeID: 1, CurrentVersionID: 3, Status: 2})
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionVersion.WithContext(ctx).Create(
		&models.QuestionVersion{ID: 2, TenantID: 1, QuestionID: 1, VersionNo: 2, Kind: 4, Stem: "2+1", Material: `""`, Options: "[]", Rubric: `""`, AnswerKey: `["3"]`, Status: 3},
		&models.QuestionVersion{ID: 3, TenantID: 1, QuestionID: 2, VersionNo: 1, Kind: 4, Stem: "3+2", Material: `""`, Options: "[]", Rubric: `""`, AnswerKey: `["5"]`, Status: 3},
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.QuestionItem.WithContext(ctx).Where(q.QuestionItem.ID.Eq(1)).UpdateSimple(q.QuestionItem.CurrentVersionID.Value(2))
	if err != nil {
		t.Fatal(err)
	}
	err = q.QuestionVersionPoint.WithContext(ctx).Create(
		&models.QuestionVersionPoint{TenantID: 1, QuestionVersionID: 2, PointID: 1},
		&models.QuestionVersionPoint{TenantID: 1, QuestionVersionID: 3, PointID: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHomeworkTaskCase(&biz.BaseCase{}, store)
	input := &adminv1.SaveHomeworkRequest{
		RequestId: "old-version", ClassroomId: 1, SubjectId: 1, Title: "再练", DueAt: time.Now().Add(time.Hour).Format(time.RFC3339),
		Items:          []*adminv1.TeachingItemInput{{QuestionVersionId: new(int64(2)), MaxScore: 100}},
		FollowupSource: &adminv1.HomeworkFollowupSource{TargetKind: 1, TargetId: 1, Seq: 1},
	}
	_, err = h.SaveHomework(ctx, input)
	if !errors.IsBadRequest(err) {
		t.Fatalf("不得用原题的新版本充作新题 %v", err)
	}
	input.FollowupSource.Seq = 2
	input.RequestId = "wrong-seq"
	input.Items[0].QuestionVersionId = new(int64(3))
	_, err = h.SaveHomework(ctx, input)
	if !errors.IsBadRequest(err) {
		t.Fatalf("必须验证原题题序 %v", err)
	}
	input.FollowupSource.Seq = 1
	input.RequestId = "follow-up"
	var saved *adminv1.SaveHomeworkResponse
	saved, err = h.SaveHomework(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	var detail *adminv1.GetHomeworkResponse
	detail, err = h.GetHomework(ctx, &adminv1.GetHomeworkRequest{Id: saved.Id})
	if err != nil || detail.Homework.FollowupSource.GetTargetId() != 1 || detail.Homework.FollowupSource.GetSeq() != 1 || detail.Items[0].Stem != "3+2" {
		t.Fatalf("再练来源和题目必须随草稿回显 %v %v", detail, err)
	}
	_, err = h.PublishHomework(ctx, &adminv1.PublishHomeworkRequest{Id: saved.Id, Revision: saved.Revision, RosterIds: []int64{1}, RequestId: "publish-followup"})
	if err != nil {
		t.Fatal(err)
	}
	recipients := NewHomeworkRecipientCase(&biz.BaseCase{}, store)
	var roster *adminv1.PageRecipientsResponse
	roster, err = recipients.PageRecipients(ctx, &adminv1.PageRecipientsRequest{Id: saved.Id})
	if err != nil || roster.Total != 1 {
		t.Fatalf("应只布置给所选学生 %v %v", roster, err)
	}
	record := roster.Items[0]
	g := NewAnswerAttemptCase(&biz.BaseCase{}, store)
	var result *adminv1.RecordPaperBatchResponse
	result, err = g.RecordPaperBatch(ctx, &adminv1.RecordPaperBatchRequest{Items: []*adminv1.PaperRecord{{
		Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_HomeworkRecipientId{HomeworkRecipientId: record.Id}}, RequestId: "received",
		RoundNo: 1, Revision: record.Revision, Receipt: 2, TotalScore: new(int32(0)), ItemResults: []*adminv1.GradingResult{{Seq: 1, Verdict: 2}},
	}}})
	if err != nil || !result.Items[0].Success {
		t.Fatalf("再练结果登记失败 %v %v", result, err)
	}
	report := NewReportClassSummaryCase(&biz.BaseCase{}, store)
	var stats *adminv1.GetClassReportResponse
	stats, err = report.GetClassReport(ctx, &adminv1.GetClassReportRequest{Id: 1, SubjectId: new(int64(1)), TargetId: new(saved.Id),
		TargetKind: new(commonv1.ReportTargetKind_REPORT_TARGET_KIND_HOMEWORK), EndDate: time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)})
	if err != nil || stats.Metrics.SampleCount != 0 || stats.Metrics.RateBp != nil ||
		stats.Metrics.SimilarCount != 1 || stats.Metrics.SimilarRateBp == nil || *stats.Metrics.SimilarRateBp != 0 {
		t.Fatalf("同类新题应保留有效零正确率且不冲抵普通首答 %v %v", stats, err)
	}
}

// TestHomeworkLifecycle 覆盖发布、重试、名单、纸质收取、订正和归档。
func TestHomeworkLifecycle(t *testing.T) {
	ctx, store := teachingStore(t)
	h := NewHomeworkTaskCase(&biz.BaseCase{}, store)
	g := NewAnswerAttemptCase(&biz.BaseCase{}, store)
	input := &adminv1.SaveHomeworkRequest{RequestId: "draft", ClassroomId: 1, SubjectId: 1, Title: "课后作业", DueAt: time.Now().Add(time.Hour).Format(time.RFC3339), Items: []*adminv1.TeachingItemInput{{QuestionVersionId: new(int64(1)), MaxScore: 100}}}
	draft, err := h.SaveHomework(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	var item *adminv1.GetHomeworkResponse
	item, err = h.GetHomework(ctx, &adminv1.GetHomeworkRequest{Id: draft.Id})
	if err != nil || len(item.Items) != 1 || item.Items[0].Stem != "1+1" {
		t.Fatalf("题单异常 %v %v", item, err)
	}
	var blank *adminv1.PrintHomeworkResponse
	blank, err = h.PrintHomework(ctx, &adminv1.PrintHomeworkRequest{Id: draft.Id})
	if err != nil || len(blank.Items[0].AnswerKey) > 0 || blank.Items[0].Explanation != "" {
		t.Fatalf("空白打印泄漏答案 %v %v", blank, err)
	}
	pub := &adminv1.PublishHomeworkRequest{RequestId: "publish", Id: draft.Id, Revision: draft.Revision}
	for range 2 {
		var result *adminv1.PublishHomeworkResponse
		result, err = h.PublishHomework(ctx, pub)
		if err != nil || result.Count != 2 || result.OfflineCount != 2 {
			t.Fatalf("未绑定家长名单异常 %v %v", result, err)
		}
	}
	recipients := NewHomeworkRecipientCase(&biz.BaseCase{}, store)
	var list *adminv1.PageRecipientsResponse
	list, err = recipients.PageRecipients(ctx, &adminv1.PageRecipientsRequest{Id: draft.Id, Linked: new(false)})
	if err != nil || list.Total != 2 {
		t.Fatalf("收取名单异常 %v %v", list, err)
	}
	one, two := list.Items[0], list.Items[1]
	batch := &adminv1.RecordPaperBatchRequest{Items: []*adminv1.PaperRecord{
		{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_HomeworkRecipientId{HomeworkRecipientId: one.Id}}, RequestId: "received", RoundNo: 1, Revision: one.Revision, Receipt: 2, TotalScore: new(int32(0)), ItemResults: []*adminv1.GradingResult{{Seq: 1, Verdict: 2}}},
		{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_HomeworkRecipientId{HomeworkRecipientId: two.Id}}, RequestId: "missing", RoundNo: 1, Revision: two.Revision, Receipt: 1},
	}}
	var saved *adminv1.RecordPaperBatchResponse
	for range 2 {
		saved, err = g.RecordPaperBatch(ctx, batch)
		if err != nil || !saved.Items[0].Success || !saved.Items[1].Success || saved.Items[1].AttemptId != 0 {
			t.Fatalf("纸质收取结果异常 %v %v", saved, err)
		}
	}
	var queue *adminv1.PageGradingQueueResponse
	queue, err = g.PageGradingQueue(ctx, &adminv1.PageGradingQueueRequest{})
	if err != nil || queue.Total != 1 || queue.Items[0].GetTotalScore() != 0 {
		t.Fatalf("批改队列异常 %v %v", queue, err)
	}
	var ret *adminv1.ReturnHomeworkResponse
	ret, err = recipients.ReturnHomework(ctx, &adminv1.ReturnHomeworkRequest{Id: one.Id, RequestId: "correction", Revision: saved.Items[0].Revision, Correction: true, Reason: "重新计算", CorrectionSeqs: []int32{1}})
	if err != nil || ret.RoundNo != 2 {
		t.Fatalf("开启订正失败 %v %v", ret, err)
	}
	report := NewReportClassSummaryCase(&biz.BaseCase{}, store)
	filter := &adminv1.GetClassReportRequest{Id: 1, SubjectId: new(int64(1)), EndDate: time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)}
	var stats *adminv1.GetClassReportResponse
	stats, err = report.GetClassReport(ctx, filter)
	if err != nil || stats.Metrics.CorrectionAssignedCount != 1 || stats.Metrics.CorrectionRateBp == nil || *stats.Metrics.CorrectionRateBp != 0 {
		t.Fatalf("订正已分配、未通过时应显示零完成率 %v %v", stats, err)
	}
	batch.Items = []*adminv1.PaperRecord{{Task: batch.Items[0].Task, RequestId: "again", RoundNo: 2, Revision: ret.Revision, Receipt: 2}}
	saved, err = g.RecordPaperBatch(ctx, batch)
	if err != nil || !saved.Items[0].Success {
		t.Fatalf("订正提交失败 %v %v", saved, err)
	}
	_, err = h.CloseHomework(ctx, &adminv1.CloseHomeworkRequest{Id: draft.Id, Revision: 2, Archive: true, RequestId: "premature"})
	if err == nil {
		t.Fatal("未复核不得归档")
	}
	_, err = h.CloseHomework(ctx, &adminv1.CloseHomeworkRequest{Id: draft.Id, Revision: 2, RequestId: "stop"})
	if err != nil {
		t.Fatal(err)
	}
	var desk *adminv1.GetTeachingDeskResponse
	desk, err = report.GetTeachingDesk(ctx, &adminv1.GetTeachingDeskRequest{})
	if err != nil || desk.CheckCount != 1 || desk.MissingCount != 0 {
		t.Fatalf("停止收取后应保留复核待办并停止催交 %v %v", desk, err)
	}
	_, err = recipients.CheckCorrection(ctx, &adminv1.CheckCorrectionRequest{Id: one.Id, Revision: saved.Items[0].Revision, RoundNo: 2, Approve: true, Feedback: "通过", RequestId: "check"})
	if err != nil {
		t.Fatal(err)
	}
	stats, err = report.GetClassReport(ctx, filter)
	if err != nil || stats.Metrics.CorrectionCompletedCount != 1 || stats.Metrics.GetCorrectionRateBp() != 10000 ||
		stats.Learners[0].Metrics.GetCorrectionRateBp() != 10000 || stats.Learners[1].Metrics.CorrectionRateBp != nil {
		t.Fatalf("已通过订正应进入班级和单生统计，未分配订正者须保持无样本 %v %v", stats, err)
	}
	list, err = recipients.PageRecipients(ctx, &adminv1.PageRecipientsRequest{Id: draft.Id})
	if err != nil || len(list.Items) != 2 || list.Items[0].AttemptId != saved.Items[0].AttemptId || list.Items[0].TotalScore == nil || list.Items[0].GetTotalScore() != 0 {
		t.Fatalf("已通过订正不得覆盖首交的零分成绩 %v %v", list, err)
	}
	var page *adminv1.PageHomeworkResponse
	page, err = h.PageHomework(ctx, &adminv1.PageHomeworkRequest{})
	if err != nil || page.Total != 1 || page.Items[0].SubmittedCount != 1 || page.Items[0].GradedCount != 1 {
		t.Fatalf("统计异常 %v %v", page, err)
	}
	_, err = h.CloseHomework(ctx, &adminv1.CloseHomeworkRequest{Id: draft.Id, Revision: 3, Archive: true, RequestId: "archive"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.GetHomework(catalogContext(t, 2), &adminv1.GetHomeworkRequest{Id: draft.Id})
	if err == nil {
		t.Fatal("跨租户访问未阻止")
	}
}

// TestCloseOpenHomework 验证停止收取时结算无时限答卷，有限时答卷和归档仍受保护。
func TestCloseOpenHomework(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(q.HomeworkTask.WithContext(ctx).Create(&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, Status: 2, Revision: 1, DueAt: now, AllowLate: true}))
	must(q.HomeworkItem.WithContext(ctx).Create(&models.HomeworkItem{TenantID: 1, HomeworkID: 1, Seq: 1, MaxScore: 100, Snapshot: `{"kind":4,"stem":"1+1","answer_key":["2"],"point_ids":[1]}`}))
	must(q.HomeworkRecipient.WithContext(ctx).Create(
		&models.HomeworkRecipient{ID: 1, TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 3, RoundNo: 1, CorrectionSeqs: "[]"},
		&models.HomeworkRecipient{ID: 2, TenantID: 1, HomeworkID: 1, RosterID: 2, Status: 5, RoundNo: 2, CorrectionSeqs: "[1]"}))
	a := q.AnswerAttempt
	must(a.WithContext(ctx).Create(
		&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 2, SourceID: 1, RoundNo: 1, Purpose: 1, Status: 1, StartedAt: now, Channel: 1},
		&models.AnswerAttempt{ID: 2, TenantID: 1, SourceKind: 2, SourceID: 2, RoundNo: 2, Purpose: 3, Status: 1, StartedAt: now, Channel: 1, DeadlineAt: new(now.Add(time.Hour))}))
	must(q.AnswerItem.WithContext(ctx).Create(&models.AnswerItem{TenantID: 1, AttemptID: 1, Seq: 1, Response: `["2"]`}))
	h := NewHomeworkTaskCase(&biz.BaseCase{}, store)
	req := &adminv1.CloseHomeworkRequest{Id: 1, Revision: 1, RequestId: "close"}
	_, err := h.CloseHomework(ctx, req)
	if err == nil {
		t.Fatal("未到截止时间不能提前收取限时答卷")
	}
	_, err = a.WithContext(ctx).Where(a.ID.Eq(2)).UpdateSimple(a.DeadlineAt.Null())
	must(err)
	req.Archive = true
	_, err = h.CloseHomework(ctx, req)
	if err == nil {
		t.Fatal("不能直接归档仍在作答的任务")
	}
	req.Archive = false
	for range 2 {
		_, err = h.CloseHomework(ctx, req)
		must(err)
	}
	var rows []*models.AnswerAttempt
	rows, err = a.WithContext(ctx).Order(a.ID).Find()
	must(err)
	if len(rows) != 2 || rows[0].Status != 3 || rows[0].TotalScore != 100 || rows[0].GradingVersion != 1 || rows[1].Status != 2 || rows[1].SubmittedAt == nil {
		t.Fatalf("自动收卷或订正复核状态异常 %v", rows)
	}
}

// teachingStore 在独立内存库提供一个班级、两名无家长学生与一道已审核试题。
func teachingStore(t *testing.T) (context.Context, *data.Data) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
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
		err = stmt.Parse(model)
		if err != nil {
			t.Fatal(err)
		}
		stmt.Schema.FieldsByName["ID"].DataType = schema.Int
	}
	if err = db.AutoMigrate(data.Models()...); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, value := range []any{
		&models.SubjectGrade{ID: 1, TenantID: 1, Enabled: true}, &models.SubjectInfo{ID: 1, TenantID: 1, Enabled: true},
		&models.SubjectKnowledgePoint{ID: 1, TenantID: 1, SubjectID: 1, Enabled: true},
		&models.ClassroomInfo{ID: 1, TenantID: 1, GradeID: 1, Status: 1},
		&models.ClassroomMember{JoinedAt: now, ID: 1, TenantID: 1, ClassroomID: 1, TeacherID: 17, Status: 1, ActiveSlot: 1},
		&models.ClassroomTeacherSubject{GrantedAt: now, ID: 1, TenantID: 1, MemberID: 1, SubjectID: 1, ActiveSlot: 1},
		&models.ClassroomStudent{EnrolledAt: now, ID: 1, TenantID: 1, ClassroomID: 1, DisplayName: "小安", RosterNo: "001", Status: 1},
		&models.ClassroomStudent{EnrolledAt: now, ID: 2, TenantID: 1, ClassroomID: 1, DisplayName: "小宁", RosterNo: "002", Status: 1},
		&models.QuestionBank{ID: 1, TenantID: 1, SubjectID: 1, Status: 1, OwnerID: 17},
		&models.QuestionItem{ID: 1, TenantID: 1, BankID: 1, GradeID: 1, CurrentVersionID: 1, Status: 2},
		&models.QuestionVersion{ID: 1, TenantID: 1, QuestionID: 1, Kind: 4, Stem: "1+1", Material: `""`, Options: "[]", Rubric: `""`, AnswerKey: `["2"]`, Status: 3, Explanation: "两个一相加"},
		&models.QuestionVersionPoint{ID: 1, TenantID: 1, QuestionVersionID: 1, PointID: 1},
	} {
		if err = db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	var store *data.Data
	store, err = data.NewData(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	if err != nil {
		t.Fatal(err)
	}
	return catalogContext(t, 1), store
}
