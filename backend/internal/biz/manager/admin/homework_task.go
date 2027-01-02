package admin

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// HomeworkTaskCase 作业任务业务。
type HomeworkTaskCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewHomeworkTaskCase 创建作业任务业务实例。
func NewHomeworkTaskCase(baseCase *biz.BaseCase, store *data.Data) *HomeworkTaskCase {
	return &HomeworkTaskCase{BaseCase: baseCase, store: store}
}

// PageHomework 先按有效任教关系过滤，再统计提交和批改进度。
func (c *HomeworkTaskCase) PageHomework(ctx context.Context, req *adminv1.PageHomeworkRequest) (*adminv1.PageHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	h, m, t, b := s.Q.HomeworkTask, s.Q.ClassroomMember, s.Q.ClassroomTeacherSubject, s.Q.ClassroomInfo
	d := h.WithContext(ctx).Select(h.ALL).Join(b, b.DeletedAt.EqCol(h.DeletedAt), b.TenantID.Eq(s.TenantID), b.ID.EqCol(h.ClassroomID), b.Status.Eq(1)).
		Join(m, m.DeletedAt.EqCol(h.DeletedAt), m.TenantID.Eq(s.TenantID), m.ClassroomID.EqCol(h.ClassroomID), m.TeacherID.Eq(s.UserID), m.Status.Eq(1), m.ActiveSlot.Eq(1), m.LeftAt.IsNull()).
		Join(t, t.DeletedAt.EqCol(h.DeletedAt), t.TenantID.Eq(s.TenantID), t.MemberID.EqCol(m.ID), t.SubjectID.EqCol(h.SubjectID), t.ActiveSlot.Eq(1), t.RevokedAt.IsNull()).Where(h.TenantID.Eq(s.TenantID))
	if req.ClassroomId != nil {
		d = d.Where(h.ClassroomID.Eq(req.GetClassroomId()))
	}
	if req.SubjectId != nil {
		d = d.Where(h.SubjectID.Eq(req.GetSubjectId()))
	}
	if req.Status != nil {
		d = d.Where(h.Status.Eq(int32(req.GetStatus())))
	}
	if req.Date != nil {
		var start, end time.Time
		start, end, err = assessment.DateRange(req.GetDate(), time.Local)
		if err != nil {
			return nil, err
		}
		d = d.Where(h.DueAt.Gte(start), h.DueAt.Lt(end))
	}
	out := &adminv1.PageHomeworkResponse{}
	var rows []*models.HomeworkTask
	rows, out.Total, err = d.Order(h.DueAt.Desc(), h.ID.Desc()).FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var info *adminv1.Homework
		info, _, err = homeworkInfo(ctx, s, row)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, info)
	}
	return out, nil
}

// GetHomework 获取完整题单与已发布名单。
func (c *HomeworkTaskCase) GetHomework(ctx context.Context, req *adminv1.GetHomeworkRequest) (*adminv1.GetHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var h *models.HomeworkTask
	h, err = s.Homework(ctx, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	out := &adminv1.GetHomeworkResponse{}
	out.Homework, out.RosterIds, err = homeworkInfo(ctx, s, h)
	if err != nil {
		return nil, err
	}
	src := &assessment.Source{TenantID: s.TenantID, Kind: 2, Home: h}
	var items []*assessment.Item
	items, err = src.Sheet(ctx, s.Q, nil)
	if err != nil {
		return nil, err
	}
	out.Items = assessment.Teaching(items, true)
	if len(items) > 0 {
		if followup := items[0].Question.Followup; followup != nil {
			out.Homework.FollowupSource = &adminv1.HomeworkFollowupSource{TargetKind: followup.Kind, TargetId: followup.ID, Seq: followup.Seq}
		}
	}
	return out, nil
}

// SaveHomework 新建或更新草稿，发布后不可改题。
func (c *HomeworkTaskCase) SaveHomework(ctx context.Context, req *adminv1.SaveHomeworkRequest) (*adminv1.SaveHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var due time.Time
	due, err = time.Parse(time.RFC3339, req.DueAt)
	if err != nil {
		return nil, relations.Invalid("截止时间无效")
	}
	var row *models.HomeworkTask
	out := &adminv1.SaveHomeworkResponse{Status: 1}
	out.Id, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_TASK, func(q *query.Query) error {
		_, err = relations.Teacher(ctx, q, s.TenantID, s.UserID, req.ClassroomId, req.SubjectId)
		if err != nil {
			return err
		}
		if req.Id != nil {
			row, err = s.Homework(ctx, q, req.GetId(), true)
		}
		return err
	}, func(q *query.Query) (int64, int32, error) {
		b := q.ClassroomInfo
		var classroom *models.ClassroomInfo
		classroom, err = b.WithContext(ctx).Where(b.TenantID.Eq(s.TenantID), b.ID.Eq(req.ClassroomId)).First()
		if err != nil {
			return 0, 0, err
		}
		if row == nil {
			row = &models.HomeworkTask{TenantID: s.TenantID, TeacherID: s.UserID, Status: 1, CreatedBy: s.UserID}
		} else if row.Status != 1 || row.Revision != req.GetRevision() {
			return 0, 0, assessment.Conflict()
		}
		var items []*assessment.Item
		items, _, err = assessment.Freeze(ctx, q, s, req.SubjectId, classroom.GradeID, req.Items)
		if err != nil {
			return 0, 0, err
		}
		if req.FollowupSource != nil {
			err = freezeHomeworkFollowup(ctx, s, q, req, items)
			if err != nil {
				return 0, 0, err
			}
		}
		row.ClassroomID, row.SubjectID, row.Title, row.Instructions = req.ClassroomId, req.SubjectId, req.Title, req.Instructions
		row.EstimatedMinutes, row.DueAt, row.AllowLate, row.RequireCorrection = req.GetEstimatedMinutes(), due.UTC(), req.AllowLate, req.RequireCorrection
		row.Revision++
		row.UpdatedBy = s.UserID
		h, i := q.HomeworkTask, q.HomeworkItem
		if row.ID == 0 {
			err = h.WithContext(ctx).Create(row)
		} else {
			err = h.WithContext(ctx).Save(row)
			if err == nil {
				_, err = i.WithContext(ctx).Where(i.TenantID.Eq(s.TenantID), i.HomeworkID.Eq(row.ID)).Delete()
			}
		}
		if err != nil {
			return 0, 0, err
		}
		var records []*models.HomeworkItem
		for _, item := range items {
			records = append(records, &models.HomeworkItem{TenantID: s.TenantID, HomeworkID: row.ID, Seq: item.Seq, QuestionVersionID: item.QuestionVersionID, RuleID: item.RuleID, Snapshot: item.Snapshot, MaxScore: item.MaxScore, CreatedBy: s.UserID, UpdatedBy: s.UserID})
		}
		err = i.WithContext(ctx).Create(records...)
		return row.ID, row.Revision, err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PublishHomework 固定本次名单并为每名在读学生创建接收记录。
func (c *HomeworkTaskCase) PublishHomework(ctx context.Context, req *adminv1.PublishHomeworkRequest) (*adminv1.PublishHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var row *models.HomeworkTask
	out := &adminv1.PublishHomeworkResponse{Status: 2}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_TASK, func(q *query.Query) error {
		row, err = s.Homework(ctx, q, req.Id, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if row.Status != 1 || row.Revision != req.Revision {
			return 0, 0, assessment.Conflict()
		}
		now := time.Now().UTC()
		if !now.Before(row.DueAt) {
			return 0, 0, assessment.Closed()
		}
		var roster []*models.ClassroomStudent
		roster, err = s.Rosters(ctx, q, row.ClassroomID, req.RosterIds)
		if err != nil {
			return 0, 0, err
		}
		row.Status, row.PublishedAt, row.UpdatedBy = 2, &now, s.UserID
		row.Revision++
		if err = q.HomeworkTask.WithContext(ctx).Save(row); err != nil {
			return 0, 0, err
		}
		var rows []*models.HomeworkRecipient
		for _, r := range roster {
			rows = append(rows, &models.HomeworkRecipient{TenantID: s.TenantID, HomeworkID: row.ID, RosterID: r.ID, Status: 3, RoundNo: 1, CorrectionSeqs: "[]", Revision: 1, CreatedBy: s.UserID, UpdatedBy: s.UserID})
		}
		if err = q.HomeworkRecipient.WithContext(ctx).Create(rows...); err != nil {
			return 0, 0, err
		}
		ids := make(map[int64]int64, len(rows))
		for _, r := range rows {
			ids[r.RosterID] = r.ID
		}
		out.Count = int32(len(rows))
		out.NotifyCount, out.OfflineCount, err = s.Notify(ctx, q, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, ids, 1, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION)
		return row.ID, row.Revision, err
	})
	if err != nil {
		return nil, err
	}
	if out.Count == 0 {
		r := s.Q.HomeworkRecipient
		var rows []*models.HomeworkRecipient
		rows, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(req.Id)).Find()
		if err != nil {
			return nil, err
		}
		ids := make(map[int64]int64, len(rows))
		for _, item := range rows {
			ids[item.RosterID] = item.ID
		}
		out.Count = int32(len(rows))
		out.NotifyCount, out.OfflineCount, err = s.Notify(ctx, s.Q, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_RECIPIENT, ids, 1, 0)
	}
	return out, err
}

// PrintHomework 再次核验任教关系并在名单和题单之间选择一种。
func (c *HomeworkTaskCase) PrintHomework(ctx context.Context, req *adminv1.PrintHomeworkRequest) (*adminv1.PrintHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var h *models.HomeworkTask
	h, err = s.Homework(ctx, s.Q, req.Id, false)
	if err != nil {
		return nil, err
	}
	out := &adminv1.PrintHomeworkResponse{Title: h.Title, Instructions: h.Instructions}
	if req.RosterOnly {
		if req.WithAnswers {
			return nil, relations.Invalid("收取名单不得附带答案")
		}
		var list *adminv1.PageRecipientsResponse
		list, err = homeworkRecipients(ctx, s, h, &adminv1.PageRecipientsRequest{Id: h.ID}, true)
		if err != nil {
			return nil, err
		}
		out.Recipients = list.Items
	} else {
		src := &assessment.Source{TenantID: s.TenantID, Kind: 2, Home: h}
		var sheet []*assessment.Item
		sheet, err = src.Sheet(ctx, s.Q, nil)
		if err != nil {
			return nil, err
		}
		out.Items = assessment.Teaching(sheet, req.WithAnswers)
	}
	return out, nil
}

// ReleaseHomework 独立设置成绩、讲评和家长可见范围。
func (c *HomeworkTaskCase) ReleaseHomework(ctx context.Context, req *adminv1.ReleaseHomeworkRequest) (*adminv1.ReleaseHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var bits int32
	bits, err = assessment.Release(req.ReleaseFlags)
	if err != nil {
		return nil, err
	}
	var h *models.HomeworkTask
	out := &adminv1.ReleaseHomeworkResponse{}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_TASK, func(q *query.Query) error {
		h, err = s.Homework(ctx, q, req.Id, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if h.Revision != req.Revision || h.Status == 1 {
			return 0, 0, assessment.Conflict()
		}
		h.ReleaseFlags, h.UpdatedBy = bits, s.UserID
		h.Revision++
		if err = q.HomeworkTask.WithContext(ctx).Save(h); err != nil {
			return 0, 0, err
		}
		err = task.Event(ctx, q, s.TenantID, s.UserID, commonv1.TaskEventKind_TASK_EVENT_KIND_VISIBILITY_CHANGED, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_TASK, h.ID, h.Revision, 0)
		return h.ID, h.Revision, err
	})
	if err != nil {
		return nil, err
	}
	out.ReleaseFlags = assessment.Flags(h.ReleaseFlags)
	return out, nil
}

// CloseHomework 停止收取时按已保存内容结算无时限答卷，归档时要求所有答卷已处理。
func (c *HomeworkTaskCase) CloseHomework(ctx context.Context, req *adminv1.CloseHomeworkRequest) (*adminv1.CloseHomeworkResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var h *models.HomeworkTask
	out := &adminv1.CloseHomeworkResponse{Id: req.Id}
	_, out.Revision, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_HOMEWORK_TASK, func(q *query.Query) error {
		h, err = s.Homework(ctx, q, req.Id, true)
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if h.Revision != req.Revision || h.Status != 2 && (!req.Archive || h.Status != 3) {
			return 0, 0, assessment.Conflict()
		}
		r, a := q.HomeworkRecipient, q.AnswerAttempt
		// 先锁接收记录再锁答卷，与学生保存、转出及到期收卷使用相同顺序。
		lock := clause.Locking{Strength: "UPDATE"}
		var recipients []*models.HomeworkRecipient
		recipients, err = r.WithContext(ctx).Clauses(lock).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(h.ID), r.Status.In(3, 4, 5)).Order(r.ID).Find()
		if err != nil {
			return 0, 0, err
		}
		if len(recipients) > 0 {
			ids := make([]int64, 0, len(recipients))
			byID := make(map[int64]*models.HomeworkRecipient, len(recipients))
			for _, row := range recipients {
				ids = append(ids, row.ID)
				byID[row.ID] = row
			}
			var attempts []*models.AnswerAttempt
			attempts, err = a.WithContext(ctx).Clauses(lock).Where(a.TenantID.Eq(s.TenantID), a.SourceKind.Eq(2), a.SourceID.In(ids...), a.Status.Eq(1)).Order(a.ID).Find()
			if err != nil {
				return 0, 0, err
			}
			now := time.Now().UTC()
			for _, attempt := range attempts {
				if req.Archive || attempt.DeadlineAt != nil && now.Before(*attempt.DeadlineAt) {
					return 0, 0, errorsx.Conflict("尚有学生在线作答，请待交卷后停止收取")
				}
				src := &assessment.Source{Kind: 2, ID: attempt.SourceID, TenantID: s.TenantID, Home: h, Recipient: byID[attempt.SourceID]}
				if err = src.Settle(ctx, q, attempt, now); err != nil {
					return 0, 0, err
				}
			}
		}
		h.Status = 3
		if req.Archive {
			var count int64
			count, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(h.ID), r.Status.In(1, 2)).Count()
			if err != nil {
				return 0, 0, err
			}
			if count > 0 {
				return 0, 0, errorsx.Conflict("请先完成批改与订正复核")
			}
			h.Status = 4
		}
		h.UpdatedBy = s.UserID
		h.Revision++
		err = q.HomeworkTask.WithContext(ctx).Save(h)
		return h.ID, h.Revision, err
	})
	if err != nil {
		return nil, err
	}
	var info *adminv1.Homework
	info, _, err = homeworkInfo(ctx, s, h)
	if err != nil {
		return nil, err
	}
	out.Status = info.Status
	out.UnfinishedCount = info.RecipientCount - info.GradedCount + info.CorrectionCount
	return out, nil
}

// homeworkInfo 汇总作业进度，不把订正次数重复计算为提交人数。
func homeworkInfo(ctx context.Context, s *assessment.Scope, h *models.HomeworkTask) (*adminv1.Homework, []int64, error) {
	out := &adminv1.Homework{Id: h.ID, ClassroomId: h.ClassroomID, SubjectId: h.SubjectID, TeacherId: h.TeacherID, Title: h.Title, Instructions: h.Instructions, DueAt: assessment.Time(&h.DueAt), AllowLate: h.AllowLate, RequireCorrection: h.RequireCorrection, Status: commonv1.HomeworkStatus(h.Status), PublishedAt: assessment.Time(h.PublishedAt), ReleaseFlags: assessment.Flags(h.ReleaseFlags), Revision: h.Revision}
	if h.EstimatedMinutes != 0 {
		out.EstimatedMinutes = &h.EstimatedMinutes
	}
	r := s.Q.HomeworkRecipient
	rows, err := r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.HomeworkID.Eq(h.ID), r.Status.Neq(7)).Order(r.ID).Find()
	if err != nil {
		return nil, nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.RosterID)
		out.RecipientCount++
		if row.FirstSubmittedAt != nil {
			out.SubmittedCount++
		}
		if row.Status == 5 || row.Status == 2 {
			out.CorrectionCount++
		}
		if row.Status == 6 || row.Status == 5 || row.Status == 2 {
			out.GradedCount++
		}
	}
	return out, ids, nil
}

// freezeHomeworkFollowup 复核原题的班级和任教学科，冻结与原题同知识点的不同题目。
func freezeHomeworkFollowup(ctx context.Context, s *assessment.Scope, q *query.Query, req *adminv1.SaveHomeworkRequest, items []*assessment.Item) error {
	link := req.FollowupSource
	source := &assessment.Source{TenantID: s.TenantID}
	var err error
	switch link.TargetKind {
	case commonv1.ReportTargetKind_REPORT_TARGET_KIND_HOMEWORK:
		source.Kind = 2
		source.Home, err = s.Homework(ctx, q, link.TargetId, false)
		if err != nil {
			return err
		}
		if source.Home.ClassroomID != req.ClassroomId || source.Home.SubjectID != req.SubjectId || source.Home.Status == 1 {
			return assessment.Denied()
		}
	case commonv1.ReportTargetKind_REPORT_TARGET_KIND_EXAM:
		source.Kind = 3
		var paper *models.ExamPaper
		source.Exam, paper, err = s.Exam(ctx, q, link.TargetId, false)
		if err != nil {
			return err
		}
		if source.Exam.ClassroomID != req.ClassroomId || paper.SubjectID != req.SubjectId || source.Exam.Status == 1 {
			return assessment.Denied()
		}
	default:
		return errorsx.WithMessageKey(errorsx.InvalidArgument("同类再练来源无效"), "manager.homework.error.followup_source", nil)
	}
	var original []*assessment.Item
	original, err = source.Sheet(ctx, q, nil)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(original, func(item *assessment.Item) bool { return item.Seq == link.Seq })
	if index < 0 {
		return errorsx.WithMessageKey(errorsx.InvalidArgument("同类再练来源无效"), "manager.homework.error.followup_source", nil)
	}
	old := original[index]
	var versions []int64
	for _, item := range items {
		if item.Question.Stem == old.Question.Stem ||
			!slices.ContainsFunc(item.Question.PointIDs, func(id int64) bool { return slices.Contains(old.Question.PointIDs, id) }) {
			return errorsx.WithMessageKey(errorsx.InvalidArgument("同类再练必须选择与原题共享知识点的新题"), "manager.homework.error.followup_items", nil)
		}
		if item.QuestionVersionID > 0 {
			versions = append(versions, item.QuestionVersionID)
		}
	}
	if old.QuestionVersionID > 0 && len(versions) > 0 {
		v := q.QuestionVersion
		var version *models.QuestionVersion
		version, err = v.WithContext(ctx).Unscoped().Where(v.TenantID.Eq(s.TenantID), v.ID.Eq(old.QuestionVersionID)).First()
		if err != nil {
			return err
		}
		var duplicates int64
		duplicates, err = v.WithContext(ctx).Where(v.TenantID.Eq(s.TenantID), v.ID.In(versions...), v.QuestionID.Eq(version.QuestionID)).Count()
		if err != nil {
			return err
		}
		if duplicates > 0 {
			return errorsx.WithMessageKey(errorsx.InvalidArgument("同类再练必须选择与原题共享知识点的新题"), "manager.homework.error.followup_items", nil)
		}
	}
	frozen := &question.FollowupSource{Kind: link.TargetKind, ID: link.TargetId, Seq: link.Seq}
	for _, item := range items {
		item.Question.Followup = frozen
		var raw []byte
		raw, err = json.Marshal(item.Question)
		if err != nil {
			return err
		}
		item.Snapshot = string(raw)
	}
	return nil
}
