package app

import (
	"context"
	"slices"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/admin"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
)

// ReportClassSummaryCase 复用教学工作台和班级报告的实时授权，仅提供汇总字段。
type ReportClassSummaryCase struct {
	*biz.BaseCase
	reports *admin.ReportClassSummaryCase
}

// NewReportClassSummaryCase 创建移动端班级学情业务实例。
func NewReportClassSummaryCase(base *biz.BaseCase, reports *admin.ReportClassSummaryCase) *ReportClassSummaryCase {
	return &ReportClassSummaryCase{BaseCase: base, reports: reports}
}

// GetTeacherDesk 只返回匹配当前筛选的任教范围和待办数，避免把越权查询解释成零待办。
func (c *ReportClassSummaryCase) GetTeacherDesk(ctx context.Context, req *appv1.GetTeacherDeskRequest) (*appv1.GetTeacherDeskResponse, error) {
	desk, err := c.reports.GetTeachingDesk(ctx, &adminv1.GetTeachingDeskRequest{ClassroomId: req.ClassroomId, SubjectId: req.SubjectId})
	if err != nil {
		return nil, err
	}
	result := &appv1.GetTeacherDeskResponse{
		PendingCount: desk.PendingCount, MissingCount: desk.MissingCount, OverdueCount: desk.OverdueCount,
		GradingCount: desk.GradingCount, CorrectionCount: desk.CorrectionCount, CheckCount: desk.CheckCount,
	}
	for _, class := range desk.Classes {
		if req.ClassroomId != nil && class.Id != *req.ClassroomId || req.SubjectId != nil && !slices.Contains(class.SubjectIds, *req.SubjectId) {
			continue
		}
		result.Classes = append(result.Classes, class)
	}
	if len(result.Classes) == 0 && (req.ClassroomId != nil || req.SubjectId != nil) {
		return nil, assessment.Denied()
	}
	return result, nil
}

// GetTeacherReport 只读取班级汇总，排除学生名单、题干和需调用模型的综合周报。
func (c *ReportClassSummaryCase) GetTeacherReport(ctx context.Context, req *appv1.GetTeacherReportRequest) (*appv1.GetTeacherReportResponse, error) {
	if req.TargetId != nil && req.TargetKind == nil {
		return nil, errorsx.InvalidArgument("请只选择作业或考试")
	}
	report, err := c.reports.GetClassReport(ctx, &adminv1.GetClassReportRequest{
		Id: req.Id, SubjectId: req.SubjectId, StartDate: req.StartDate, EndDate: req.EndDate,
		TargetKind: req.TargetKind, TargetId: req.TargetId,
	})
	if err != nil {
		return nil, err
	}
	return &appv1.GetTeacherReportResponse{
		Metrics: report.Metrics, Points: report.Points, Trends: report.Trends,
		Tasks: report.Tasks, Distribution: report.Distribution, Workload: report.Workload,
	}, nil
}
