package module

import (
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/liujitcn/kratos-edu/backend/internal/data"
	"github.com/liujitcn/kratos-edu/backend/migration"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// TestEducationContracts 核对按表拆分后的协议、注册模型、路由唯一性和菜单权限，防止继续引用原服务名。
func TestEducationContracts(t *testing.T) {
	seed, err := fs.ReadFile(migration.Assets(), "v0.0.1/mysql/default_data.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	// 接口元数据也包含操作名，只有菜单内的操作才授予权限。
	permissions := map[string]bool{}
	operation := regexp.MustCompile(`/manager\.(admin|app)\.v1\.\w+Service/\w+`)
	for line := range strings.Lines(string(seed)) {
		if strings.HasPrefix(line, "INSERT IGNORE INTO `base_menu` ") {
			for _, op := range operation.FindAllString(line, -1) {
				permissions[op] = true
			}
		}
	}
	tables := map[string]string{}
	for _, model := range data.Models() {
		tables[model.(interface{ TableName() string }).TableName()] = reflect.TypeOf(model).Elem().Name() + "Service"
	}
	routes := map[string]string{}
	for _, side := range []string{"admin", "app"} {
		pkg := protoreflect.FullName("manager." + side + ".v1")
		if protoregistry.GlobalFiles.NumFilesByPackage(pkg) == 0 {
			t.Fatalf("%s 未加载教育协议", pkg)
		}
		protoregistry.GlobalFiles.RangeFilesByPackage(pkg, func(file protoreflect.FileDescriptor) bool {
			if file.Services().Len() != 1 {
				t.Errorf("%s 应声明一个按表命名的服务", file.Path())
				return true
			}
			service := file.Services().Get(0)
			table := strings.TrimSuffix(path.Base(file.Path()), ".proto")
			if tables[table] != string(service.Name()) {
				t.Errorf("%s 与表 %s 的注册模型不匹配", service.FullName(), table)
			}
			for i := range service.Methods().Len() {
				method := service.Methods().Get(i)
				op := "/" + string(service.FullName()) + "/" + string(method.Name())
				if !permissions[op] {
					t.Errorf("%s 未配置菜单权限", op)
				}
				delete(permissions, op)
				rule := proto.GetExtension(method.Options(), annotations.E_Http).(*annotations.HttpRule)
				if rule == nil {
					t.Errorf("%s 缺少 HTTP 映射", op)
					continue
				}
				httpRule := rule.ProtoReflect()
				pattern := httpRule.WhichOneof(httpRule.Descriptor().Oneofs().ByName("pattern"))
				if pattern == nil || pattern.Kind() != protoreflect.StringKind {
					t.Errorf("%s 缺少标准 HTTP 方法", op)
					continue
				}
				url := httpRule.Get(pattern).String()
				if !strings.HasPrefix(url, "/api/v1/"+side+"/") {
					t.Errorf("%s 的访问端与路径 %s 不一致", op, url)
				}
				key := string(pattern.Name()) + " " + url
				if other, ok := routes[key]; ok {
					t.Errorf("%s 与 %s 共用同一 HTTP 路由", op, other)
				}
				routes[key] = op
			}
			return true
		})
	}
	for op := range permissions {
		t.Errorf("菜单引用了不存在的教育接口 %s", op)
	}
}

// TestTeachingMenuTaskAccess 校验单独授予教学菜单时可加载相应的任务列表和纸质题单。
func TestTeachingMenuTaskAccess(t *testing.T) {
	seed, err := fs.ReadFile(migration.Assets(), "v0.0.1/mysql/default_data.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	const homework = "/manager.admin.v1.HomeworkTaskService/PageHomework"
	const exams = "/manager.admin.v1.ExamSessionService/PageExams"
	for page, operations := range map[string][]string{
		"homework/detail":     {homework},
		"homework/correction": {homework},
		"answer/paper":        {homework, exams, "/manager.admin.v1.HomeworkTaskService/GetHomework", "/manager.admin.v1.ExamSessionService/GetExam", "/manager.admin.v1.ExamPaperService/GetPaper"},
		"answer/grading":      {homework, exams},
		"answer/result":       {homework, exams},
		"exam/candidates":     {exams},
		"exam/result":         {exams},
	} {
		menu := regexp.MustCompile("(?m)^INSERT IGNORE INTO `base_menu` .*'manager/" + page + "/index'.*$").FindString(string(seed))
		for _, op := range operations {
			if !strings.Contains(menu, `"`+op+`"`) {
				t.Errorf("菜单 %s 缺少 %s", page, op)
			}
		}
	}
}

// TestEducationMenuSeeds 核对两种数据库的菜单、按钮和角色初始化内容及执行顺序。
func TestEducationMenuSeeds(t *testing.T) {
	var expected []string
	for _, driver := range []string{"mysql", "postgres"} {
		seed, err := fs.ReadFile(migration.Assets(), "v0.0.1/"+driver+"/default_data.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		dialect := strings.NewReplacer("INSERT IGNORE INTO", "INSERT INTO", "`", `"`, "NOW(3)", "CURRENT_TIMESTAMP(3)", " ON CONFLICT DO NOTHING;", ";")
		var rows []string
		for line := range strings.Lines(string(seed)) {
			line = dialect.Replace(line)
			if strings.HasPrefix(line, `INSERT INTO "base_menu" `) || strings.HasPrefix(line, `INSERT INTO "base_role" `) {
				rows = append(rows, line)
			}
		}
		if len(rows) == 0 {
			t.Fatalf("%s 缺少教育菜单和角色", driver)
		}
		if driver == "mysql" {
			expected = rows
		} else if !slices.Equal(rows, expected) {
			t.Fatalf("两库的教育菜单、按钮或角色初始化内容和顺序不一致，MySQL %d 条，PostgreSQL %d 条", len(expected), len(rows))
		}
	}
}
