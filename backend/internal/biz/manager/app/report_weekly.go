package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"gorm.io/gorm/clause"
)

// ReportWeeklyCase 负责家庭周报业务。
type ReportWeeklyCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewReportWeeklyCase 创建家庭周报业务实例。
func NewReportWeeklyCase(base *biz.BaseCase, store *data.Data) *ReportWeeklyCase {
	return &ReportWeeklyCase{BaseCase: base, store: store}
}

// GetWeeklyReport 按家庭当地周一计算并更新本人周报快照。
func (c *ReportWeeklyCase) GetWeeklyReport(ctx context.Context, req *appv1.GetWeeklyReportRequest) (*appv1.GetWeeklyReportResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var loc *time.Location
	loc, err = familyLocation(ctx, s, req.StudentId)
	if err != nil {
		return nil, err
	}
	start := time.Now().In(loc)
	if req.WeekStart != "" {
		start, err = time.ParseInLocation(time.DateOnly, req.WeekStart, loc)
		if err != nil || start.Weekday() != time.Monday {
			return nil, errorsx.InvalidArgument("周报开始日应为周一")
		}
	}
	start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7)
	var res *appv1.GetChildReportResponse
	res, err = collectLearnerReport(ctx, s, req.StudentId, 0, start.Format(time.DateOnly), start.AddDate(0, 0, 6).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	out := &appv1.GetWeeklyReportResponse{WeekStart: start.Format(time.DateOnly), Metrics: res.Metrics, Points: res.Points, Trends: res.Trends, Narrative: res.Narrative}
	var raw []byte
	raw, err = json.Marshal(out)
	if err != nil {
		return nil, err
	}
	row := &models.ReportWeekly{TenantID: s.TenantID, GuardianID: s.UserID, StudentID: req.StudentId, WeekStart: time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local), ScopeRevision: fmt.Sprintf("%x", sha256.Sum256(raw)), Metrics: string(raw), Narrative: out.Narrative, ComputedAt: time.Now().UTC(), CreatedBy: s.UserID, UpdatedBy: s.UserID}
	err = s.Q.ReportWeekly.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "tenant_id"}, {Name: "guardian_id"}, {Name: "student_id"}, {Name: "week_start"}, {Name: "deleted_at"}}, DoUpdates: clause.AssignmentColumns([]string{"scope_revision", "metrics", "narrative", "computed_at", "updated_at"})}).Create(row)
	return out, err
}
