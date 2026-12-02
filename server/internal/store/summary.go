package store

import "sort"

// buildSummaries MySQL 与内存实现共用：未吊销的连接器全部列出；已吊销的只在有历史消息时列出。
// 按最后一条消息时间倒序，没有消息的排在后面（按创建时间倒序）。
func buildSummaries(conns []Connector, pending map[string]int, last map[string]LastRequest) []ConnectorSummary {
	out := []ConnectorSummary{}
	created := map[string]int64{}
	for _, c := range conns {
		lr, hasLast := last[c.ID]
		if c.RevokedAt != nil && !hasLast {
			continue
		}
		s := ConnectorSummary{ConnectorID: c.ID, Name: c.Name, Revoked: c.RevokedAt != nil, ClientName: c.ClientName, PendingCount: pending[c.ID]}
		if hasLast {
			l := lr
			s.LastRequest = &l
		}
		created[c.ID] = c.CreatedAt.UnixNano()
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].LastRequest, out[j].LastRequest
		switch {
		case a != nil && b != nil:
			return a.CreatedAt.After(b.CreatedAt)
		case a != nil:
			return true
		case b != nil:
			return false
		default:
			return created[out[i].ConnectorID] > created[out[j].ConnectorID]
		}
	})
	return out
}
