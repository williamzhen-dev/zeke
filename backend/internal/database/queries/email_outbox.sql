-- name: EnqueueEmail :exec
INSERT INTO email_outbox (kind, artist_id, next_attempt_at)
VALUES (@kind, @artist_id, @now);

-- name: EnqueueEmailByAddress :exec
-- One statement whether or not the address has an account.
INSERT INTO email_outbox (kind, artist_id, next_attempt_at)
SELECT @kind, id, @now FROM artists WHERE email = @email;

-- name: ClaimEmail :one
-- Pushing next_attempt_at out leases the row while it is sent.
UPDATE email_outbox
SET attempts = attempts + 1, next_attempt_at = @lease_until
WHERE id = (
    SELECT e.id FROM email_outbox e
    WHERE e.sent_at IS NULL AND e.failed_at IS NULL AND e.next_attempt_at <= @now
    ORDER BY e.next_attempt_at
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING id, kind, artist_id, attempts;

-- name: MarkEmailSent :exec
UPDATE email_outbox SET sent_at = @now::timestamptz WHERE id = @id;

-- name: MarkEmailFailed :exec
UPDATE email_outbox SET failed_at = @now::timestamptz WHERE id = @id;

-- name: RetryEmail :exec
UPDATE email_outbox SET next_attempt_at = @next_attempt_at WHERE id = @id;
