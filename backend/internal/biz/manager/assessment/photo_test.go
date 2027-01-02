//go:build cgo

package assessment

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"github.com/liujitcn/kratos-kit/oss"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestHomeworkPhotoAccess 核对小程序图片分类、上传人、所属任务、撤权和批改时的完整性。
func TestHomeworkPhotoAccess(t *testing.T) {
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
	records := []any{
		&models.FamilyGroup{ID: 1, TenantID: 1, Status: 1, OwnerID: 2},
		&models.FamilyMember{ID: 1, TenantID: 1, FamilyID: 1, UserID: 2, Status: 1, ActiveSlot: 1},
		&models.FamilyGuardian{ID: 1, TenantID: 1, FamilyID: 1, StudentID: 1, MemberID: 1, GuardianID: 2, ActiveSlot: 1},
		&models.StudentProfile{ID: 1, TenantID: 1, FamilyID: 1, Status: 1},
		&models.ClassroomInfo{ID: 1, TenantID: 1, Status: 1},
		&models.ClassroomStudent{ID: 1, TenantID: 1, ClassroomID: 1, Status: 1},
		&models.ClassroomStudentLink{ID: 1, TenantID: 1, ClassroomID: 1, StudentID: 1, RosterID: 1, ActiveSlot: 1},
		&models.ClassroomGuardian{ID: 1, TenantID: 1, LinkID: 1, FamilyGuardianID: 1, GuardianID: 2, ActiveSlot: 1},
		&models.HomeworkTask{ID: 1, TenantID: 1, ClassroomID: 1, Status: 2, DueAt: time.Now().Add(time.Hour)},
		&models.HomeworkRecipient{ID: 7, TenantID: 1, HomeworkID: 1, RosterID: 1, Status: 3, RoundNo: 1},
	}
	err = db.AutoMigrate(append(records, &photoRecord{})...)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		err = db.Create(record).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	q := query.Use(db)
	obj := &photoObject{payload: []byte("\x89PNG\r\n\x1a\n")}
	base := &biz.BaseCase{OSS: obj}
	file := &basev1.UploadFileInfo{Path: "edu-homework-7/docs/2026/12/29", Content: obj.payload, AccessMode: 2}
	err = AuthorizePhotoUpload(ctx, q, 1, 2, file)
	if err != nil || file.Path != "edu-homework-7/images/2026/12/29" {
		t.Fatalf("家长上传照片未归类 %v %v", file.Path, err)
	}
	record := &photoRecord{ID: 55, TenantID: 1, CreatedBy: 2, FileDirectory: file.Path, LinkURL: file.Path + "/1.png", MimeType: "image/png", ContentHash: fmt.Sprintf("%x", sha256.Sum256(obj.payload)), AccessMode: 2}
	err = db.Create(record).Error
	if err != nil {
		t.Fatal(err)
	}
	url := "/data/" + record.LinkURL
	var id int64
	id, _, err = Photo(ctx, q, base, 1, 2, 7, 0, url)
	if err != nil || id != record.ID {
		t.Fatalf("提交时未能匹配照片 %d %v", id, err)
	}
	for _, args := range [][3]int64{{2, 2, 7}, {1, 3, 7}, {1, 2, 8}} {
		_, _, err = Photo(ctx, q, base, args[0], args[1], args[2], 0, url)
		if err == nil {
			t.Fatal("允许关联其他租户、账号或任务的照片")
		}
	}
	var preview string
	_, preview, err = Photo(ctx, q, base, 1, 2, 7, id, "")
	if err != nil || !strings.HasPrefix(preview, "data:image/png;base64,") {
		t.Fatalf("已授权照片预览失败 %v", err)
	}
	obj.payload = append(obj.payload, 1)
	_, _, err = Photo(ctx, q, base, 1, 2, 7, id, "")
	if err == nil {
		t.Fatal("允许预览内容已被替换的照片")
	}
	err = db.Model(&models.ClassroomGuardian{}).Where(&models.ClassroomGuardian{ID: 1}).Update("active_slot", nil).Error
	if err != nil {
		t.Fatal(err)
	}
	err = AuthorizePhotoUpload(ctx, q, 1, 2, file)
	if err == nil {
		t.Fatal("撤销家校授权后仍能上传")
	}
}

// photoRecord 表示底座作业照片的最小测试元数据。
type photoRecord struct {
	ID, TenantID, CreatedBy, DeletedAt            int64
	AccessMode                                    int32
	LinkURL, FileDirectory, MimeType, ContentHash string
}

// TableName 映射底座文件表。
func (photoRecord) TableName() string { return "base_file" }

// photoObject 在内存中模拟授权照片。
type photoObject struct {
	oss.OSS
	payload []byte
}

// GetFileByte 读取当前文件内容。
func (p *photoObject) GetFileByte(string) ([]byte, error) { return p.payload, nil }
