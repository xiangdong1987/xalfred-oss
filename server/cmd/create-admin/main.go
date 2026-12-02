// create-admin 创建管理员账号的命令行工具
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"github.com/xiangdong1987/xalfred/server/internal/config"
	"github.com/xiangdong1987/xalfred/server/internal/id"
)

func main() {
	username := flag.String("username", "", "管理员用户名")
	password := flag.String("password", "", "管理员密码")
	flag.Parse()

	if *username == "" || *password == "" {
		fmt.Println("用法: create-admin -username <用户名> -password <密码>")
		flag.PrintDefaults()
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("数据库连接测试失败: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(*password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("密码加密失败: %v", err)
	}

	adminID := id.New()
	now := time.Now().UTC()
	
	_, err = db.ExecContext(ctx, `INSERT INTO xalfred_admin_accounts (id, username, password_hash, created_at, enabled) VALUES (?,?,?,?,?)`,
		adminID, *username, string(hash), now, true)
	if err != nil {
		log.Fatalf("创建管理员账号失败: %v", err)
	}

	fmt.Printf("✅ 管理员账号创建成功\n")
	fmt.Printf("用户名: %s\n", *username)
	fmt.Printf("ID: %s\n", adminID)
}
