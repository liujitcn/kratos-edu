package admin

import (
	"context"
	"encoding/json"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen"
)

// AnswerAttemptCase 答卷登记业务。
type AnswerAttemptCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewAnswerAttemptCase 创建答卷登记业务实例。
func NewAnswerAttemptCase(baseCase *biz.BaseCase, store *data.Data) *AnswerAttemptCase {
	return &AnswerAttemptCase{BaseCase: baseCase, store: store}
}

// RecordPaperBatch 每名学生独立事务，失败不覆盖其他人的成功收取。
func (c *AnswerAttemptCase) RecordPaperBatch(ctx context.Context, req *adminv1.RecordPaperBatchRequest) (*adminv1.RecordPaperBatchResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	out := &adminv1.RecordPaperBatchResponse{}
	for _, item := range req.Items {
		result := &adminv1.PaperRecordResult{Task: item.Task, RequestId: item.RequestId}
		err = c.record(ctx, s, item, result)
		if err != nil {
			result.Reason = "收取失败，请刷新后重试"
			if status := errors.FromError(err); status.Code < 500 {
				result.Reason = status.Message
			}
		} else {
			result.Success = true
		}
		out.Items = append(out.Items, result)
	}
	return out, nil
}

// record 未交只记录处理结果，批改数据与答卷在同一事务写入。
func (c *AnswerAttemptCase) record(ctx context.Context, s *assessment.Scope, item *adminv1.PaperRecord, result *adminv1.PaperRecordResult) error {
	kind, id := assessment.Reference(item.Task)
	if kind != 2 && kind != 3 {
		return assessment.Denied()
	}
	target := commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT
	if item.Receipt == 1 {
		if kind == 2 {
			target = commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT
		} else {
			target = commonv1.ResourceKind_RESOURCE_KIND_EXAM_CANDIDATE
		}
	}
	var src *assessment.Source
	var err error
	var resultID int64
	resultID, result.Revision, err = s.Once(ctx, item, target, func(q *query.Query) error {
		src, err = assessment.Load(ctx, q, s.TenantID, kind, id, true)
		if err != nil {
			return err
		}
		if err = src.Authorize(ctx, q, s, true); err != nil {
			return err
		}
		if kind == 3 && src.Exam.Mode != 1 {
			return relations.Invalid("在线考试不可纸质登记")
		}
		var rows []*models.AnswerAttempt
		rows, err = src.Attempts(ctx, q, true)
		if err != nil {
			return err
		}
		for _, old := range rows {
			if old.RoundNo == item.RoundNo {
				result.AttemptId = old.ID
				result.Channel = commonv1.SubmissionChannel(old.Channel)
				result.SubmittedAt = assessment.Time(old.SubmittedAt)
			}
		}
		return nil
	}, func(q *query.Query) (int64, int32, error) {
		if result.AttemptId != 0 {
			return 0, 0, assessment.Submitted()
		}
		if item.Receipt == 1 {
			if item.TotalScore != nil || len(item.ItemResults) > 0 || item.Comment != "" {
				return 0, 0, relations.Invalid("未交不得登记评分")
			}
			if kind == 2 {
				if src.Recipient.Status == 7 || src.Home.Status != 2 || src.Recipient.RoundNo != item.RoundNo || src.Recipient.Revision != item.Revision {
					return 0, 0, assessment.Conflict()
				}
				return id, src.Recipient.Revision, nil
			}
			if src.Candidate.Status == 6 || src.Candidate.Revision != item.Revision || src.Candidate.UsedAttempts != 0 || item.RoundNo != 1 {
				return 0, 0, assessment.Conflict()
			}
			src.Candidate.Status = 5
			src.Candidate.UpdatedBy = s.UserID
			src.Candidate.Revision++
			err = q.ExamCandidate.WithContext(ctx).Save(src.Candidate)
			return id, src.Candidate.Revision, err
		}
		if item.Receipt != 2 {
			return 0, 0, relations.Invalid("收取结果无效")
		}
		var a *models.AnswerAttempt
		a, err = src.Receive(ctx, q, s.UserID, item.RoundNo, item.Revision, 4)
		if err != nil {
			return 0, 0, err
		}
		if item.TotalScore != nil || len(item.ItemResults) > 0 || item.Comment != "" {
			if a.Purpose == 3 {
				return 0, 0, relations.Invalid("订正交回后请单独复核")
			}
			_, err = src.Grade(ctx, q, a, s.UserID, 2, item.TotalScore, item.ItemResults, item.Comment, "")
			if err != nil {
				return 0, 0, err
			}
		}
		if kind == 2 {
			return a.ID, src.Recipient.Revision, nil
		}
		return a.ID, src.Candidate.Revision, nil
	})
	if err != nil {
		return err
	}
	if item.Receipt == 2 {
		a := s.Q.AnswerAttempt
		var row *models.AnswerAttempt
		row, err = a.WithContext(ctx).Where(a.TenantID.Eq(s.TenantID), a.ID.Eq(resultID)).First()
		if err != nil {
			return err
		}
		result.AttemptId = row.ID
		result.Channel = commonv1.SubmissionChannel(row.Channel)
		result.SubmittedAt = assessment.Time(row.SubmittedAt)
	}
	return nil
}

// PageGradingQueue 先分别按作业和考试过滤授权，再合并查询答卷分页。
func (c *AnswerAttemptCase) PageGradingQueue(ctx context.Context, req *adminv1.PageGradingQueueRequest) (*adminv1.PageGradingQueueResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	if req.HomeworkId != nil && req.SessionId != nil {
		return nil, relations.Invalid("请只选择作业或考试")
	}
	q := s.Q
	a, r, h, e, p, k, u, m, t, b := q.AnswerAttempt, q.HomeworkRecipient, q.HomeworkTask, q.ExamSession, q.ExamPaper, q.ExamCandidate, q.ClassroomStudent, q.ClassroomMember, q.ClassroomTeacherSubject, q.ClassroomInfo
	hw := r.WithContext(ctx).Select(r.ID).Join(h, h.DeletedAt.EqCol(r.DeletedAt), h.ID.EqCol(r.HomeworkID), h.TenantID.Eq(s.TenantID)).
		Join(u, u.DeletedAt.EqCol(r.DeletedAt), u.TenantID.Eq(s.TenantID), u.ID.EqCol(r.RosterID)).Join(b, b.DeletedAt.EqCol(r.DeletedAt), b.TenantID.Eq(s.TenantID), b.ID.EqCol(h.ClassroomID), b.Status.Eq(1)).
		Join(m, m.DeletedAt.EqCol(r.DeletedAt), m.TenantID.Eq(s.TenantID), m.ClassroomID.EqCol(h.ClassroomID), m.TeacherID.Eq(s.UserID), m.Status.Eq(1), m.ActiveSlot.Eq(1), m.LeftAt.IsNull()).
		Join(t, t.DeletedAt.EqCol(r.DeletedAt), t.TenantID.Eq(s.TenantID), t.MemberID.EqCol(m.ID), t.SubjectID.EqCol(h.SubjectID), t.ActiveSlot.Eq(1), t.RevokedAt.IsNull()).
		Where(r.TenantID.Eq(s.TenantID), r.ID.EqCol(a.SourceID), a.SourceKind.Eq(2))
	ex := k.WithContext(ctx).Select(k.ID).Join(e, e.DeletedAt.EqCol(k.DeletedAt), e.ID.EqCol(k.SessionID), e.TenantID.Eq(s.TenantID)).Join(p, p.DeletedAt.EqCol(k.DeletedAt), p.ID.EqCol(e.PaperID), p.TenantID.Eq(s.TenantID)).
		Join(u, u.DeletedAt.EqCol(k.DeletedAt), u.TenantID.Eq(s.TenantID), u.ID.EqCol(k.RosterID)).Join(b, b.DeletedAt.EqCol(k.DeletedAt), b.TenantID.Eq(s.TenantID), b.ID.EqCol(e.ClassroomID), b.Status.Eq(1)).
		Join(m, m.DeletedAt.EqCol(k.DeletedAt), m.TenantID.Eq(s.TenantID), m.ClassroomID.EqCol(e.ClassroomID), m.TeacherID.Eq(s.UserID), m.Status.Eq(1), m.ActiveSlot.Eq(1), m.LeftAt.IsNull()).
		Join(t, t.DeletedAt.EqCol(k.DeletedAt), t.TenantID.Eq(s.TenantID), t.MemberID.EqCol(m.ID), t.SubjectID.EqCol(p.SubjectID), t.ActiveSlot.Eq(1), t.RevokedAt.IsNull()).
		Where(k.TenantID.Eq(s.TenantID), k.ID.EqCol(a.SourceID), a.SourceKind.Eq(3))
	if req.ClassroomId != nil {
		hw = hw.Where(h.ClassroomID.Eq(req.GetClassroomId()))
		ex = ex.Where(e.ClassroomID.Eq(req.GetClassroomId()))
	}
	if req.SubjectId != nil {
		hw = hw.Where(h.SubjectID.Eq(req.GetSubjectId()))
		ex = ex.Where(p.SubjectID.Eq(req.GetSubjectId()))
	}
	if req.Name != "" {
		hw = hw.Where(u.DisplayName.Like("%" + req.Name + "%"))
		ex = ex.Where(u.DisplayName.Like("%" + req.Name + "%"))
	}
	d := a.WithContext(ctx).Where(a.TenantID.Eq(s.TenantID), a.Status.In(2, 3))
	switch {
	case req.HomeworkId != nil:
		d = d.Where(gen.Exists(hw.Where(h.ID.Eq(req.GetHomeworkId()))))
	case req.SessionId != nil:
		d = d.Where(gen.Exists(ex.Where(e.ID.Eq(req.GetSessionId()))))
	default:
		d = d.Where(a.WithContext(ctx).Where(gen.Exists(hw)).Or(gen.Exists(ex)))
	}
	if req.Channel != nil {
		d = d.Where(a.Channel.Eq(int32(req.GetChannel())))
	}
	if req.Status != nil {
		d = d.Where(a.Status.Eq(int32(req.GetStatus())))
	}
	out := &adminv1.PageGradingQueueResponse{}
	var rows []*models.AnswerAttempt
	rows, out.Total, err = d.Order(a.SubmittedAt.Desc(), a.ID.Desc()).FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var src *assessment.Source
		src, err = assessment.Load(ctx, q, s.TenantID, row.SourceKind, row.SourceID, false)
		if err != nil {
			return nil, err
		}
		var info *adminv1.GradingAttempt
		info, err = gradingInfo(ctx, s, src, row)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, info)
	}
	return out, nil
}

// GetGradingSheet 查询作答、受保护附件和历次评分。
func (c *AnswerAttemptCase) GetGradingSheet(ctx context.Context, req *adminv1.GetGradingSheetRequest) (*adminv1.GetGradingSheetResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	var a *models.AnswerAttempt
	src, a, err = assessment.LookupAttempt(ctx, s.Q, s, req.Id, true, false)
	if err != nil {
		return nil, err
	}
	if a.Status == 1 {
		return nil, assessment.Denied()
	}
	out := &adminv1.GetGradingSheetResponse{}
	out.Attempt, err = gradingInfo(ctx, s, src, a)
	if err != nil {
		return nil, err
	}
	var items []*assessment.Item
	items, err = src.Sheet(ctx, s.Q, a)
	if err != nil {
		return nil, err
	}
	var saved map[int32]*models.AnswerItem
	var answers map[int32][]string
	saved, answers, err = assessment.Responses(ctx, s.Q, a)
	if err != nil {
		return nil, err
	}
	for _, item := range assessment.Teaching(items, true) {
		question := &adminv1.GradingQuestion{Question: item, Response: answers[item.Seq]}
		if result := saved[item.Seq]; result != nil && result.Verdict > 0 {
			question.Result = &adminv1.GradingResult{Seq: item.Seq, Verdict: commonv1.AnswerVerdict(result.Verdict), Score: &result.Score, Feedback: result.Feedback}
		}
		out.Items = append(out.Items, question)
	}
	f := s.Q.AnswerAttachment
	var files []*models.AnswerAttachment
	files, err = f.WithContext(ctx).Where(f.TenantID.Eq(s.TenantID), f.AttemptID.Eq(a.ID)).Order(f.SortNo).Find()
	if err != nil {
		return nil, err
	}
	for _, row := range files {
		var url string
		_, url, err = assessment.Photo(ctx, s.Q, c.BaseCase, s.TenantID, row.UploadedBy, src.ID, row.FileID, "")
		if err != nil {
			return nil, err
		}
		out.Attachments = append(out.Attachments, &adminv1.GradingAttachment{FileId: row.FileID, SortNo: row.SortNo, Url: url})
	}
	g := s.Q.AnswerGrading
	var versions []*models.AnswerGrading
	versions, err = g.WithContext(ctx).Where(g.TenantID.Eq(s.TenantID), g.AttemptID.Eq(a.ID)).Order(g.VersionNo.Desc()).Find()
	if err != nil {
		return nil, err
	}
	for _, row := range versions {
		entry := &adminv1.GradingHistory{VersionNo: row.VersionNo, Method: commonv1.GradingMethod(row.Method), GraderId: row.GraderID, TotalScore: &row.TotalScore, Comment: row.Comment, ChangeReason: row.ChangeReason, GradedAt: assessment.Time(&row.GradedAt)}
		if err = json.Unmarshal([]byte(row.ItemResults), &entry.ItemResults); err != nil {
			return nil, err
		}
		out.History = append(out.History, entry)
	}
	return out, nil
}

// gradingInfo 将个人资格、任务主键和版本分别映射到批改列表。
func gradingInfo(ctx context.Context, s *assessment.Scope, src *assessment.Source, a *models.AnswerAttempt) (*adminv1.GradingAttempt, error) {
	r := s.Q.ClassroomStudent
	student, err := r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.ID.Eq(src.RosterID)).First()
	if err != nil {
		return nil, err
	}
	out := &adminv1.GradingAttempt{Id: a.ID, SourceKind: commonv1.TaskKind(a.SourceKind), SourceId: a.SourceID, RoundNo: a.RoundNo, Purpose: commonv1.AttemptPurpose(a.Purpose), Channel: commonv1.SubmissionChannel(a.Channel), Status: commonv1.AttemptStatus(a.Status), SubmittedAt: assessment.Time(a.SubmittedAt), GradingVersion: a.GradingVersion, Revision: a.Revision, ClassroomId: src.ClassroomID, SubjectId: src.SubjectID, Name: student.DisplayName}
	if src.Kind == 2 {
		out.Title, out.TaskId, out.SourceRevision = src.Home.Title, src.Home.ID, src.Recipient.Revision
	} else {
		out.Title, out.TaskId, out.SourceRevision = src.Exam.Title, src.Exam.ID, src.Candidate.Revision
	}
	if a.Status == 3 {
		out.TotalScore = &a.TotalScore
	}
	return out, nil
}
