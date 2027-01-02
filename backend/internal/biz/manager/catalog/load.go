package catalog

import (
	"context"

	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// Load 批量读取目录并按章节绑定知识点，学习端跳过停用分支。
func Load(ctx context.Context, q *query.Query, t, subjectID, gradeID, bookID int64, active bool) (*adminv1.GetTeachingCatalogResponse, error) {
	g, s, b, h, p, c := q.SubjectGrade, q.SubjectInfo, q.SubjectTextbook, q.SubjectChapter, q.SubjectKnowledgePoint, q.SubjectChapterPoint
	grades := g.WithContext(ctx).Where(g.TenantID.Eq(t))
	subjects := s.WithContext(ctx).Where(s.TenantID.Eq(t))
	books := b.WithContext(ctx).Where(b.TenantID.Eq(t))
	if active {
		grades = grades.Where(g.Enabled.Is(true))
		subjects = subjects.Where(s.Enabled.Is(true))
		books = books.Where(b.Enabled.Is(true))
	}
	if gradeID != 0 {
		grades = grades.Where(g.ID.Eq(gradeID))
	}
	if subjectID != 0 {
		subjects = subjects.Where(s.ID.Eq(subjectID))
	}
	if bookID != 0 {
		books = books.Where(b.ID.Eq(bookID))
	}
	result := &adminv1.GetTeachingCatalogResponse{}
	gs, err := grades.Order(g.SortNo, g.ID).Find()
	if err != nil {
		return nil, err
	}
	var gradeIDs, subjectIDs, bookIDs, chapterIDs []int64
	for _, v := range gs {
		gradeIDs = append(gradeIDs, v.ID)
		result.Grades = append(result.Grades, &adminv1.SubjectGrade{Id: v.ID, TenantId: t, StageCode: v.StageCode, GradeCode: v.GradeCode, Name: v.Name, SortNo: v.SortNo, Enabled: v.Enabled, CreatedBy: v.CreatedBy, UpdatedBy: v.UpdatedBy, CreatedAt: relations.Stamp(v.CreatedAt), UpdatedAt: relations.Stamp(v.UpdatedAt), DeletedAt: int64(v.DeletedAt)})
	}
	var ss []*models.SubjectInfo
	ss, err = subjects.Order(s.SortNo, s.ID).Find()
	if err != nil {
		return nil, err
	}
	for _, v := range ss {
		subjectIDs = append(subjectIDs, v.ID)
		result.Subjects = append(result.Subjects, &adminv1.SubjectInfo{Id: v.ID, TenantId: t, Code: v.Code, Name: v.Name, SortNo: v.SortNo, Enabled: v.Enabled, CreatedBy: v.CreatedBy, UpdatedBy: v.UpdatedBy, CreatedAt: relations.Stamp(v.CreatedAt), UpdatedAt: relations.Stamp(v.UpdatedAt), DeletedAt: int64(v.DeletedAt)})
	}
	if len(subjectIDs) == 0 {
		return result, nil
	}
	var bs []*models.SubjectTextbook
	bs, err = books.Where(b.GradeID.In(gradeIDs...), b.SubjectID.In(subjectIDs...)).Order(b.ID).Find()
	if err != nil {
		return nil, err
	}
	for _, v := range bs {
		bookIDs = append(bookIDs, v.ID)
		result.Textbooks = append(result.Textbooks, &adminv1.Textbook{Id: v.ID, SubjectId: v.SubjectID, GradeId: v.GradeID, Name: v.Name, Edition: v.Edition, Volume: v.Volume, Enabled: v.Enabled, UpdatedAt: relations.Stamp(v.UpdatedAt)})
	}
	var ps []*models.SubjectKnowledgePoint
	ps, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.SubjectID.In(subjectIDs...)).Order(p.SortNo, p.ID).Find()
	if err != nil {
		return nil, err
	}
	parents := map[int64]int64{}
	for _, v := range ps {
		if v.Enabled || !active {
			parents[v.ID] = v.ParentID
		}
	}
	valid := map[int64]bool{}
	for _, v := range ps {
		if active && !reachable(parents, v.ID) {
			continue
		}
		valid[v.ID] = true
		result.Points = append(result.Points, &adminv1.KnowledgePoint{Id: v.ID, SubjectId: v.SubjectID, ParentId: v.ParentID, Code: v.Code, Name: v.Name, SortNo: v.SortNo, Enabled: v.Enabled, UpdatedAt: relations.Stamp(v.UpdatedAt)})
	}
	if len(bookIDs) == 0 {
		return result, nil
	}
	var hs []*models.SubjectChapter
	hs, err = h.WithContext(ctx).Where(h.TenantID.Eq(t), h.TextbookID.In(bookIDs...)).Order(h.SortNo, h.ID).Find()
	if err != nil {
		return nil, err
	}
	clear(parents)
	for _, v := range hs {
		if v.Enabled || !active {
			parents[v.ID] = v.ParentID
		}
	}
	byID := map[int64]*adminv1.Chapter{}
	for _, v := range hs {
		if active && !reachable(parents, v.ID) {
			continue
		}
		chapterIDs = append(chapterIDs, v.ID)
		byID[v.ID] = &adminv1.Chapter{Id: v.ID, TextbookId: v.TextbookID, ParentId: v.ParentID, Name: v.Name, SortNo: v.SortNo, Enabled: v.Enabled, UpdatedAt: relations.Stamp(v.UpdatedAt)}
		result.Chapters = append(result.Chapters, byID[v.ID])
	}
	if len(chapterIDs) == 0 {
		return result, nil
	}
	var links []*models.SubjectChapterPoint
	links, err = c.WithContext(ctx).Where(c.TenantID.Eq(t), c.ChapterID.In(chapterIDs...)).Order(c.SortNo, c.ID).Find()
	if err != nil {
		return nil, err
	}
	for _, v := range links {
		if valid[v.PointID] {
			row := byID[v.ChapterID]
			row.PointIds = append(row.PointIds, v.PointID)
		}
	}
	return result, nil
}

// CheckParent 限定在当前教材或学科内沿父链向上校验，禁止成环。
func CheckParent(parents map[int64]int64, id, parentID int64) error {
	delete(parents, id)
	if !reachable(parents, parentID) {
		return errorsx.InvalidArgument("父节点不可用或会造成循环引用")
	}
	return nil
}

// reachable 仅在父链完整并最终到达根节点时返回真。
func reachable(parents map[int64]int64, id int64) bool {
	for range len(parents) + 1 {
		if id == 0 {
			return true
		}
		next, ok := parents[id]
		if !ok {
			return false
		}
		id = next
	}
	return false
}
