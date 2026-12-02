package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// 生产是 MySQL 8：这些 IF [NOT] EXISTS 写法只有 MariaDB 支持，MySQL 8 会报 1064 导致服务起不来。
var mariaDBOnly = regexp.MustCompile(`(?is)\b(CREATE\s+(UNIQUE\s+|FULLTEXT\s+)?INDEX|ADD\s+(COLUMN|INDEX|KEY|UNIQUE)|DROP\s+(COLUMN|INDEX|KEY)|MODIFY\s+COLUMN|CHANGE\s+COLUMN)\s+IF\s+(NOT\s+)?EXISTS\b`)

func TestMigrationsAvoidMariaDBOnlySyntax(t *testing.T) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range splitStatements(string(raw)) {
			if m := mariaDBOnly.FindString(stmt); m != "" {
				t.Errorf("%s: MySQL 8 不支持 %q（MariaDB 语法），去掉 IF [NOT] EXISTS，重跑由 Migrate 处理", e.Name(), m)
			}
		}
	}
}

func TestAlreadyApplied(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&mysql.MySQLError{Number: 1060, Message: "Duplicate column name"}, true},
		{&mysql.MySQLError{Number: 1061, Message: "Duplicate key name"}, true},
		{fmt.Errorf("wrapped: %w", &mysql.MySQLError{Number: 1061}), true},
		{&mysql.MySQLError{Number: 1064, Message: "syntax error"}, false},
		{&mysql.MySQLError{Number: 1146, Message: "Table doesn't exist"}, false},
		{errors.New("connection refused"), false},
	}
	for _, c := range cases {
		if got := alreadyApplied(c.err); got != c.want {
			t.Errorf("alreadyApplied(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

// 真 MySQL 上：迁移可重复执行；某个迁移执行了一半（语句已生效但没记账）时重启能接着完成。
func TestMigrateResumesOnMySQL(t *testing.T) {
	dsn := os.Getenv("XALFRED_TEST_DSN")
	if dsn == "" {
		t.Skip("XALFRED_TEST_DSN 未设置")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("second run: %v", err)
	}
	// 模拟 0004 / 0006 的语句已执行但版本没记上（例如执行到一半进程退出）。
	if _, err := db.ExecContext(ctx, "DELETE FROM xalfred_schema_migrations WHERE version IN ('0004_request_callback_url.sql', '0006_admin_tables.sql')"); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("resume after partial apply: %v", err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM xalfred_schema_migrations WHERE version IN ('0004_request_callback_url.sql', '0006_admin_tables.sql')").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("expected 0004 and 0006 recorded again, got %d", n)
	}
}
