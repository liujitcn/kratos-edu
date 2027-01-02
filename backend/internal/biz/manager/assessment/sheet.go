package assessment

import (
	"context"
	"encoding/json"
	"slices"

	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// Item 为题单中的一题，作答与打印均按权限重新投影。
type Item struct {
	// Seq 首次发布时的题序。
	Seq int32
	// QuestionVersionID 审核版本。
	QuestionVersionID int64
	// RuleID 动态规则。
	RuleID int64
	// MaxScore 满分。
	MaxScore int32
	// Snapshot 保存的原始快照。
	Snapshot string
	// Question 解析后的题面。
	Question question.Snapshot `gorm:"-"`
}

// Freeze 在同一租户内锁定原题顺序与分值。
func Freeze(ctx context.Context, q *query.Query, s *Scope, subjectID, gradeID int64, input []*adminv1.TeachingItemInput) ([]*Item, int32, error) {
	if len(input) == 0 || len(input) > 200 {
		return nil, 0, relations.Invalid("题量应在1到200之间")
	}
	var total int32
	items := make([]*Item, 0, len(input))
	for idx, row := range input {
		if (row.GetQuestionVersionId() > 0) == (row.GetRuleId() > 0) || row.MaxScore <= 0 || row.MaxScore > 1000000 {
			return nil, 0, relations.Invalid("每题须填写分值并且仅选择一个题目版本或规则")
		}
		raw, err := question.Freeze(ctx, q, s.TenantID, s.UserID, subjectID, gradeID, row.GetQuestionVersionId(), row.GetRuleId())
		if err != nil {
			return nil, 0, err
		}
		item := &Item{Seq: int32(idx + 1), QuestionVersionID: row.GetQuestionVersionId(), RuleID: row.GetRuleId(), MaxScore: row.MaxScore, Snapshot: raw}
		if err = json.Unmarshal([]byte(raw), &item.Question); err != nil {
			return nil, 0, err
		}
		total += item.MaxScore
		items = append(items, item)
	}
	return items, total, nil
}

// Sheet 按来源查询快照。订正历史使用该轮答卷已保存的指定题序。
func (src *Source) Sheet(ctx context.Context, q *query.Query, attempt *models.AnswerAttempt) ([]*Item, error) {
	var items []*Item
	var err error
	switch src.Kind {
	case 1:
		i := q.PracticeItem
		err = i.WithContext(ctx).Where(i.TenantID.Eq(src.TenantID), i.SessionID.Eq(src.ID)).Order(i.Seq).Scan(&items)
	case 2:
		i := q.HomeworkItem
		d := i.WithContext(ctx).Where(i.TenantID.Eq(src.TenantID), i.HomeworkID.Eq(src.Home.ID))
		if src.Recipient != nil && (attempt == nil && src.Recipient.Status == 5 || attempt != nil && attempt.Purpose == 3) {
			var seqs []int32
			if attempt == nil || attempt.RoundNo == src.Recipient.RoundNo {
				seqs, err = Corrections(src.Recipient)
			} else {
				a := q.AnswerItem
				err = a.WithContext(ctx).Where(a.TenantID.Eq(src.TenantID), a.AttemptID.Eq(attempt.ID)).Pluck(a.Seq, &seqs)
			}
			if err != nil {
				return nil, err
			}
			if len(seqs) == 0 {
				return nil, relations.Invalid("未指定订正题目")
			}
			d = d.Where(i.Seq.In(seqs...))
		}
		err = d.Order(i.Seq).Scan(&items)
	case 3:
		i := q.ExamPaperItem
		err = i.WithContext(ctx).Where(i.TenantID.Eq(src.TenantID), i.PaperID.Eq(src.Exam.PaperID)).Order(i.Seq).Scan(&items)
	case 4:
		items, err = src.original.Sheet(ctx, q, nil)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.Seq == src.seq {
				item.Seq = 1
				return []*Item{item}, nil
			}
		}
		return nil, Denied()
	}
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if err = json.Unmarshal([]byte(item.Snapshot), &item.Question); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// Teaching 构造教师查看或打印用题目，空白卷省略全部答案信息。
func Teaching(items []*Item, answers bool) []*adminv1.TeachingQuestion {
	result := make([]*adminv1.TeachingQuestion, 0, len(items))
	for _, item := range items {
		q := item.Question
		row := &adminv1.TeachingQuestion{Seq: item.Seq, MaxScore: item.MaxScore, Kind: commonv1.QuestionKind(q.Kind), Difficulty: commonv1.QuestionDifficulty(q.Difficulty), Stem: q.Stem, Material: q.Material}
		for _, o := range q.Options {
			row.Options = append(row.Options, &adminv1.TeachingOption{Id: o.ID, Content: o.Content})
		}
		if answers {
			if item.QuestionVersionID > 0 {
				row.QuestionVersionId = &item.QuestionVersionID
			}
			if item.RuleID > 0 {
				row.RuleId = &item.RuleID
			}
			row.AnswerKey, row.Explanation, row.Rubric = q.AnswerKey, q.Explanation, q.Rubric
		}
		result = append(result, row)
	}
	return result
}

// Study 构造不含答案、规则和解析的题面。
func (item *Item) Study(response []string) *appv1.StudyQuestion {
	return question.Study(item.Question, item.Seq, item.MaxScore, response)
}

// Check 校验选项归属和题型，按选择集合或允许的填空答案判分。
func (item *Item) Check(response []string) (*adminv1.GradingResult, error) {
	q := item.Question
	out := &adminv1.GradingResult{Seq: item.Seq, Verdict: 2, Score: new(int32(0))}
	if q.Kind != 2 && len(response) > 1 {
		return nil, relations.Invalid("当前题型只能提交一个回答")
	}
	if q.Kind == 5 {
		out.Verdict = 4
		out.Score = nil
		return out, nil
	}
	if len(response) == 0 {
		return out, nil
	}
	if q.Kind == 1 || q.Kind == 2 {
		for idx, value := range response {
			if slices.Contains(response[:idx], value) || !slices.ContainsFunc(q.Options, func(o question.Option) bool { return o.ID == value }) {
				return nil, relations.Invalid("选项无效或重复")
			}
		}
	}
	if q.Kind == 3 && response[0] != "true" && response[0] != "false" {
		return nil, relations.Invalid("判断题答案无效")
	}
	correct := slices.Contains(q.AnswerKey, response[0])
	if q.Kind == 2 {
		correct = len(response) == len(q.AnswerKey) && !slices.ContainsFunc(response, func(v string) bool { return !slices.Contains(q.AnswerKey, v) })
	}
	if correct {
		out.Verdict = 1
		out.Score = &item.MaxScore
	}
	return out, nil
}

// Responses 取回逐题原始作答与对应判定。
func Responses(ctx context.Context, q *query.Query, a *models.AnswerAttempt) (map[int32]*models.AnswerItem, map[int32][]string, error) {
	i := q.AnswerItem
	rows, err := i.WithContext(ctx).Where(i.TenantID.Eq(a.TenantID), i.AttemptID.Eq(a.ID)).Find()
	if err != nil {
		return nil, nil, err
	}
	saved := make(map[int32]*models.AnswerItem, len(rows))
	answers := make(map[int32][]string, len(rows))
	for _, row := range rows {
		saved[row.Seq] = row
		if row.Response != "" {
			var values []string
			if err = json.Unmarshal([]byte(row.Response), &values); err != nil {
				return nil, nil, err
			}
			answers[row.Seq] = values
		}
	}
	return saved, answers, nil
}
