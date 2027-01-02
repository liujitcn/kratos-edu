package assessment

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Scope 保存本次请求的登录身份和设备学习范围。
type Scope struct {
	// TenantID 登录租户。
	TenantID int64
	// UserID 成人操作者。
	UserID int64
	// Mode 当前设备上的学生模式。
	Mode *models.StudentModeSession
	// Q 当前事务查询。
	Q     *query.Query
	store *data.Data
}

// Open 读取当前账号与设备状态，成人操作在学生模式下拒绝。
func Open(ctx context.Context, base *biz.BaseCase, store *data.Data, adult bool) (*Scope, error) {
	actor, err := base.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	s := &Scope{TenantID: actor.TenantId, UserID: actor.UserId, store: store, Q: store.Query(ctx)}
	s.Mode, err = relations.Mode(ctx, s.Q, s.TenantID, s.UserID)
	if err != nil {
		return nil, err
	}
	if adult && s.Mode != nil {
		return nil, Denied()
	}
	return s, nil
}

// Once 在同一事务内校验最新授权、登记请求号并应用业务变更。
func (s *Scope) Once(ctx context.Context, req proto.Message, kind commonv1.ResourceKind, authorize func(*query.Query) error, apply func(*query.Query) (int64, int32, error)) (int64, int32, error) {
	var id int64
	var version int32
	var err error
	err = s.store.Transaction(ctx, func(tx context.Context) error {
		q := s.store.Query(tx)
		if err = authorize(q); err != nil {
			return err
		}
		id, version, err = task.Once(ctx, q, s.TenantID, s.UserID, req, kind, func() (int64, int32, error) { return apply(q) })
		return err
	})
	return id, version, err
}

// Homework 查询并核对任教权限。写操作锁定草稿或发布态主表。
func (s *Scope) Homework(ctx context.Context, q *query.Query, id int64, lock bool) (*models.HomeworkTask, error) {
	h := q.HomeworkTask
	d := h.WithContext(ctx).Where(h.TenantID.Eq(s.TenantID), h.ID.Eq(id))
	if lock {
		d = d.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	row, err := d.First()
	if err != nil {
		return nil, Found(err)
	}
	_, err = relations.Teacher(ctx, q, s.TenantID, s.UserID, row.ClassroomID, row.SubjectID)
	return row, err
}

// Exam 查询考试及试卷并核对任教关系。
func (s *Scope) Exam(ctx context.Context, q *query.Query, id int64, lock bool) (*models.ExamSession, *models.ExamPaper, error) {
	e := q.ExamSession
	d := e.WithContext(ctx).Where(e.TenantID.Eq(s.TenantID), e.ID.Eq(id))
	if lock {
		d = d.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	row, err := d.First()
	if err != nil {
		return nil, nil, Found(err)
	}
	p := q.ExamPaper
	dp := p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.ID.Eq(row.PaperID))
	if lock {
		dp = dp.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var paper *models.ExamPaper
	paper, err = dp.First()
	if err != nil {
		return nil, nil, Found(err)
	}
	_, err = relations.Teacher(ctx, q, s.TenantID, s.UserID, row.ClassroomID, paper.SubjectID)
	return row, paper, err
}

// Rosters 校验发布名单均为本班在读学生，空列表表示全班。
func (s *Scope) Rosters(ctx context.Context, q *query.Query, classroomID int64, ids []int64) ([]*models.ClassroomStudent, error) {
	r := q.ClassroomStudent
	d := r.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(r.TenantID.Eq(s.TenantID), r.ClassroomID.Eq(classroomID), r.Status.Eq(1))
	if len(ids) > 0 {
		d = d.Where(r.ID.In(ids...))
	}
	rows, err := d.Order(r.ID).Find()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(ids) > 0 && len(rows) != len(ids) {
		return nil, errorsx.InvalidArgument("请选择本班在读学生")
	}
	return rows, nil
}

// Parents 返回每名学生当前可通知的家长。
func (s *Scope) Parents(ctx context.Context, q *query.Query, rosters []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64)
	if len(rosters) == 0 {
		return out, nil
	}
	l, g, f := q.ClassroomStudentLink, q.ClassroomGuardian, q.FamilyGuardian
	var rows []struct {
		RosterID   int64
		GuardianID int64
	}
	err := l.WithContext(ctx).Select(l.RosterID, g.GuardianID).
		Join(g, g.LinkID.EqCol(l.ID), g.TenantID.Eq(s.TenantID), g.RevokedAt.IsNull(), g.ActiveSlot.Eq(1), g.DeletedAt.EqCol(l.DeletedAt)).
		Join(f, f.ID.EqCol(g.FamilyGuardianID), f.StudentID.EqCol(l.StudentID), f.GuardianID.EqCol(g.GuardianID), f.TenantID.Eq(s.TenantID), f.RevokedAt.IsNull(), f.ActiveSlot.Eq(1), f.DeletedAt.EqCol(l.DeletedAt)).
		Where(l.TenantID.Eq(s.TenantID), l.ActiveSlot.Eq(1), l.EndedAt.IsNull(), l.RosterID.In(rosters...)).Scan(&rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.RosterID] = append(out[row.RosterID], row.GuardianID)
	}
	return out, nil
}

// ChildRosters 只查当前家庭成员有权访问的在读学生关系。
func (s *Scope) ChildRosters(ctx context.Context, studentID int64) ([]int64, error) {
	if s.Mode != nil && (s.Mode.Scope != 1 || s.Mode.LearnerID != studentID) {
		return nil, Denied()
	}
	family, err := relations.Guardian(ctx, s.Q, s.TenantID, s.UserID, studentID)
	if err != nil {
		return nil, err
	}
	l, g, r, c := s.Q.ClassroomStudentLink, s.Q.ClassroomGuardian, s.Q.ClassroomStudent, s.Q.ClassroomInfo
	var ids []int64
	// 监护人重新加入家庭时会获得新的授权编号，原班级授权不得随账号恢复。
	err = l.WithContext(ctx).
		Join(g, g.LinkID.EqCol(l.ID), g.TenantID.Eq(s.TenantID), g.GuardianID.Eq(s.UserID), g.FamilyGuardianID.Eq(family.ID), g.RevokedAt.IsNull(), g.ActiveSlot.Eq(1), g.DeletedAt.EqCol(l.DeletedAt)).
		Join(r, r.ID.EqCol(l.RosterID), r.ClassroomID.EqCol(l.ClassroomID), r.Status.Eq(1), r.TenantID.Eq(s.TenantID), r.DeletedAt.EqCol(l.DeletedAt)).
		Join(c, c.ID.EqCol(l.ClassroomID), c.Status.Eq(1), c.TenantID.Eq(s.TenantID), c.DeletedAt.EqCol(l.DeletedAt)).
		Where(l.TenantID.Eq(s.TenantID), l.StudentID.Eq(studentID), l.ActiveSlot.Eq(1), l.EndedAt.IsNull()).Pluck(l.RosterID, &ids)
	return ids, err
}

// Notify 给有效家长逐条安排通知，事件类型为零时仅统计人数。
func (s *Scope) Notify(ctx context.Context, q *query.Query, kind commonv1.ResourceKind, ids map[int64]int64, version int32, event commonv1.TaskEventKind) (int32, int32, error) {
	rosters := make([]int64, 0, len(ids))
	for id := range ids {
		rosters = append(rosters, id)
	}
	parents, err := s.Parents(ctx, q, rosters)
	if err != nil {
		return 0, 0, err
	}
	var count, offline int32
	for _, id := range rosters {
		if len(parents[id]) == 0 {
			offline++
			continue
		}
		for _, guardian := range parents[id] {
			if event != 0 {
				err = task.Event(ctx, q, s.TenantID, s.UserID, event, kind, ids[id], version, guardian)
				if err != nil {
					return 0, 0, err
				}
			}
			count++
		}
	}
	return count, offline, nil
}

// Denied 统一处理已撤销或超出范围的访问。
func Denied() error { return kerrors.Forbidden("ACCESS_REVOKED", "无权访问此任务") }

// Found 跨租户与不存在的资源返回相同提示。
func Found(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errorsx.ResourceNotFound("任务不存在")
	}
	return err
}

// Conflict 请求方需要重新加载版本。
func Conflict() error {
	return kerrors.Conflict("VERSION_CONFLICT", "记录已更新，请刷新后重试")
}

// Closed 服务器已终止本轮收取。
func Closed() error { return kerrors.Conflict("WINDOW_CLOSED", "当前不在允许的作答时段") }

// Submitted 同一轮已经通过其他渠道交卷。
func Submitted() error {
	return kerrors.Conflict("ALREADY_SUBMITTED", "本轮已收取，请刷新查看")
}

// Page 换算受限的分页范围。
func Page(number, size int32) (int, int) {
	if size == 0 {
		size = 20
	}
	limit := int(min(100, max(1, size)))
	return int(max(1, number)-1) * limit, limit
}

// DateRange 按指定时区的自然日生成 UTC 半开区间，包含夏令时切换日。
func DateRange(date string, loc *time.Location) (time.Time, time.Time, error) {
	t, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return time.Time{}, time.Time{}, errorsx.InvalidArgument("日期格式无效")
	}
	return t.UTC(), t.AddDate(0, 0, 1).UTC(), nil
}

// Time 输出业务时间，未发生的事件留空。
func Time(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}

// Flags 分解开放范围。
func Flags(bits int32) []commonv1.ReleaseFlag {
	var flags []commonv1.ReleaseFlag
	for _, bit := range []int32{1, 2, 4} {
		if bits&bit != 0 {
			flags = append(flags, commonv1.ReleaseFlag(bit))
		}
	}
	return flags
}

// Release 检查成绩、讲评、家长分享的依赖与重复设置。
func Release(flags []commonv1.ReleaseFlag) (int32, error) {
	var bits int32
	for _, flag := range flags {
		if !slices.Contains([]commonv1.ReleaseFlag{1, 2, 4}, flag) || bits&int32(flag) != 0 {
			return 0, errorsx.InvalidArgument("开放范围无效")
		}
		bits |= int32(flag)
	}
	if bits != 0 && bits&1 == 0 {
		return 0, errorsx.InvalidArgument("开放讲评或分享前请先公布成绩")
	}
	return bits, nil
}

// Corrections 读取本轮应订正的题序。
func Corrections(r *models.HomeworkRecipient) ([]int32, error) {
	var seqs []int32
	if r.CorrectionSeqs == "" {
		return nil, nil
	}
	err := json.Unmarshal([]byte(r.CorrectionSeqs), &seqs)
	return seqs, err
}
