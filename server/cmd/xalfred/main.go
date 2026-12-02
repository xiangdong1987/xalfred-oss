// XAlfred 后端入口：读配置 → 连库 → 迁移 → 组装 REST API 与 MCP → 监听，收到信号优雅退出。
package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/xiangdong1987/xalfred/server/internal/admin"
	"github.com/xiangdong1987/xalfred/server/internal/api"
	"github.com/xiangdong1987/xalfred/server/internal/appstore"
	"github.com/xiangdong1987/xalfred/server/internal/auth"
	"github.com/xiangdong1987/xalfred/server/internal/config"
	"github.com/xiangdong1987/xalfred/server/internal/legal"
	"github.com/xiangdong1987/xalfred/server/internal/mcp"
	"github.com/xiangdong1987/xalfred/server/internal/push"
	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
	"github.com/xiangdong1987/xalfred/server/internal/webhook"
)

const jwtTTL = 30 * 24 * time.Hour

func main() {
	// distroless 镜像没有 shell/curl，Docker healthcheck 用 `/xalfred healthcheck`。
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		log.Fatalf("xalfred: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return err
	}
	if cfg.AutoMigrate {
		if err := store.Migrate(ctx, db); err != nil {
			return err
		}
	}
	st := store.NewMySQL(db)

	var adminDB *sql.DB
	var adminSrv *http.Server
	if cfg.AdminAddr != "" {
		adminDB, err = sql.Open("mysql", cfg.DSN)
		if err != nil {
			return err
		}
		defer adminDB.Close()
		adminDB.SetMaxOpenConns(5)
		adminDB.SetMaxIdleConns(2)
		adminDB.SetConnMaxLifetime(5 * time.Minute)
		if err := adminDB.PingContext(ctx); err != nil {
			return err
		}
		adminStore := store.NewMySQL(adminDB)
		adminAuth := admin.NewAuthenticator(adminStore)
		adminMux := admin.NewRouter(adminStore, adminAuth)
		adminMux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte("ok"))
		})
		adminSrv = &http.Server{Addr: cfg.AdminAddr, Handler: adminMux, ReadHeaderTimeout: 10 * time.Second}
		log.Printf("xalfred: admin server will listen on %s (localhost only)", cfg.AdminAddr)
	}

	apns, err := push.NewAPNs(push.Config{
		KeyID: cfg.APNsKeyID, TeamID: cfg.APNsTeamID, KeyP8: push.NormalizeP8(cfg.APNsKeyP8), BundleID: cfg.APNsBundleID, WidgetTopic: cfg.APNsWidgetTopic,
	}, st)
	if err != nil {
		return err
	}
	var pusher service.Pusher = service.NopPusher{}
	if apns != nil {
		pusher = apns
	} else {
		log.Printf("xalfred: APNs not configured, push disabled")
	}
	svc := service.New(st, pusher, nil)
	svc.BillingEnforced = cfg.BillingEnforced
	svc.Callbacks = webhook.New()
	asv := appstore.NewVerifier(cfg.AppStoreBundleID)
	asv.AppAppleID = cfg.AppStoreAppAppleID
	asv.AllowSandbox = cfg.AppStoreAllowSandbox
	svc.AppStore = asv
	mux := api.NewRouter(svc, auth.NewIssuer(cfg.JWTSecret, jwtTTL), appleVerifier(cfg), googleVerifier(cfg))
	mux.Handle("/mcp", mcp.NewHandler(svc, cfg.PublicURL))
	mux.Handle("GET /install/xalfred-wait", mcp.WaitScriptHandler(cfg.PublicURL))
	legal.Register(mux, cfg.ContactEmail)

	mux.HandleFunc("GET /admin", notFound)
	mux.HandleFunc("GET /admin/", notFound)
	mux.HandleFunc("/api/v1/admin/", notFound)

	srv := &http.Server{Addr: cfg.Addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	err = serve(srv, adminSrv)
	if apns != nil {
		apns.Wait()
	}
	return err
}

func healthcheck() int {
	addr := os.Getenv("XALFRED_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + addr + "/health")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func appleVerifier(cfg config.Config) api.TokenVerifier {
	return &auth.OIDCVerifier{Issuers: []string{auth.AppleIssuer}, Audiences: cfg.AppleAudiences, JWKSURL: auth.AppleJWKSURL}
}

// googleVerifier 未配置 client id 时返回 nil，Google 登录接口回 503。
func googleVerifier(cfg config.Config) api.TokenVerifier {
	if len(cfg.GoogleClientIDs) == 0 {
		return nil
	}
	return &auth.OIDCVerifier{Issuers: auth.GoogleIssuers, Audiences: cfg.GoogleClientIDs, JWKSURL: auth.GoogleJWKSURL}
}

func serve(srv *http.Server, adminSrv *http.Server) error {
	errCh := make(chan error, 2)
	go func() {
		log.Printf("xalfred: listening on %s", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()
	if adminSrv != nil {
		go func() {
			log.Printf("xalfred: admin listening on %s", adminSrv.Addr)
			errCh <- adminSrv.ListenAndServe()
		}()
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case <-sig:
	}
	// get_reply 最长挂 25 秒，留 30 秒让在途请求结束。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if adminSrv != nil {
		if err := adminSrv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	return nil
}

func notFound(w http.ResponseWriter, r *http.Request) {
	http.NotFound(w, r)
}
