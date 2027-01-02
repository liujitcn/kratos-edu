package app

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/catalog"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
)

// SubjectInfoCase 负责学习目录业务。
type SubjectInfoCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewSubjectInfoCase 创建学习目录业务实例。
func NewSubjectInfoCase(base *biz.BaseCase, store *data.Data) *SubjectInfoCase {
	return &SubjectInfoCase{BaseCase: base, store: store}
}

// GetStudyCatalog 只下发启用中的目录选项。
func (c *SubjectInfoCase) GetStudyCatalog(ctx context.Context, req *appv1.GetStudyCatalogRequest) (*appv1.GetStudyCatalogResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	var data *adminv1.GetTeachingCatalogResponse
	data, err = catalog.Load(ctx, c.store.Query(ctx), actor.TenantId, req.GetSubjectId(), req.GetGradeId(), req.GetTextbookId(), true)
	if err != nil {
		return nil, err
	}
	out := &appv1.GetStudyCatalogResponse{}
	for _, v := range data.Grades {
		out.Grades = append(out.Grades, &appv1.CatalogGrade{Id: v.Id, Name: v.Name, StageCode: v.StageCode, GradeCode: v.GradeCode})
	}
	for _, v := range data.Subjects {
		out.Subjects = append(out.Subjects, &appv1.CatalogSubject{Id: v.Id, Name: v.Name, Code: v.Code})
	}
	for _, v := range data.Textbooks {
		out.Textbooks = append(out.Textbooks, &appv1.Textbook{Id: v.Id, SubjectId: v.SubjectId, GradeId: v.GradeId, Name: v.Name, Edition: v.Edition, Volume: v.Volume, Enabled: true})
	}
	for _, v := range data.Chapters {
		out.Chapters = append(out.Chapters, &appv1.Chapter{Id: v.Id, TextbookId: v.TextbookId, Name: v.Name, ParentId: v.ParentId, PointIds: v.PointIds, SortNo: v.SortNo, Enabled: true})
	}
	for _, v := range data.Points {
		out.Points = append(out.Points, &appv1.KnowledgePoint{Id: v.Id, SubjectId: v.SubjectId, Name: v.Name, Code: v.Code, ParentId: v.ParentId, SortNo: v.SortNo, Enabled: true})
	}
	return out, nil
}
