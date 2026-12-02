package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/smtp"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/redis/go-redis/v9"
)

const (
	otpTTL         = 5 * time.Minute
	otpResendAfter = 30 * time.Second
	otpMaxAttempts = 5
)

var (
	e164      = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	emailRe   = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	nonDigits = regexp.MustCompile(`[\s\-()]`)
)

// NormalizePhone converts local Ethiopian formats (09…, 07…, 2519…) to E.164.
func NormalizePhone(p string) (string, bool) {
	p = nonDigits.ReplaceAllString(strings.TrimSpace(p), "")
	switch {
	case strings.HasPrefix(p, "0") && len(p) == 10:
		p = "+251" + p[1:]
	case strings.HasPrefix(p, "251") && len(p) == 12:
		p = "+" + p
	case len(p) == 9 && (p[0] == '9' || p[0] == '7'):
		p = "+251" + p
	}
	return p, e164.MatchString(p)
}

// NormalizeEmail lowercases and validates an email address.
func NormalizeEmail(e string) (string, bool) {
	e = strings.ToLower(strings.TrimSpace(e))
	return e, emailRe.MatchString(e)
}

func randomDigits(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		d, _ := rand.Int(rand.Reader, big.NewInt(10))
		sb.WriteString(d.String())
	}
	return sb.String()
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// OTPStore keeps one-time passwords in Redis.
type OTPStore struct{ rdb *redis.Client }

func otpKey(channel, dest, role string) string { return "otp:" + channel + ":" + role + ":" + dest }

// Issue generates a new code, enforcing the resend cool-down.
func (s *OTPStore) Issue(ctx context.Context, channel, dest, role string) (string, error) {
	cool := "otp:cool:" + channel + ":" + dest
	ok, err := s.rdb.SetNX(ctx, cool, 1, otpResendAfter).Result()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", httpx.Err(http.StatusTooManyRequests, "otp_cooldown", "Please wait 30 seconds before requesting a new code")
	}
	code := randomDigits(6)
	key := otpKey(channel, dest, role)
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, key, "hash", sha(code), "attempts", 0)
	pipe.Expire(ctx, key, otpTTL)
	_, err = pipe.Exec(ctx)
	return code, err
}

// Verify checks a code; a code can be used once and has limited attempts.
func (s *OTPStore) Verify(ctx context.Context, channel, dest, role, code string) error {
	key := otpKey(channel, dest, role)
	vals, err := s.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return err
	}
	invalid := httpx.Unprocessable("invalid_otp", "Invalid OTP.")
	if len(vals) == 0 {
		return invalid // expired or never requested
	}
	attempts, _ := s.rdb.HIncrBy(ctx, key, "attempts", 1).Result()
	if attempts > otpMaxAttempts {
		s.rdb.Del(ctx, key)
		return invalid
	}
	if subtle.ConstantTimeCompare([]byte(vals["hash"]), []byte(sha(code))) != 1 {
		return invalid
	}
	s.rdb.Del(ctx, key)
	return nil
}

// --- delivery of codes ---

// Sender delivers a message to a phone or email address.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogSender prints messages to the log (development).
type LogSender struct{ Channel string }

func (l LogSender) Send(_ context.Context, to, _, body string) error {
	slog.Info("DEV message (not actually sent)", "channel", l.Channel, "to", to, "body", body)
	return nil
}

// AfroMessageSender sends SMS through the AfroMessage HTTP API (Ethiopia).
type AfroMessageSender struct {
	Token, Sender, Identifier string
	HTTP                      *http.Client
}

func (a AfroMessageSender) Send(ctx context.Context, to, _, body string) error {
	q := url.Values{"to": {to}, "message": {body}}
	if a.Identifier != "" {
		q.Set("from", a.Identifier)
	}
	if a.Sender != "" {
		q.Set("sender", a.Sender)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.afromessage.com/api/send?"+q.Encode(), nil)
	req.Header.Set("Authorization", "Bearer "+a.Token)
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("sms provider status %d", resp.StatusCode)
	}
	return nil
}

// SMTPSender sends email through an SMTP server.
type SMTPSender struct {
	Host, Port, User, Pass, From string
}

func (s SMTPSender) Send(_ context.Context, to, subject, body string) error {
	msg := "From: " + s.From + "\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body
	var a smtp.Auth
	if s.User != "" {
		a = smtp.PlainAuth("", s.User, s.Pass, s.Host)
	}
	return smtp.SendMail(s.Host+":"+s.Port, a, s.From, []string{to}, []byte(msg))
}
