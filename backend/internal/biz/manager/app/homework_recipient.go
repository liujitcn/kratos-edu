package app

import (
	"context"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// HomeworkRecipientCase 学生作业业务。
type HomeworkRecipientCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewHomeworkRecipientCase 创建学生作业业务实例。
func NewHomeworkRecipientCase(baseCase *biz.BaseCase, store *data.Data) *HomeworkRecipientCase {
	return &HomeworkRecipientCase{BaseCase: baseCase, store: store}
}

// PageChildHomework 先按当前孩子的有效家校关联过滤，再统计和分页。
func (c *HomeworkRecipientCase) PageChildHomework(ctx context.Context, req *appv1.PageChildHomeworkRequest) (*appv1.PageChildHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var ids []int64
	ids, err = s.ChildRosters(ctx, req.StudentId)
	if err != nil {
		return nil, err
	}
	out := &appv1.PageChildHomeworkResponse{}
	if len(ids) == 0 {
		return out, nil
	}
	r, h := s.Q.HomeworkRecipient, s.Q.HomeworkTask
	d := r.WithContext(ctx).Select(r.ALL).Join(h, h.DeletedAt.EqCol(r.DeletedAt), h.ID.EqCol(r.HomeworkID), h.TenantID.Eq(s.TenantID), h.Status.Neq(1)).Where(r.TenantID.Eq(s.TenantID), r.RosterID.In(ids...), r.Status.Neq(7))
	if req.Status != nil {
		d = d.Where(r.Status.Eq(int32(req.GetStatus())))
	}
	if req.SubjectId != nil {
		d = d.Where(h.SubjectID.Eq(req.GetSubjectId()))
	}
	if req.ClassroomId != nil {
		d = d.Where(h.ClassroomID.Eq(req.GetClassroomId()))
	}
	if req.Date != nil {
		var loc *time.Location
		loc, err = familyLocation(ctx, s, req.StudentId)
		if err != nil {
			return nil, err
		}
		var start, end time.Time
		start, end, err = assessment.DateRange(req.GetDate(), loc)
		if err != nil {
			return nil, err
		}
		d = d.Where(h.DueAt.Gte(start), h.DueAt.Lt(end))
	}
	var rows []*models.HomeworkRecipient
	rows, out.Total, err = d.Order(h.DueAt, r.ID).FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var src *assessment.Source
		src, err = assessment.Load(ctx, s.Q, s.TenantID, 2, row.ID, false)
		if err != nil {
			return nil, err
		}
		var info *appv1.ChildHomework
		info, err = childHomework(src)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, info)
	}
	return out, nil
}

// GetChildHomework 查看当前轮题面，历史结果只展示已收取且可见的部分。
func (c *HomeworkRecipientCase) GetChildHomework(ctx context.Context, req *appv1.GetChildHomeworkRequest) (*appv1.GetChildHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, false)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	src, err = assessment.Load(ctx, s.Q, s.TenantID, 2, req.Id, false)
	if err != nil {
		return nil, err
	}
	if err = src.Authorize(ctx, s.Q, s, false); err != nil {
		return nil, err
	}
	out := &appv1.GetChildHomeworkResponse{}
	out.Homework, err = childHomework(src)
	if err != nil {
		return nil, err
	}
	var sheet []*assessment.Item
	sheet, err = src.Sheet(ctx, s.Q, nil)
	if err != nil {
		return nil, err
	}
	for _, item := range sheet {
		out.Items = append(out.Items, item.Study(nil))
	}
	var rows []*models.AnswerAttempt
	rows, err = src.Attempts(ctx, s.Q, false)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		if a.Status != 2 && a.Status != 3 {
			continue
		}
		out.AttemptIds = append(out.AttemptIds, a.ID)
		if out.Feedback == nil {
			out.Feedback, err = src.Feedback(ctx, s.Q, s, a)
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// childHomework 根据服务器时间计算逾期状态与提交动作。
func childHomework(src *assessment.Source) (*appv1.ChildHomework, error) {
	h, r := src.Home, src.Recipient
	seqs, err := assessment.Corrections(r)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	_, _, _, err = src.Round(now, false, nil)
	out := &appv1.ChildHomework{Id: r.ID, HomeworkId: h.ID, ClassroomId: h.ClassroomID, SubjectId: h.SubjectID, Title: h.Title, Instructions: h.Instructions, DueAt: assessment.Time(&h.DueAt), AllowLate: h.AllowLate, RequireCorrection: h.RequireCorrection, Status: commonv1.ReceiptStatus(r.Status), RoundNo: r.RoundNo, SubmittedAt: assessment.Time(r.LastSubmittedAt), ReturnedReason: r.ReturnedReason, CorrectionSeqs: seqs, Revision: r.Revision, CanSubmit: err == nil, Overdue: r.FirstSubmittedAt == nil && now.After(h.DueAt) || r.FirstSubmittedAt != nil && r.FirstSubmittedAt.After(h.DueAt)}
	if h.EstimatedMinutes > 0 {
		out.EstimatedMinutes = &h.EstimatedMinutes
	}
	return out, nil
}
