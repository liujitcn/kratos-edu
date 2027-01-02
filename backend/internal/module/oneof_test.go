package module

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/encoding"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	kit "github.com/liujitcn/kratos-kit/server/http"
)

// TestEducationHTTPBranches 用实际网关编解码器和生成路由验证移动端扁平字段。
func TestEducationHTTPBranches(t *testing.T) {
	server, err := kit.CreateHttpServer(nil)
	if err != nil {
		t.Fatal(err)
	}
	stub := &educationBranches{}
	appv1.RegisterFamilyGroupServiceHTTPServer(server, stub)
	appv1.RegisterStudentModeSessionServiceHTTPServer(server, stub)
	for _, item := range []struct {
		method, path, body, want string
		status                   int
	}{
		{http.MethodGet, "/api/v1/app/family", "", `"family":{"id":"9007199254740993"`, 200},
		{http.MethodPost, "/api/v1/app/student/mode/open", `{"student_id":"5"}`, `"learner_id":5`, 200},
		{http.MethodPost, "/api/v1/app/student/mode/open", `{"roster_id":9,"task_ref":{"exam_candidate_id":"11"}}`, `"task_ref":{"exam_candidate_id":"11"}`, 200},
		{http.MethodPost, "/api/v1/app/student/mode/open", `{"student_id":5,"roster_id":9}`, "", 400},
		{http.MethodPost, "/api/v1/app/student/mode/open", `{"roster_id":9,"task_ref":{"homework_recipient_id":2,"exam_candidate_id":11}}`, "", 400},
	} {
		req := httptest.NewRequest(item.method, item.path, strings.NewReader(item.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != item.status || !strings.Contains(rec.Body.String(), item.want) {
			t.Fatalf("网关响应不符 %s %d %s", item.body, rec.Code, rec.Body)
		}
	}
	codec := encoding.GetCodec("json")
	var application appv1.ApplyClassroomRequest
	err = codec.Unmarshal([]byte(`{"child":{"student_id":"7","claimed_name":"学生"}}`), &application)
	if err != nil || application.GetChild().GetStudentId() != 7 {
		t.Fatalf("学生申请解码失败 %v %v", &application, err)
	}
	err = codec.Unmarshal([]byte(`{"teacher":{}}`), &application)
	if err != nil || application.GetTeacher() == nil || application.GetChild() != nil {
		t.Fatalf("教师申请解码失败 %v %v", &application, err)
	}
	var attempt appv1.StartAttemptRequest
	err = codec.Unmarshal([]byte(`{"task":{"practice_session_id":"12"}}`), &attempt)
	if err != nil || attempt.GetTask().GetPracticeSessionId() != 12 {
		t.Fatalf("练习来源丢失 %v %v", &attempt, err)
	}
	var raw []byte
	raw, err = codec.Marshal(&appv1.GetCurrentFamilyResponse{Result: &appv1.GetCurrentFamilyResponse_PendingApplication{PendingApplication: &appv1.FamilyApplication{Id: 3}}})
	if err != nil || !json.Valid(raw) || !strings.Contains(string(raw), `"pending_application"`) {
		t.Fatalf("待审申请编码失败 %s %v", raw, err)
	}
}

type educationBranches struct {
	appv1.FamilyGroupServiceHTTPServer
	appv1.StudentModeSessionServiceHTTPServer
}

// GetCurrentFamily 返回超出 JS 安全整数范围的家庭编号。
func (*educationBranches) GetCurrentFamily(context.Context, *appv1.GetCurrentFamilyRequest) (*appv1.GetCurrentFamilyResponse, error) {
	return &appv1.GetCurrentFamilyResponse{Result: &appv1.GetCurrentFamilyResponse_Family{Family: &appv1.FamilySummary{Id: 9007199254740993}}}, nil
}

// OpenStudyMode 回显实际解码的学习者和考生资格。
func (*educationBranches) OpenStudyMode(_ context.Context, req *appv1.OpenStudyModeRequest) (*appv1.OpenStudyModeResponse, error) {
	out := &appv1.OpenStudyModeResponse{LearnerId: req.GetStudentId()}
	if req.GetRosterId() == 9 {
		out.LearnerId = req.GetRosterId()
		out.TaskRef = &commonv1.TaskRef{Target: &commonv1.TaskRef_ExamCandidateId{ExamCandidateId: req.TaskRef.GetExamCandidateId()}}
	}
	return out, nil
}
