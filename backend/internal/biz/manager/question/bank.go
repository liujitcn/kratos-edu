package question

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen"
	"gorm.io/gorm/clause"
)

// Bank 核对私有库归属与共享库维护权，明确区分读取和写入。
func Bank(ctx context.Context, q *query.Query, t, u, id int64, canManage, write bool) (*models.QuestionBank, error) {
	b := q.QuestionBank
	scope := b.WithContext(ctx).Where(b.TenantID.Eq(t), b.ID.Eq(id))
	if write {
		scope = scope.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	row, err := scope.First()
	if err != nil {
		return nil, err
	}
	if row.Visibility == 1 && row.OwnerID != u || row.Visibility == 2 && write && !canManage {
		return nil, errorsx.PermissionDenied("无权操作该题库")
	}
	return row, nil
}

// Available 在题库可见范围内按当前审核版本选题，规则只返回有效参数的摘要。
func Available(ctx context.Context, q *query.Query, t, grade, subject int64, points []int64) ([]*appv1.PracticeChoice, []int64, error) {
	b, i, v, r, p := q.QuestionBank, q.QuestionItem, q.QuestionVersion, q.QuestionRule, q.QuestionVersionPoint
	var banks []int64
	err := b.WithContext(ctx).Where(b.TenantID.Eq(t), b.SubjectID.Eq(subject), b.Visibility.Eq(2), b.Status.Eq(1)).Pluck(b.ID, &banks)
	if err != nil || len(banks) == 0 {
		return nil, nil, err
	}
	// 与冻结时的校验保持一致，一道题关联的全部知识点都必须有效。
	k, g, s := q.SubjectKnowledgePoint, q.SubjectGrade, q.SubjectInfo
	var enabled []int64
	err = k.WithContext(ctx).Where(k.TenantID.Eq(t), k.SubjectID.Eq(subject), k.Enabled.Is(true),
		gen.Exists(g.WithContext(ctx).Select(g.ID).Where(g.TenantID.Eq(t), g.ID.Eq(grade), g.Enabled.Is(true))),
		gen.Exists(s.WithContext(ctx).Select(s.ID).Where(s.TenantID.Eq(t), s.ID.Eq(subject), s.Enabled.Is(true)))).Pluck(k.ID, &enabled)
	if err != nil || len(enabled) == 0 {
		return nil, nil, err
	}
	valid := make(map[int64]bool, len(enabled))
	for _, id := range enabled {
		valid[id] = true
	}
	var versions []int64
	err = i.WithContext(ctx).Where(i.TenantID.Eq(t), i.BankID.In(banks...), i.Status.Eq(2), i.GradeID.Eq(grade)).Pluck(i.CurrentVersionID, &versions)
	if err != nil {
		return nil, nil, err
	}
	var choices []*appv1.PracticeChoice
	var ids []int64
	if len(versions) > 0 {
		var links []*models.QuestionVersionPoint
		links, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.QuestionVersionID.In(versions...)).Find()
		if err != nil {
			return nil, nil, err
		}
		byID := map[int64][]int64{}
		for _, link := range links {
			byID[link.QuestionVersionID] = append(byID[link.QuestionVersionID], link.PointID)
		}
		var rows []*models.QuestionVersion
		rows, err = v.WithContext(ctx).Select(v.ID, v.Kind, v.Difficulty).Where(v.TenantID.Eq(t), v.ID.In(versions...), v.Status.Eq(3)).Order(v.ID).Find()
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			list := byID[row.ID]
			if len(list) == 0 || slices.ContainsFunc(list, func(id int64) bool { return !valid[id] }) {
				continue
			}
			if len(points) > 0 && !slices.ContainsFunc(list, func(id int64) bool { return slices.Contains(points, id) }) {
				continue
			}
			choices = append(choices, &appv1.PracticeChoice{Kind: commonv1.QuestionKind(row.Kind), Difficulty: commonv1.QuestionDifficulty(row.Difficulty), PointIds: list, Count: 1})
			ids = append(ids, row.ID)
		}
	}
	rules := r.WithContext(ctx).Where(r.TenantID.Eq(t), r.BankID.In(banks...), r.GradeID.Eq(grade), r.Enabled.Is(true))
	if len(points) > 0 {
		rules = rules.Where(r.PointID.In(points...))
	}
	var rows []*models.QuestionRule
	rows, err = rules.Order(r.ID).Find()
	if err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		if !valid[row.PointID] {
			continue
		}
		var p adminv1.RuleParameters
		err = json.Unmarshal([]byte(row.Parameters), &p)
		if err != nil {
			return nil, nil, err
		}
		choices = append(choices, &appv1.PracticeChoice{Kind: commonv1.QuestionKind(row.Kind), Difficulty: p.Difficulty, PointIds: []int64{row.PointID}, RuleId: new(row.ID), Name: row.Name, Count: 100})
	}
	return choices, ids, nil
}

// Check 检查固定题的答案引用、选项唯一性和主观题评分标准。
func Check(s *Snapshot) error {
	if strings.TrimSpace(s.Stem) == "" || s.Kind < 1 || s.Kind > 5 || s.Difficulty < 1 || s.Difficulty > 5 || len(s.PointIDs) == 0 || len(s.AnswerKey) == 0 {
		return errorsx.InvalidArgument("请补全题干、题型、难度、答案和知识点")
	}
	options := map[string]bool{}
	for _, o := range s.Options {
		if o.ID == "" || o.Content == "" || options[o.ID] {
			return errorsx.InvalidArgument("选项需要唯一标识和内容")
		}
		options[o.ID] = true
	}
	answers := map[string]bool{}
	for _, key := range s.AnswerKey {
		if key == "" || answers[key] || s.Kind <= 2 && !options[key] {
			return errorsx.InvalidArgument("答案重复或选项不存在")
		}
		answers[key] = true
	}
	if s.Kind <= 2 && len(options) < 2 || s.Kind == 1 && len(answers) != 1 || s.Kind == 2 && len(answers) < 2 || s.Kind > 2 && len(options) > 0 {
		return errorsx.InvalidArgument("选项或答案数量和题型不符")
	}
	if s.Kind == 3 && (len(answers) != 1 || !answers["true"] && !answers["false"]) {
		return errorsx.InvalidArgument("判断题答案应为 true 或 false")
	}
	if s.Kind == 5 && s.Rubric == "" {
		return errorsx.InvalidArgument("主观题需填写评分标准")
	}
	return nil
}
