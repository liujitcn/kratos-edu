package report

import (
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
)

// TestSummaryLocale 验证无样本、零正确和满分的摘要，知识点名称始终保留原文。
func TestSummaryLocale(t *testing.T) {
	for locale, expected := range map[string][2]string{
		"zh-CN": {"本期暂无", "本期首次作答 2 题，正确 0 题。建议优先复习小数。"},
		"zh-TW": {"本期尚無", "本期首次作答 2 題，答對 0 題。建議優先複習小数。"},
		"en-US": {"No first attempts", "First attempts this period: 0 correct out of 2. Review 小数 first."},
		"ja-JP": {"この期間に採点済み", "この期間の初回解答は2問で、正解は0問でした。まず「小数」を復習しましょう。"},
	} {
		ctx := biz.WithLocale(t.Context(), locale)
		s, err := New("", "", time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Finish(ctx, nil); err != nil || !strings.HasPrefix(s.Class.Narrative, expected[0]) {
			t.Fatalf("%s 空报告异常 %q %v", locale, s.Class.Narrative, err)
		}
		s.Class.Metrics.SampleCount = 2
		s.Class.Points = []*adminv1.Mastery{{Name: "小数", RateBp: new(int32(0))}}
		if err = s.Finish(ctx, nil); err != nil || s.Class.Narrative != expected[1] {
			t.Fatalf("%s 摘要异常 %q %v", locale, s.Class.Narrative, err)
		}
		s.Class.Metrics.CorrectCount = 2
		s.Class.Points[0].RateBp = new(int32(10000))
		if err = s.Finish(ctx, nil); err != nil || strings.Contains(s.Class.Narrative, "小数") {
			t.Fatalf("%s 满分报告不应建议复习 %q %v", locale, s.Class.Narrative, err)
		}
	}
}
