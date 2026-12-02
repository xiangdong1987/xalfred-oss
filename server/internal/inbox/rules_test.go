package inbox

import (
	"strings"
	"testing"
	"time"
)

func strp(s string) *string { return &s }
func intp(i int) *int       { return &i }

func TestValidateCreate(t *testing.T) {
	cases := []struct {
		name    string
		in      CreateInput
		wantErr bool
	}{
		{"notify ok", CreateInput{Kind: KindNotify, Title: "t"}, false},
		{"unknown kind", CreateInput{Kind: "foo", Title: "t"}, true},
		{"empty title", CreateInput{Kind: KindAsk, Title: "  "}, true},
		{"title 80 ok", CreateInput{Kind: KindAsk, Title: strings.Repeat("字", 80)}, false},
		{"title 81 rejected", CreateInput{Kind: KindAsk, Title: strings.Repeat("字", 81)}, true},
		{"body 2001 rejected", CreateInput{Kind: KindAsk, Title: "t", Body: strp(strings.Repeat("a", 2001))}, true},
		{"choose 1 option", CreateInput{Kind: KindChoose, Title: "t", Options: []string{"a"}}, true},
		{"choose 5 options", CreateInput{Kind: KindChoose, Title: "t", Options: []string{"a", "b", "c", "d", "e"}}, true},
		{"choose blank option", CreateInput{Kind: KindChoose, Title: "t", Options: []string{"a", " "}}, true},
		{"choose option 41", CreateInput{Kind: KindChoose, Title: "t", Options: []string{"a", strings.Repeat("x", 41)}}, true},
		{"choose ok", CreateInput{Kind: KindChoose, Title: "t", Options: []string{"a", "b"}}, false},
		{"approve no action", CreateInput{Kind: KindApprove, Title: "t"}, true},
		{"approve action 501", CreateInput{Kind: KindApprove, Title: "t", Action: strp(strings.Repeat("x", 501))}, true},
		{"approve ok", CreateInput{Kind: KindApprove, Title: "t", Action: strp("rm -rf build")}, false},
		{"expires 0", CreateInput{Kind: KindAsk, Title: "t", ExpiresInMinutes: intp(0)}, true},
		{"expires 10081", CreateInput{Kind: KindAsk, Title: "t", ExpiresInMinutes: intp(10081)}, true},
		{"expires 10080", CreateInput{Kind: KindAsk, Title: "t", ExpiresInMinutes: intp(10080)}, false},
		{"callback https ok", CreateInput{Kind: KindAsk, Title: "t", CallbackURL: strp("https://bot.example/hook?x=1")}, false},
		{"callback empty ignored", CreateInput{Kind: KindAsk, Title: "t", CallbackURL: strp(" ")}, false},
		{"callback http rejected", CreateInput{Kind: KindAsk, Title: "t", CallbackURL: strp("http://bot.example/hook")}, true},
		{"callback userinfo rejected", CreateInput{Kind: KindAsk, Title: "t", CallbackURL: strp("https://u:p@bot.example/")}, true},
		{"callback no host rejected", CreateInput{Kind: KindAsk, Title: "t", CallbackURL: strp("https:///hook")}, true},
		{"callback 501 rejected", CreateInput{Kind: KindAsk, Title: "t", CallbackURL: strp("https://b.example/" + strings.Repeat("x", 483))}, true},
		{"callback on notify rejected", CreateInput{Kind: KindNotify, Title: "t", CallbackURL: strp("https://bot.example/")}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ValidateCreate(c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, c.wantErr)
			}
		})
	}
}

func TestValidateCreateNormalizes(t *testing.T) {
	n, err := ValidateCreate(CreateInput{Kind: KindAsk, Title: "t", Options: []string{"x", "y"}, Action: strp("a")})
	if err != nil {
		t.Fatal(err)
	}
	if n.ExpiresInMinutes != 1440 {
		t.Fatalf("default expires = %d", n.ExpiresInMinutes)
	}
	if n.Options != nil || n.Action != nil {
		t.Fatalf("ask must drop options/action: %+v", n)
	}
}

func TestValidateAnswer(t *testing.T) {
	opts := []string{"A", "B"}
	if _, err := ValidateAnswer(KindNotify, nil, map[string]any{}); err == nil {
		t.Fatal("notify must not accept answers")
	}
	if _, err := ValidateAnswer(KindAsk, nil, map[string]any{"text": ""}); err == nil {
		t.Fatal("empty text must fail")
	}
	got, err := ValidateAnswer(KindAsk, nil, map[string]any{"text": "ok"})
	if err != nil || got.(AskAnswer).Text != "ok" {
		t.Fatalf("ask: %v %v", got, err)
	}
	if _, err := ValidateAnswer(KindChoose, opts, map[string]any{"index": float64(2)}); err == nil {
		t.Fatal("index out of range must fail")
	}
	if _, err := ValidateAnswer(KindChoose, opts, map[string]any{"index": 1.5}); err == nil {
		t.Fatal("non-integer index must fail")
	}
	c, err := ValidateAnswer(KindChoose, opts, map[string]any{"index": float64(1)})
	if err != nil || c.(ChooseAnswer).Option != "B" || c.(ChooseAnswer).Index != 1 {
		t.Fatalf("choose: %v %v", c, err)
	}
	if _, err := ValidateAnswer(KindApprove, nil, map[string]any{"approved": "yes"}); err == nil {
		t.Fatal("approved must be bool")
	}
	if _, err := ValidateAnswer(KindApprove, nil, map[string]any{"approved": false, "comment": strings.Repeat("x", 2001)}); err == nil {
		t.Fatal("comment too long must fail")
	}
	a, err := ValidateAnswer(KindApprove, nil, map[string]any{"approved": false, "comment": "no"})
	if err != nil || a.(ApproveAnswer).Approved || *a.(ApproveAnswer).Comment != "no" {
		t.Fatalf("approve: %v %v", a, err)
	}
}

func TestStatus(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	if DisplayStatus("pending", past, now) != "expired" {
		t.Fatal("pending+past must be expired")
	}
	if DisplayStatus("answered", past, now) != "answered" {
		t.Fatal("answered stays answered")
	}
	if !Answerable(KindAsk, "pending", future, now) {
		t.Fatal("pending future ask answerable")
	}
	if Answerable(KindAsk, "pending", past, now) || Answerable(KindNotify, "pending", future, now) || Answerable(KindAsk, "answered", future, now) {
		t.Fatal("not answerable cases")
	}
}
