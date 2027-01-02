//go:build cgo

package admin

import (
	"testing"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
)

// TestQuestionRulePreview 验证试算无持久化副作用、规则越界及合法答案。
func TestQuestionRulePreview(t *testing.T) {
	ctx, store := teachingStore(t)
	banks := NewQuestionBankCase(&biz.BaseCase{}, store)
	c := NewQuestionRuleCase(&biz.BaseCase{}, store)
	bank, err := banks.SaveQuestionBank(ctx, &adminv1.SaveQuestionBankRequest{Name: "个人练习", SubjectId: 1, Visibility: 1, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	req := &adminv1.SaveQuestionRuleRequest{BankId: bank.Bank.Id, GradeId: 1, PointId: 1, Name: "除法", Kind: 4, Enabled: true, PreviewOnly: true, Parameters: &adminv1.RuleParameters{Minimum: 1, Maximum: 20, Operator: "÷", Difficulty: 2, Template: "{a} {op} {b}"}}
	var res *adminv1.SaveQuestionRuleResponse
	res, err = c.SaveQuestionRule(ctx, req)
	if err != nil || len(res.Example.AnswerKey) != 1 || res.Rule.Id != 0 {
		t.Fatalf("试算结果 %v %v", res, err)
	}
	var list *adminv1.PageQuestionRulesResponse
	list, err = c.PageQuestionRules(ctx, &adminv1.PageQuestionRulesRequest{})
	if err != nil || list.Total != 0 {
		t.Fatalf("试算落库 %v %v", list, err)
	}
	req.PreviewOnly = false
	req.Parameters.Maximum = 10001
	_, err = c.SaveQuestionRule(ctx, req)
	if err == nil {
		t.Fatal("越界规则应拒绝")
	}
	req.Parameters.Maximum = 20
	res, err = c.SaveQuestionRule(ctx, req)
	if err != nil || res.Rule.Id == 0 {
		t.Fatalf("保存规则 %v %v", res, err)
	}
}
