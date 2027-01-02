package auth

import (
	"context"
	"errors"
	"time"

	"zeke/backend/internal/database/sqlc"
)

const cleanupInterval = time.Hour

// Cleanup deletes expired sessions, links and rate-limit counters.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.now()
	return errors.Join(
		s.q.DeleteExpiredSessions(ctx, sqlc.DeleteExpiredSessionsParams{Now: now, IdleCutoff: now.Add(-sessionIdleTimeout)}),
		s.q.DeleteExpiredPasswordTokens(ctx, now),
		s.q.DeleteExpiredRateLimits(ctx, now),
	)
}

// RunCleanup calls Cleanup periodically until ctx is cancelled.
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := s.Cleanup(ctx); err != nil {
			s.logger.ErrorContext(ctx, "cleanup failed", "error", err)
		}
	}
}
