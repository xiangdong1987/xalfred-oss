#!/bin/sh
# xalfred-wait：一直等到 XAlfred 请求被回答、过期或撤回，然后打印结果退出。
#   用法：xalfred-wait <requestId>
#   退出码：0 已回答/已处理，2 已过期/已撤回，1 出错（找不到令牌、请求不存在等）
#
# 令牌按顺序找：环境变量 XALFRED_TOKEN；~/.claude.json；~/.cursor/mcp.json；当前目录的 .mcp.json、.cursor/mcp.json。
# 请求只能由创建它的连接器查询，所以找到多个令牌时会逐个试，直到有一个查得到。
# 端点可用 XALFRED_URL 覆盖。依赖：POSIX sh + curl。
set -u

URL="${XALFRED_URL:-__XALFRED_MCP_URL__}"
ID="${1:-}"
if [ -z "$ID" ]; then
  echo "用法: xalfred-wait <requestId>" >&2
  exit 1
fi

tokens() {
  [ -n "${XALFRED_TOKEN:-}" ] && echo "$XALFRED_TOKEN"
  for f in "$HOME/.claude.json" "$HOME/.cursor/mcp.json" ./.mcp.json ./.cursor/mcp.json; do
    [ -f "$f" ] && grep -oE 'xac_[0-9a-f]{64}' "$f"
  done
}

call() { # $1=token $2=waitSeconds
  curl -sS --max-time 60 "$URL" \
    -H "Authorization: Bearer $1" -H "Content-Type: application/json" \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"get_reply\",\"arguments\":{\"requestId\":\"$ID\",\"waitSeconds\":$2}}}"
}

status_of() { printf '%s\n' "$1" | grep -oE 'status[\\"]*: *[\\"]*(pending|answered|expired|done|cancelled)' | grep -oE '(pending|answered|expired|done|cancelled)$' | head -n 1; }

# 先找到能查这条请求的令牌。
TOKEN=""
for t in $(tokens | awk '!seen[$0]++'); do
  out=$(call "$t" 0) || continue
  if [ -n "$(status_of "$out")" ]; then TOKEN="$t"; break; fi
done
if [ -z "$TOKEN" ]; then
  echo "xalfred-wait: 没有可用令牌能查到请求 $ID（设置 XALFRED_TOKEN 为创建该请求的连接器令牌）" >&2
  exit 1
fi

while :; do
  if ! out=$(call "$TOKEN" 25); then
    sleep 5 # 网络抖动：稍后重试，不放弃
    continue
  fi
  case "$(status_of "$out")" in
    pending) ;;
    answered|done) printf '%s\n' "$out"; exit 0 ;;
    expired|cancelled) printf '%s\n' "$out"; exit 2 ;;
    *)
      printf '%s\n' "$out" >&2
      case "$out" in *'"isError"'*|*'"error"'*) exit 1 ;; esac # 令牌被吊销等业务错误：重试无意义
      sleep 5 ;; # 网关 5xx 之类：稍后重试
  esac
done
