package admin

import (
	"context"
	"errors"
	"time"

	"github.com/liujitcn/gorm-kit/repository"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
)

// SubjectGradeCase 管理年级业务。
type SubjectGradeCase struct {
	*biz.BaseCase
	store *data.Data
	repo  *data.SubjectGradeRepository
}

// NewSubjectGradeCase 创建年级业务实例。
func NewSubjectGradeCase(base *biz.BaseCase, store *data.Data) *SubjectGradeCase {
	return &SubjectGradeCase{BaseCase: base, store: store, repo: data.NewSubjectGradeRepository(store)}
}

// SaveGrade 新增或修改年级，年级编码在同租户同学段内唯一。
func (c *SubjectGradeCase) SaveGrade(ctx context.Context, req *adminv1.SaveGradeRequest) (*adminv1.SaveGradeResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	grade := &models.SubjectGrade{
		ID: req.GetId(), TenantID: actor.TenantId, StageCode: req.GetStageCode(), GradeCode: req.GetGradeCode(),
		Name: req.GetName(), SortNo: req.GetSortNo(), Enabled: req.GetEnabled(),
	}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		if req.Id == nil {
			return c.repo.Create(ctx, grade)
		}
		q := c.store.Query(ctx).SubjectGrade
		// 显式更新零值，允许把已启用条目停用或将顺序改为 0。
		_, err = q.WithContext(ctx).Where(q.TenantID.Eq(actor.TenantId), q.ID.Eq(grade.ID)).UpdateSimple(
			q.StageCode.Value(grade.StageCode), q.GradeCode.Value(grade.GradeCode), q.Name.Value(grade.Name),
			q.SortNo.Value(grade.SortNo), q.Enabled.Value(grade.Enabled), q.UpdatedBy.Value(actor.UserId), q.UpdatedAt.Value(time.Now()),
		)
		if err != nil {
			return err
		}
		grade, err = c.repo.Find(ctx, repository.Where(q.TenantID.Eq(actor.TenantId), q.ID.Eq(grade.ID)))
		if err != nil {
			return err
		}
		if grade.StageCode != req.GetStageCode() || grade.GradeCode != req.GetGradeCode() || grade.Name != req.GetName() || grade.SortNo != req.GetSortNo() || grade.Enabled != req.GetEnabled() {
			return errorsx.PermissionDenied("无权修改该年级")
		}
		return nil
	})
	if err != nil {
		if errorsx.IsDuplicateKey(err) || errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorsx.UniqueConflict("同一学段的年级编码重复", models.TableNameSubjectGrade, "grade_code", "unique_subject_grade").WithCause(err)
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.ResourceNotFound("年级不存在")
		}
		return nil, err
	}
	return &adminv1.SaveGradeResponse{Grade: subjectGradeDTO(grade)}, nil
}

// subjectGradeDTO 转换年级记录，时间统一使用带时区的 RFC3339 格式。
func subjectGradeDTO(grade *models.SubjectGrade) *adminv1.SubjectGrade {
	return &adminv1.SubjectGrade{
		Id: grade.ID, TenantId: grade.TenantID, StageCode: grade.StageCode, GradeCode: grade.GradeCode,
		Name: grade.Name, SortNo: grade.SortNo, Enabled: grade.Enabled,
		CreatedBy: grade.CreatedBy, UpdatedBy: grade.UpdatedBy,
		CreatedAt: grade.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: grade.UpdatedAt.UTC().Format(time.RFC3339Nano),
		DeletedAt: int64(grade.DeletedAt),
	}
}
