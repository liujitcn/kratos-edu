package relations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// ReadUpload 仅允许读取本人上传的底座私有文件，拒绝远程 URL 和已替换的对象。
func ReadUpload(ctx context.Context, q *query.Query, tenantID, userID int64, url string) ([]byte, error) {
	key, ok := strings.CutPrefix(url, "/data/")
	if !ok || !fs.ValidPath(key) || path.Clean(key) != key || strings.ContainsAny(key, "\\:?#") {
		return nil, Invalid("请使用已上传的私有文件")
	}
	var file struct {
		Size        int64
		ContentHash string
	}
	err := q.FamilyMember.WithContext(ctx).UnderlyingDB().Session(&gorm.Session{NewDB: true}).WithContext(ctx).Table("base_file").Select("size", "content_hash").
		Where(map[string]any{"tenant_id": tenantID, "created_by": userID, "deleted_at": 0, "access_mode": 2, "link_url": key}).Take(&file).Error
	if err != nil {
		return nil, AccessError(err)
	}
	if file.Size <= 0 || file.Size > 20<<20 {
		return nil, Invalid("文件大小无效")
	}
	store := sdk.Runtime.GetOSS()
	if store == nil {
		return nil, Invalid("文件存储未配置")
	}
	var raw []byte
	raw, err = store.GetFileByte(key)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != file.Size || fmt.Sprintf("%x", sha256.Sum256(raw)) != file.ContentHash {
		return nil, Invalid("文件内容已变化，请重新上传")
	}
	return raw, nil
}

// ReadSheet 读取首个工作表或 UTF-8 CSV，保留标题和错误行供业务预检。
func ReadSheet(ctx context.Context, q *query.Query, tenantID, userID int64, url string) (rows [][]string, err error) {
	var raw []byte
	raw, err = ReadUpload(ctx, q, tenantID, userID, url)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(path.Ext(url)) {
	case ".csv":
		reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
		reader.FieldsPerRecord = -1
		rows, err = reader.ReadAll()
	case ".xlsx":
		var book *excelize.File
		book, err = excelize.OpenReader(bytes.NewReader(raw), excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 8 << 20})
		if err == nil {
			defer func() { err = errors.Join(err, book.Close()) }()
			rows, err = book.GetRows(book.GetSheetName(0))
		}
	default:
		return nil, Invalid("仅支持 CSV 和 XLSX 文件")
	}
	if err != nil || len(rows) < 2 || len(rows) > 10001 {
		return nil, Invalid("文件格式错误或数据行数不在 1 至 10000 范围内")
	}
	return rows, nil
}
