package id

import (
	"strings"
	"testing"
	"time"
)

func TestNewShapeAndOrder(t *testing.T) {
	a := newAt(time.UnixMilli(1_700_000_000_000))
	b := newAt(time.UnixMilli(1_700_000_000_001))
	if len(a) != 26 || len(b) != 26 {
		t.Fatalf("len a=%d b=%d", len(a), len(b))
	}
	if a[:10] >= b[:10] {
		t.Fatalf("time prefix not ordered: %s %s", a, b)
	}
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		v := New()
		if seen[v] {
			t.Fatalf("duplicate %s", v)
		}
		seen[v] = true
	}
}

func TestUUIDRoundTrip(t *testing.T) {
	for i := 0; i < 1000; i++ {
		v := New()
		u, ok := ToUUID(v)
		if !ok || len(u) != 36 {
			t.Fatalf("ToUUID(%s)=%q %v", v, u, ok)
		}
		back, ok := FromUUID(strings.ToUpper(u))
		if !ok || back != v {
			t.Fatalf("round trip %s → %s → %s", v, u, back)
		}
	}
	for _, bad := range []string{"", "short", "8ZZZZZZZZZZZZZZZZZZZZZZZZZ", "0123456789ABCDEFGHJKMNPQRI"} {
		if _, ok := ToUUID(bad); ok {
			t.Fatalf("ToUUID(%q) should fail", bad)
		}
	}
	for _, bad := range []string{"", "not-a-uuid", "0123456789abcdef0123456789abcdef", "zz345678-1234-1234-1234-123456789012"} {
		if _, ok := FromUUID(bad); ok {
			t.Fatalf("FromUUID(%q) should fail", bad)
		}
	}
}
