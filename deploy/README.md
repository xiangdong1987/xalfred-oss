# 自建部署 XAlfred Server

下面以一台装了 Docker 和 nginx 的 Linux 服务器为例，域名用 `alfred.example.com` 代替，换成你自己的。

> 手机推送依赖 APNs，只能推给**用同一个 Apple 开发者团队签名**的 App。自建服务端要配合你自己签名的 App（改 `app/project.yml` 的 bundle id 和团队，App 里的后端地址改成你的域名），App Store 上的官方 XAlfred 只连官方服务。

## 1. 数据库

用同目录的 [`mysql/`](mysql/README.md) 起一个 MySQL 8（含每日自动备份）。它会创建 Docker 网络 `xalfred-network`，应用容器靠这个网络连数据库，所以要先起 MySQL：

```bash
cd deploy/mysql
cp .env.example .env    # 填强密码
sudo mkdir -p /srv/xalfred-mysql/data /srv/xalfred-mysql/backups
docker compose up -d
```

也可以用你已有的 MySQL 8：XAlfred 只读写 `xalfred_*` 表，不建外键，启动时自动执行 `server/internal/store/migrations/*.sql`。

## 2. 应用

镜像由 `.github/workflows/server-image.yml` 构建并推到 GHCR，也可以自己 `docker build -f server/Dockerfile server`。

1. 在仓库根目录建 `stack.env`（已在 `.gitignore` 里，不会提交），至少填：

   | 变量 | 值 |
   |---|---|
   | `XALFRED_DSN` | `xalfred:密码@tcp(xalfred-mysql:3306)/xalfred?parseTime=true&loc=UTC&charset=utf8mb4`（密码是 `mysql/.env` 的 `XALFRED_PASSWORD`） |
   | `XALFRED_JWT_SECRET` | `openssl rand -hex 32` 生成 |
   | `XALFRED_PUBLIC_URL` | `https://alfred.example.com` |
   | `XALFRED_APPLE_AUDIENCE` | 你的 App bundle id（Sign in with Apple 校验用） |
   | `XALFRED_APNS_KEY_ID` / `XALFRED_APNS_TEAM_ID` / `XALFRED_APNS_KEY_P8` | APNs Auth Key；p8 内容用 `\n` 写成单行。三项缺一则不推送 |
   | `XALFRED_APNS_BUNDLE_ID` | 你的 App bundle id |

   全部变量见 [`server/README.md`](../server/README.md#环境变量)。

2. 启动：`docker compose -f deploy/portainer-stack.yml up -d`。用 Portainer 的话，Stacks → Add stack → Repository，Compose path 填 `deploy/portainer-stack.yml`，环境变量填在 stack 里（Portainer 会写成 `stack.env`）。

   容器只绑本机 `127.0.0.1:8090`，由 nginx 对外。

## 3. nginx 与证书

```bash
sudo cp deploy/nginx.example.conf /etc/nginx/sites-available/alfred.example.com
# 把文件里的 alfred.example.com 改成你的域名
sudo ln -s ../sites-available/alfred.example.com /etc/nginx/sites-enabled/
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d alfred.example.com --redirect
```

`proxy_read_timeout` 要大于 25 秒：MCP 的 `get_reply` 会挂起等待回答。

## 4. 验证

```bash
curl -s https://alfred.example.com/health          # {"code":0,"data":{"status":"ok",…}}
curl -s -o /dev/null -w '%{http_code}\n' https://alfred.example.com/api/v1/me   # 401
curl -s -o /dev/null -w '%{http_code}\n' -X POST -H 'Authorization: Bearer xac_x' https://alfred.example.com/mcp   # 401
```

## 发版（维护者）

```bash
git fetch origin main --tags
git tag server-v0.1.0 origin/main   # 轻量标签，不要 -a
git push origin refs/tags/server-v0.1.0
```

Actions `Server Image` 会：测试 → 构建 `linux/amd64` 镜像推 GHCR（`x.y.z / x.y / x / latest`）→ 建 GitHub Release。配了 secret `XALFRED_PORTAINER_WEBHOOK_URL` 和 variable `XALFRED_URL` 时还会触发 Portainer 重新部署并等 `/health` 的 `releaseSha` 变成标签提交；没配就只推镜像，自己重新拉镜像部署。

## 注意

- Portainer CE 的 stack webhook 只对 Git stack 生效，且要开 Force redeployment。
- 仓库里不要提交软链：Portainer 克隆遇到软链会失败。
- 管理后台（`XALFRED_ADMIN_ADDR`）只能绑本机或内网，见 `server/README.md`。
