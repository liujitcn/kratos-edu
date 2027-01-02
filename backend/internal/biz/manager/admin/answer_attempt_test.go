//go:build cgo

package admin

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestCancelledPaperReceipt 确认缺考登记不能恢复已取消的资格，失败时不占用请求号。
func TestCancelledPaperReceipt(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	now := time.Now().UTC()
	err := q.ExamPaper.WithContext(ctx).Create(&models.ExamPaper{ID: 1, TenantID: 1, SubjectID: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = q.ExamSession.WithContext(ctx).Create(&models.ExamSession{ID: 1, TenantID: 1, ClassroomID: 1, PaperID: 1, Status: 2, Mode: 1, StartsAt: now.Add(-time.Hour), EndsAt: now})
	if err != nil {
		t.Fatal(err)
	}
	c := q.ExamCandidate
	err = c.WithContext(ctx).Create(&models.ExamCandidate{ID: 1, TenantID: 1, SessionID: 1, RosterID: 1, Status: 6, Revision: 2})
	if err != nil {
		t.Fatal(err)
	}
	req := &adminv1.PaperRecord{Task: &commonv1.TaskRef{Target: &commonv1.TaskRef_ExamCandidateId{ExamCandidateId: 1}}, RequestId: "cancelled", Revision: 2, RoundNo: 1, Receipt: 1}
	var result *adminv1.RecordPaperBatchResponse
	result, err = NewAnswerAttemptCase(&biz.BaseCase{}, store).RecordPaperBatch(ctx, &adminv1.RecordPaperBatchRequest{Items: []*adminv1.PaperRecord{req}})
	if err != nil || len(result.Items) != 1 || result.Items[0].Success || result.Items[0].Reason == "" {
		t.Fatalf("已取消考生不允许登记缺考 %v %v", result, err)
	}
	var row *models.ExamCandidate
	row, err = c.WithContext(ctx).Where(c.ID.Eq(1)).First()
	if err != nil || row.Status != 6 || row.Revision != 2 {
		t.Fatalf("已取消考生状态被覆盖 %v %v", row, err)
	}
	var count int64
	count, err = q.TaskRequest.WithContext(ctx).Where(q.TaskRequest.RequestID.Eq(req.RequestId)).Count()
	if err != nil || count != 0 {
		t.Fatalf("登记失败后仍占用请求号 %d %v", count, err)
	}
}
