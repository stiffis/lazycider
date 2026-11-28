package event

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/i18n"
)

func TestControlFailedMessageIsChosenByKind(t *testing.T) {
	en := i18n.Load("en")
	cases := []struct {
		err  error
		want string
	}{
		{backend.NewError("play", backend.KindAuth, 403, "SENTINEL-body apptoken"), "Cider rejected the token (403)"},
		{backend.NewError("play", backend.KindUnreachable, 0, "dial"), "Cider is not reachable"},
		{backend.NewError("play", backend.KindTimeout, 0, ""), "Cider did not answer in time"},
		{backend.ErrBusy, "Cider is busy · try again"},
		{backend.ErrUnsupported, "seek is not supported by Cider"},
		{errors.New("raw body SENTINEL-x"), "seek failed on Cider"},
	}
	for _, c := range cases {
		k, args := ControlFailed{Action: "seek", Err: c.err, Backend: "Cider"}.Message()
		got := Text(en, k, args)
		if got != c.want {
			t.Fatalf("%v → %q, want %q", c.err, got, c.want)
		}
		if strings.Contains(got, "SENTINEL") {
			t.Fatalf("error body reached the message: %q", got)
		}
	}
}

func TestConnectionChangedMessageFromTheSecondFailure(t *testing.T) {
	en := i18n.Load("en")
	if _, _, ok := (ConnectionChanged{Health: Health{Failures: 1}, Backend: "Cider"}).Message(); ok {
		t.Fatal("first failure has a message")
	}
	k, args, ok := ConnectionChanged{Health: Health{Failures: 2}, Backend: "Cider"}.Message()
	if !ok || Text(en, k, args) != "Cider is taking longer than usual · retrying…" {
		t.Fatalf("second failure message %q", Text(en, k, args))
	}
	if _, _, ok := (ConnectionChanged{Health: Health{Connected: true}}).Message(); ok {
		t.Fatal("connected health has a message")
	}
}

func TestNoticeTextIsCappedAt256Runes(t *testing.T) {
	long := strings.Repeat("é", 1000)
	got := CapNotice(long)
	if n := utf8.RuneCountInString(got); n != MaxNoticeRunes || !strings.HasSuffix(got, "…") {
		t.Fatalf("capped to %d runes", n)
	}
	if CapNotice("short") != "short" {
		t.Fatal("short notice changed")
	}
	k, args := ControlFailed{Action: strings.Repeat("x", 600), Err: errors.New("e"), Backend: "Cider"}.Message()
	if n := utf8.RuneCountInString(Text(i18n.Load("en"), k, args)); n > MaxNoticeRunes {
		t.Fatalf("message has %d runes", n)
	}
}
