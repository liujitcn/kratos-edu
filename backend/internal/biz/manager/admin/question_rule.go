package admin

import (
	"context"
	"encoding/json"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gen"
)

// QuestionRuleCase 负责出题规则业务。
type QuestionRuleCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewQuestionRuleCase 创建出题规则业务实例。
func NewQuestionRuleCase(base *biz.BaseCase, store *data.Data) *QuestionRuleCase {
	return &QuestionRuleCase{BaseCase: base, store: store}
}

// PageQuestionRules 按授权题库查询规则。
func (c *QuestionRuleCase) PageQuestionRules(ctx context.Context, req *adminv1.PageQuestionRulesRequest) (*adminv1.PageQuestionRulesResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	r, b := q.QuestionRule, q.QuestionBank
	scope := b.WithContext(ctx).Where(b.TenantID.Eq(actor.TenantId)).Where(b.WithContext(ctx).Where(b.OwnerID.Eq(actor.UserId)).Or(b.Visibility.Eq(2)))
	if req.BankId != nil {
		scope = scope.Where(b.ID.Eq(*req.BankId))
	}
	if req.SubjectId != nil {
		scope = scope.Where(b.SubjectID.Eq(*req.SubjectId))
	}
	var banks []*models.QuestionBank
	banks, err = scope.Find()
	if err != nil {
		return nil, err
	}
	out := &adminv1.PageQuestionRulesResponse{}
	if len(banks) == 0 {
		return out, nil
	}
	write := map[int64]bool{}
	var ids []int64
	for _, x := range banks {
		ids = append(ids, x.ID)
		write[x.ID] = x.Visibility == 1 || sharedWriter(actor.RoleCode)
	}
	rules := r.WithContext(ctx).Where(r.TenantID.Eq(actor.TenantId), r.BankID.In(ids...))
	if req.GradeId != nil {
		rules = rules.Where(r.GradeID.Eq(*req.GradeId))
	}
	if req.PointId != nil {
		rules = rules.Where(r.PointID.Eq(*req.PointId))
	}
	if req.Enabled != nil {
		rules = rules.Where(r.Enabled.Is(*req.Enabled))
	}
	var rows []*models.QuestionRule
	var total int64
	rows, total, err = rules.Order(r.ID.Desc()).FindByPage(relations.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out.Total = int32(total)
	for _, row := range rows {
		p := &adminv1.RuleParameters{}
		err = json.Unmarshal([]byte(row.Parameters), p)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, ruleDTO(row, p, write[row.BankID]))
	}
	return out, nil
}

// SaveQuestionRule 校验规则并试算合法题目后再保存。
func (c *QuestionRuleCase) SaveQuestionRule(ctx context.Context, req *adminv1.SaveQuestionRuleRequest) (*adminv1.SaveQuestionRuleResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	var raw []byte
	raw, err = json.Marshal(req.Parameters)
	if err != nil {
		return nil, err
	}
	t, u := actor.TenantId, actor.UserId
	row := &models.QuestionRule{ID: req.GetId(), TenantID: t, BankID: req.BankId, GradeID: req.GradeId, PointID: req.PointId, Name: req.Name, Kind: int32(req.Kind), Parameters: string(raw), Enabled: req.Enabled, Revision: req.Revision + 1, CreatedBy: u, UpdatedBy: u}
	var sample question.Snapshot
	sample, err = question.Example(row)
	if err != nil {
		return nil, err
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var bank *models.QuestionBank
		bank, err = question.Bank(ctx, q, t, u, req.BankId, sharedWriter(actor.RoleCode), true)
		if err != nil {
			return err
		}
		err = question.ValidatePoints(ctx, q, t, bank.SubjectID, req.GradeId, []int64{req.PointId})
		if err != nil || req.PreviewOnly {
			return err
		}
		r := q.QuestionRule
		if row.ID == 0 {
			row.Revision = 1
			return r.WithContext(ctx).Create(row)
		}
		var result gen.ResultInfo
		result, err = r.WithContext(ctx).Where(r.TenantID.Eq(t), r.BankID.Eq(req.BankId), r.ID.Eq(row.ID), r.Revision.Eq(req.Revision)).Select(r.Name, r.GradeID, r.PointID, r.Kind, r.Parameters, r.Enabled, r.Revision, r.UpdatedBy, r.UpdatedAt).Updates(row)
		if err == nil && result.RowsAffected != 1 {
			return relations.Conflict()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.SaveQuestionRuleResponse{Rule: ruleDTO(row, req.Parameters, true), Example: versionDTO(&models.QuestionVersion{}, sample)}, nil
}

// ruleDTO 只在有权维护的页面返回声明式规则参数。
func ruleDTO(row *models.QuestionRule, p *adminv1.RuleParameters, write bool) *adminv1.QuestionRule {
	return &adminv1.QuestionRule{Id: row.ID, BankId: row.BankID, Name: row.Name, GradeId: row.GradeID, PointId: row.PointID, Kind: commonv1.QuestionKind(row.Kind), Parameters: p, Enabled: row.Enabled, Revision: row.Revision, Writable: write}
}
