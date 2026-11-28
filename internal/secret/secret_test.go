package secret

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
)

const sentinel = "SENTINEL-7f3a9c"

func TestNET06_SecretNeverFormatsItsValue(t *testing.T) {
	s, err := New(sentinel)
	if err != nil {
		t.Fatal(err)
	}
	holder := struct {
		Token Secret
		Bound Bound
	}{s, Bound{Origin: "http://localhost:10767", Value: s}}
	var out []string
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		out = append(out, fmt.Sprintf(verb, s), fmt.Sprintf(verb, holder), fmt.Sprintf(verb, &holder))
	}
	out = append(out, s.String(), s.GoString(), fmt.Sprint(s), fmt.Sprintln(s))
	j, err := json.Marshal(holder)
	if err != nil {
		t.Fatal(err)
	}
	txt, _ := s.MarshalText()
	out = append(out, string(j), string(txt))
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("x", "token", s, "holder", holder)
	slog.New(slog.NewTextHandler(&logs, nil)).Info("x", "token", s)
	out = append(out, logs.String())
	for _, o := range out {
		if strings.Contains(o, sentinel) {
			t.Fatalf("secret leaked through formatting: %q", o)
		}
	}
	if s.Reveal() != sentinel {
		t.Fatal("Reveal lost the value")
	}
}

func TestNET06_SecretIsNeverDecoded(t *testing.T) {
	var holder struct{ Token Secret }
	if err := json.Unmarshal([]byte(`{"Token":"abc"}`), &holder); err == nil {
		t.Fatal("a secret was decoded from JSON")
	}
	if holder.Token.IsSet() {
		t.Fatal("decoding set the secret")
	}
}

func TestNET06_NewKeepsTheVisibleASCIIRule(t *testing.T) {
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{"abc", true},
		{"!~", true},
		{"", false},
		{"a b", false},
		{"a\r\nX-Evil: 1", false},
		{"a\x00", false},
		{"a\x7f", false},
		{"tök", false},
		{strings.Repeat("a", 4096), true},
		{strings.Repeat("a", 4097), false},
	} {
		s, err := New(tc.in)
		if (err == nil) != tc.ok || s.IsSet() != tc.ok {
			t.Errorf("New(%q) = %v, %v", tc.in, s.IsSet(), err)
		}
	}
}

func TestNewPassword(t *testing.T) {
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{"pass word ñ", true},
		{"", false},
		{"a\x1b", false},
		{"a\x7f", false},
		{"a\u0085", false},
		{"\xff", false},
		{strings.Repeat("a", 256), true},
		{strings.Repeat("a", 257), false},
	} {
		if _, err := NewPassword(tc.in); (err == nil) != tc.ok {
			t.Errorf("NewPassword(%q) err = %v", tc.in, err)
		}
	}
}

func TestRedactAndEqual(t *testing.T) {
	s, _ := New(sentinel)
	if got := s.Redact("body " + sentinel + " and " + sentinel); strings.Contains(got, sentinel) {
		t.Fatalf("Redact kept the value: %q", got)
	}
	if got := (Secret{}).Redact("plain"); got != "plain" {
		t.Fatalf("unset secret changed text: %q", got)
	}
	o, _ := New(sentinel)
	other, _ := New("other")
	if !s.Equal(o) || s.Equal(other) || s.Equal(Secret{}) {
		t.Fatal("Equal is wrong")
	}
}

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"http://localhost:10767/x":    "http://localhost:10767",
		"HTTP://LocalHost":            "http://localhost:80",
		"https://cider.test/a?b":      "https://cider.test:443",
		"http://[::1]:10767":          "http://[::1]:10767",
		"https://user@h.example:8443": "https://h.example:8443",
	} {
		u, err := url.Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := Origin(u); got != want {
			t.Errorf("Origin(%q) = %q, want %q", in, got, want)
		}
	}
	if Origin(nil) != "" || Origin(&url.URL{Path: "/x"}) != "" {
		t.Fatal("origin of a relative URL must be empty")
	}
}

func TestNET06_SecretInAnUnexportedFieldStaysHidden(t *testing.T) {
	s, _ := New(sentinel)
	type inner struct {
		cred Bound
		tok  Secret
	}
	holder := struct {
		in  inner
		ptr *inner
	}{inner{Bound{Origin: "http://localhost:80", Value: s}, s}, &inner{tok: s}}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		for _, v := range []any{holder, &holder, holder.in, &holder.in} {
			if out := fmt.Sprintf(verb, v); strings.Contains(out, sentinel) || strings.Contains(out, fmt.Sprintf("%x", sentinel)) {
				t.Fatalf("%s leaked the secret: %s", verb, out)
			}
		}
	}
}
