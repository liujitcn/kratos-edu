package admin

import (
	"context"
	"errors"
	"time"

	"github.com/liujitcn/gorm-kit/repository"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/catalog"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
)

// SubjectInfoCase 管理学科业务。
type SubjectInfoCase struct {
	*biz.BaseCase
	store *data.Data
	repo  *data.SubjectInfoRepository
}

// NewSubjectInfoCase 创建学科业务实例。
func NewSubjectInfoCase(base *biz.BaseCase, store *data.Data) *SubjectInfoCase {
	return &SubjectInfoCase{BaseCase: base, store: store, repo: data.NewSubjectInfoRepository(store)}
}

// GetTeachingCatalog 按显示顺序返回当前租户的目录，保留停用条目供维护和历史回显。
func (c *SubjectInfoCase) GetTeachingCatalog(ctx context.Context, req *adminv1.GetTeachingCatalogRequest) (*adminv1.GetTeachingCatalogResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	return catalog.Load(ctx, c.store.Query(ctx), actor.TenantId, req.GetSubjectId(), req.GetGradeId(), req.GetTextbookId(), false)
}

// SaveSubjectInfo 新增或修改学科，学科编码在租户内唯一。
func (c *SubjectInfoCase) SaveSubjectInfo(ctx context.Context, req *adminv1.SaveSubjectInfoRequest) (*adminv1.SaveSubjectInfoResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	subject := &models.SubjectInfo{
		ID: req.GetId(), TenantID: actor.TenantId, Code: req.GetCode(),
		Name: req.GetName(), SortNo: req.GetSortNo(), Enabled: req.GetEnabled(),
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		if req.Id == nil {
			return c.repo.Create(ctx, subject)
		}
		q := c.store.Query(ctx).SubjectInfo
		_, err = q.WithContext(ctx).Where(q.TenantID.Eq(actor.TenantId), q.ID.Eq(subject.ID)).UpdateSimple(
			q.Code.Value(subject.Code), q.Name.Value(subject.Name), q.SortNo.Value(subject.SortNo),
			q.Enabled.Value(subject.Enabled), q.UpdatedBy.Value(actor.UserId), q.UpdatedAt.Value(time.Now()),
		)
		if err != nil {
			return err
		}
		subject, err = c.repo.Find(ctx, repository.Where(q.TenantID.Eq(actor.TenantId), q.ID.Eq(subject.ID)))
		if err != nil {
			return err
		}
		if subject.Code != req.GetCode() || subject.Name != req.GetName() || subject.SortNo != req.GetSortNo() || subject.Enabled != req.GetEnabled() {
			return errorsx.PermissionDenied("无权修改该学科")
		}
		return nil
	})
	if err != nil {
		if errorsx.IsDuplicateKey(err) || errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorsx.UniqueConflict("同一租户的学科编码重复", models.TableNameSubjectInfo, "code", "unique_subject_info").WithCause(err)
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.ResourceNotFound("学科不存在")
		}
		return nil, err
	}
	return &adminv1.SaveSubjectInfoResponse{Subject: subjectInfoDTO(subject)}, nil
}

// subjectInfoDTO 转换学科记录，时间统一使用带时区的 RFC3339 格式。
func subjectInfoDTO(subject *models.SubjectInfo) *adminv1.SubjectInfo {
	return &adminv1.SubjectInfo{
		Id: subject.ID, TenantId: subject.TenantID, Code: subject.Code, Name: subject.Name,
		SortNo: subject.SortNo, Enabled: subject.Enabled,
		CreatedBy: subject.CreatedBy, UpdatedBy: subject.UpdatedBy,
		CreatedAt: subject.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: subject.UpdatedAt.UTC().Format(time.RFC3339Nano),
		DeletedAt: int64(subject.DeletedAt),
	}
}
