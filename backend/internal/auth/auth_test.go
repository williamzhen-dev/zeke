package auth_test

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/auth"
	"zeke/backend/internal/database"
	"zeke/backend/internal/database/dbtest"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/email"
)

var requestID = regexp.MustCompile(`"request_id":"[^"]*"`)

func TestAuth(t *testing.T) {
	url := dbtest.Start(t)
	dbtest.Migrate(t, url)
	pool, err := database.NewPool(t.Context(), url, 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	tests := map[string]func(*testing.T, *pgxpool.Pool){
		"invite to logout":                testFullFlow,
		"unknown accounts look the same":  testNoAccountDisclosure,
		"links expire and work once":      testLinks,
		"password change ends sessions":   testPasswordChangeEndsSessions,
		"sessions expire":                 testSessionExpiry,
		"password rule":                   testPasswordRule,
		"login limits":                    testLoginLimits,
		"reset limits":                    testResetLimits,
		"forwarded address is not forged": testForwardedAddress,
		"cross-origin requests":           testCrossOrigin,
		"production cookie":               testProductionCookie,
		"email retries then gives up":     testEmailRetries,
		"workers share the queue":         testConcurrentWorkers,
		"logs hold no secrets":            testLogsHoldNoSecrets,
		"invalid artists":                 testCreateArtist,
		"cleanup":                         testCleanup,
	}
	// Subtests share one database, so they run one at a time.
	for name, test := range tests {
		t.Run(name, func(t *testing.T) { test(t, pool) })
	}
}

func testFullFlow(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	artist := h.createArtist("  Ann@Example.com ")
	h.expect(h.setPassword(h.deliveredToken(), passphrase), http.StatusNoContent)
	if sent := h.deliver(); len(sent) != 1 || !strings.Contains(sent[0].Subject, "changed") || sent[0].To != address {
		t.Fatalf("confirmation = %+v", sent)
	}

	rec := h.login("ANN@example.com", passphrase, "")
	h.expect(rec, http.StatusOK)
	cookie := rec.Result().Cookies()[0]
	if cookie.Name != "session" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie = %v", cookie)
	}
	me := h.do(request{method: http.MethodGet, path: "me", cookie: cookie})
	h.expect(me, http.StatusOK)
	if want := fmt.Sprintf(`{"id":%q,"name":"Ann","email":%q}`, artist.ID, address); me.Body.String() != want {
		t.Errorf("me = %s, want %s", me.Body, want)
	}

	out := h.do(request{path: "logout", cookie: cookie})
	h.expect(out, http.StatusNoContent)
	if cleared := out.Result().Cookies()[0]; cleared.MaxAge >= 0 {
		t.Errorf("logout kept the cookie: %v", cleared)
	}
	if got := h.me(cookie); got != http.StatusUnauthorized {
		t.Errorf("me after logout = %d", got)
	}
}

func testNoAccountDisclosure(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.activeArtist()
	h.createArtist("pending@example.com")
	h.deliver()

	var loginBodies, resetBodies []string
	durations := map[string]time.Duration{}
	for _, email := range []string{address, "pending@example.com", "nobody@example.com"} {
		start := time.Now()
		rec := h.login(email, "wrong wrong wrong", "")
		durations[email] = time.Since(start)
		h.expect(rec, http.StatusUnauthorized)
		loginBodies = append(loginBodies, requestID.ReplaceAllString(rec.Body.String(), ""))

		reset := h.reset(email, "")
		h.expect(reset, http.StatusAccepted)
		resetBodies = append(resetBodies, reset.Body.String())
	}
	if len(slices.Compact(loginBodies)) != 1 || len(slices.Compact(resetBodies)) != 1 {
		t.Errorf("responses differ: %q %q", loginBodies, resetBodies)
	}
	// An unknown address must cost a password hash too.
	for email, took := range durations {
		if took < durations[address]/3 {
			t.Errorf("%s rejected in %v, against %v for a wrong password", email, took, durations[address])
		}
	}
	var to []string
	for _, m := range h.deliver() {
		to = append(to, m.To)
	}
	slices.Sort(to)
	if want := []string{address, "pending@example.com"}; !slices.Equal(to, want) {
		t.Errorf("reset emails went to %q, want %q", to, want)
	}
}

func testLinks(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.createArtist(address)
	setup := h.deliveredToken()
	h.advance(7*24*time.Hour + time.Minute)
	h.expect(h.setPassword(setup, passphrase), http.StatusBadRequest)

	h.expect(h.reset(address, ""), http.StatusAccepted)
	expired := h.deliveredToken()
	h.advance(time.Hour + time.Minute)
	h.expect(h.setPassword(expired, passphrase), http.StatusBadRequest)
	h.expect(h.setPassword("made-up", passphrase), http.StatusBadRequest)

	h.expect(h.reset(address, ""), http.StatusAccepted)
	other := h.deliveredToken()
	h.expect(h.reset(address, ""), http.StatusAccepted)
	token := h.deliveredToken()

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = h.setPassword(token, passphrase).Code })
	}
	wg.Wait()
	slices.Sort(codes)
	if want := []int{http.StatusNoContent, http.StatusBadRequest}; !slices.Equal(codes, want) {
		t.Errorf("simultaneous uses = %v, want %v", codes, want)
	}
	// Using one link retires the others.
	h.expect(h.setPassword(other, passphrase), http.StatusBadRequest)
}

func testPasswordChangeEndsSessions(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.activeArtist()
	first, second := h.session(), h.session()

	h.expect(h.reset(address, ""), http.StatusAccepted)
	h.expect(h.setPassword(h.deliveredToken(), "a different long passphrase"), http.StatusNoContent)

	if h.me(first) != http.StatusUnauthorized || h.me(second) != http.StatusUnauthorized {
		t.Error("sessions survived a password change")
	}
	h.expect(h.login(address, passphrase, ""), http.StatusUnauthorized)
	h.expect(h.login(address, "a different long passphrase", ""), http.StatusOK)
}

func testSessionExpiry(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.activeArtist()

	idle := h.session()
	h.advance(7*24*time.Hour + time.Minute)
	if got := h.me(idle); got != http.StatusUnauthorized {
		t.Errorf("after a week idle: %d", got)
	}

	active := h.session()
	for day := 6; day < 30; day += 6 {
		h.advance(6 * 24 * time.Hour)
		if got := h.me(active); got != http.StatusOK {
			t.Fatalf("day %d of use: %d", day, got)
		}
	}
	h.advance(6*24*time.Hour + time.Minute)
	if got := h.me(active); got != http.StatusUnauthorized {
		t.Errorf("past 30 days: %d", got)
	}
}

func testPasswordRule(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.createArtist(address)
	token := h.deliveredToken()

	for name, password := range map[string]string{
		"14 characters":  strings.Repeat("é", 14),
		"129 characters": strings.Repeat("a", 129),
		"leaked":         leaked,
	} {
		rec := h.setPassword(token, password)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	// An outage of the leak check must not block anyone.
	h.leakCheck.Store(false)
	h.expect(h.setPassword(token, leaked), http.StatusNoContent)
}

func testLoginLimits(t *testing.T, pool *pgxpool.Pool) {
	const wrong = "wrong wrong wrong"
	h := newHarness(t, pool, false)
	h.activeArtist()

	// Success clears the count for that address.
	for range 2 {
		for range 4 {
			h.expect(h.login(address, wrong, "192.0.2.1"), http.StatusUnauthorized)
		}
		h.expect(h.login(address, passphrase, "192.0.2.1"), http.StatusOK)
	}
	for range 5 {
		h.expect(h.login(address, wrong, "192.0.2.1"), http.StatusUnauthorized)
	}
	blocked := h.login(address, passphrase, "192.0.2.1")
	h.expect(blocked, http.StatusTooManyRequests)
	if blocked.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	h.expect(h.login(address, passphrase, "192.0.2.2"), http.StatusOK)
	h.advance(16 * time.Minute)
	h.expect(h.login(address, passphrase, "192.0.2.1"), http.StatusOK)

	for i := range 30 {
		h.expect(h.login(fmt.Sprintf("n%d@example.com", i), wrong, "198.51.100.1"), http.StatusUnauthorized)
	}
	h.expect(h.login("one-more@example.com", wrong, "198.51.100.1"), http.StatusTooManyRequests)

	// One IPv6 subscriber can't get a fresh allowance per address.
	for i := range 5 {
		h.expect(h.login("v6@example.com", wrong, fmt.Sprintf("2001:db8::%d", i+1)), http.StatusUnauthorized)
	}
	h.expect(h.login("v6@example.com", wrong, "2001:db8::99"), http.StatusTooManyRequests)

	for i := range 50 {
		h.expect(h.login("target@example.com", wrong, fmt.Sprintf("203.0.113.%d", i+1)), http.StatusUnauthorized)
	}
	h.expect(h.login("target@example.com", wrong, "203.0.113.200"), http.StatusTooManyRequests)
}

func testResetLimits(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.activeArtist()

	for _, email := range []string{address, "nobody@example.com"} {
		for range 3 {
			h.expect(h.reset(email, "192.0.2.1"), http.StatusAccepted)
		}
		h.expect(h.reset(email, "192.0.2.2"), http.StatusTooManyRequests)
	}
	for i := range 10 {
		h.expect(h.reset(fmt.Sprintf("n%d@example.com", i), "198.51.100.1"), http.StatusAccepted)
	}
	h.expect(h.reset("one-more@example.com", "198.51.100.1"), http.StatusTooManyRequests)
	h.advance(time.Hour + time.Minute)
	h.expect(h.reset("one-more@example.com", "198.51.100.1"), http.StatusAccepted)

	for range 10 {
		h.expect(h.setPassword("guess", passphrase), http.StatusBadRequest)
	}
	h.expect(h.setPassword("guess", passphrase), http.StatusTooManyRequests)
}

func testForwardedAddress(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	attempt := func(peer, forwarded string) int {
		return h.do(request{
			path: "login", peer: peer, ip: forwarded,
			body: `{"email":"a@example.com","password":"wrong"}`,
		}).Code
	}
	// A direct caller's header is ignored.
	for i := range 5 {
		attempt("203.0.113.9:1000", fmt.Sprintf("192.0.2.%d", i))
	}
	if got := attempt("203.0.113.9:1000", "192.0.2.50"); got != http.StatusTooManyRequests {
		t.Errorf("forged header from a direct caller: %d", got)
	}
	// Behind the proxy, only the entry the proxy appended counts.
	for i := range 5 {
		attempt(proxyAddr, fmt.Sprintf("192.0.2.%d, 198.51.100.7", i))
	}
	if got := attempt(proxyAddr, "192.0.2.50, 198.51.100.7"); got != http.StatusTooManyRequests {
		t.Errorf("forged entry before the proxy's: %d", got)
	}
}

func testCrossOrigin(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	tests := map[string]struct {
		headers map[string]string
		want    int
	}{
		"other site":   {map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusForbidden},
		"other origin": {map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		"web app":      {map[string]string{"Origin": webURL}, http.StatusNoContent},
		"same origin":  {map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusNoContent},
	}
	for name, tt := range tests {
		if rec := h.do(request{path: "logout", headers: tt.headers}); rec.Code != tt.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, tt.want)
		}
	}
}

func testProductionCookie(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, true)
	h.activeArtist()

	cookie := h.session()

	if cookie.Name != "__Host-session" || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" {
		t.Errorf("cookie = %v", cookie)
	}
	if got := h.me(cookie); got != http.StatusOK {
		t.Errorf("me = %d", got)
	}
}

func testEmailRetries(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.createArtist(address)
	h.mail.fail = true
	h.deliver()
	if sent := h.deliver(); len(sent) != 0 {
		t.Fatalf("retried at once: %v", sent)
	}
	h.mail.fail = false
	h.advance(2 * time.Minute)
	if sent := h.deliver(); len(sent) != 1 {
		t.Fatalf("sent %d after retry delay, want 1", len(sent))
	}

	h.expect(h.reset(address, ""), http.StatusAccepted)
	h.mail.fail = true
	for range 8 {
		h.deliver()
		h.advance(2 * time.Hour)
	}
	h.mail.fail = false
	if sent := h.deliver(); len(sent) != 0 {
		t.Errorf("abandoned email was sent: %v", sent)
	}
	if !strings.Contains(h.logs.String(), "email abandoned") {
		t.Error("giving up was not logged")
	}
}

func testConcurrentWorkers(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	var want []string
	for i := range 10 {
		want = append(want, fmt.Sprintf("n%d@example.com", i))
		h.createArtist(want[i])
	}

	var wg sync.WaitGroup
	for range 4 {
		worker := &email.Worker{
			Outbox: sqlc.New(pool), Compose: h.service.ComposeEmail, Sender: h.mail, Logger: h.worker.Logger, Now: h.now,
		}
		wg.Go(func() {
			for {
				found, err := worker.ProcessNext(t.Context())
				if err != nil {
					t.Error(err)
				}
				if !found || err != nil {
					return
				}
			}
		})
	}
	wg.Wait()

	var got []string
	for _, m := range h.mail.sent {
		got = append(got, m.To)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("sent to %q, want each once", got)
	}
}

func testLogsHoldNoSecrets(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.createArtist(address)
	h.mail.fail = true
	h.deliver()
	h.mail.fail = false
	h.advance(2 * time.Minute)
	token := h.deliveredToken()
	h.leakCheck.Store(false)
	h.expect(h.setPassword(token, passphrase), http.StatusNoContent)
	cookie := h.session()
	h.expect(h.login(address, "wrong wrong wrong", ""), http.StatusUnauthorized)

	logs := h.logs.String()
	if !strings.Contains(logs, "email failed") || !strings.Contains(logs, "leak check skipped") {
		t.Fatalf("expected events are missing: %s", logs)
	}
	for _, secret := range []string{address, passphrase, token, cookie.Value} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
}

func testCreateArtist(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.createArtist(address)
	tests := map[string]struct{ name, email string }{
		"duplicate":    {"Ann", "ANN@example.com"},
		"no name":      {"  ", "b@example.com"},
		"long name":    {strings.Repeat("a", 101), "b@example.com"},
		"not an email": {"Bo", "bo"},
		"display name": {"Bo", "Bo <b@example.com>"},
	}
	for name, tt := range tests {
		if _, err := auth.CreateArtist(t.Context(), pool, tt.name, tt.email, h.now()); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if sent := h.deliver(); len(sent) != 1 {
		t.Errorf("rejected artists queued email: %d sent", len(sent))
	}
}

func testCleanup(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool, false)
	h.activeArtist()
	h.session()
	h.expect(h.reset(address, ""), http.StatusAccepted)
	h.deliver()
	rows := func() (n int) {
		err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM sessions) +
			(SELECT count(*) FROM password_tokens) + (SELECT count(*) FROM rate_limits)`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := h.service.Cleanup(t.Context()); err != nil {
		t.Fatal(err)
	}
	if rows() == 0 {
		t.Fatal("cleanup removed live rows")
	}

	h.advance(31 * 24 * time.Hour)
	if err := h.service.Cleanup(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := rows(); n != 0 {
		t.Errorf("%d expired rows remain", n)
	}
}
