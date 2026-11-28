package backend

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

const sentinel = "SENTINEL-be7c41"

func mustSecret(t *testing.T, v string) secret.Secret {
	t.Helper()
	s, err := secret.New(v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSECFS12_ReasonIsCleanedAndBounded(t *testing.T) {
	body := strings.Repeat("upstream \x1b]52;c;SGVsbG8=\x07 body ‮", 8<<10)
	e := NewError("cider GET /api/v1/playback/now-playing", KindProtocol, 500, body)
	if len(e.Reason) > text.MaxReason || !utf8.ValidString(e.Reason) {
		t.Fatalf("reason is %d bytes", len(e.Reason))
	}
	if !text.IsClean(e.Reason) || !text.IsClean(e.Error()) {
		t.Fatalf("reason is not clean: %q", e.Reason)
	}
	if strings.ContainsAny(e.Error(), "\x1b\x07‮") {
		t.Fatalf("Error() carries control characters: %q", e.Error())
	}
	wide := NewError("op", KindProtocol, 500, strings.Repeat("東", 300))
	if len(wide.Reason) > text.MaxReason || !utf8.ValidString(wide.Reason) {
		t.Fatalf("multibyte reason is %d bytes or invalid", len(wide.Reason))
	}
	long := NewError(strings.Repeat("o", 500), KindUnknown, 0, "")
	if len(long.Op) > maxOp {
		t.Fatalf("op is %d bytes", len(long.Op))
	}
}

func TestSECFS12_AuthFailuresCarryNoReason(t *testing.T) {
	for _, status := range []int{401, 403} {
		e := NewError("cider", KindAuth, status, "token "+sentinel+" was rejected")
		if e.Reason != "" {
			t.Errorf("status %d kept reason %q", status, e.Reason)
		}
		if !errors.Is(e, ErrUnauthorized) {
			t.Errorf("status %d is not ErrUnauthorized", status)
		}
	}
}

func TestNET06_SecretsAreRedactedFromErrors(t *testing.T) {
	s := mustSecret(t, sentinel)
	pw, err := secret.NewPassword("pass  word")
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{
		"echo apptoken: " + sentinel,
		strings.Repeat("x", 190) + sentinel,
		"\x1b[31m" + sentinel + "\x1b[0m",
		"split " + sentinel[:7] + "\x00" + sentinel[7:],
		"password pass  word leaked",
	} {
		e := NewError("op "+sentinel, KindProtocol, 500, reason, s, pw)
		msg := e.Error() + fmt.Sprintf(" %v %+v %#v", e, e, e)
		if strings.Contains(msg, sentinel) || strings.Contains(msg, "pass  word") || strings.Contains(msg, "pass word") {
			t.Errorf("reason %q leaks a secret: %q", reason, msg)
		}
	}
}

func TestErrorKindsMapToSentinels(t *testing.T) {
	for kind, want := range map[ErrKind]error{
		KindAuth:        ErrUnauthorized,
		KindUnreachable: ErrDisconnected,
		KindTimeout:     ErrDisconnected,
		KindBusy:        ErrBusy,
		KindUnsupported: ErrUnsupported,
	} {
		err := fmt.Errorf("wrapped: %w", NewError("op", kind, 0, ""))
		if !errors.Is(err, want) {
			t.Errorf("kind %d is not %v", kind, want)
		}
		var be *Error
		if !errors.As(err, &be) || be.Kind != kind {
			t.Errorf("kind %d does not unwrap to *Error", kind)
		}
	}
	for _, kind := range []ErrKind{KindUnknown, KindProtocol, KindNotFound, KindRateLimited, KindRejectedConfig} {
		e := NewError("op", kind, 0, "")
		for _, s := range []error{ErrUnauthorized, ErrDisconnected, ErrBusy, ErrUnsupported} {
			if errors.Is(e, s) {
				t.Errorf("kind %d matches %v", kind, s)
			}
		}
	}
}

func TestErrorMessageShape(t *testing.T) {
	if got := NewError("cider status", KindUnreachable, 0, "").Error(); got != "cider status: unreachable" {
		t.Errorf("got %q", got)
	}
	if got := NewError("cider queue", KindProtocol, 502, "bad gateway").Error(); got != "cider queue: protocol error (status 502): bad gateway" {
		t.Errorf("got %q", got)
	}
	if got := NewError("", KindBusy, 0, "").Error(); got != "busy" {
		t.Errorf("got %q", got)
	}
}
