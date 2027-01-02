package assessment

import (
	"context"

	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/query"
)

// Feedback 仅返回当前身份允许查看的交卷、成绩或逐题讲评。
func (src *Source) Feedback(ctx context.Context, q *query.Query, s *Scope, a *models.AnswerAttempt) (*appv1.AttemptFeedback, error) {
	out := &appv1.AttemptFeedback{AttemptId: a.ID, Revision: a.Revision, RoundNo: a.RoundNo, Status: commonv1.AttemptStatus(a.Status), SubmittedAt: Time(a.SubmittedAt)}
	pending := (src.Kind == 1 || src.Kind == 4) && a.Channel == 1 && a.Status == 2
	if !src.ScoreVisible(s) || a.Status != 3 && !pending {
		return out, nil
	}
	if !pending {
		out.ScoreVisible = true
		out.TotalScore = &a.TotalScore
	}
	if !src.FeedbackVisible(s) {
		return out, nil
	}
	var err error
	if !pending {
		out.FeedbackVisible = true
		h := q.AnswerGrading
		var history *models.AnswerGrading
		history, err = h.WithContext(ctx).Where(h.TenantID.Eq(s.TenantID), h.AttemptID.Eq(a.ID), h.VersionNo.Eq(a.GradingVersion)).First()
		if err != nil {
			return nil, err
		}
		out.Comment = history.Comment
	}
	var sheet []*Item
	sheet, err = src.Sheet(ctx, q, a)
	if err != nil {
		return nil, err
	}
	var saved map[int32]*models.AnswerItem
	var answers map[int32][]string
	saved, answers, err = Responses(ctx, q, a)
	if err != nil {
		return nil, err
	}
	for _, item := range sheet {
		row := &appv1.StudyResult{Seq: item.Seq, Question: item.Study(answers[item.Seq]), AnswerKey: item.Question.AnswerKey, Explanation: item.Question.Explanation}
		if pending && item.Question.Kind == 5 {
			row.Verdict, row.Feedback = 4, item.Question.Rubric
		} else if result := saved[item.Seq]; result != nil && result.Verdict != 0 {
			row.Verdict = commonv1.AnswerVerdict(result.Verdict)
			row.Score = &result.Score
			row.Feedback = result.Feedback
		}
		out.Items = append(out.Items, row)
	}
	return out, nil
}
