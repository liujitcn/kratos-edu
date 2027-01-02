package task

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm/clause"
)

// Once 在调用方事务内占用请求号，业务失败时随事务释放。调用方需先校验当前授权。
func Once(ctx context.Context, q *query.Query, tenantID, actorID int64, req proto.Message, kind commonv1.ResourceKind, apply func() (int64, int32, error)) (int64, int32, error) {
	ref := req.ProtoReflect()
	field := ref.Descriptor().Fields().ByName("request_id")
	if field == nil || ref.Get(field).String() == "" {
		return 0, 0, errorsx.InvalidArgument("缺少请求编号")
	}
	code, err := resource(kind)
	if err != nil {
		return 0, 0, err
	}
	var raw []byte
	raw, err = proto.MarshalOptions{Deterministic: true}.Marshal(req)
	if err != nil {
		return 0, 0, err
	}
	op := string(ref.Descriptor().FullName())
	id := ref.Get(field).String()
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	r := q.TaskRequest
	record := &models.TaskRequest{TenantID: tenantID, ActorID: actorID, Operation: op, RequestID: id, PayloadDigest: digest, ResultKind: code, ExpiresAt: time.Now().UTC().Add(24 * time.Hour), CreatedBy: actorID, UpdatedBy: actorID}
	err = r.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(record)
	if err != nil {
		return 0, 0, err
	}
	var current *models.TaskRequest
	current, err = r.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(r.TenantID.Eq(tenantID), r.ActorID.Eq(actorID), r.Operation.Eq(op), r.RequestID.Eq(id)).First()
	if err != nil {
		return 0, 0, err
	}
	if current.PayloadDigest != digest || current.ResultKind != code {
		return 0, 0, errorsx.Conflict("同一请求编号不能用于不同内容")
	}
	if current.ResultID > 0 {
		return current.ResultID, current.ResultVersion, nil
	}
	var resultID int64
	var version int32
	resultID, version, err = apply()
	if err != nil {
		return 0, 0, err
	}
	if resultID <= 0 {
		return 0, 0, errorsx.Conflict("操作未产生有效结果")
	}
	_, err = r.WithContext(ctx).Where(r.TenantID.Eq(tenantID), r.ID.Eq(current.ID)).UpdateSimple(r.ResultID.Value(resultID), r.ResultVersion.Value(version))
	return resultID, version, err
}

// Event 在业务事务内追加可重试事件，相同对象版本和接收人只记录一次。
func Event(ctx context.Context, q *query.Query, tenantID, actorID int64, kind commonv1.TaskEventKind, target commonv1.ResourceKind, id int64, version int32, recipientID int64) error {
	code, err := resource(target)
	if err != nil {
		return err
	}
	if _, ok := commonv1.TaskEventKind_name[int32(kind)]; !ok || kind == 0 || id <= 0 {
		return errorsx.InvalidArgument("无效的教育事件")
	}
	key := fmt.Sprintf("%d:%s:%d:%d:%d", kind, code, id, version, recipientID)
	return q.TaskEvent.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&models.TaskEvent{TenantID: tenantID, EventKey: key, Kind: int32(kind), TargetKind: code, TargetID: id, TargetVersion: version, RecipientID: recipientID, Status: 1, NextRunAt: time.Now().UTC(), CreatedBy: actorID, UpdatedBy: actorID})
}

// resource 校验资源枚举并转换为持久化编码。
func resource(kind commonv1.ResourceKind) (string, error) {
	name, ok := commonv1.ResourceKind_name[int32(kind)]
	if !ok || kind == 0 {
		return "", errorsx.InvalidArgument("无效的教育资源")
	}
	return strings.ToLower(strings.TrimPrefix(name, "RESOURCE_KIND_")), nil
}
