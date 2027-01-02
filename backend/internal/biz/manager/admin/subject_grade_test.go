//go:build cgo

package admin

import (
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
)

// TestGradeCatalog 验证年级的学段唯一键及编辑范围。
func TestGradeCatalog(t *testing.T) {
	c := NewSubjectInfoCase(&biz.BaseCase{}, newCatalogStore(t))
	grades := NewSubjectGradeCase(c.BaseCase, c.store)
	ctx := catalogContext(t, 1)
	form := &adminv1.SaveGradeRequest{StageCode: "primary", GradeCode: "1", Name: "一年级", SortNo: 1, Enabled: new(true)}
	first, err := grades.SaveGrade(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	_, err = grades.SaveGrade(ctx, form)
	if errors.Reason(err) != errorsx.ReasonConflict {
		t.Fatalf("同学段重复编码应当冲突，实际 %v", err)
	}
	form.StageCode = "middle"
	_, err = grades.SaveGrade(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	form.Id = &first.Grade.Id
	_, err = grades.SaveGrade(ctx, form)
	if errors.Reason(err) != errorsx.ReasonConflict {
		t.Fatalf("编辑时未检查学段和编码 %v", err)
	}
	form.StageCode, form.Name, form.SortNo, form.Enabled = "primary", "小学一年级", 0, new(false)
	_, err = grades.SaveGrade(catalogContext(t, 2), form)
	if errors.Reason(err) != errorsx.ReasonResourceNotFound {
		t.Fatalf("跨租户更新年级应当失败，实际 %v", err)
	}
	_, err = grades.SaveGrade(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	var list *adminv1.GetTeachingCatalogResponse
	list, err = c.GetTeachingCatalog(ctx, &adminv1.GetTeachingCatalogRequest{GradeId: form.Id})
	if err != nil || len(list.Grades) != 1 || list.Grades[0].Name != form.Name || list.Grades[0].Enabled || list.Grades[0].SortNo != 0 {
		t.Fatalf("年级回显异常 %v %v", list, err)
	}
}
