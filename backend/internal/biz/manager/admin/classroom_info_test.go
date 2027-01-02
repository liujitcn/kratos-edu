//go:build cgo

package admin

import (
	"testing"

	"github.com/liujitcn/kratos-core/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	"gorm.io/gorm"
)

// TestClassroomCampus 验证校区默认值、学校归属、停用限制和按校区分页。
func TestClassroomCampus(t *testing.T) {
	store := relationStore(t)
	ctx := relationContext(t, 1)
	rooms := NewClassroomInfoCase(&biz.BaseCase{}, store)
	req := &adminv1.CreateClassroomInfoRequest{Name: "一班", GradeId: 1, SubjectIds: []int64{1}}
	created, err := rooms.CreateClassroomInfo(ctx, req)
	if err != nil || created.GetClassroom().GetProjectId() != 1 || created.GetClassroom().GetTenantId() != 1 {
		t.Fatalf("只有一个启用校区时应自动归属该校区，实际 %v，错误 %v", created, err)
	}
	db := store.Query(ctx).ClassroomInfo.WithContext(ctx).UnderlyingDB().Session(&gorm.Session{NewDB: true})
	err = db.Create(&[]classroomCampusFixture{
		{ID: 2, TenantID: 1, Name: "东校区", Status: 1},
		{ID: 3, TenantID: 2, Name: "其他学校", Status: 1},
		{ID: 4, TenantID: 1, Name: "原校区", Status: 2},
		{ID: 5, TenantID: 1, Name: "已删除校区", Status: 1, DeletedAt: 1},
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []*int64{nil, new(int64(3)), new(int64(4)), new(int64(5))} {
		req.ProjectId = id
		_, err = rooms.CreateClassroomInfo(ctx, req)
		if err == nil {
			t.Fatalf("无唯一候选或传入跨校、停用、删除的校区时应拒绝，收到 %d", req.GetProjectId())
		}
	}
	classroom := created.GetClassroom()
	b := store.Query(ctx).ClassroomInfo
	_, err = b.WithContext(ctx).Where(b.ID.Eq(classroom.GetId())).UpdateSimple(b.ProjectID.Null())
	if err != nil {
		t.Fatal(err)
	}
	var updated *adminv1.UpdateClassroomInfoResponse
	updated, err = rooms.UpdateClassroomInfo(ctx, &adminv1.UpdateClassroomInfoRequest{
		Id: classroom.GetId(), Name: classroom.GetName(), GradeId: 1, Revision: classroom.GetRevision(),
	})
	if err != nil || updated.GetClassroom().GetProjectId() != 0 {
		t.Fatalf("未分配校区的班级应能继续编辑，实际 %v，错误 %v", updated, err)
	}
	updated, err = rooms.UpdateClassroomInfo(ctx, &adminv1.UpdateClassroomInfoRequest{
		Id: classroom.GetId(), Name: classroom.GetName(), GradeId: 1, Revision: updated.GetClassroom().GetRevision(), ProjectId: new(int64(2)),
	})
	if err != nil || updated.GetClassroom().GetProjectId() != 2 {
		t.Fatalf("应允许补录本校启用校区，实际 %v，错误 %v", updated, err)
	}
	var page *adminv1.PageClassroomInfoResponse
	page, err = rooms.PageClassroomInfo(ctx, &adminv1.PageClassroomInfoRequest{ProjectId: new(int64(2)), IncludeCampuses: new(true)})
	if err != nil || page.GetTotal() != 1 || len(page.GetItems()) != 1 || page.GetItems()[0].GetId() != classroom.GetId() {
		t.Fatalf("应按校区返回本人班级，实际 %v，错误 %v", page, err)
	}
	if options := page.GetCampuses(); len(options) != 3 || options[2].GetId() != 4 || options[2].GetEnabled() {
		t.Fatalf("校区选项应包含本校停用记录并排除跨校或已删除校区，实际 %v", options)
	}
	page, err = rooms.PageClassroomInfo(relationContext(t, 2), &adminv1.PageClassroomInfoRequest{ProjectId: new(int64(2))})
	if err != nil || page.GetTotal() != 0 {
		t.Fatalf("校区条件不能放宽任教范围，实际 %v，错误 %v", page, err)
	}
}

// classroomCampusFixture 提供隔离测试所需的底座项目字段。
type classroomCampusFixture struct {
	ID, TenantID, DeletedAt int64
	Name                    string
	Sort, Status            int32
}

// TableName 使用底座项目表名。
func (classroomCampusFixture) TableName() string { return "base_tenant_project" }
