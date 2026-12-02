// dev-token 本地联调用：按名字建（或找回）一个 provider=dev 的用户，打印其用户 JWT。
// 只连你指定的库，生产不会用到。用法：
//
//	XALFRED_DSN=... XALFRED_JWT_SECRET=... go run ./cmd/dev-token -name mom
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

	"github.com/xiangdong1987/xalfred/server/internal/auth"
	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

func main() {
	name := flag.String("name", "dev", "开发用户名（同名复用同一用户）")
	flag.Parse()
	dsn, secret := os.Getenv("XALFRED_DSN"), os.Getenv("XALFRED_JWT_SECRET")
	if dsn == "" || len(secret) < 32 {
		log.Fatal("需要 XALFRED_DSN 和 ≥32 字节的 XALFRED_JWT_SECRET")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := store.Migrate(ctx, db); err != nil {
		log.Fatal(err)
	}
	svc := service.New(store.NewMySQL(db), service.NopPusher{}, nil)
	u, err := svc.Login(ctx, "dev", "dev-"+*name, "", *name)
	if err != nil {
		log.Fatal(err)
	}
	tok, err := auth.NewIssuer([]byte(secret), 30*24*time.Hour).Issue(u.ID, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tok)
}
