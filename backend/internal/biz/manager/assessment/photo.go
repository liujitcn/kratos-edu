package assessment

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"gorm.io/gen/field"
)

// AuthorizePhotoUpload 只允许仍有独立授权的家长向当前可代交作业上传图片。
func AuthorizePhotoUpload(ctx context.Context, q *query.Query, tenantID, userID int64, file *basev1.UploadFileInfo) error {
	prefix, subpath, _ := strings.Cut(file.Path, "/")
	recipientID, err := strconv.ParseInt(strings.TrimPrefix(prefix, "edu-homework-"), 10, 64)
	if err != nil || recipientID <= 0 || prefix != fmt.Sprintf("edu-homework-%d", recipientID) {
		return relations.Invalid("作业接收记录不合法")
	}
	category, date, _ := strings.Cut(subpath, "/")
	if !slices.Contains([]string{"images", "docs", "files"}, category) || !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, http.DetectContentType(file.Content)) {
		return relations.Invalid("作业照片仅支持 PNG、JPEG 和 WebP")
	}
	_, err = time.Parse("2006/01/02", date)
	if err != nil {
		return relations.Invalid("作业图片路径不合法")
	}
	var src *Source
	src, err = Load(ctx, q, tenantID, 2, recipientID, false)
	if err != nil {
		return err
	}
	err = src.Authorize(ctx, q, &Scope{TenantID: tenantID, UserID: userID}, false)
	if err != nil {
		return err
	}
	_, _, _, err = src.Round(time.Now(), false, nil)
	if err != nil {
		return err
	}
	// 小程序可能使用 application/octet-stream 上传照片，按内容核实后归入图片目录。
	file.Path = prefix + "/images/" + date
	return nil
}

// Photo 只按授权的作答附件读取底座文件元数据。底座仓储为内部包，使用公开字段契约映射。
func Photo(ctx context.Context, q *query.Query, base *biz.BaseCase, tenantID, actorID, recipientID, fileID int64, url string) (int64, string, error) {
	directory := fmt.Sprintf("edu-homework-%d/images/", recipientID)
	const table = "base_file"
	t := q.AnswerAttachment.Table(table)
	link := field.NewString(table, "link_url")
	mime := field.NewString(table, "mime_type")
	d := t.WithContext(ctx).Select(t.ID, link, mime, field.NewString(table, "content_hash")).Where(t.TenantID.Eq(tenantID), t.CreatedBy.Eq(actorID), field.NewInt32(table, "access_mode").Eq(2), field.NewString(table, "file_directory").Like(directory+"%"))
	if fileID > 0 {
		d = d.Where(t.ID.Eq(fileID))
	} else {
		raw, ok := strings.CutPrefix(url, "/data/")
		if !ok || path.Clean(raw) != raw || !strings.HasPrefix(raw, directory) {
			return 0, "", relations.Invalid("仅接受本次作业的私有文件")
		}
		d = d.Where(link.Eq(raw))
	}
	var file struct {
		ID          int64
		LinkURL     string
		MimeType    string
		ContentHash string
	}
	err := d.Limit(1).Scan(&file)
	if err != nil {
		return 0, "", err
	}
	if file.ID == 0 || !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, file.MimeType) || path.Clean(file.LinkURL) != file.LinkURL || !strings.HasPrefix(file.LinkURL, directory) {
		return 0, "", Denied()
	}
	if fileID == 0 {
		return file.ID, "", nil
	}
	var data []byte
	data, err = base.OSS.GetFileByte(file.LinkURL)
	if err != nil {
		return 0, "", err
	}
	if http.DetectContentType(data) != file.MimeType || fmt.Sprintf("%x", sha256.Sum256(data)) != file.ContentHash {
		return 0, "", Denied()
	}
	return file.ID, "data:" + file.MimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
