package data

import (
	"context"

	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Campus 是底座项目在教育模块中的校区投影。
type Campus struct {
	ID     int64
	Name   string
	Status int32
}

// ListCampuses 读取本校校区。班级写入时只选启用校区，并在事务中锁定候选行。
func ListCampuses(ctx context.Context, q *query.Query, tenantID, projectID int64, forAssignment bool) ([]Campus, error) {
	conditions := map[string]any{"tenant_id": tenantID, "deleted_at": 0}
	if projectID > 0 {
		conditions["id"] = projectID
	}
	db := q.ClassroomInfo.WithContext(ctx).UnderlyingDB().Session(&gorm.Session{NewDB: true}).WithContext(ctx).
		Table("base_tenant_project").Select("id", "name", "status")
	if forAssignment {
		conditions["status"] = 1
		// 最多读取两个候选即可判断省略校区时是否存在唯一选择。
		db = db.Clauses(clause.Locking{Strength: "SHARE"}).Limit(2)
	}
	var campuses []Campus
	err := db.Where(conditions).Order(clause.OrderBy{Columns: []clause.OrderByColumn{
		{Column: clause.Column{Name: "sort"}}, {Column: clause.Column{Name: "id"}},
	}}).Find(&campuses).Error
	return campuses, err
}
