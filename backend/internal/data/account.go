package data

import (
	"github.com/liujitcn/kratos-kit/auth"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RegisterAccountScope 允许本人范围的教师和家长读取代建账号与内置业务工具。
func RegisterAccountScope(db *gorm.DB) error {
	return db.Callback().Query().Before("kratos:data_scope:query").Register("edu:own_account", func(tx *gorm.DB) {
		stmt := tx.Statement
		switch stmt.Table {
		case "base_user", "ai_plugin", "ai_plugin_installation", "ai_plugin_tool":
		default:
			return
		}
		if stmt.TableExpr != nil && stmt.TableExpr.SQL != stmt.Quote(stmt.Table) || len(stmt.Joins) != 0 || len(stmt.Preloads) != 0 {
			return
		}
		user, err := auth.FromContext(stmt.Context)
		if err != nil || user.UserId <= 0 || user.TenantId <= 0 || user.DataScope != kitgorm.DataScopeSelfUser ||
			(user.RoleCode != "teacher" && user.RoleCode != "parent") {
			return
		}
		id := clause.Column{Table: clause.CurrentTable, Name: "id"}
		tenant := clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: "tenant_id"}, Value: user.TenantId}
		if stmt.Table == "base_user" {
			// 底座密码策略按账号查询，管理员代建的账号也必须同时匹配学校和本人。
			stmt.AddClause(clause.Where{Exprs: []clause.Expression{tenant, clause.Eq{Column: id, Value: user.UserId}}})
		} else {
			// 底座 SyncBuiltinTools 固定内置插件编号为 1。只补充其目录，不扩大个人连接或写操作权限。
			plugin := clause.Column{Table: clause.CurrentTable, Name: "plugin_id"}
			if stmt.Table == "ai_plugin" {
				plugin = id
			}
			if stmt.Table == "ai_plugin_installation" {
				stmt.AddClause(clause.Where{Exprs: []clause.Expression{tenant}})
			}
			stmt.AddClause(clause.Where{Exprs: []clause.Expression{clause.Or(
				clause.Eq{Column: plugin, Value: 1},
				clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: "created_by"}, Value: user.UserId},
			)}})
		}
		self := *user
		self.DataScope = kitgorm.DataScopeAll
		stmt.Context = engine.ContextWithAuthClaims(stmt.Context, self.MakeAuthClaims())
	})
}
