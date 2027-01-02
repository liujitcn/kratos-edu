package admin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"github.com/liujitcn/kratos-edu/backend/internal/i18n"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ClassroomStudentCase 管理班级学生业务。
type ClassroomStudentCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewClassroomStudentCase 创建班级学生业务实例。
func NewClassroomStudentCase(base *biz.BaseCase, store *data.Data) *ClassroomStudentCase {
	return &ClassroomStudentCase{BaseCase: base, store: store}
}

// PageRoster 按姓名、编号、在读和家长关联状态分页。
func (c *ClassroomStudentCase) PageRoster(ctx context.Context, req *adminv1.PageRosterRequest) (*adminv1.PageRosterResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	_, err = relations.Teacher(ctx, q, a.TenantId, a.UserId, req.Id, 0)
	if err != nil {
		return nil, err
	}
	s, l, g := q.ClassroomStudent, q.ClassroomStudentLink, q.ClassroomGuardian
	sel := s.WithContext(ctx).Select(s.ALL).Where(s.TenantID.Eq(a.TenantId), s.ClassroomID.Eq(req.Id))
	if req.Status != nil {
		sel = sel.Where(s.Status.Eq(int32(req.GetStatus())))
	}
	if req.RosterNo != "" {
		sel = sel.Where(s.RosterNo.Like("%" + req.RosterNo + "%"))
	}
	if req.DisplayName != "" {
		sel = sel.Where(s.DisplayName.Like("%" + req.DisplayName + "%"))
	}
	if req.Linked != nil {
		sel = sel.LeftJoin(l, l.TenantID.Eq(a.TenantId), l.ClassroomID.Eq(req.Id), l.RosterID.EqCol(s.ID), l.ActiveSlot.Eq(1))
		if req.GetLinked() {
			sel = sel.Where(l.ID.IsNotNull())
		} else {
			sel = sel.Where(l.ID.IsNull())
		}
	}
	offset, size := relations.Page(req.GetPageNum(), req.GetPageSize())
	res := &adminv1.PageRosterResponse{}
	var rows []*models.ClassroomStudent
	rows, res.Total, err = sel.Order(s.RosterNo, s.ID).FindByPage(offset, size)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return res, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	var links []struct {
		RosterID int64
		Count    int32
	}
	err = l.WithContext(ctx).Select(l.RosterID, g.ID.Count().As("count")).Join(g, g.TenantID.Eq(a.TenantId), g.LinkID.EqCol(l.ID), g.ActiveSlot.Eq(1)).Where(l.TenantID.Eq(a.TenantId), l.RosterID.In(ids...), l.ActiveSlot.Eq(1)).Group(l.RosterID).Scan(&links)
	if err != nil {
		return nil, err
	}
	counts := map[int64]int32{}
	for _, link := range links {
		counts[link.RosterID] = link.Count
	}
	for _, row := range rows {
		res.Items = append(res.Items, rosterSummary(row, counts[row.ID]))
	}
	return res, nil
}

// AddRosterStudent 在班内创建独立的在读行。
func (c *ClassroomStudentCase) AddRosterStudent(ctx context.Context, req *adminv1.AddRosterStudentRequest) (*adminv1.AddRosterStudentResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	student := &models.ClassroomStudent{TenantID: a.TenantId, ClassroomID: req.Id, RosterNo: req.RosterNo, DisplayName: req.DisplayName, Status: 1, EnrolledAt: time.Now(), Revision: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, true)
		if err != nil {
			return err
		}
		return q.ClassroomStudent.WithContext(ctx).Create(student)
	})
	if err != nil {
		return nil, rosterError(err)
	}
	return &adminv1.AddRosterStudentResponse{RosterId: student.ID, Revision: student.Revision}, nil
}

// UpdateRosterStudent 修改班内姓名与编号，不修改家庭档案。
func (c *ClassroomStudentCase) UpdateRosterStudent(ctx context.Context, req *adminv1.UpdateRosterStudentRequest) (*adminv1.UpdateRosterStudentResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &adminv1.UpdateRosterStudentResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var row *models.ClassroomStudent
		row, err = managedRoster(ctx, q, a.TenantId, a.UserId, req.Id, req.Revision)
		if err != nil {
			return err
		}
		s, l, g := q.ClassroomStudent, q.ClassroomStudentLink, q.ClassroomGuardian
		row.DisplayName, row.RosterNo, row.Revision = req.DisplayName, req.RosterNo, req.Revision+1
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id)).UpdateSimple(s.DisplayName.Value(req.DisplayName), s.RosterNo.Value(req.RosterNo), s.Revision.Add(1), s.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		var count int64
		count, err = l.WithContext(ctx).Join(g, g.TenantID.Eq(a.TenantId), g.LinkID.EqCol(l.ID), g.ActiveSlot.Eq(1)).Where(l.TenantID.Eq(a.TenantId), l.RosterID.Eq(row.ID), l.ActiveSlot.Eq(1)).Count()
		if err != nil {
			return err
		}
		res.Student = rosterSummary(row, int32(count))
		return nil
	})
	if err != nil {
		return nil, rosterError(err)
	}
	return res, nil
}

// CheckRosterImport 预检私有名单文件，标出错误及重名提醒。
func (c *ClassroomStudentCase) CheckRosterImport(ctx context.Context, req *adminv1.CheckRosterImportRequest) (*adminv1.CheckRosterImportResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	_, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, false)
	if err != nil {
		return nil, err
	}
	return checkRoster(ctx, q, a.TenantId, a.UserId, req.Id, req.FileUrl)
}

// ImportRoster 在班级锁内重新读取同一私有文件并核对预检摘要。
func (c *ClassroomStudentCase) ImportRoster(ctx context.Context, req *adminv1.ImportRosterRequest) (*adminv1.ImportRosterResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &adminv1.ImportRosterResponse{}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = classroomManager(ctx, q, a.TenantId, a.UserId, req.Id, true)
		if err != nil {
			return err
		}
		var check *adminv1.CheckRosterImportResponse
		check, err = checkRoster(ctx, q, a.TenantId, a.UserId, req.Id, req.FileUrl)
		if err != nil {
			return err
		}
		if check.ErrorCount > 0 || check.Checksum != req.Checksum || len(check.Preview) == 0 {
			return relations.Invalid("文件或班内名单已变化，请重新检查")
		}
		rows := make([]*models.ClassroomStudent, 0, len(check.Preview))
		now := time.Now()
		for _, item := range check.Preview {
			rows = append(rows, &models.ClassroomStudent{TenantID: a.TenantId, ClassroomID: req.Id, RosterNo: item.RosterNo, DisplayName: item.DisplayName, Status: 1, EnrolledAt: now, Revision: 1, CreatedBy: a.UserId, UpdatedBy: a.UserId})
		}
		res.CreatedCount = int32(len(rows))
		return q.ClassroomStudent.WithContext(ctx).CreateInBatches(rows, 200)
	})
	if err != nil {
		return nil, rosterError(err)
	}
	return res, nil
}

// TransferOut 转出学生，作废未交作业和在答考试，保留已交答卷、成绩和班内编号。
func (c *ClassroomStudentCase) TransferOut(ctx context.Context, req *adminv1.TransferOutRequest) (*adminv1.TransferOutResponse, error) {
	a, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	res := &adminv1.TransferOutResponse{Id: req.Id, Revision: req.Revision + 1}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		_, err = managedRoster(ctx, q, a.TenantId, a.UserId, req.Id, req.Revision)
		if err != nil {
			return err
		}
		s, l, g, m := q.ClassroomStudent, q.ClassroomStudentLink, q.ClassroomGuardian, q.StudentModeSession
		var grants []*models.ClassroomGuardian
		grants, err = g.WithContext(ctx).Select(g.ALL).Join(l, l.TenantID.Eq(a.TenantId), l.ID.EqCol(g.LinkID), l.RosterID.Eq(req.Id), l.ActiveSlot.Eq(1)).Where(g.TenantID.Eq(a.TenantId), g.ActiveSlot.Eq(1)).Find()
		if err != nil {
			return err
		}
		for _, grant := range grants {
			err = relations.RevokeLink(ctx, q, a.TenantId, a.UserId, grant.ID, "学生已转出")
			if err != nil {
				return err
			}
			res.RevokedCount++
		}
		// 迟交、重交和订正可能没有截止时间，转出时一并结束未交答卷。
		r, attempt := q.HomeworkRecipient, q.AnswerAttempt
		var ids []int64
		err = r.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(r.TenantID.Eq(a.TenantId), r.RosterID.Eq(req.Id), r.Status.In(3, 4, 5)).
			Order(r.ID).Pluck(r.ID, &ids)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			_, err = attempt.WithContext(ctx).Where(attempt.TenantID.Eq(a.TenantId), attempt.SourceKind.Eq(2), attempt.SourceID.In(ids...), attempt.Status.Eq(1)).
				UpdateSimple(attempt.Status.Value(4), attempt.Revision.Add(1), attempt.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
			_, err = r.WithContext(ctx).Where(r.TenantID.Eq(a.TenantId), r.ID.In(ids...)).
				UpdateSimple(r.Status.Value(7), r.Revision.Add(1), r.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
		}
		// 先锁考生资格，避免定时收卷与转出同时改变答卷状态。已交和已评轮次保留。
		candidate := q.ExamCandidate
		var candidateIDs []int64
		err = candidate.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(candidate.TenantID.Eq(a.TenantId), candidate.RosterID.Eq(req.Id), candidate.Status.In(1, 2)).
			Order(candidate.ID).Pluck(candidate.ID, &candidateIDs)
		if err != nil {
			return err
		}
		if len(candidateIDs) > 0 {
			_, err = attempt.WithContext(ctx).Where(attempt.TenantID.Eq(a.TenantId), attempt.SourceKind.Eq(3), attempt.SourceID.In(candidateIDs...), attempt.Status.Eq(1)).
				UpdateSimple(attempt.Status.Value(4), attempt.Revision.Add(1), attempt.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
			_, err = candidate.WithContext(ctx).Where(candidate.TenantID.Eq(a.TenantId), candidate.ID.In(candidateIDs...)).
				UpdateSimple(candidate.Status.Value(6), candidate.Revision.Add(1), candidate.UpdatedBy.Value(a.UserId))
			if err != nil {
				return err
			}
		}
		now := time.Now()
		_, err = m.WithContext(ctx).Where(m.TenantID.Eq(a.TenantId), m.Scope.Eq(2), m.LearnerID.Eq(req.Id), m.ActiveSlot.Eq(1)).UpdateSimple(m.EndedAt.Value(now), m.EndReason.Value(4), m.ActiveSlot.Null(), m.UpdatedBy.Value(a.UserId))
		if err != nil {
			return err
		}
		_, err = s.WithContext(ctx).Where(s.TenantID.Eq(a.TenantId), s.ID.Eq(req.Id)).UpdateSimple(s.Status.Value(2), s.LeftAt.Value(now), s.Revision.Add(1), s.UpdatedBy.Value(a.UserId))
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// managedRoster 先获取所属班级，再按班级、花名册顺序锁定并检查版本。
func managedRoster(ctx context.Context, q *query.Query, tenantID, userID, id int64, revision int32) (*models.ClassroomStudent, error) {
	s := q.ClassroomStudent
	row, err := s.WithContext(ctx).Where(s.TenantID.Eq(tenantID), s.ID.Eq(id), s.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	_, err = classroomManager(ctx, q, tenantID, userID, row.ClassroomID, true)
	if err != nil {
		return nil, err
	}
	row, err = s.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(s.TenantID.Eq(tenantID), s.ID.Eq(id), s.Status.Eq(1)).First()
	if err != nil {
		return nil, relations.AccessError(err)
	}
	if row.Revision != revision {
		return nil, relations.Conflict()
	}
	return row, nil
}

// rosterSummary 以当前有效家长授权数计算线下通知标记。
func rosterSummary(row *models.ClassroomStudent, count int32) *adminv1.RosterStudent {
	item := &adminv1.RosterStudent{Id: row.ID, ClassroomId: row.ClassroomID, RosterNo: row.RosterNo, DisplayName: row.DisplayName, Status: commonv1.ClassroomStudentStatus(row.Status), EnrolledAt: relations.Stamp(row.EnrolledAt), Revision: row.Revision, Linked: count > 0, GuardianCount: count, OfflineNotice: count == 0 && row.Status == 1}
	if row.LeftAt != nil {
		item.LeftAt = relations.Stamp(*row.LeftAt)
	}
	return item
}

// rosterError 班内编号不可复用，包括历史转出记录。
func rosterError(err error) error {
	if errorsx.IsDuplicateKey(err) || errors.Is(err, gorm.ErrDuplicatedKey) {
		return kerrors.Conflict("ROSTER_CONFLICT", "班内编号已使用")
	}
	return err
}

// checkRoster 校验多语言模板，文件、操作者、班级和现有编号共同决定校验摘要。
func checkRoster(ctx context.Context, q *query.Query, tenantID, userID, classroomID int64, url string) (*adminv1.CheckRosterImportResponse, error) {
	if !strings.HasPrefix(url, "/data/edu-roster/") {
		return nil, relations.Invalid("请使用名单导入入口上传的文件")
	}
	rows, err := relations.ReadSheet(ctx, q, tenantID, userID, url)
	if err != nil {
		return nil, err
	}
	s := q.ClassroomStudent
	var records []*models.ClassroomStudent
	records, err = s.WithContext(ctx).Select(s.RosterNo, s.DisplayName).Where(s.TenantID.Eq(tenantID), s.ClassroomID.Eq(classroomID)).Order(s.ID).Find()
	if err != nil {
		return nil, err
	}
	var payload []byte
	payload, err = json.Marshal([]any{tenantID, userID, classroomID, url, rows, records})
	if err != nil {
		return nil, err
	}
	res := &adminv1.CheckRosterImportResponse{Checksum: fmt.Sprintf("%x", sha256.Sum256(payload))}
	if !i18n.MatchesHeader("manager.import.roster_header", rows[0]) {
		res.Issues = []*adminv1.RosterImportIssue{{Row: 1, Column: i18n.Text(ctx, "manager.import.header", nil), Message: i18n.Text(ctx, "manager.import.roster_columns", nil)}}
		res.ErrorCount = 1
		return res, nil
	}
	columns := strings.Split(i18n.Text(ctx, "manager.import.roster_header", nil), ",")
	numbers, names := map[string]bool{}, map[string]bool{}
	for _, record := range records {
		numbers[strings.ToLower(record.RosterNo)] = true
		names[record.DisplayName] = true
	}
	for index, row := range rows[1:] {
		line := int32(index + 2)
		if len(row) != 2 {
			res.Issues = append(res.Issues, &adminv1.RosterImportIssue{Row: line, Column: i18n.Text(ctx, "manager.import.row", nil), Message: i18n.Text(ctx, "manager.import.two_columns", nil)})
			res.ErrorCount++
			continue
		}
		before := res.ErrorCount
		for col, value := range row {
			if strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 64 {
				res.Issues = append(res.Issues, &adminv1.RosterImportIssue{Row: line, Column: columns[col], Message: i18n.Text(ctx, "manager.import.required", nil)})
				res.ErrorCount++
			}
		}
		key := strings.ToLower(row[0])
		if numbers[key] {
			res.Issues = append(res.Issues, &adminv1.RosterImportIssue{Row: line, Column: columns[0], Message: i18n.Text(ctx, "manager.import.duplicate_no", nil)})
			res.ErrorCount++
		}
		numbers[key] = true
		if names[row[1]] {
			res.Issues = append(res.Issues, &adminv1.RosterImportIssue{Row: line, Column: columns[1], Message: i18n.Text(ctx, "manager.import.duplicate_name", nil), Warning: true})
		}
		names[row[1]] = true
		if before == res.ErrorCount {
			res.Preview = append(res.Preview, &adminv1.RosterStudent{ClassroomId: classroomID, RosterNo: row[0], DisplayName: row[1]})
			res.ValidCount++
		}
	}
	return res, nil
}
