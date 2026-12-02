// Package webhook 在请求被回答后，把结果 POST 到创建方留下的 callbackUrl。
// 回调只是「有结果了」的提醒：请求体不签名，接收方应以 get_reply 查到的结果为准。
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/store"
)

// Payload 与 get_reply 的结果同形，多带 requestId / kind。
type Payload struct {
	RequestID  string          `json:"requestId"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Answer     json.RawMessage `json:"answer"`
	AnsweredAt *time.Time      `json:"answeredAt"`
}

var errBlockedAddr = errors.New("callback 地址解析到内网/回环地址，拒绝投递")

type Sender struct {
	Client  *http.Client
	Backoff []time.Duration // 第 i 次失败后等多久再试；长度即重试次数
}

// New 返回的 Sender 只连公网地址（防止借回调探测服务器所在内网），不跟随重定向。
func New() *Sender {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip == nil || !publicIP(ip) {
			return errBlockedAddr
		}
		return nil
	}}
	tr := &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, Proxy: nil}
	return &Sender{
		Client: &http.Client{Transport: tr, Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Backoff: []time.Duration{2 * time.Second, 10 * time.Second, 60 * time.Second},
	}
}

func publicIP(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast())
}

// Deliver 异步投递：网络错误或 5xx 按 Backoff 重试，4xx 不重试；只记日志，不影响回答本身。
// 服务重启时在途重试会丢——回调只是提醒，接收方仍可 get_reply 兜底。
func (s *Sender) Deliver(r store.Request) {
	if r.CallbackURL == nil {
		return
	}
	body, _ := json.Marshal(Payload{RequestID: r.ID, Kind: r.Kind, Status: r.Status, Answer: r.Answer, AnsweredAt: r.AnsweredAt})
	url := *r.CallbackURL
	go func() {
		for attempt := 0; ; attempt++ {
			err := s.post(url, r.ID, body)
			if err == nil {
				return
			}
			var se statusError
			permanent := errors.Is(err, errBlockedAddr) || (errors.As(err, &se) && se < 500)
			if attempt >= len(s.Backoff) || permanent {
				log.Printf("webhook: request %s callback failed, giving up: %v", r.ID, err)
				return
			}
			time.Sleep(s.Backoff[attempt])
		}
	}()
}

type statusError int

func (e statusError) Error() string { return "callback responded " + http.StatusText(int(e)) }

func (s *Sender) post(url, requestID string, body []byte) error {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "XAlfred-Webhook/1")
	req.Header.Set("X-XAlfred-Request-Id", requestID)
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return statusError(resp.StatusCode)
	}
	return nil
}
