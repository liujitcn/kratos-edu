//go:build cgo

package admin

import (
	"strings"
	"testing"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	"github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/database/gorm"
)

// TestQuestionVersions 验证共享范围、审核版本、幂等重放及历史题单隔离。
func TestQuestionVersions(t *testing.T) {
	teacher, store := teachingStore(t)
	actor := data.UserTokenPayload{UserId: 18, TenantId: 1, TenantCode: gorm.DefaultTenantCode, UserName: "editor", RoleCode: "catalog_manager"}
	ctx := engine.ContextWithAuthClaims(t.Context(), actor.MakeAuthClaims())
	banks := NewQuestionBankCase(&biz.BaseCase{}, store)
	versions := NewQuestionVersionCase(&biz.BaseCase{}, store)
	c := NewQuestionItemCase(&biz.BaseCase{}, store)
	req := &adminv1.SaveQuestionBankRequest{Name: "共享单元", SubjectId: 1, Visibility: 2, Status: 1}
	_, err := banks.SaveQuestionBank(teacher, req)
	if err == nil {
		t.Fatal("普通老师不能新建共享库")
	}
	var bank *adminv1.SaveQuestionBankResponse
	bank, err = banks.SaveQuestionBank(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	draft := &adminv1.SaveQuestionDraftRequest{BankId: bank.Bank.Id, GradeId: 1, Kind: 4, Difficulty: 2, Stem: "3+4", AnswerKey: []string{"7"}, PointIds: []int64{1}, Material: "旧材料", Explanation: "原解析", SubmitReview: true, RequestId: "draft-1"}
	var first *adminv1.SaveQuestionDraftResponse
	first, err = c.SaveQuestionDraft(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	id := first.Question.Id
	version := first.Question.VersionId
	var replay *adminv1.SaveQuestionDraftResponse
	replay, err = c.SaveQuestionDraft(ctx, draft)
	if err != nil || replay.Question.Id != id || replay.Question.VersionId != version {
		t.Fatalf("重试未复用原草稿 %v %v", replay, err)
	}
	_, err = c.GetQuestion(teacher, &adminv1.GetQuestionRequest{Id: id})
	if err == nil {
		t.Fatal("其他老师不应读到共享题的待审版本")
	}
	_, err = question.Freeze(ctx, store.Query(ctx), 1, 17, 1, 1, version, 0)
	if err == nil {
		t.Fatal("未审核不得组卷")
	}
	audit := &adminv1.ReviewQuestionVersionRequest{Id: version, Approve: true, Revision: first.Question.Revision, RequestId: "accept"}
	var accepted *adminv1.ReviewQuestionVersionResponse
	accepted, err = versions.ReviewQuestionVersion(ctx, audit)
	if err != nil || accepted.Question.CurrentVersionId != version {
		t.Fatalf("未生效 %v %v", accepted, err)
	}
	var snapshot string
	snapshot, err = question.Freeze(teacher, store.Query(teacher), 1, 17, 1, 1, version, 0)
	if err != nil || !strings.Contains(snapshot, "旧材料") {
		t.Fatalf("题目快照异常 %s %v", snapshot, err)
	}
	draft.Id = &id
	draft.Revision = accepted.Question.Revision
	draft.Stem = "4+3"
	draft.RequestId = "draft-2"
	var second *adminv1.SaveQuestionDraftResponse
	second, err = c.SaveQuestionDraft(ctx, draft)
	if err != nil || second.Question.VersionNo != 2 || second.Question.CurrentVersionId != version {
		t.Fatalf("修订覆盖正式版 %v %v", second, err)
	}
	filter := &adminv1.PageQuestionsRequest{BankId: &bank.Bank.Id, PointId: new(int64(1)), PageSize: new(int32(1)), Keyword: "3+4"}
	var page *adminv1.PageQuestionsResponse
	page, err = c.PageQuestions(teacher, filter)
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].VersionId != version || page.Items[0].Writable || len(page.Items[0].PointIds) != 1 {
		t.Fatalf("共享库应返回最新已审版本及知识点 %v %v", page, err)
	}
	page, err = c.PageQuestions(ctx, filter)
	if err != nil || page.Total != 0 {
		t.Fatalf("先选最新版本再筛选，不能用旧题干命中草稿 %v %v", page, err)
	}
	filter.Keyword = "4+3"
	page, err = c.PageQuestions(ctx, filter)
	if err != nil || page.Total != 1 || page.Items[0].VersionId != second.Question.VersionId || !page.Items[0].Writable {
		t.Fatalf("维护者应看到最新草稿 %v %v", page, err)
	}
	filter.Status = new(commonv1.QuestionStatus(2))
	filter.Keyword = ""
	page, err = c.PageQuestions(ctx, filter)
	if err != nil || page.Total != 1 || page.Items[0].VersionId != version {
		t.Fatalf("组卷应使用当前审核版 %v %v", page, err)
	}
	var read *adminv1.GetQuestionResponse
	read, err = c.GetQuestion(teacher, &adminv1.GetQuestionRequest{Id: id})
	if err != nil || read.Version.Stem != "3+4" || len(read.Versions) != 1 {
		t.Fatalf("读取草稿越权 %v %v", read, err)
	}
	_, err = versions.ReviewQuestionVersion(ctx, &adminv1.ReviewQuestionVersionRequest{Id: second.Question.VersionId, Revision: second.Question.Revision, Reason: "需要修改", RequestId: "reject"})
	if err != nil {
		t.Fatal(err)
	}
	var after string
	after, err = question.Freeze(teacher, store.Query(teacher), 1, 17, 1, 1, version, 0)
	if err != nil || after != snapshot {
		t.Fatalf("退回后快照发生变化 %v", err)
	}
	_, err = c.GetQuestion(catalogContext(t, 2), &adminv1.GetQuestionRequest{Id: id})
	if err == nil {
		t.Fatal("跨租户访问题目")
	}
}
