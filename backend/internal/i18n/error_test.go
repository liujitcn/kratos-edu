package i18n

import (
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/resource/i18n"
)

// TestBusinessError 验证业务错误按请求语言输出，并保留已有模板参数。
func TestBusinessError(t *testing.T) {
	catalog, err := i18n.NewI18n("manager", Assets())
	if err != nil {
		t.Fatal(err)
	}
	original := errors.Conflict("VERSION_CONFLICT", "记录已更新，请刷新后重试")
	mapped := BusinessError(original)
	if len(original.Metadata) != 0 {
		t.Fatal("不能改写业务层的原始错误")
	}
	shortage := errorsx.WithMessageKey(errorsx.Conflict("缺题"), "manager.practice.error.insufficient_questions", map[string]string{"Count": "17"})
	for locale, expected := range map[string]string{"en-US": "The record changed.", "zh-CN": "记录已更新", "ja-JP": "記録が更新", "zh-TW": "記錄已更新"} {
		localized := errors.FromError(i18n.LocalizeError(catalog, locale, "zh-CN", mapped))
		if localized.Code != 409 || !strings.Contains(localized.Message, expected) {
			t.Errorf("%s 版本冲突翻译异常 %v", locale, localized)
		}
		localized = errors.FromError(i18n.LocalizeError(catalog, locale, "zh-CN", BusinessError(shortage)))
		if !strings.Contains(localized.Message, "17") {
			t.Errorf("%s 缺题数量未显示 %v", locale, localized)
		}
	}
}

// TestImportMessages 验证多语言模板的列数、顺序以及逐行校验提示。
func TestImportMessages(t *testing.T) {
	for locale, want := range map[string]string{
		"zh-CN": "知识点编号无效", "zh-TW": "知識點編號無效",
		"ja-JP": "学習項目の番号が無効です。", "en-US": "Invalid learning objective ID.",
	} {
		ctx := biz.WithLocale(t.Context(), locale)
		for key, size := range map[string]int{"manager.import.roster_header": 2, "manager.import.question_header": 8} {
			header := Text(ctx, key, nil)
			columns := strings.Split(header, ",")
			if len(columns) != size || !MatchesHeader(key, columns) || MatchesHeader(key, []string{header}) {
				t.Fatalf("%s 模板列数异常 %q", locale, header)
			}
			columns[0], columns[1] = columns[1], columns[0]
			if MatchesHeader(key, columns) {
				t.Fatalf("%s 不得接受调换列顺序的模板 %q", locale, columns)
			}
		}
		if text := ValidationMessage(ctx, errorsx.InvalidArgument("知识点编号无效")); text != want {
			t.Fatalf("%s 预检结果应仅有本地化提示 %q", locale, text)
		}
	}
}
