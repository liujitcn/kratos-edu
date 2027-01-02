//go:build cgo

package admin

import (
	"testing"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
)

// TestCatalogBranches 验证章节与知识点父链、跨学科隔离、连续保存及旧版历史回显。
func TestCatalogBranches(t *testing.T) {
	c := NewSubjectInfoCase(&biz.BaseCase{}, newCatalogStore(t))
	grades := NewSubjectGradeCase(c.BaseCase, c.store)
	books := NewSubjectTextbookCase(c.BaseCase, c.store)
	points := NewSubjectKnowledgePointCase(c.BaseCase, c.store)
	chapters := NewSubjectChapterCase(c.BaseCase, c.store)
	ctx := catalogContext(t, 1)
	grade, err := grades.SaveGrade(ctx, &adminv1.SaveGradeRequest{GradeCode: "1", StageCode: "primary", Name: "一年级", Enabled: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	var math, art *adminv1.SaveSubjectInfoResponse
	math, err = c.SaveSubjectInfo(ctx, &adminv1.SaveSubjectInfoRequest{Code: "math", Name: "数学", Enabled: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	art, err = c.SaveSubjectInfo(ctx, &adminv1.SaveSubjectInfoRequest{Code: "art", Name: "美术", Enabled: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	edition := &adminv1.SaveTextbookRequest{SubjectId: math.Subject.Id, GradeId: grade.Grade.Id, Name: "数学课本", Edition: "第一版", Volume: "上册", Enabled: true}
	var book *adminv1.SaveTextbookResponse
	book, err = books.SaveTextbook(ctx, edition)
	if err != nil {
		t.Fatal(err)
	}
	point := &adminv1.SaveKnowledgePointRequest{SubjectId: math.Subject.Id, Name: "数", Code: "M1", Enabled: true}
	var first, child, other *adminv1.SaveKnowledgePointResponse
	first, err = points.SaveKnowledgePoint(ctx, point)
	if err != nil {
		t.Fatal(err)
	}
	child, err = points.SaveKnowledgePoint(ctx, &adminv1.SaveKnowledgePointRequest{SubjectId: math.Subject.Id, ParentId: first.Point.Id, Name: "认识数字", Code: "M2", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	point.Id, point.ParentId = &first.Point.Id, child.Point.Id
	_, err = points.SaveKnowledgePoint(ctx, point)
	if err == nil {
		t.Fatal("不应允许知识点以自己的后代为上级")
	}
	other, err = points.SaveKnowledgePoint(ctx, &adminv1.SaveKnowledgePointRequest{SubjectId: art.Subject.Id, Name: "色彩", Code: "A1", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	chapter := &adminv1.SaveChapterRequest{TextbookId: book.Textbook.Id, Name: "第一单元", PointIds: []int64{other.Point.Id}, Enabled: true}
	_, err = chapters.SaveChapter(ctx, chapter)
	if err == nil {
		t.Fatal("不应关联其他学科的知识点")
	}
	chapter.PointIds = []int64{first.Point.Id, child.Point.Id}
	var saved, sub *adminv1.SaveChapterResponse
	saved, err = chapters.SaveChapter(ctx, chapter)
	if err != nil {
		t.Fatal(err)
	}
	sub, err = chapters.SaveChapter(ctx, &adminv1.SaveChapterRequest{TextbookId: book.Textbook.Id, Name: "第一节", ParentId: saved.Chapter.Id, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	chapter.Id, chapter.ParentId = &saved.Chapter.Id, sub.Chapter.Id
	_, err = chapters.SaveChapter(ctx, chapter)
	if err == nil {
		t.Fatal("不应允许章节以自己的后代为上级")
	}
	chapter.ParentId = 0
	for i := range 3 {
		chapter.SortNo = int32(i)
		saved, err = chapters.SaveChapter(ctx, chapter)
		if err != nil {
			t.Fatalf("连续编辑章节失败 %v", err)
		}
		if saved.Chapter.UpdatedAt == "" || saved.Chapter.UpdatedAt == "0001-01-01T00:00:00Z" {
			t.Fatalf("未回显更新时间 %v", saved.Chapter)
		}
	}
	edition.Id, edition.Enabled = &book.Textbook.Id, false
	_, err = books.SaveTextbook(ctx, edition)
	if err != nil {
		t.Fatal(err)
	}
	edition.Id, edition.Edition, edition.Enabled = nil, "第二版", true
	_, err = books.SaveTextbook(ctx, edition)
	if err != nil {
		t.Fatal(err)
	}
	var catalog *adminv1.GetTeachingCatalogResponse
	catalog, err = c.GetTeachingCatalog(ctx, &adminv1.GetTeachingCatalogRequest{})
	if err != nil || len(catalog.Textbooks) != 2 || catalog.Textbooks[0].Enabled || len(catalog.Chapters) != 2 {
		t.Fatalf("停用旧版后应保留历史 %v %v", catalog, err)
	}
	for _, row := range catalog.Chapters {
		if row.Id == saved.Chapter.Id && (row.SortNo != 2 || len(row.PointIds) != 2 || row.PointIds[1] != child.Point.Id) {
			t.Fatalf("章节排序或知识点关联错误 %v", row)
		}
	}
}
