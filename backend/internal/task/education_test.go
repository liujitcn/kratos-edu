//go:build cgo

package task

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestEducationEvents 校验租约、失败重试、失效通知以及不应重复执行的已完成事件。
func TestEducationEvents(t *testing.T) {
	ctx := t.Context()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var pool *sql.DB
	pool, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if closeErr := pool.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if err = db.AutoMigrate(data.Models()...); err != nil {
		t.Fatal(err)
	}
	var store *data.Data
	store, err = data.NewData(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(-time.Minute)
	rows := []models.TaskEvent{
		{ID: 1, TenantID: 1, EventKey: "stale", Kind: 1, TargetKind: "classroom_application", TargetID: 1, Status: 1, NextRunAt: due},
		{ID: 2, TenantID: 1, EventKey: "retry", Kind: 3, TargetKind: "answer_attempt", TargetID: 5, Status: 1, NextRunAt: due},
		{ID: 3, TenantID: 1, EventKey: "expired", Kind: 2, Status: 2, Attempts: 1, NextRunAt: due},
		{ID: 4, TenantID: 1, EventKey: "reserved", Kind: 2, Status: 2, Attempts: 1, NextRunAt: due.Add(time.Hour)},
		{ID: 5, TenantID: 2, EventKey: "retry", Kind: 3, TargetKind: "answer_attempt", TargetID: 5, Status: 4, Attempts: 2, NextRunAt: due},
	}
	if err = db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&models.AnswerAttempt{ID: 5, TenantID: 2, SourceKind: 4, Status: 3}).Error; err != nil {
		t.Fatal(err)
	}
	worker := &EducationTask{store: store}
	_, err = worker.Exec(ctx, nil)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("缺少租户一的答卷时应重试，实际 %v", err)
	}
	_, err = worker.Exec(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := store.Query(ctx).TaskEvent
	var events []*models.TaskEvent
	events, err = e.WithContext(ctx).Order(e.ID).Find()
	if err != nil || len(events) != len(rows) {
		t.Fatalf("读取执行结果失败 %d %v", len(events), err)
	}
	for i, want := range [][2]int32{{5, 1}, {4, 1}, {3, 2}, {2, 1}, {3, 3}} {
		if events[i].Status != want[0] || events[i].Attempts != want[1] {
			t.Fatalf("事件 %d 状态或执行次数异常 %+v", i+1, events[i])
		}
	}
	if events[1].LastError == "" || !events[1].NextRunAt.After(time.Now()) {
		t.Fatal("未记录失败原因和退避时间")
	}
}
