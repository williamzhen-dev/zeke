package auth

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/httpx"
)

// limit allows max attempts per window.
type limit struct {
	action string
	max    int32
	window time.Duration
}

var (
	loginPerIP      = limit{"login-ip", 30, 15 * time.Minute}
	loginPerEmailIP = limit{"login-email-ip", 5, 15 * time.Minute}
	// Loose, because a tight limit would let anyone lock an artist out.
	loginPerEmail = limit{"login-email", 50, time.Hour}
	resetPerIP    = limit{"reset-ip", 10, time.Hour}
	resetPerEmail = limit{"reset-email", 3, time.Hour}
	passwordPerIP = limit{"password-ip", 10, 15 * time.Minute}
)

// rateKey identifies a counter. It is hashed so the table holds no addresses.
func rateKey(l limit, subject []string) []byte {
	sum := sha256.Sum256([]byte(l.action + "\x00" + strings.Join(subject, "\x00")))
	return sum[:]
}

// allow counts an attempt and fails with 429 once the limit is passed.
func (s *Service) allow(ctx context.Context, w http.ResponseWriter, l limit, subject ...string) error {
	now := s.now()
	row, err := s.q.HitRateLimit(ctx, sqlc.HitRateLimitParams{
		Key: rateKey(l, subject), Now: now, WindowEnd: now.Add(l.window),
	})
	if err != nil {
		return fmt.Errorf("count attempt: %w", err)
	}
	if row.Hits <= l.max {
		return nil
	}
	wait := max(int(row.ExpiresAt.Sub(now).Seconds()), 1)
	w.Header().Set("Retry-After", strconv.Itoa(wait))
	return httpx.NewError(http.StatusTooManyRequests, "too many attempts; try again later")
}

// clientNetwork returns the caller's address for rate limiting. IPv6 is cut to
// /64, since one subscriber holds that whole range.
func clientNetwork(ctx context.Context) string {
	addr := middleware.GetClientIPAddr(ctx)
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}
