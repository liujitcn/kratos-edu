package admin

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assistant"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/question"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/task"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
	"github.com/liujitcn/kratos-edu/backend/internal/i18n"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QuestionItemCase 负责题目业务。
type QuestionItemCase struct {
	*biz.BaseCase
	store *data.Data
}

// NewQuestionItemCase 创建题目业务实例。
func NewQuestionItemCase(base *biz.BaseCase, store *data.Data) *QuestionItemCase {
	return &QuestionItemCase{BaseCase: base, store: store}
}

// PageQuestions 按可见版本过滤和分页。
func (c *QuestionItemCase) PageQuestions(ctx context.Context, req *adminv1.PageQuestionsRequest) (*adminv1.PageQuestionsResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	b, i, v, point := q.QuestionBank, q.QuestionItem, q.QuestionVersion, q.QuestionVersionPoint
	manage := sharedWriter(actor.RoleCode)
	active := sql.NullInt64{Valid: true}
	scope := i.WithContext(ctx).
		Join(b, b.ID.EqCol(i.BankID), b.TenantID.Eq(actor.TenantId), b.DeletedAt.Eq(active)).
		Join(v, v.QuestionID.EqCol(i.ID), v.TenantID.Eq(actor.TenantId), v.DeletedAt.Eq(active)).
		Where(i.TenantID.Eq(actor.TenantId), field.Or(b.OwnerID.Eq(actor.UserId), b.Visibility.Eq(2)))
	if !manage {
		scope = scope.Where(field.Or(b.Visibility.Eq(1), v.Status.Eq(3)))
	}
	if req.GetVersionStatus() == 3 || req.GetStatus() == 2 && req.VersionStatus == nil {
		scope = scope.Where(v.ID.EqCol(i.CurrentVersionID))
	} else {
		// 先选每题最新可见版本，再筛题干和难度，避免命中已被替换的旧题。
		newer := v.As("newer")
		on := []field.Expr{newer.TenantID.Eq(actor.TenantId), newer.QuestionID.EqCol(i.ID), newer.VersionNo.GtCol(v.VersionNo), newer.DeletedAt.Eq(active)}
		if !manage {
			on = append(on, field.Or(b.Visibility.Eq(1), newer.Status.Eq(3)))
		}
		scope = scope.LeftJoin(newer, on...).Where(newer.ID.IsNull())
	}
	if req.SubjectId != nil {
		scope = scope.Where(b.SubjectID.Eq(*req.SubjectId))
	}
	if req.BankId != nil {
		scope = scope.Where(i.BankID.Eq(*req.BankId))
	}
	if req.GradeId != nil {
		scope = scope.Where(i.GradeID.Eq(*req.GradeId))
	}
	if req.Source != nil {
		scope = scope.Where(i.Source.Eq(int32(*req.Source)))
	}
	if req.Status != nil {
		scope = scope.Where(i.Status.Eq(int32(*req.Status)))
	}
	if req.PointId != nil {
		scope = scope.Where(gen.Exists(point.WithContext(ctx).Select(point.ID).Where(point.TenantID.Eq(actor.TenantId), point.QuestionVersionID.EqCol(v.ID), point.PointID.Eq(*req.PointId))))
	}
	if req.Kind != nil {
		scope = scope.Where(v.Kind.Eq(int32(*req.Kind)))
	}
	if req.Difficulty != nil {
		scope = scope.Where(v.Difficulty.Eq(int32(*req.Difficulty)))
	}
	if req.VersionStatus != nil {
		scope = scope.Where(v.Status.Eq(int32(*req.VersionStatus)))
	}
	if req.Keyword != "" {
		// 题干中的百分号和下划线也按字面匹配。
		scope = scope.Where(v.Stem.Replace(req.Keyword, "").Length().LtCol(v.Stem.Length()))
	}
	var rows []struct {
		models.QuestionItem
		VersionID                                              int64
		VersionNo, Kind, Difficulty, VersionStatus, Visibility int32
		Stem                                                   string
	}
	offset, size := relations.Page(req.GetPageNum(), req.GetPageSize())
	var total int64
	total, err = scope.Select(i.ALL, b.Visibility, v.ID.As("version_id"), v.VersionNo, v.Kind, v.Difficulty, v.Stem, v.Status.As("version_status")).
		Order(i.ID.Desc()).ScanByPage(&rows, offset, size)
	if err != nil {
		return nil, err
	}
	result := &adminv1.PageQuestionsResponse{Total: int32(total)}
	if len(rows) == 0 {
		return result, nil
	}
	versions := make([]int64, 0, len(rows))
	byVersion := make(map[int64]*adminv1.QuestionSummary, len(rows))
	for _, row := range rows {
		item := &adminv1.QuestionSummary{Id: row.ID, BankId: row.BankID, GradeId: row.GradeID, Source: commonv1.QuestionSource(row.Source), CurrentVersionId: row.CurrentVersionID, Status: commonv1.QuestionStatus(row.Status), Revision: row.Revision, VersionId: row.VersionID, VersionNo: row.VersionNo, Kind: commonv1.QuestionKind(row.Kind), Difficulty: commonv1.QuestionDifficulty(row.Difficulty), Stem: row.Stem, VersionStatus: commonv1.QuestionVersionStatus(row.VersionStatus), Writable: (row.Visibility == 1 || manage) && row.Status != 3}
		result.Items = append(result.Items, item)
		versions = append(versions, row.VersionID)
		byVersion[row.VersionID] = item
	}
	var links []*models.QuestionVersionPoint
	links, err = point.WithContext(ctx).Select(point.QuestionVersionID, point.PointID).
		Where(point.TenantID.Eq(actor.TenantId), point.QuestionVersionID.In(versions...)).Order(point.ID).Find()
	if err != nil {
		return nil, err
	}
	for _, link := range links {
		item := byVersion[link.QuestionVersionID]
		item.PointIds = append(item.PointIds, link.PointID)
	}
	return result, nil
}

// GetQuestion 展示有权查看的指定版本及引用数。
func (c *QuestionItemCase) GetQuestion(ctx context.Context, req *adminv1.GetQuestionRequest) (*adminv1.GetQuestionResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	return questionDetail(ctx, c.store.Query(ctx), actor.TenantId, actor.UserId, req.Id, req.GetVersionId(), sharedWriter(actor.RoleCode), true)
}

// SaveQuestionDraft 将人工修订作为新版本保存。
func (c *QuestionItemCase) SaveQuestionDraft(ctx context.Context, req *adminv1.SaveQuestionDraftRequest) (*adminv1.SaveQuestionDraftResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	s := question.Snapshot{Kind: int32(req.Kind), Difficulty: int32(req.Difficulty), Stem: req.Stem, Material: req.Material, Rubric: req.Rubric, Explanation: req.Explanation, AnswerKey: req.AnswerKey, PointIDs: req.PointIds}
	for _, o := range req.Options {
		s.Options = append(s.Options, question.Option{ID: o.Id, Content: o.Content})
	}
	var items []*adminv1.QuestionSummary
	items, err = c.save(ctx, actor.TenantId, actor.UserId, sharedWriter(actor.RoleCode), req, req.BankId, req.GradeId, req.GetId(), req.Revision, 1, req.SubmitReview, []question.Snapshot{s})
	if err != nil {
		return nil, err
	}
	return &adminv1.SaveQuestionDraftResponse{Question: items[0]}, nil
}

// ImportQuestions 校验多语言模板和预检摘要，逐行返回校验提示，确认后批量创建草稿。
func (c *QuestionItemCase) ImportQuestions(ctx context.Context, req *adminv1.ImportQuestionsRequest) (*adminv1.ImportQuestionsResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	manage := sharedWriter(actor.RoleCode)
	var bank *models.QuestionBank
	bank, err = question.Bank(ctx, q, actor.TenantId, actor.UserId, req.BankId, manage, true)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	rows, err = relations.ReadSheet(ctx, q, actor.TenantId, actor.UserId, req.FileUrl)
	if err != nil {
		return nil, err
	}
	if !i18n.MatchesHeader("manager.import.question_header", rows[0]) {
		return nil, errorsx.InvalidArgument("列名与题目导入模板不一致")
	}
	var raw []byte
	raw, err = json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	out := &adminv1.ImportQuestionsResponse{Digest: fmt.Sprintf("%x", sha256.Sum256(raw))}
	var drafts []question.Snapshot
	for index, cells := range rows[1:] {
		var draft question.Snapshot
		draft, err = parseQuestion(cells)
		if err == nil {
			err = question.ValidatePoints(ctx, q, actor.TenantId, bank.SubjectID, req.GradeId, draft.PointIDs)
		}
		if err != nil {
			if !kerrors.IsBadRequest(err) {
				return nil, err
			}
			out.Errors = append(out.Errors, &adminv1.ImportIssue{
				Row: int32(index + 2), Field: i18n.Text(ctx, "manager.import.question", nil), Reason: i18n.ValidationMessage(ctx, err),
			})
			continue
		}
		drafts = append(drafts, draft)
	}
	out.Count = int32(len(drafts))
	if req.CheckOnly || len(out.Errors) != 0 {
		return out, nil
	}
	if req.Digest != out.Digest {
		return nil, errorsx.Conflict("文件已变化，请重新预检")
	}
	out.Items, err = c.save(ctx, actor.TenantId, actor.UserId, manage, req, req.BankId, req.GradeId, 0, 0, 2, false, drafts)
	return out, err
}

// GenerateQuestionDrafts 在授权题库内生成需人工复核的草稿。
func (c *QuestionItemCase) GenerateQuestionDrafts(ctx context.Context, req *adminv1.GenerateQuestionDraftsRequest) (*adminv1.GenerateQuestionDraftsResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	manage := sharedWriter(actor.RoleCode)
	var bank *models.QuestionBank
	bank, err = question.Bank(ctx, q, actor.TenantId, actor.UserId, req.BankId, manage, true)
	if err != nil {
		return nil, err
	}
	err = question.ValidatePoints(ctx, q, actor.TenantId, bank.SubjectID, req.GradeId, req.PointIds)
	if err != nil {
		return nil, err
	}
	p := q.SubjectKnowledgePoint
	var names []string
	err = p.WithContext(ctx).Where(p.TenantID.Eq(actor.TenantId), p.ID.In(req.PointIds...)).Pluck(p.Name, &names)
	if err != nil {
		return nil, err
	}
	var output struct {
		Items []question.Snapshot `json:"items"`
	}
	err = assistant.Generate(ctx, "按知识点和题型出题，选项用稳定字母编号，判断答案为 true 或 false，主观题附评分标准。只输出待审草稿", map[string]any{"points": names, "type": req.Kind.String(), "difficulty": req.Difficulty, "count": req.Count, "instruction": req.Instruction}, &output)
	if err != nil {
		return nil, err
	}
	if len(output.Items) != int(req.Count) {
		return nil, errorsx.Conflict("生成数量不符，请重新生成")
	}
	for i := range output.Items {
		v := &output.Items[i]
		v.PointIDs = req.PointIds
		v.Kind = int32(req.Kind)
		v.Difficulty = int32(req.Difficulty)
	}
	out := &adminv1.GenerateQuestionDraftsResponse{}
	out.Items, err = c.save(ctx, actor.TenantId, actor.UserId, manage, req, req.BankId, req.GradeId, 0, 0, 3, true, output.Items)
	return out, err
}

// ArchiveQuestion 按修订号归档已存在的题目。
func (c *QuestionItemCase) ArchiveQuestion(ctx context.Context, req *adminv1.ArchiveQuestionRequest) (*adminv1.ArchiveQuestionResponse, error) {
	actor, err := c.GetAuthInfo(ctx)
	if err != nil {
		return nil, err
	}
	q := c.store.Query(ctx)
	var detail *adminv1.GetQuestionResponse
	detail, err = questionDetail(ctx, q, actor.TenantId, actor.UserId, req.Id, 0, sharedWriter(actor.RoleCode), false)
	if err != nil {
		return nil, err
	}
	if !detail.Question.Writable {
		return nil, errorsx.PermissionDenied("无权归档该题目")
	}
	i := q.QuestionItem
	var result gen.ResultInfo
	result, err = i.WithContext(ctx).Where(i.TenantID.Eq(actor.TenantId), i.ID.Eq(req.Id), i.Revision.Eq(req.Revision), i.Status.Neq(3)).UpdateSimple(i.Status.Value(3), i.Revision.Add(1))
	if err != nil {
		return nil, err
	}
	if result.RowsAffected == 0 {
		return nil, relations.Conflict()
	}
	detail.Question.Revision++
	detail.Question.Status = 3
	return &adminv1.ArchiveQuestionResponse{Question: detail.Question}, nil
}

// save 统一处理人工、导入和辅助草稿。所有行在同一事务内完成，重试复用每行的结果引用。
func (c *QuestionItemCase) save(ctx context.Context, t, u int64, manage bool, req proto.Message, bankID, gradeID, id int64, revision, source int32, pending bool, drafts []question.Snapshot) ([]*adminv1.QuestionSummary, error) {
	var out []*adminv1.QuestionSummary
	var err error
	err = c.store.Transaction(ctx, func(ctx context.Context) error {
		q := c.store.Query(ctx)
		var bank *models.QuestionBank
		bank, err = question.Bank(ctx, q, t, u, bankID, manage, true)
		if err != nil {
			return err
		}
		for index, snap := range drafts {
			err = question.Check(&snap)
			if err != nil {
				return err
			}
			err = question.ValidatePoints(ctx, q, t, bank.SubjectID, gradeID, snap.PointIDs)
			if err != nil {
				return err
			}
			key := proto.Clone(req)
			ref := key.ProtoReflect()
			field := ref.Descriptor().Fields().ByName("request_id")
			ref.Set(field, protoreflect.ValueOfString(fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d", ref.Get(field).String(), index))))))
			var itemID int64
			var number int32
			itemID, number, err = task.Once(ctx, q, t, u, key, commonv1.ResourceKind_RESOURCE_KIND_QUESTION_ITEM, func() (int64, int32, error) {
				i, v := q.QuestionItem, q.QuestionVersion
				item := &models.QuestionItem{ID: id, TenantID: t, BankID: bankID, GradeID: gradeID, Source: source, Status: 1, Revision: 1, CreatedBy: u, UpdatedBy: u}
				no := int32(1)
				if id == 0 {
					err = i.WithContext(ctx).Omit(i.CurrentVersionID).Create(item)
				} else {
					item, err = i.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(i.TenantID.Eq(t), i.ID.Eq(id), i.BankID.Eq(bankID), i.GradeID.Eq(gradeID), i.Status.Neq(3), i.Revision.Eq(revision)).First()
					if err != nil {
						return 0, 0, err
					}
					var last *models.QuestionVersion
					last, err = v.WithContext(ctx).Where(v.TenantID.Eq(t), v.QuestionID.Eq(id)).Order(v.VersionNo.Desc()).First()
					if err != nil {
						return 0, 0, err
					}
					no = last.VersionNo + 1
					_, err = i.WithContext(ctx).Where(i.TenantID.Eq(t), i.ID.Eq(id)).UpdateSimple(i.Revision.Add(1), i.UpdatedBy.Value(u))
				}
				if err != nil {
					return 0, 0, err
				}
				row := &models.QuestionVersion{TenantID: t, QuestionID: item.ID, VersionNo: no, Kind: snap.Kind, Difficulty: snap.Difficulty, Stem: snap.Stem, Explanation: snap.Explanation, Status: 1, CreatedBy: u, UpdatedBy: u}
				if pending {
					row.Status = 2
				}
				for key, value := range map[*string]any{&row.Options: snap.Options, &row.Material: snap.Material, &row.Rubric: snap.Rubric, &row.AnswerKey: snap.AnswerKey} {
					var raw []byte
					raw, err = json.Marshal(value)
					if err != nil {
						return 0, 0, err
					}
					*key = string(raw)
				}
				err = v.WithContext(ctx).Omit(v.ReviewerID).Create(row)
				if err != nil {
					return 0, 0, err
				}
				for _, point := range snap.PointIDs {
					err = q.QuestionVersionPoint.WithContext(ctx).Create(&models.QuestionVersionPoint{TenantID: t, QuestionVersionID: row.ID, PointID: point, CreatedBy: u, UpdatedBy: u})
					if err != nil {
						return 0, 0, err
					}
				}
				return item.ID, no, nil
			})
			if err != nil {
				return err
			}
			v := q.QuestionVersion
			var version *models.QuestionVersion
			version, err = v.WithContext(ctx).Where(v.TenantID.Eq(t), v.QuestionID.Eq(itemID), v.VersionNo.Eq(number)).First()
			if err != nil {
				return err
			}
			var detail *adminv1.GetQuestionResponse
			detail, err = questionDetail(ctx, q, t, u, itemID, version.ID, manage, false)
			if err != nil {
				return err
			}
			out = append(out, detail.Question)
		}
		return nil
	})
	return out, err
}

// parseQuestion 解析模板，选项、答案和知识点由竖线分隔。
func parseQuestion(row []string) (question.Snapshot, error) {
	var s question.Snapshot
	if len(row) < 6 || len(row) > 8 {
		return s, errorsx.InvalidArgument("题目列数不正确")
	}
	var err error
	for index, value := range []string{"单选", "多选", "判断", "填空", "主观"} {
		if row[0] == value || row[0] == fmt.Sprint(index+1) {
			s.Kind = int32(index + 1)
		}
	}
	var difficulty int64
	difficulty, err = strconv.ParseInt(row[1], 10, 32)
	if err != nil {
		return s, errorsx.InvalidArgument("难度应为一到五的整数")
	}
	s.Difficulty = int32(difficulty)
	s.Stem = row[2]
	if row[3] != "" {
		for i, text := range strings.Split(row[3], "|") {
			s.Options = append(s.Options, question.Option{ID: string(rune('A' + i)), Content: text})
		}
	}
	s.AnswerKey = strings.Split(row[4], "|")
	for text := range strings.SplitSeq(row[5], "|") {
		var id int64
		id, err = strconv.ParseInt(text, 10, 64)
		if err != nil {
			return s, errorsx.InvalidArgument("知识点编号无效")
		}
		s.PointIDs = append(s.PointIDs, id)
	}
	if len(row) > 6 {
		s.Explanation = row[6]
	}
	if len(row) > 7 {
		s.Rubric = row[7]
	}
	return s, question.Check(&s)
}

// questionDetail 先核权再读取版本。普通老师在共享库只能看到已通过内容。
func questionDetail(ctx context.Context, q *query.Query, t, u, id, versionID int64, manage, history bool) (*adminv1.GetQuestionResponse, error) {
	i, v := q.QuestionItem, q.QuestionVersion
	item, err := i.WithContext(ctx).Where(i.TenantID.Eq(t), i.ID.Eq(id)).First()
	if err != nil {
		return nil, err
	}
	var bank *models.QuestionBank
	bank, err = question.Bank(ctx, q, t, u, item.BankID, manage, false)
	if err != nil {
		return nil, err
	}
	write := bank.Visibility == 1 || manage
	versions := v.WithContext(ctx).Where(v.TenantID.Eq(t), v.QuestionID.Eq(id))
	if !write {
		versions = versions.Where(v.Status.Eq(3))
	}
	if !history {
		if versionID != 0 {
			versions = versions.Where(v.ID.Eq(versionID))
		}
		versions = versions.Limit(1)
	}
	var rows []*models.QuestionVersion
	rows, err = versions.Order(v.VersionNo.Desc()).Find()
	if err != nil {
		return nil, err
	}
	out := &adminv1.GetQuestionResponse{}
	for _, row := range rows {
		var snap question.Snapshot
		snap, err = question.Decode(ctx, q, row)
		if err != nil {
			return nil, err
		}
		version := versionDTO(row, snap)
		if history {
			out.Versions = append(out.Versions, version)
		}
		if out.Version == nil && (versionID == 0 || versionID == row.ID) {
			out.Version = version
			out.Question = &adminv1.QuestionSummary{Id: id, BankId: item.BankID, GradeId: item.GradeID, Source: commonv1.QuestionSource(item.Source), CurrentVersionId: item.CurrentVersionID, Status: commonv1.QuestionStatus(item.Status), Revision: item.Revision, VersionId: row.ID, VersionNo: row.VersionNo, Kind: version.Kind, Difficulty: version.Difficulty, Stem: version.Stem, VersionStatus: version.Status, PointIds: snap.PointIDs, Writable: write && item.Status != 3}
		}
	}
	if out.Version == nil {
		return nil, gorm.ErrRecordNotFound
	}
	if history {
		h, e, p := q.HomeworkItem, q.ExamPaperItem, q.PracticeItem
		var count int64
		count, err = h.WithContext(ctx).Where(h.TenantID.Eq(t), h.QuestionVersionID.Eq(out.Version.Id)).Count()
		if err != nil {
			return nil, err
		}
		out.References = int32(count)
		count, err = e.WithContext(ctx).Where(e.TenantID.Eq(t), e.QuestionVersionID.Eq(out.Version.Id)).Count()
		if err != nil {
			return nil, err
		}
		out.References += int32(count)
		count, err = p.WithContext(ctx).Where(p.TenantID.Eq(t), p.QuestionVersionID.Eq(out.Version.Id)).Count()
		if err != nil {
			return nil, err
		}
		out.References += int32(count)
	}
	return out, nil
}
