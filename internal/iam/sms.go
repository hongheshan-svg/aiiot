package iam

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// The life of a verification code.
const (
	CodeTTL      = 5 * time.Minute
	ResendAfter  = time.Minute
	codeAttempts = 5
)

// Limits on sending, to protect the owner of a number and the bill.
const (
	codesPerPhoneHour   = 5
	codesPerPhoneDay    = 10
	codesPerAddressHour = 20
)

var phoneRE = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

// checkPhone accepts an E.164 number whose calling code the brand allows.
func checkPhone(b *ent.Brand, phone string) error {
	if !phoneRE.MatchString(phone) {
		return &Invalid{"phone", InvalidFormat}
	}
	for _, code := range b.PhoneCountryCodes {
		if strings.HasPrefix(phone, code) {
			return nil
		}
	}
	return &Invalid{"phone", NotAllowed}
}

// codeRecord is what is kept of a sent code: its hash, never the code.
type codeRecord struct {
	ID   uuid.UUID `json:"id"`
	Hash []byte    `json:"hash"`
}

func codeKeys(ctx context.Context, phone string) (record, cooldown, subject string, err error) {
	tenant, ok := tenancy.Tenant(ctx)
	if !ok {
		return "", "", "", tenancy.ErrNoScope
	}
	subject = tenant.String() + "/" + phone
	h := digest(subject)
	return "iam:sms:code:" + h, "iam:sms:cooldown:" + h, subject, nil
}

// SendCode sends a new sign-in code, which replaces the previous one. It does
// the same whether or not the number has an account. locale is the language of
// the message.
func (s *Service) SendCode(ctx context.Context, b *ent.Brand, phone, locale string, c Client) error {
	if !s.Offers(ctx, b, LoginSMS) {
		return ErrFeatureDisabled
	}
	if err := checkPhone(b, phone); err != nil {
		return err
	}
	record, cooldown, subject, err := codeKeys(ctx, phone)
	if err != nil {
		return err
	}
	if err := s.Limit(ctx, "sms-address", c.source(), codesPerAddressHour, time.Hour); err != nil {
		return err
	}
	until := []byte(strconv.FormatInt(s.now().Add(ResendAfter).Unix(), 10))
	first, err := s.kv.SetNX(ctx, cooldown, until, ResendAfter)
	if err != nil {
		return fmt.Errorf("iam: %w", err)
	}
	if !first {
		wait := ResendAfter
		if v, err := s.kv.Get(ctx, cooldown); err == nil {
			if at, err := strconv.ParseInt(string(v), 10, 64); err == nil {
				wait = max(time.Second, time.Unix(at, 0).Sub(s.now()))
			}
		}
		return &RateLimited{RetryAfter: wait}
	}
	if err := s.Limit(ctx, "sms-hour", subject, codesPerPhoneHour, time.Hour); err != nil {
		return err
	}
	if err := s.Limit(ctx, "sms-day", subject, codesPerPhoneDay, 24*time.Hour); err != nil {
		return err
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return fmt.Errorf("iam: %w", err)
	}
	code := fmt.Sprintf("%06d", n.Int64())
	id := uuid.New()
	raw, err := json.Marshal(codeRecord{ID: id, Hash: mac(s.codeKey, subject, code)})
	if err != nil {
		return fmt.Errorf("iam: %w", err)
	}
	if err := s.kv.Set(ctx, record, raw, CodeTTL); err != nil {
		return fmt.Errorf("iam: keep a code: %w", err)
	}
	lang := catalog.Match(locale, b.DefaultLocale)
	err = s.sms.SendCode(ctx, notify.Code{Phone: phone, Code: code, TTL: CodeTTL, Locale: locale,
		Text: catalog.Text(lang, "sms.sign_in_code", code, int(CodeTTL.Minutes()))})
	if err != nil {
		// A provider's error may quote the message.
		s.log.Error("cannot send a verification code", "error", strings.ReplaceAll(err.Error(), code, "[code]"))
		if derr := s.kv.Delete(ctx, record, cooldown); derr != nil {
			s.log.Warn("cannot discard an unsent code", "error", derr)
		}
		return ErrSendFailed
	}
	return nil
}

// useCode consumes the code of a number. A code works once, and after five
// wrong attempts not at all.
func (s *Service) useCode(ctx context.Context, phone, code string) error {
	record, _, subject, err := codeKeys(ctx, phone)
	if err != nil {
		return err
	}
	raw, err := s.kv.Get(ctx, record)
	if errors.Is(err, kv.ErrNotFound) {
		return ErrCodeExpired
	}
	if err != nil {
		return fmt.Errorf("iam: %w", err)
	}
	var r codeRecord
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("iam: read a code: %w", err)
	}
	// Count before comparing, so that parallel guesses cannot exceed the limit.
	n, err := s.kv.Incr(ctx, "iam:sms:attempts:"+r.ID.String(), 1, CodeTTL)
	if err != nil {
		return fmt.Errorf("iam: %w", err)
	}
	if n > codeAttempts {
		return &TooMany{ResendAfter}
	}
	if !hmac.Equal(r.Hash, mac(s.codeKey, subject, code)) {
		return ErrInvalidCode
	}
	used, err := s.kv.CompareAndDelete(ctx, record, raw)
	if err != nil {
		return fmt.Errorf("iam: %w", err)
	}
	if !used {
		return ErrCodeExpired
	}
	return nil
}
