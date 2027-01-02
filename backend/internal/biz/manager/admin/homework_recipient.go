package admin

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// HomeworkRecipientCase 作业接收业务。
type HomeworkRecipientCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewHomeworkRecipientCase 创建作业接收业务实例。
func NewHomeworkRecipientCase(baseCase *biz.BaseCase, store *data.Data) *HomeworkRecipientCase {
	return &HomeworkRecipientCase{BaseCase: baseCase, store: store}
}

// PageRecipients 查询筛选后的名单与历次交卷信息。
func (c *HomeworkRecipientCase) PageRecipients(ctx context.Context, req *adminv1.PageRecipientsRequest) (*adminv1.PageRecipientsResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var h *models.HomeworkTask
	h, err = s.Homework(ctx, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	return homeworkRecipients(ctx, s, h, req, false)
}

// RemindRecipients 只允许催交本作业尚未提交的指定记录。
func (c *HomeworkRecipientCase) RemindRecipients(ctx context.Context, req *adminv1.RemindRecipientsRequest) (*adminv1.RemindRecipientsResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var h *models.HomeworkTask
	out := &adminv1.RemindRecipientsResponse{}
	var version int32
	_, version, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_TASK, func(q *query.Query) error {
		h, err = s.Homework(ctx, q, req.Id, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if h.Status != 2 {
			return 0, 0, assessment.Closed()
		}
		r := q.HomeworkRecipient
		var rows []*models.HomeworkRecipient
		rows, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(h.ID), r.ID.In(req.RecipientIds...), r.Status.In(3, 4, 5)).Find()
		if err != nil {
			return 0, 0, err
		}
		if len(rows) != len(req.RecipientIds) || len(rows) == 0 {
			return 0, 0, relations.Invalid("仅可提醒待交、重交或订正的学生")
		}
		ids := map[int64]int64{}
		for _, row := range rows {
			ids[row.RosterID] = row.ID
		}
		h.Revision++
		h.UpdatedBy = s.UserID
		if err = q.HomeworkTask.WithContext(ctx).Save(h); err != nil {
			return 0, 0, err
		}
		out.NotifyCount, out.OfflineCount, err = s.Notify(ctx, q, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, ids, h.Revision, commonv1.TaskEventKind_TASK_EVENT_KIND_HOMEWORK_REMINDER)
		return h.ID, h.Revision, err
	})
	if err != nil {
		return nil, err
	}
	if out.NotifyCount+out.OfflineCount == 0 {
		r := s.Q.HomeworkRecipient
		var rows []*models.HomeworkRecipient
		rows, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(h.ID), r.ID.In(req.RecipientIds...)).Find()
		if err != nil {
			return nil, err
		}
		ids := map[int64]int64{}
		for _, row := range rows {
			ids[row.RosterID] = row.ID
		}
		out.NotifyCount, out.OfflineCount, err = s.Notify(ctx, s.Q, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, ids, version, 0)
	}
	return out, err
}

// ReturnHomework 保留原轮次，重交和订正开启不同用途的新轮次。
func (c *HomeworkRecipientCase) ReturnHomework(ctx context.Context, req *adminv1.ReturnHomeworkRequest) (*adminv1.ReturnHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	out := &adminv1.ReturnHomeworkResponse{Id: req.Id}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, func(q *query.Query) error {
		src, err = assessment.Load(ctx, q, s.TenantID, 2, req.Id, true)
		if err != nil {
			return err
		}
		return src.Authorize(ctx, q, s, true)
	}, func(q *query.Query) (int64, int32, error) {
		r := src.Recipient
		if src.Home.Status != 2 || r.Revision != req.Revision {
			return 0, 0, assessment.Conflict()
		}
		if req.Correction {
			if r.Status != 6 || len(req.CorrectionSeqs) == 0 {
				return 0, 0, relations.Invalid("须对已评作业指定订正题目")
			}
			var sheet []*assessment.Item
			sheet, err = src.Sheet(ctx, q, nil)
			if err != nil {
				return 0, 0, err
			}
			for _, seq := range req.CorrectionSeqs {
				if seq < 1 || int(seq) > len(sheet) {
					return 0, 0, relations.Invalid("指定订正题序无效")
				}
			}
			var raw []byte
			raw, err = json.Marshal(req.CorrectionSeqs)
			if err != nil {
				return 0, 0, err
			}
			r.Status, r.CorrectionSeqs = 5, string(raw)
		} else {
			if r.Status != 1 || len(req.CorrectionSeqs) != 0 {
				return 0, 0, relations.Invalid("只有已收待批作业可以退回重交")
			}
			a := q.AnswerAttempt
			_, err = a.WithContext(ctx).Where(a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(2), a.SourceID.Eq(r.ID), a.RoundNo.Eq(r.RoundNo), a.Status.Eq(2)).UpdateSimple(a.Status.Value(4), a.Revision.Add(1), a.UpdatedBy.Value(s.UserID))
			if err != nil {
				return 0, 0, err
			}
			r.Status, r.CorrectionSeqs = 4, "[]"
		}
		r.ReturnedReason, r.UpdatedBy = req.Reason, s.UserID
		r.Revision++
		r.RoundNo++
		if err = q.HomeworkRecipient.WithContext(ctx).Save(r); err != nil {
			return 0, 0, err
		}
		_, _, err = s.Notify(ctx, q, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, map[int64]int64{r.RosterID: r.ID}, r.Revision, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION)
		return r.ID, r.Revision, err
	})
	if err != nil {
		return nil, err
	}
	out.Status, out.RoundNo = commonv1.ReceiptStatus(src.Recipient.Status), src.Recipient.RoundNo
	return out, nil
}

// CheckCorrection 评分独立的订正答卷，通过后完成，未通过则发起下一轮。
func (c *HomeworkRecipientCase) CheckCorrection(ctx context.Context, req *adminv1.CheckCorrectionRequest) (*adminv1.CheckCorrectionResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	out := &adminv1.CheckCorrectionResponse{Id: req.Id}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, func(q *query.Query) error {
		src, err = assessment.Load(ctx, q, s.TenantID, 2, req.Id, true)
		if err != nil {
			return err
		}
		return src.Authorize(ctx, q, s, true)
	}, func(q *query.Query) (int64, int32, error) {
		r := src.Recipient
		if r.Revision != req.Revision || r.Status != 2 || r.RoundNo != req.RoundNo || src.Home.Status == 4 {
			return 0, 0, assessment.Conflict()
		}
		if !req.Approve && src.Home.Status != 2 {
			return 0, 0, assessment.Closed()
		}
		var rows []*models.AnswerAttempt
		rows, err = src.Attempts(ctx, q, true)
		if err != nil {
			return 0, 0, err
		}
		if len(rows) == 0 || rows[0].Purpose != 3 || rows[0].Status != 2 || rows[0].RoundNo != r.RoundNo {
			return 0, 0, assessment.Conflict()
		}
		var seqs []int32
		seqs, err = assessment.Corrections(r)
		if err != nil {
			return 0, 0, err
		}
		var results []*adminv1.GradingResult
		verdict := commonv1.AnswerVerdict_ANSWER_VERDICT_CORRECT
		if !req.Approve {
			verdict = commonv1.AnswerVerdict_ANSWER_VERDICT_INCORRECT
		}
		for _, seq := range seqs {
			results = append(results, &adminv1.GradingResult{Seq: seq, Verdict: verdict, Feedback: req.Feedback})
		}
		_, err = src.Grade(ctx, q, rows[0], s.UserID, 2, nil, results, req.Feedback, "")
		if err != nil {
			return 0, 0, err
		}
		if !req.Approve {
			r.Status = 5
			r.RoundNo++
		}
		r.ReturnedReason = req.Feedback
		if err = q.HomeworkRecipient.WithContext(ctx).Save(r); err != nil {
			return 0, 0, err
		}
		_, _, err = s.Notify(ctx, q, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, map[int64]int64{r.RosterID: r.ID}, r.Revision, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION)
		return r.ID, r.Revision, err
	})
	if err != nil {
		return nil, err
	}
	out.Status, out.RoundNo = commonv1.ReceiptStatus(src.Recipient.Status), src.Recipient.RoundNo
	return out, nil
}

// homeworkRecipients 在家长关联状态筛选完成后再分页，打印名单不含分数。
func homeworkRecipients(ctx context.Context, s *assessment.Scope, h *models.HomeworkTask, req *adminv1.PageRecipientsRequest, printAll bool) (*adminv1.PageRecipientsResponse, error) {
	r, u := s.Q.HomeworkRecipient, s.Q.ClassroomStudent
	d := r.WithContext(ctx).Select(r.ALL).Join(u, u.TenantID.Eq(s.TenantID), u.ID.EqCol(r.RosterID)).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(h.ID))
	if req.Status != nil {
		d = d.Where(r.Status.Eq(int32(req.GetStatus())))
	}
	if req.Name != "" {
		d = d.Where(u.DisplayName.Like("%" + req.Name + "%"))
	}
	rows, err := d.Order(u.RosterNo, r.ID).Find()
	if err != nil {
		return nil, err
	}
	out := &adminv1.PageRecipientsResponse{}
	if len(rows) == 0 {
		return out, nil
	}
	var ids []int64
	for _, row := range rows {
		ids = append(ids, row.RosterID)
	}
	var parents map[int64][]int64
	parents, err = s.Parents(ctx, s.Q, ids)
	if err != nil {
		return nil, err
	}
	if req.Linked != nil {
		rows = slices.DeleteFunc(rows, func(row *models.HomeworkRecipient) bool { return (len(parents[row.RosterID]) > 0) != req.GetLinked() })
	}
	out.Total = int64(len(rows))
	if !printAll {
		offset, limit := assessment.Page(req.GetPageNum(), req.GetPageSize())
		rows = rows[min(offset, len(rows)):min(offset+limit, len(rows))]
	}
	var roster []*models.ClassroomStudent
	roster, err = u.WithContext(ctx).Where(u.TenantID.Eq(s.TenantID), u.ID.In(ids...)).Find()
	if err != nil {
		return nil, err
	}
	names := map[int64]*models.ClassroomStudent{}
	for _, item := range roster {
		names[item.ID] = item
	}
	for _, row := range rows {
		student := names[row.RosterID]
		if student == nil {
			continue
		}
		entry := &adminv1.HomeworkRecipient{Id: row.ID, HomeworkId: h.ID, RosterId: row.RosterID, Status: commonv1.ReceiptStatus(row.Status), RoundNo: row.RoundNo, FirstSubmittedAt: assessment.Time(row.FirstSubmittedAt), LastSubmittedAt: assessment.Time(row.LastSubmittedAt), Revision: row.Revision, Name: student.DisplayName, StudentNo: student.RosterNo, Linked: len(parents[row.RosterID]) > 0, Overdue: row.FirstSubmittedAt == nil && time.Now().After(h.DueAt) || row.FirstSubmittedAt != nil && row.FirstSubmittedAt.After(h.DueAt)}
		out.Items = append(out.Items, entry)
		if printAll {
			continue
		}
		entry.ReturnedReason = row.ReturnedReason
		entry.CorrectionSeqs, err = assessment.Corrections(row)
		if err != nil {
			return nil, err
		}
		src := &assessment.Source{TenantID: s.TenantID, ID: row.ID, Kind: 2}
		var attempts []*models.AnswerAttempt
		attempts, err = src.Attempts(ctx, s.Q, false)
		if err != nil {
			return nil, err
		}
		for _, a := range attempts {
			if a.Status != 2 && a.Status != 3 {
				continue
			}
			entry.AttemptIds = append(entry.AttemptIds, a.ID)
			if entry.AttemptId == 0 {
				entry.AttemptId, entry.Channel, entry.GradingVersion = a.ID, commonv1.SubmissionChannel(a.Channel), a.GradingVersion
			}
			// 最新轮次用于复核，成绩只取最近一次已终评的非订正答卷。
			if entry.TotalScore == nil && a.Purpose != 3 && a.Status == 3 {
				entry.TotalScore = &a.TotalScore
			}
		}
	}
	return out, nil
}
