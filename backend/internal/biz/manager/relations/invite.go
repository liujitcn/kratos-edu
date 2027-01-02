package relations

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"github.com/liujitcn/kratos-kit/sdk"
	"gorm.io/gorm/clause"
)

// InviteError 统一返回无效签名、错误用途、已核销或过期邀请的提示。
func InviteError() error {
	return errors.BadRequest("INVITE_INVALID", "邀请已失效，请重新扫码")
}

// SignInvite 用底座派生的独立密钥绑定租户、用途及数据库不可变邀请记录。
func SignInvite(ctx context.Context, tenantID int64, scope string, id int64) (string, error) {
	provider := sdk.Runtime.GetKey()
	if provider == nil {
		return "", errors.InternalServer("INVITE_KEY_MISSING", "邀请签名服务不可用")
	}
	key, err := provider.Derive(ctx, "kratos-edu:invitation/v1")
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	body := strconv.FormatInt(id, 10)
	_, err = fmt.Fprintf(mac, "%d/%s/%s", tenantID, scope, body)
	if err != nil {
		return "", err
	}
	return scope + "." + body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// VerifyInvite 核对二维码用途和签名。剩余有效期及范围必须使用当前库内记录判断。
func VerifyInvite(ctx context.Context, tenantID int64, scope, token string) (int64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != scope {
		return 0, InviteError()
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, InviteError()
	}
	var signature string
	signature, err = SignInvite(ctx, tenantID, scope, id)
	if err != nil {
		return 0, err
	}
	if !hmac.Equal([]byte(signature), []byte(token)) {
		return 0, InviteError()
	}
	return id, nil
}

// Snapshot 固定授权 ID 顺序，复用码时不受客户端选择顺序影响。
func Snapshot(ids []int64) (string, error) {
	ordered := append([]int64{}, ids...)
	slices.Sort(ordered)
	raw, err := json.Marshal(ordered)
	return string(raw), err
}

// IDs 解码邀请时保存的实际授权范围。
func IDs(snapshot string) ([]int64, error) {
	var ids []int64
	err := json.Unmarshal([]byte(snapshot), &ids)
	return ids, err
}

// ValidateReview 按提交版本校验申请。邀请过期不影响尚在有效期内的申请。
func ValidateReview(status, version, want int32, expires time.Time) error {
	if status == 5 || (status == 1 && !expires.After(time.Now())) {
		return errors.Conflict("APPLICATION_EXPIRED", "申请已过期，请重新扫码")
	}
	if status != 1 || version != want {
		return Conflict()
	}
	return nil
}

// RevokeLink 在最后一名家长退出时结束孩子与花名册的对应关系。
func RevokeLink(ctx context.Context, q *query.Query, tenantID, actorID, grantID int64, reason string) error {
	g, l := q.ClassroomGuardian, q.ClassroomStudentLink
	grant, err := g.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(g.TenantID.Eq(tenantID), g.ID.Eq(grantID), g.ActiveSlot.Eq(1)).First()
	if err != nil {
		return AccessError(err)
	}
	_, err = l.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(l.TenantID.Eq(tenantID), l.ID.Eq(grant.LinkID), l.ActiveSlot.Eq(1)).First()
	if err != nil {
		return AccessError(err)
	}
	now := time.Now()
	_, err = g.WithContext(ctx).Where(g.TenantID.Eq(tenantID), g.ID.Eq(grantID)).UpdateSimple(g.RevokedAt.Value(now), g.RevokeReason.Value(reason), g.ActiveSlot.Null(), g.UpdatedBy.Value(actorID))
	if err != nil {
		return err
	}
	err = task.Event(ctx, q, tenantID, actorID, commonv1.TaskEventKind_TASK_EVENT_KIND_VISIBILITY_CHANGED, commonv1.ResourceKind_RESOURCE_KIND_CLASSROOM_GUARDIAN, grantID, 1, grant.GuardianID)
	if err != nil {
		return err
	}
	var other []*models.ClassroomGuardian
	other, err = g.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(g.TenantID.Eq(tenantID), g.LinkID.Eq(grant.LinkID), g.ActiveSlot.Eq(1)).Limit(1).Find()
	if err != nil || len(other) > 0 {
		return err
	}
	_, err = l.WithContext(ctx).Where(l.TenantID.Eq(tenantID), l.ID.Eq(grant.LinkID)).UpdateSimple(l.EndedAt.Value(now), l.ActiveSlot.Null(), l.UpdatedBy.Value(actorID))
	return err
}
