package question

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// Option 将稳定的选项标识与显示顺序分离。
type Option struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

// Snapshot 是锁定在题单内的完整原题，禁止直接返回给作答端。
type Snapshot struct {
	Kind        int32           `json:"kind"`
	Difficulty  int32           `json:"difficulty"`
	Stem        string          `json:"stem"`
	Options     []Option        `json:"options"`
	AnswerKey   []string        `json:"answer_key"`
	Explanation string          `json:"explanation"`
	Rubric      string          `json:"rubric"`
	Material    string          `json:"material"`
	PointIDs    []int64         `json:"point_ids"`
	RuleVersion int32           `json:"rule_version,omitempty"`
	Followup    *FollowupSource `json:"followup,omitempty"`
}

// FollowupSource 在冻结题单内保留已验证的班级同类新题来源。
type FollowupSource struct {
	// Kind 区分原作业与原测验场次。
	Kind commonv1.ReportTargetKind `json:"kind"`
	// ID 标识原作业或原测验场次。
	ID int64 `json:"id"`
	// Seq 标识原题题序。
	Seq int32 `json:"seq"`
}

// Freeze 只选用指定年级、学科下当前有效的审核版本或已启用的规则。
func Freeze(ctx context.Context, q *query.Query, tenantID, teacherID, subjectID, gradeID, versionID, ruleID int64) (string, error) {
	if (versionID > 0) == (ruleID > 0) {
		return "", errorsx.InvalidArgument("每题应指定一个版本或一条规则")
	}
	var snap Snapshot
	var bankID int64
	var err error
	if versionID > 0 {
		i, v := q.QuestionItem, q.QuestionVersion
		var item *models.QuestionItem
		item, err = i.WithContext(ctx).Where(i.TenantID.Eq(tenantID), i.Status.Eq(2), i.GradeID.Eq(gradeID), i.CurrentVersionID.Eq(versionID)).First()
		if err != nil {
			return "", err
		}
		bankID = item.BankID
		var version *models.QuestionVersion
		version, err = v.WithContext(ctx).Where(v.TenantID.Eq(tenantID), v.ID.Eq(versionID), v.QuestionID.Eq(item.ID), v.Status.Eq(3)).First()
		if err != nil {
			return "", err
		}
		snap, err = Decode(ctx, q, version)
	} else {
		r := q.QuestionRule
		var rule *models.QuestionRule
		rule, err = r.WithContext(ctx).Where(r.TenantID.Eq(tenantID), r.ID.Eq(ruleID), r.GradeID.Eq(gradeID), r.Enabled.Is(true)).First()
		if err != nil {
			return "", err
		}
		bankID = rule.BankID
		snap, err = Example(rule)
	}
	if err != nil {
		return "", err
	}
	b := q.QuestionBank
	var bank *models.QuestionBank
	bank, err = b.WithContext(ctx).Where(b.TenantID.Eq(tenantID), b.ID.Eq(bankID), b.SubjectID.Eq(subjectID), b.Status.Eq(1)).First()
	if err != nil {
		return "", err
	}
	if bank.Visibility != 2 && (teacherID <= 0 || bank.OwnerID != teacherID) {
		return "", errorsx.PermissionDenied("无权使用该题库")
	}
	err = ValidatePoints(ctx, q, tenantID, subjectID, gradeID, snap.PointIDs)
	if err != nil {
		return "", err
	}
	var raw []byte
	raw, err = json.Marshal(snap)
	return string(raw), err
}

// Decode 读取版本的独立知识点及业务字段，不使用题目当前版本覆盖历史。
func Decode(ctx context.Context, q *query.Query, version *models.QuestionVersion) (Snapshot, error) {
	s := Snapshot{Stem: version.Stem, Kind: version.Kind, Difficulty: version.Difficulty, Explanation: version.Explanation}
	for _, item := range []struct {
		raw   string
		value any
	}{{version.Options, &s.Options}, {version.AnswerKey, &s.AnswerKey}, {version.Material, &s.Material}, {version.Rubric, &s.Rubric}} {
		if item.raw != "" {
			if err := json.Unmarshal([]byte(item.raw), item.value); err != nil {
				return s, err
			}
		}
	}
	p := q.QuestionVersionPoint
	err := p.WithContext(ctx).Where(p.TenantID.Eq(version.TenantID), p.QuestionVersionID.Eq(version.ID)).Order(p.ID).Pluck(p.PointID, &s.PointIDs)
	return s, err
}

// ValidatePoints 校验题目所属的学科、年级和全部知识点均有效。
func ValidatePoints(ctx context.Context, q *query.Query, tenantID, subjectID, gradeID int64, ids []int64) error {
	g, s, p := q.SubjectGrade, q.SubjectInfo, q.SubjectKnowledgePoint
	_, err := g.WithContext(ctx).Where(g.TenantID.Eq(tenantID), g.ID.Eq(gradeID), g.Enabled.Is(true)).First()
	if err != nil {
		return err
	}
	_, err = s.WithContext(ctx).Where(s.TenantID.Eq(tenantID), s.ID.Eq(subjectID), s.Enabled.Is(true)).First()
	if err != nil {
		return err
	}
	var count int64
	count, err = p.WithContext(ctx).Where(p.TenantID.Eq(tenantID), p.SubjectID.Eq(subjectID), p.ID.In(ids...), p.Enabled.Is(true)).Count()
	if err != nil {
		return err
	}
	if count == 0 || count != int64(len(ids)) {
		return errorsx.InvalidArgument("请选择同学科有效且不重复的知识点")
	}
	return nil
}

// Example 在限制范围内代入模板，不接受脚本或任意表达式。
func Example(rule *models.QuestionRule) (Snapshot, error) {
	var p adminv1.RuleParameters
	s := Snapshot{Kind: rule.Kind, PointIDs: []int64{rule.PointID}, RuleVersion: rule.Revision}
	err := json.Unmarshal([]byte(rule.Parameters), &p)
	if err != nil {
		return s, err
	}
	if p.Minimum < 0 || p.Maximum > 10000 || p.Maximum <= p.Minimum || p.Difficulty < 1 || p.Difficulty > 5 || rule.Kind < 1 || rule.Kind > 5 {
		return s, errorsx.InvalidArgument("规则范围应在零到一万之间，且上限大于下限")
	}
	s.Difficulty = int32(p.Difficulty)
	a := p.Minimum + rand.Int32N(p.Maximum-p.Minimum+1)
	b := p.Minimum + rand.Int32N(p.Maximum-p.Minimum+1)
	var result int32
	switch p.Operator {
	case "+":
		result = a + b
	case "-":
		a, b = max(a, b), min(a, b)
		result = a - b
	case "*", "×":
		result = a * b
	case "/", "÷":
		b = max(1, b)
		a = b * max(1, a/b)
		if a < p.Minimum {
			a = b
		}
		result = a / b
	default:
		return s, errorsx.InvalidArgument("请选择加减乘除运算")
	}
	s.Stem = fmt.Sprintf("%d %s %d", a, p.Operator, b)
	if p.Template != "" {
		if !strings.Contains(p.Template, "{a}") || !strings.Contains(p.Template, "{b}") || len([]rune(p.Template)) > 512 {
			return s, errorsx.InvalidArgument("模板应包含两个运算数占位符")
		}
		s.Stem = strings.NewReplacer("{a}", fmt.Sprint(a), "{b}", fmt.Sprint(b), "{op}", p.Operator).Replace(p.Template)
	}
	s.Explanation = fmt.Sprintf("%d %s %d = %d", a, p.Operator, b, result)
	s.AnswerKey = []string{fmt.Sprint(result)}
	switch rule.Kind {
	case 1, 2:
		s.AnswerKey = nil
		answers := []string{fmt.Sprint(result), fmt.Sprint(result + 1), fmt.Sprint(result + 2), fmt.Sprint(result + 3)}
		if rule.Kind == 2 {
			answers[1] = fmt.Sprintf("%d + 0", result)
		}
		rand.Shuffle(len(answers), func(i, j int) { answers[i], answers[j] = answers[j], answers[i] })
		for i, value := range answers {
			id := string(rune('A' + i))
			s.Options = append(s.Options, Option{ID: id, Content: value})
			if value == fmt.Sprint(result) || strings.HasSuffix(value, " + 0") {
				s.AnswerKey = append(s.AnswerKey, id)
			}
		}
	case 3:
		offset := rand.Int32N(2)
		s.Stem += fmt.Sprintf(" = %d", result+offset)
		s.AnswerKey = []string{fmt.Sprint(offset == 0)}
	case 5:
		s.Rubric = "写出运算过程及正确结果"
	}
	return s, nil
}

// Study 只投影题面和个人回答，剔除判分依据。
func Study(s Snapshot, seq, score int32, response []string) *appv1.StudyQuestion {
	item := &appv1.StudyQuestion{Seq: seq, Kind: commonv1.QuestionKind(s.Kind), Stem: s.Stem, MaxScore: score, Material: s.Material, Response: response}
	for _, o := range s.Options {
		item.Options = append(item.Options, &appv1.StudyOption{Id: o.ID, Content: o.Content})
	}
	return item
}
