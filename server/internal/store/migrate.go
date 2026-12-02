package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Migrate 依文件名顺序执行尚未执行的迁移，记录在 xalfred_schema_migrations（不碰 Prisma 的迁移表）。
func Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS `xalfred_schema_migrations` ("+
		"`version` VARCHAR(191) NOT NULL, `applied_at` DATETIME(3) NOT NULL, PRIMARY KEY (`version`)"+
		") DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		if err := applyOne(ctx, db, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func applyOne(ctx context.Context, db *sql.DB, name string) error {
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM xalfred_schema_migrations WHERE version = ?", name).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	raw, err := migrationFS.ReadFile("migrations/" + name)
	if err != nil {
		return err
	}
	// MySQL 的 DDL 会隐式提交，无法整体回滚，迁移中途失败时前面的语句已经生效。
	// 建表写 IF NOT EXISTS；加列、加索引在 MySQL 8 没有 IF NOT EXISTS，重跑时「列/索引已存在」视为已完成，
	// 这样失败后重启即可从断点继续。
	for _, stmt := range splitStatements(string(raw)) {
		if _, err := db.ExecContext(ctx, stmt); err != nil && !alreadyApplied(err) {
			return err
		}
	}
	_, err = db.ExecContext(ctx, "INSERT INTO xalfred_schema_migrations (version, applied_at) VALUES (?, ?)", name, time.Now().UTC())
	return err
}

// MySQL 错误码：1060 列名重复（ADD COLUMN 已执行过），1061 索引名重复（CREATE INDEX / ADD INDEX 已执行过）。
const (
	errDupFieldName = 1060
	errDupKeyName   = 1061
)

func alreadyApplied(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && (me.Number == errDupFieldName || me.Number == errDupKeyName)
}

func splitStatements(sqlText string) []string {
	var out []string
	var b strings.Builder
	for _, line := range strings.Split(sqlText, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	for _, s := range strings.Split(b.String(), ";") {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}
