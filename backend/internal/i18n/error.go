package i18n

import (
	"context"
	"errors"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/resource/i18n"
)

// BusinessError 为教育业务自定义错误补充消息键，保留底座已有的消息键和错误参数。
func BusinessError(err error) error {
	e, ok := errors.AsType[*kerrors.Error](err)
	if !ok || e.Metadata[errorsx.METADATA_KEY_MESSAGE_KEY] != "" {
		return err
	}
	switch e.Reason {
	case "INVALID_INPUT", "INVITE_INVALID", "APPLICATION_EXPIRED", "VERSION_CONFLICT",
		"ACCESS_REVOKED", "NOT_RELEASED", "MODEL_UNAVAILABLE", "ALREADY_JOINED",
		"ALREADY_SUBMITTED", "APPLICATION_PENDING", "FAMILY_ALREADY_JOINED",
		"FAMILY_APPLICATION_PENDING", "ROSTER_CONFLICT", "WINDOW_CLOSED":
		return errorsx.WithMessageKey(kerrors.Clone(e), errorsx.MessageKey(e.Message), nil)
	}
	return err
}

// ValidationMessage 预检的逐行错误不会经过错误中间件，只返回本地化后的用户提示。
func ValidationMessage(ctx context.Context, err error) string {
	localized := i18n.LocalizeError(messages, biz.LocaleFromContext(ctx), "zh-CN", BusinessError(err))
	return kerrors.FromError(localized).Message
}
