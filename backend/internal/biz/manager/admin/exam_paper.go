package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm/clause"
)

// ExamPaperCase 试卷业务。
type ExamPaperCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewExamPaperCase 创建试卷业务实例。
func NewExamPaperCase(baseCase *biz.BaseCase, store *data.Data) *ExamPaperCase {
	return &ExamPaperCase{BaseCase: baseCase, store: store}
}

// PagePapers 查询当前老师的个人试卷。
func (c *ExamPaperCase) PagePapers(ctx context.Context, req *adminv1.PagePapersRequest) (*adminv1.PagePapersResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	p := s.Q.ExamPaper
	d := p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.OwnerID.Eq(s.UserID))
	if req.SubjectId != nil {
		d = d.Where(p.SubjectID.Eq(req.GetSubjectId()))
	}
	if req.GradeId != nil {
		d = d.Where(p.GradeID.Eq(req.GetGradeId()))
	}
	if req.Status != nil {
		d = d.Where(p.Status.Eq(int32(req.GetStatus())))
	}
	out := &adminv1.PagePapersResponse{}
	var papers []*models.ExamPaper
	papers, out.Total, err = d.Order(p.ID.Desc()).FindByPage(assessment.Page(req.GetPageNum(), req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	for _, row := range papers {
		i := s.Q.ExamPaperItem
		var count int64
		count, err = i.WithContext(ctx).Where(i.TenantID.Eq(s.TenantID), i.PaperID.Eq(row.ID)).Count()
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, examPaper(row, int(count)))
	}
	return out, nil
}

// GetPaper 查看本人试卷与已引用场次。
func (c *ExamPaperCase) GetPaper(ctx context.Context, req *adminv1.GetPaperRequest) (*adminv1.GetPaperResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var row *models.ExamPaper
	row, err = ownedPaper(ctx, s.Q, s, req.Id, false)
	if err != nil {
		return nil, err
	}
	var items []*assessment.Item
	items, err = paperItems(ctx, s, row.ID)
	if err != nil {
		return nil, err
	}
	out := &adminv1.GetPaperResponse{Paper: examPaper(row, len(items)), Items: assessment.Teaching(items, true)}
	e := s.Q.ExamSession
	err = e.WithContext(ctx).Where(e.TenantID.Eq(s.TenantID), e.PaperID.Eq(row.ID), e.TeacherID.Eq(s.UserID)).Order(e.ID).Pluck(e.ID, &out.SessionIds)
	return out, err
}

// SavePaper 生成真实题面和总分，已用于考试的试卷只允许另存。
func (c *ExamPaperCase) SavePaper(ctx context.Context, req *adminv1.SavePaperRequest) (*adminv1.SavePaperResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var paper *models.ExamPaper
	var id int64
	id, _, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_EXAM_PAPER, func(q *query.Query) error {
		if req.Id != nil {
			paper, err = ownedPaper(ctx, q, s, req.GetId(), true)
		}
		return err
	}, func(q *query.Query) (int64, int32, error) {
		if paper == nil {
			paper = &models.ExamPaper{TenantID: s.TenantID, OwnerID: s.UserID, CreatedBy: s.UserID, Status: 1}
		} else if paper.Status != 1 || paper.Revision != req.GetRevision() {
			return 0, 0, assessment.Conflict()
		}
		var items []*assessment.Item
		items, paper.TotalScore, err = assessment.Freeze(ctx, q, s, req.SubjectId, req.GradeId, req.Items)
		if err != nil {
			return 0, 0, err
		}
		paper.Title, paper.SubjectID, paper.GradeID = req.Title, req.SubjectId, req.GradeId
		paper.Revision++
		paper.UpdatedBy = s.UserID
		p, i := q.ExamPaper, q.ExamPaperItem
		if paper.ID == 0 {
			err = p.WithContext(ctx).Create(paper)
		} else {
			err = p.WithContext(ctx).Save(paper)
			if err == nil {
				_, err = i.WithContext(ctx).Where(i.TenantID.Eq(s.TenantID), i.PaperID.Eq(paper.ID)).Delete()
			}
		}
		if err != nil {
			return 0, 0, err
		}
		var rows []*models.ExamPaperItem
		for _, item := range items {
			rows = append(rows, &models.ExamPaperItem{TenantID: s.TenantID, PaperID: paper.ID, Seq: item.Seq, QuestionVersionID: item.QuestionVersionID, RuleID: item.RuleID, Snapshot: item.Snapshot, MaxScore: item.MaxScore, CreatedBy: s.UserID, UpdatedBy: s.UserID})
		}
		err = i.WithContext(ctx).Create(rows...)
		return paper.ID, paper.Revision, err
	})
	if err != nil {
		return nil, err
	}
	var out *adminv1.GetPaperResponse
	out, err = c.GetPaper(ctx, &adminv1.GetPaperRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return &adminv1.SavePaperResponse{Paper: out.Paper, Items: out.Items}, nil
}

// PrintPaper 现场生成空白卷或教师评分参考，不返回可复用的公开地址。
func (c *ExamPaperCase) PrintPaper(ctx context.Context, req *adminv1.PrintPaperRequest) (*adminv1.PrintPaperResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var p *models.ExamPaper
	p, err = ownedPaper(ctx, s.Q, s, req.Id, false)
	if err != nil {
		return nil, err
	}
	var items []*assessment.Item
	items, err = paperItems(ctx, s, p.ID)
	if err != nil {
		return nil, err
	}
	return &adminv1.PrintPaperResponse{Title: p.Title, Items: assessment.Teaching(items, req.WithAnswers)}, nil
}

// ownedPaper 校验当前账号的试卷归属。
func ownedPaper(ctx context.Context, q *query.Query, s *assessment.Scope, id int64, lock bool) (*models.ExamPaper, error) {
	p := q.ExamPaper
	d := p.WithContext(ctx).Where(p.TenantID.Eq(s.TenantID), p.OwnerID.Eq(s.UserID), p.ID.Eq(id))
	if lock {
		d = d.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	row, err := d.First()
	return row, assessment.Found(err)
}

// paperItems 按试卷ID读取冻结题单。
func paperItems(ctx context.Context, s *assessment.Scope, id int64) ([]*assessment.Item, error) {
	src := &assessment.Source{TenantID: s.TenantID, Kind: 3, Exam: &models.ExamSession{PaperID: id}}
	return src.Sheet(ctx, s.Q, nil)
}

// examPaper 映射试卷摘要。
func examPaper(row *models.ExamPaper, count int) *adminv1.ExamPaper {
	return &adminv1.ExamPaper{Id: row.ID, SubjectId: row.SubjectID, GradeId: row.GradeID, OwnerId: row.OwnerID, Title: row.Title, TotalScore: row.TotalScore, Status: commonv1.ExamPaperStatus(row.Status), FrozenAt: assessment.Time(row.FrozenAt), Revision: row.Revision, ItemCount: int32(count)}
}
