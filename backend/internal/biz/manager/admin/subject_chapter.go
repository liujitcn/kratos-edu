package admin

import (
	"context"
	"errors"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/catalog"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SubjectChapterCase 管理教材章节业务。
type SubjectChapterCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewSubjectChapterCase 创建教材章节业务实例。
func NewSubjectChapterCase(base *biz.BaseCase, store *data.Data) *SubjectChapterCase {
	return &SubjectChapterCase{BaseCase: base, store: store}
}

// SaveChapter 维护章节并检查引用范围。
func (c *SubjectChapterCase) SaveChapter(ctx context.Context, req *adminv1.SaveChapterRequest) (*adminv1.SaveChapterResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	t := actor.TenantId
	row := &models.SubjectChapter{ID: req.GetId(), TenantID: t, CreatedBy: actor.UserId, UpdatedBy: actor.UserId, TextbookID: req.TextbookId, ParentID: req.ParentId, Name: req.Name, SortNo: req.SortNo, Enabled: req.Enabled}
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		x := q.SubjectChapter
		b := q.SubjectTextbook
		var book *models.SubjectTextbook
		book, err = b.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(b.TenantID.Eq(t), b.ID.Eq(req.TextbookId), b.Enabled.Is(true)).First()
		if err != nil {
			return err
		}
		if len(req.PointIds) > 0 {
			err = question.ValidatePoints(ctx, q, t, book.SubjectID, book.GradeID, req.PointIds)
			if err != nil {
				return err
			}
		}
		scope := x.WithContext(ctx).Where(x.TenantID.Eq(t), x.TextbookID.Eq(req.TextbookId))
		if req.SortNo < 0 || req.ParentId < 0 {
			return errorsx.InvalidArgument("排序和父节点不能为负数")
		}
		var nodes []*models.SubjectChapter
		nodes, err = scope.WithContext(ctx).Find()
		if err != nil {
			return err
		}
		parents := make(map[int64]int64, len(nodes))
		for _, v := range nodes {
			if v.Enabled || !req.Enabled {
				parents[v.ID] = v.ParentID
			}
		}
		err = catalog.CheckParent(parents, row.ID, req.ParentId)
		if err != nil {
			return err
		}
		if row.ID == 0 {
			err = x.WithContext(ctx).Create(row)
		} else {
			_, err = scope.WithContext(ctx).Where(x.ID.Eq(row.ID)).First()
			if err != nil {
				return err
			}
			_, err = scope.Where(x.ID.Eq(row.ID)).Select(x.ParentID, x.Name, x.SortNo, x.Enabled, x.UpdatedBy, x.UpdatedAt).Updates(row)
		}
		if err != nil {
			return err
		}
		link := q.SubjectChapterPoint
		var links []*models.SubjectChapterPoint
		links, err = link.WithContext(ctx).Where(link.TenantID.Eq(t), link.ChapterID.Eq(row.ID)).Find()
		if err != nil {
			return err
		}
		// 保留未改变的关联，避免连续编辑章节产生重复的删除时间和唯一键。
		existing := make(map[int64]*models.SubjectChapterPoint, len(links))
		for _, item := range links {
			existing[item.PointID] = item
		}
		for i, id := range req.PointIds {
			order := int32(i + 1)
			if item := existing[id]; item == nil {
				err = link.WithContext(ctx).Create(&models.SubjectChapterPoint{TenantID: t, ChapterID: row.ID, PointID: id, SortNo: order, CreatedBy: actor.UserId, UpdatedBy: actor.UserId})
			} else {
				delete(existing, id)
				if item.SortNo != order {
					_, err = link.WithContext(ctx).Where(link.TenantID.Eq(t), link.ID.Eq(item.ID)).UpdateSimple(link.SortNo.Value(order), link.UpdatedBy.Value(actor.UserId))
				}
			}
			if err != nil {
				return err
			}
		}
		if len(existing) > 0 {
			removed := make([]int64, 0, len(existing))
			for _, item := range existing {
				removed = append(removed, item.ID)
			}
			_, err = link.WithContext(ctx).Where(link.TenantID.Eq(t), link.ID.In(removed...)).Delete()
		}
		return err
	})
	if err != nil {
		if errorsx.IsDuplicateKey(err) || errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorsx.Conflict("章节重复")
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorsx.InvalidArgument("章节或引用的目录不存在或已停用")
		}
		return nil, err
	}
	return &adminv1.SaveChapterResponse{Chapter: &adminv1.Chapter{Id: row.ID, TextbookId: req.TextbookId, ParentId: req.ParentId, Name: req.Name, SortNo: req.SortNo, Enabled: req.Enabled, PointIds: req.PointIds, UpdatedAt: relations.Stamp(row.UpdatedAt)}}, nil
}
