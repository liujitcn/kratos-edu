package app

import (
	"context"
	"slices"

	"github.com/liujitcn/kratos-core/biz"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// AnswerAttachmentCase 作业照片业务。
type AnswerAttachmentCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewAnswerAttachmentCase 创建作业照片业务实例。
func NewAnswerAttachmentCase(baseCase *biz.BaseCase, store *data.Data) *AnswerAttachmentCase {
	return &AnswerAttachmentCase{BaseCase: baseCase, store: store}
}

// SubmitHomeworkPhotos 核对本人上传的私有图片并按原顺序收取。
func (c *AnswerAttachmentCase) SubmitHomeworkPhotos(ctx context.Context, req *appv1.SubmitHomeworkPhotosRequest) (*appv1.SubmitHomeworkPhotosResponse, error) {
	s, err := assessment.Open(ctx, c.BaseCase, c.store, true)
	if err != nil {
		return nil, err
	}
	var src *assessment.Source
	var id int64
	var version int32
	id, version, err = s.Once(ctx, req, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, func(q *query.Query) error {
		src, err = assessment.Load(ctx, q, s.TenantID, 2, req.Id, true)
		if err != nil {
			return err
		}
		return src.Authorize(ctx, q, s, false)
	}, func(q *query.Query) (int64, int32, error) {
		if len(req.FileUrls) == 0 || len(req.FileUrls) > 15 {
			return 0, 0, relations.Invalid("请提交1至15张作业图片")
		}
		var a *models.AnswerAttempt
		a, err = src.Receive(ctx, q, s.UserID, req.RoundNo, req.Revision, 2)
		if err != nil {
			return 0, 0, err
		}
		var files []*models.AnswerAttachment
		for idx, url := range req.FileUrls {
			if slices.Contains(req.FileUrls[:idx], url) {
				return 0, 0, relations.Invalid("不能重复提交同一图片")
			}
			var fileID int64
			fileID, _, err = assessment.Photo(ctx, q, c.BaseCase, s.TenantID, s.UserID, req.Id, 0, url)
			if err != nil {
				return 0, 0, err
			}
			files = append(files, &models.AnswerAttachment{TenantID: s.TenantID, AttemptID: a.ID, FileID: fileID, SortNo: int32(idx + 1), UploadedBy: s.UserID, CreatedBy: s.UserID, UpdatedBy: s.UserID})
		}
		if err = q.AnswerAttachment.WithContext(ctx).Create(files...); err != nil {
			return 0, 0, err
		}
		err = task.Event(ctx, q, s.TenantID, s.UserID, commonv1.TaskEventKind_TASK_EVENT_KIND_NOTIFICATION, commonv1.ResourceKind_RESOURCE_KIND_ANSWER_ATTEMPT, a.ID, a.Revision, src.Home.TeacherID)
		return a.ID, src.Recipient.Revision, err
	})
	if err != nil {
		return nil, err
	}
	t := s.Q.AnswerAttempt
	var a *models.AnswerAttempt
	a, err = t.WithContext(ctx).Where(t.TenantID.Eq(s.TenantID), t.ID.Eq(id)).First()
	if err != nil {
		return nil, err
	}
	status := commonv1.ReceiptStatus_RECEIPT_STATUS_WAITING_GRADE
	if a.Purpose == 3 {
		status = commonv1.ReceiptStatus_RECEIPT_STATUS_WAITING_RECHECK
	}
	return &appv1.SubmitHomeworkPhotosResponse{AttemptId: id, RoundNo: a.RoundNo, Revision: version, SubmittedAt: assessment.Time(a.SubmittedAt), Status: status}, nil
}
