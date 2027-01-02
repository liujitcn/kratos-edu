package assessment

import (
	"testing"
	"time"

	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
)

// TestMakeupWindow 验证缺考、普通次数与补考次数分开计算，并在窗口结束时准时收卷。
func TestMakeupWindow(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	exam := &models.ExamSession{Mode: 2, Status: 2, MaxAttempts: 3, DurationSeconds: 120, StartsAt: now.Add(-time.Hour), EndsAt: now}
	candidate := &models.ExamCandidate{Status: 1, ExtraAttempts: 1, MakeupStart: &now, MakeupEnd: new(now.Add(time.Minute))}
	src := &Source{Kind: 3, Exam: exam, Candidate: candidate}
	if CandidateStatus(now, exam, candidate) != 1 || CandidateStatus(*candidate.MakeupEnd, exam, candidate) != 5 {
		t.Fatal("补考截止前不应判缺考，截止后应判缺考")
	}
	round, purpose, deadline, err := src.Round(now, true, nil)
	if err != nil || round != 1 || purpose != 4 || !deadline.Equal(*candidate.MakeupEnd) {
		t.Fatalf("补考起点未生效或未按窗口截断 %d %d %v %v", round, purpose, deadline, err)
	}
	candidate.UsedAttempts = 1
	_, _, _, err = src.Round(now, true, []*models.AnswerAttempt{{Purpose: 4, RoundNo: 1}})
	if err == nil {
		t.Fatal("普通考试剩余次数不能用于重复补考")
	}
	_, _, _, err = src.Round(*candidate.MakeupEnd, true, nil)
	if err == nil {
		t.Fatal("补考结束时不能继续开卷")
	}
}

// TestScoreVisibility 隔离家庭学习、家长查看与学校共用设备。
func TestScoreVisibility(t *testing.T) {
	src := &Source{Flags: 3}
	family := &Scope{Mode: &models.StudentModeSession{Scope: 1}}
	school := &Scope{Mode: &models.StudentModeSession{Scope: 2}}
	if !src.FeedbackVisible(family) || src.ScoreVisible(&Scope{}) {
		t.Fatal("仅发布给学生的结果不应向家长公开")
	}
	src.Flags = 7
	if !src.FeedbackVisible(&Scope{}) || src.ScoreVisible(school) || src.FeedbackVisible(school) {
		t.Fatal("学校共用设备不得显示已交答卷的成绩和讲评")
	}
}
