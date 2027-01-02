package relations

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AccessError 在授权查询未命中时统一隐藏资源存在性。
func AccessError(err error) error {
	if err == nil || stderrors.Is(err, gorm.ErrRecordNotFound) {
		return errors.Forbidden("ACCESS_REVOKED", "授权已失效或无权访问")
	}
	return err
}

// Conflict 返回乐观锁版本过期错误。
func Conflict() error {
	return errors.Conflict("VERSION_CONFLICT", "版本已变化，请刷新后重试")
}

// Invalid 返回可由用户修正的业务输入错误。
func Invalid(text string) error { return errors.BadRequest("INVALID_INPUT", text) }

// Page 校验分页范围并计算稳定偏移量。
func Page(num, size int32) (int, int) {
	if size < 1 {
		size = 20
	}
	size = min(size, 100)
	return (max(1, int(num)) - 1) * int(size), int(size)
}

// Stamp 统一输出 UTC 业务时间。
func Stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Teacher 复核所在班级的有效成员及可选任教学科。
func Teacher(ctx context.Context, q *query.Query, tenantID, userID, classroomID, subjectID int64) (*models.ClassroomMember, error) {
	m, c, s := q.ClassroomMember, q.ClassroomInfo, q.ClassroomTeacherSubject
	selector := m.WithContext(ctx).Select(m.ALL).Join(c, c.DeletedAt.EqCol(m.DeletedAt), c.ID.EqCol(m.ClassroomID), c.TenantID.Eq(tenantID), c.Status.Eq(1)).
		Where(m.TenantID.Eq(tenantID), m.ClassroomID.Eq(classroomID), m.TeacherID.Eq(userID), m.ActiveSlot.Eq(1), m.LeftAt.IsNull(), m.Status.Eq(1))
	if subjectID != 0 {
		selector = selector.Join(s, s.DeletedAt.EqCol(m.DeletedAt), s.MemberID.EqCol(m.ID), s.TenantID.Eq(tenantID), s.SubjectID.Eq(subjectID), s.ActiveSlot.Eq(1), s.RevokedAt.IsNull())
	}
	member, err := selector.First()
	if err != nil {
		return nil, AccessError(err)
	}
	return member, nil
}

// Guardian 复核本人的孩子、家庭、成员与授权仍在有效期内。
func Guardian(ctx context.Context, q *query.Query, tenantID, userID, studentID int64) (*models.FamilyGuardian, error) {
	g, m, f, p := q.FamilyGuardian, q.FamilyMember, q.FamilyGroup, q.StudentProfile
	grant, err := g.WithContext(ctx).Select(g.ALL).
		Join(m, m.DeletedAt.EqCol(g.DeletedAt), m.ID.EqCol(g.MemberID), m.TenantID.Eq(tenantID), m.FamilyID.EqCol(g.FamilyID), m.UserID.Eq(userID), m.Status.Eq(1), m.ActiveSlot.Eq(1)).
		Join(f, f.DeletedAt.EqCol(g.DeletedAt), f.ID.EqCol(g.FamilyID), f.TenantID.Eq(tenantID), f.Status.Eq(1)).
		Join(p, p.DeletedAt.EqCol(g.DeletedAt), p.ID.EqCol(g.StudentID), p.TenantID.Eq(tenantID), p.FamilyID.EqCol(g.FamilyID), p.Status.Eq(1)).
		Where(g.TenantID.Eq(tenantID), g.StudentID.Eq(studentID), g.GuardianID.Eq(userID), g.ActiveSlot.Eq(1), g.RevokedAt.IsNull()).First()
	if err != nil {
		return nil, AccessError(err)
	}
	return grant, nil
}

// LinkedGuardian 由在读行反查当前家长对该孩子的独立授权。
func LinkedGuardian(ctx context.Context, q *query.Query, tenantID, userID, rosterID int64) (*models.ClassroomGuardian, error) {
	l, g, s, c := q.ClassroomStudentLink, q.ClassroomGuardian, q.ClassroomStudent, q.ClassroomInfo
	link, err := l.WithContext(ctx).Select(l.ALL).
		Join(s, s.DeletedAt.EqCol(l.DeletedAt), s.TenantID.Eq(tenantID), s.ID.EqCol(l.RosterID), s.ClassroomID.EqCol(l.ClassroomID), s.Status.Eq(1)).
		Join(c, c.DeletedAt.EqCol(l.DeletedAt), c.ID.EqCol(l.ClassroomID), c.TenantID.Eq(tenantID), c.Status.Eq(1)).
		Where(l.TenantID.Eq(tenantID), l.RosterID.Eq(rosterID), l.ActiveSlot.Eq(1), l.EndedAt.IsNull()).First()
	if err != nil {
		return nil, AccessError(err)
	}
	var family *models.FamilyGuardian
	family, err = Guardian(ctx, q, tenantID, userID, link.StudentID)
	if err != nil {
		return nil, err
	}
	var grant *models.ClassroomGuardian
	grant, err = g.WithContext(ctx).Where(g.TenantID.Eq(tenantID), g.GuardianID.Eq(userID), g.FamilyGuardianID.Eq(family.ID), g.LinkID.Eq(link.ID), g.ActiveSlot.Eq(1), g.RevokedAt.IsNull()).First()
	if err != nil {
		return nil, AccessError(err)
	}
	return grant, nil
}

// SubjectNames 验证任教授权中每个学科均属于当前租户，按输入顺序返回名称。
func SubjectNames(ctx context.Context, q *query.Query, tenantID int64, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, Invalid("请选择任教学科")
	}
	s := q.SubjectInfo
	subjects, err := s.WithContext(ctx).Where(s.TenantID.Eq(tenantID), s.ID.In(ids...), s.Enabled.Is(true)).Find()
	if err != nil {
		return nil, err
	}
	if len(subjects) != len(ids) {
		return nil, Invalid("学科无效、重复或已停用")
	}
	lookup := make(map[int64]string, len(ids))
	for _, subject := range subjects {
		lookup[subject.ID] = subject.Name
	}
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		result = append(result, lookup[id])
	}
	return result, nil
}

// GradeName 要求当前租户有效年级，保留历史停用年级的名称查询能力。
func GradeName(ctx context.Context, q *query.Query, tenantID, gradeID int64, enabled bool) (string, error) {
	g := q.SubjectGrade
	grade, err := g.WithContext(ctx).Where(g.TenantID.Eq(tenantID), g.ID.Eq(gradeID)).First()
	if stderrors.Is(err, gorm.ErrRecordNotFound) || (err == nil && enabled && !grade.Enabled) {
		return "", Invalid("年级不存在或已停用")
	}
	if err != nil {
		return "", err
	}
	return grade.Name, nil
}

// AccountName 只读取底座账号的昵称。家庭资格操作在同一事务锁定账号行，避免跨表并发占位。
func AccountName(ctx context.Context, q *query.Query, tenantID, userID int64, lock bool) (string, error) {
	db := q.FamilyMember.WithContext(ctx).UnderlyingDB().Session(&gorm.Session{NewDB: true}).WithContext(ctx).Table("base_user").
		Select("nick_name").Where(map[string]any{"tenant_id": tenantID, "id": userID, "deleted_at": 0})
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var account struct{ NickName string }
	err := db.Take(&account).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) && !lock {
		return "已注销用户", nil
	}
	if err != nil {
		return "", AccessError(err)
	}
	return account.NickName, nil
}
