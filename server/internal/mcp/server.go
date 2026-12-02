// Package mcp 实现 XAlfred 的 MCP 端点（Streamable HTTP，请求直接回 JSON，不开 SSE）。
// 只支持 initialize / notifications/* / ping / tools/list / tools/call，足够 AI 客户端调用收件箱工具。
package mcp

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/xiangdong1987/xalfred/server/internal/buildinfo"
	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const (
	defaultProtocolVersion = "2025-06-18"
	maxBodyBytes           = 1 << 20
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type Handler struct {
	svc          *service.Service
	instructions string
}

// NewHandler publicURL 是对外地址（如 https://alfred.xfuteam.com），用于下发给 AI 的安装命令。
func NewHandler(svc *service.Service, publicURL string) *Handler {
	return &Handler{svc: svc, instructions: instructions(publicURL)}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	conn, err := h.svc.ResolveConnector(r.Context(), tok)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "连接器令牌无效或已吊销"})
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	if len(req.ID) == 0 { // 通知：无需响应体
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeRPC(w, h.dispatch(r, conn, req))
}

func (h *Handler) dispatch(r *http.Request, conn store.Connector, req rpcRequest) rpcResponse {
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(orEmpty(req.Params), &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = defaultProtocolVersion
		}
		if err := h.svc.RecordConnectorClient(r.Context(), conn, p.ClientInfo.Name, p.ClientInfo.Version); err != nil {
			log.Printf("mcp: record client for connector %s: %v", conn.ID, err) // 不影响握手
		}
		resp.Result = map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "xalfred", "version": buildinfo.Version()},
			"instructions":    h.instructions,
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefs}
	case "tools/call":
		resp.Result, resp.Error = h.call(r, conn, req.Params)
	default:
		resp.Error = &rpcError{-32601, "method not found: " + req.Method}
	}
	return resp
}

func (h *Handler) call(r *http.Request, conn store.Connector, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(orEmpty(params), &p); err != nil {
		return nil, &rpcError{-32602, "invalid params"}
	}
	data, err := callTool(r.Context(), h.svc, conn, p.Name, p.Arguments)
	if errors.Is(err, errUnknownTool) {
		return nil, &rpcError{-32602, "unknown tool: " + p.Name}
	}
	if err != nil {
		var ve service.ValidationError
		var ce service.CancelConflictError
		if !errors.As(err, &ve) && !errors.As(err, &ce) && !errors.Is(err, service.ErrRateLimited) && !errors.Is(err, errRequestNotFound) {
			log.Printf("[mcp] tool %s failed: %v", p.Name, err)
		}
		return toolResult("错误: "+err.Error(), true), nil
	}
	text, _ := json.MarshalIndent(data, "", "  ")
	return toolResult(string(text), false), nil
}

func toolResult(text string, isError bool) map[string]any {
	out := map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}
	if isError {
		out["isError"] = true
	}
	return out
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
