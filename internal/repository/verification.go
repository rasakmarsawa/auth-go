package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	verifyEmailKeyPrefix   = "auth:verify:email"
	verifyCooldownKeyPrefix = "auth:verify:cooldown"
	verifyRequestsKeyPrefix = "auth:verify:requests"
	verifyAttemptsKeyPrefix = "auth:verify:attempts"
	verifyIPRateKeyPrefix   = "ratelimit:verify:ip"

	verifyEmailTTL      = 900 * time.Second
	verifyCoolDownTTL   = 60 * time.Second
	verifyRequestsTTL   = 900 * time.Second
	verifyAttemptsTTL   = 900 * time.Second
	verifyIPRateTTL     = 900 * time.Second
)

// verifyConsumeScript performs atomic verify-and-consume of a single verification credential.
//
// Returns:
//   "OK"       — credential matched; record deleted (single-use).
//   "INVALID"  — credential did not match; attempt counters incremented.
//   "EXPIRED"  — no record found for the email.
//   "EXHAUSTED" — per-record or global attempt budget reached; record deleted.
const verifyConsumeScript = `
local record_key = KEYS[1]
local global_key = KEYS[2]

local token_hash = ARGV[1]
local otp_hash = ARGV[2]
local max_record = tonumber(ARGV[3])
local max_global = tonumber(ARGV[4])

local exists = redis.call('EXISTS', record_key)
if exists == 0 then
    return "EXPIRED"
end

local record = redis.call('HMGET', record_key, 'token_hash', 'otp_hash', 'attempts')
local stored_token_hash = record[1]
local stored_otp_hash = record[2]
local attempts = tonumber(record[3])
if attempts == nil then
    attempts = 0
end

if attempts >= max_record then
    redis.call('DEL', record_key)
    return "EXHAUSTED"
end

local match = false
if stored_token_hash == token_hash then
    match = true
end
if stored_otp_hash == otp_hash then
    match = true
end

if match then
    redis.call('DEL', record_key)
    return "OK"
end

local global = redis.call('INCR', global_key)
if global >= max_global then
    redis.call('DEL', record_key)
    redis.call('EXPIRE', global_key, 900)
    return "EXHAUSTED"
end

local new_attempts = redis.call('HINCRBY', record_key, 'attempts', 1)
if new_attempts >= max_record then
    redis.call('DEL', record_key)
    return "EXHAUSTED"
end

return "INVALID"
`

var verifyConsume = redis.NewScript(verifyConsumeScript)

type VerificationRepository struct {
	rdb *redis.Client
}

func NewVerificationRepository(rdb *redis.Client) *VerificationRepository {
	return &VerificationRepository{rdb: rdb}
}

func (r *VerificationRepository) emailKey(email string) string {
	return fmt.Sprintf("%s:%s", verifyEmailKeyPrefix, email)
}

func (r *VerificationRepository) cooldownKey(email string) string {
	return fmt.Sprintf("%s:%s", verifyCooldownKeyPrefix, email)
}

func (r *VerificationRepository) requestsKey(email string) string {
	return fmt.Sprintf("%s:%s", verifyRequestsKeyPrefix, email)
}

func (r *VerificationRepository) attemptsKey(email string) string {
	return fmt.Sprintf("%s:%s", verifyAttemptsKeyPrefix, email)
}

func (r *VerificationRepository) ipKey(ip string) string {
	return fmt.Sprintf("%s:%s", verifyIPRateKeyPrefix, ip)
}

// StoreVerificationRecord creates/overwrites a verification record with TTL and attempts=0.
func (r *VerificationRepository) StoreVerificationRecord(ctx context.Context, email, tokenHash, otpHash string) error {
	key := r.emailKey(email)
	pipe := r.rdb.Pipeline()
	pipe.HSet(ctx, key, "token_hash", tokenHash, "otp_hash", otpHash, "attempts", "0", "created_at", time.Now().Unix())
	pipe.Expire(ctx, key, verifyEmailTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("store verification record: %w", err)
	}
	return nil
}

// HasCooldown returns true if a resend cooldown is active for the email.
func (r *VerificationRepository) HasCooldown(ctx context.Context, email string) (bool, error) {
	n, err := r.rdb.Exists(ctx, r.cooldownKey(email)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// SetCooldown sets the resend cooldown for the email.
func (r *VerificationRepository) SetCooldown(ctx context.Context, email string) error {
	return r.rdb.Set(ctx, r.cooldownKey(email), "1", verifyCoolDownTTL).Err()
}

// CheckAndReserveRequestCounter increments the per-email send counter and returns the new count.
// TTL is set on first creation (fixed window) and not extended on subsequent increments.
func (r *VerificationRepository) CheckAndReserveRequestCounter(ctx context.Context, email string) (int64, error) {
	key := r.requestsKey(email)
	count, err := r.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if count == 1 {
		if err := r.rdb.Expire(ctx, key, verifyRequestsTTL).Err(); err != nil {
			return count, err
		}
	}
	return count, nil
}

// CancelRequestCounter decrements the per-email send counter (undoes a reservation on failed delivery).
func (r *VerificationRepository) CancelRequestCounter(ctx context.Context, email string) error {
	key := r.requestsKey(email)
	count, err := r.rdb.Decr(ctx, key).Result()
	if err != nil {
		return err
	}
	if count <= 0 {
		r.rdb.Del(ctx, key)
	}
	return nil
}

// CheckGlobalAttempts returns the current global failed-attempt count for the email.
func (r *VerificationRepository) CheckGlobalAttempts(ctx context.Context, email string) (int64, error) {
	return r.rdb.Get(ctx, r.attemptsKey(email)).Int64()
}

// CheckAndReserveIPCounter increments the per-IP request counter and returns the new count.
func (r *VerificationRepository) CheckAndReserveIPCounter(ctx context.Context, ip string) (int64, error) {
	key := r.ipKey(ip)
	count, err := r.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if count == 1 {
		if err := r.rdb.Expire(ctx, key, verifyIPRateTTL).Err(); err != nil {
			return count, err
		}
	}
	return count, nil
}

// ConsumeVerification atomically verifies and consumes a single credential via Lua script.
func (r *VerificationRepository) ConsumeVerification(ctx context.Context, email, tokenHash, otpHash string, maxRecordAttempts, maxGlobalAttempts int) (string, error) {
	res, err := verifyConsume.Run(ctx, r.rdb, []string{r.emailKey(email), r.attemptsKey(email)}, tokenHash, otpHash, maxRecordAttempts, maxGlobalAttempts).Result()
	if err != nil {
		return "", err
	}
	switch v := res.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return "", fmt.Errorf("unexpected verify consume result type: %T", res)
	}
}

// DeleteVerificationRecord removes the verification record for the email.
func (r *VerificationRepository) DeleteVerificationRecord(ctx context.Context, email string) error {
	return r.rdb.Del(ctx, r.emailKey(email)).Err()
}

// DeleteCooldown removes the resend cooldown for the email.
func (r *VerificationRepository) DeleteCooldown(ctx context.Context, email string) error {
	return r.rdb.Del(ctx, r.cooldownKey(email)).Err()
}
