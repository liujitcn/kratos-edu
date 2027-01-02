//go:build cgo

package admin

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kit/oss"
	"github.com/liujitcn/kratos-kit/sdk"
	"gorm.io/gorm"
)

// TestTransferOutHomework 验证转出后作废在答作业和考试，已交答卷仍可批改。
func TestTransferOutHomework(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	b := q.ClassroomInfo
	_, err := b.WithContext(ctx).Where(b.ID.Eq(1)).UpdateSimple(b.OwnerID.Value(17))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	err = q.HomeworkTask.WithContext(ctx).Create(&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, DueAt: now, Status: 2, AllowLate: true, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.HomeworkRecipient.WithContext(ctx).Create(
		&models.HomeworkRecipient{ID: 1, TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 3, RoundNo: 1, CorrectionSeqs: "[]"},
		&models.HomeworkRecipient{ID: 2, TenantID: 1, HomeworkID: 1, RosterID: 2, Status: 1, RoundNo: 1, FirstSubmittedAt: &now, CorrectionSeqs: "[]"})
	if err != nil {
		t.Fatal(err)
	}
	a := q.AnswerAttempt
	err = a.WithContext(ctx).Create(
		&models.AnswerAttempt{ID: 1, TenantID: 1, SourceKind: 2, SourceID: 1, RoundNo: 1, Purpose: 1, Status: 1, StartedAt: now, Channel: 1},
		&models.AnswerAttempt{ID: 2, TenantID: 1, SourceKind: 2, SourceID: 2, RoundNo: 1, Purpose: 1, Status: 2, StartedAt: now, SubmittedAt: &now, Channel: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ExamCandidate.WithContext(ctx).Create(
		&models.ExamCandidate{ID: 1, TenantID: 1, RosterID: 1, SessionID: 1, Status: 2},
		&models.ExamCandidate{ID: 2, TenantID: 1, RosterID: 1, SessionID: 2, Status: 3},
		&models.ExamCandidate{ID: 3, TenantID: 1, RosterID: 1, SessionID: 3, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = a.WithContext(ctx).Create(
		&models.AnswerAttempt{ID: 3, TenantID: 1, SourceKind: 3, SourceID: 1, RoundNo: 1, Status: 1, StartedAt: now, DeadlineAt: &now},
		&models.AnswerAttempt{ID: 4, TenantID: 1, SourceKind: 3, SourceID: 2, RoundNo: 1, Status: 2, StartedAt: now, SubmittedAt: &now})
	if err != nil {
		t.Fatal(err)
	}
	base := &biz.BaseCase{}
	_, err = NewClassroomStudentCase(base, store).TransferOut(ctx, &adminv1.TransferOutRequest{Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err = assessment.SettleExpired(ctx, store); err != nil {
		t.Fatal(err)
	}
	var candidates []*models.ExamCandidate
	candidates, err = q.ExamCandidate.WithContext(ctx).Order(q.ExamCandidate.ID).Find()
	if err != nil || len(candidates) != 3 || candidates[0].Status != 6 || candidates[1].Status != 3 || candidates[2].Status != 6 {
		t.Fatalf("未交考试应取消，已交记录保留 %v %v", candidates, err)
	}
	var attempts []*models.AnswerAttempt
	attempts, err = a.WithContext(ctx).Order(a.ID).Find()
	if err != nil || len(attempts) != 4 || attempts[0].Status != 4 || attempts[1].Status != 2 || attempts[2].Status != 4 || attempts[3].Status != 2 {
		t.Fatalf("转出处理答卷异常 %v %v", attempts, err)
	}
	_, err = NewHomeworkTaskCase(base, store).CloseHomework(ctx, &adminv1.CloseHomeworkRequest{Id: 1, Revision: 1, RequestId: "close"})
	if err != nil {
		t.Fatal(err)
	}
	var desk *adminv1.GetTeachingDeskResponse
	desk, err = NewReportClassSummaryCase(base, store).GetTeachingDesk(ctx, &adminv1.GetTeachingDeskRequest{})
	if err != nil || desk.GradingCount != 1 {
		t.Fatalf("停止收取不能丢失待评任务 %v %v", desk, err)
	}
}

// TestRosterImport 验证预检、重复编号、重名、授权、内容变化及原子导入。
func TestRosterImport(t *testing.T) {
	store := relationStore(t)
	ctx := relationContext(t, 1)
	base := &biz.BaseCase{}
	rooms, roster := NewClassroomInfoCase(base, store), NewClassroomStudentCase(base, store)
	room, err := rooms.CreateClassroomInfo(ctx, &adminv1.CreateClassroomInfoRequest{Name: "一班", GradeId: 1, SubjectIds: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	db := store.Query(ctx).ClassroomStudent.WithContext(ctx).UnderlyingDB().Session(&gorm.Session{NewDB: true})
	err = db.AutoMigrate(&rosterFile{})
	if err != nil {
		t.Fatal(err)
	}
	objects := &rosterFiles{data: map[string][]byte{}}
	old := sdk.Runtime.GetOSS()
	sdk.Runtime.SetOSS(objects)
	t.Cleanup(func() { sdk.Runtime.SetOSS(old) })
	for i, row := range []string{"班内编号,姓名\n01,小安\n01,小明", "班内编号,姓名\n01,小安\n02,小安", "班内编号,姓名\n03,小安"} {
		key := fmt.Sprintf("edu-roster/docs/%d.csv", i)
		objects.data[key] = []byte(row)
		file := &rosterFile{TenantID: 1, CreatedBy: 1, LinkURL: key, Size: int64(len(row)), ContentHash: fmt.Sprintf("%x", sha256.Sum256([]byte(row))), AccessMode: 2}
		if i == 2 {
			file.CreatedBy = 2
		}
		err = db.Create(file).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	req := &adminv1.CheckRosterImportRequest{Id: room.Classroom.Id, FileUrl: "/data/edu-roster/docs/2.csv"}
	_, err = roster.CheckRosterImport(ctx, req)
	if err == nil {
		t.Fatal("不应读取另一人的私有文件")
	}
	req.FileUrl = "/data/edu-roster/docs/0.csv"
	var pre *adminv1.CheckRosterImportResponse
	pre, err = roster.CheckRosterImport(ctx, req)
	if err != nil || pre.ErrorCount != 1 {
		t.Fatalf("重复编号未阻止导入 %v %v", pre, err)
	}
	req.FileUrl = "/data/edu-roster/docs/1.csv"
	pre, err = roster.CheckRosterImport(ctx, req)
	if err != nil || pre.ValidCount != 2 || len(pre.Issues) != 1 || !pre.Issues[0].Warning {
		t.Fatalf("重名应允许导入但提醒 %v %v", pre, err)
	}
	submit := &adminv1.ImportRosterRequest{Id: room.Classroom.Id, FileUrl: req.FileUrl, Checksum: pre.Checksum}
	_, err = roster.AddRosterStudent(ctx, &adminv1.AddRosterStudentRequest{Id: req.Id, RosterNo: "03", DisplayName: "小文"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = roster.ImportRoster(ctx, submit)
	if err == nil {
		t.Fatal("名单变化后必须重新预检")
	}
	pre, err = roster.CheckRosterImport(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	submit.Checksum = pre.Checksum
	var result *adminv1.ImportRosterResponse
	result, err = roster.ImportRoster(ctx, submit)
	if err != nil || result.CreatedCount != 2 {
		t.Fatalf("确认导入错误 %v %v", result, err)
	}
	_, err = roster.ImportRoster(ctx, submit)
	if err == nil {
		t.Fatal("同一名单不应重复导入")
	}
}

// rosterFile 表示底座私有文件的最小测试元数据。
type rosterFile struct {
	TenantID, CreatedBy, Size, DeletedAt int64
	AccessMode                           int32
	ContentHash, LinkURL                 string
}

// TableName 对应底座上传文件元数据表。
func (rosterFile) TableName() string { return "base_file" }

// rosterFiles 仅模拟本次导入的文件读取接口。
type rosterFiles struct {
	oss.OSS
	data map[string][]byte
}

// GetFileByte 返回隔离的内存文件内容。
func (r *rosterFiles) GetFileByte(key string) ([]byte, error) { return r.data[key], nil }
