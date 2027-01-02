package admin

import (
	"context"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// ReportMasteryCase 负责学生学情业务。
type ReportMasteryCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewReportMasteryCase 创建学生学情业务实例。
func NewReportMasteryCase(base *biz.BaseCase, store *data.Data) *ReportMasteryCase {
	return &ReportMasteryCase{BaseCase: base, store: store}
}

// GetLearnerReport 从花名册回溯所属班级，只计算在校数据。
func (c *ReportMasteryCase) GetLearnerReport(ctx context.Context, req *adminv1.GetLearnerReportRequest) (*adminv1.GetLearnerReportResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	r := s.Q.ClassroomStudent
	var student *models.ClassroomStudent
	student, err = r.WithContext(ctx).Where(r.TenantID.Eq(s.TenantID), r.ID.Eq(req.Id)).First()
	if err != nil {
		return nil, err
	}
	var v *adminv1.GetClassReportResponse
	v, err = collectClassReport(ctx, s, &adminv1.GetClassReportRequest{Id: student.ClassroomID, SubjectId: req.SubjectId, StartDate: req.StartDate, EndDate: req.EndDate, TargetKind: req.TargetKind, TargetId: req.TargetId}, student.ID, nil)
	if err != nil {
		return nil, err
	}
	return &adminv1.GetLearnerReportResponse{Metrics: v.Metrics, Points: v.Points, Trends: v.Trends, Narrative: v.Narrative, Tasks: v.Tasks, Learners: v.Learners, EstimatedMinutes: v.EstimatedMinutes, HighFrequency: v.HighFrequency, Distribution: v.Distribution, Workload: v.Workload}, nil
}
