package assessment

import (
	"slices"
	"testing"

	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
)

// TestCheckResponse 核对多选无序判定、无效选项和主观题待批。
func TestCheckResponse(t *testing.T) {
	item := &Item{Seq: 1, MaxScore: 250, Question: question.Snapshot{
		Kind: 2, AnswerKey: []string{"A", "B"}, Options: []question.Option{{ID: "A"}, {ID: "B"}, {ID: "C"}},
	}}
	out, err := item.Check([]string{"B", "A"})
	if err != nil || out.GetScore() != 250 {
		t.Fatalf("多选换序判定异常 %v %v", out, err)
	}
	for _, response := range [][]string{{"A", "A"}, {"X"}} {
		_, err = item.Check(response)
		if err == nil {
			t.Fatalf("错误接受无效或重复选项 %v", response)
		}
	}
	for _, response := range [][]string{nil, {"A"}, {"A", "C"}} {
		out, err = item.Check(response)
		if err != nil || out.Verdict != 2 || out.Score == nil || out.GetScore() != 0 {
			t.Fatalf("未答、漏选或错选应计零分 %v %v", out, err)
		}
	}
	item.Question.Kind = 5
	out, err = item.Check([]string{"解题过程"})
	if err != nil || out.Verdict != 4 || out.Score != nil {
		t.Fatalf("主观题不得自动终判 %v %v", out, err)
	}
}

// TestValidateResults 核对总分、部分评分和重复题号的约束。
func TestValidateResults(t *testing.T) {
	sheet := []*Item{{Seq: 1, MaxScore: 150}, {Seq: 2, MaxScore: 350}}
	partial := []*adminv1.GradingResult{{Seq: 1, Verdict: 3, Score: new(int32(100))}}
	sum, missed, err := ValidateResults(sheet, new(int32(450)), partial)
	if err != nil || sum != 450 || !slices.Equal(missed, []int32{1}) {
		t.Fatalf("仅应记录明确勾选的错题 %d %v %v", sum, missed, err)
	}
	for _, total := range []*int32{nil, new(int32(99)), new(int32(451))} {
		_, _, err = ValidateResults(sheet, total, partial)
		if err == nil {
			t.Fatal("部分评分必须填写与明细一致的总分")
		}
	}
	_, _, err = ValidateResults(sheet, nil, []*adminv1.GradingResult{{Seq: 1, Verdict: 1}, {Seq: 1, Verdict: 2}})
	if err == nil {
		t.Fatal("重复题号不能计分")
	}
}
