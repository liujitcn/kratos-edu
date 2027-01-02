//go:build cgo

package admin

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestReminderAndReturn 验证同一接收人的催交和退回即使版本相同，也应独立投递并各自去重。
func TestReminderAndReturn(t *testing.T) {
	ctx, store := teachingStore(t)
	q := store.Query(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	must(q.ClassroomStudentLink.WithContext(ctx).Create(&models.ClassroomStudentLink{ID: 1, ConfirmedAt: now, TenantID: 1, StudentID: 1, RosterID: 1, ActiveSlot: 1}))
	must(q.ClassroomGuardian.WithContext(ctx).Create(&models.ClassroomGuardian{ID: 1, GrantedAt: now, TenantID: 1, LinkID: 1, FamilyGuardianID: 1, GuardianID: 19, ActiveSlot: 1}))
	must(q.FamilyGuardian.WithContext(ctx).Create(&models.FamilyGuardian{ID: 1, GrantedAt: now, TenantID: 1, StudentID: 1, GuardianID: 19, ActiveSlot: 1}))
	must(q.HomeworkTask.WithContext(ctx).Create(&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, SubjectID: 1, Status: 2, Revision: 2, DueAt: now.Add(time.Hour)}))
	r := q.HomeworkRecipient
	must(r.WithContext(ctx).Create(&models.HomeworkRecipient{ID: 1, TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 3, RoundNo: 1, Revision: 1, CorrectionSeqs: "[]"}))
	c := NewHomeworkRecipientCase(&biz.BaseCase{}, store)
	var err error
	for range 2 {
		var result *adminv1.RemindRecipientsResponse
		result, err = c.RemindRecipients(ctx, &adminv1.RemindRecipientsRequest{Id: 1, RecipientIds: []int64{1}, RequestId: "remind"})
		must(err)
		if result.NotifyCount != 1 {
			t.Fatal(result)
		}
	}
	_, err = r.WithContext(ctx).Where(r.ID.Eq(1)).UpdateSimple(r.Status.Value(1), r.Revision.Value(2))
	must(err)
	for range 2 {
		_, err = c.ReturnHomework(ctx, &adminv1.ReturnHomeworkRequest{Id: 1, Revision: 2, Reason: "请重交", RequestId: "return"})
		must(err)
	}
	e := q.TaskEvent
	var events []*models.TaskEvent
	events, err = e.WithContext(ctx).Where(e.RecipientID.Eq(19), e.TargetVersion.Eq(3)).Find()
	must(err)
	if len(events) != 2 || events[0].EventKey == events[1].EventKey {
		t.Fatalf("同版本的通知丢失或重复 %v", events)
	}
}
