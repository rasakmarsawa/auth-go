package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	accessKeyPrefix   = "auth:access"
	refreshKeyPrefix  = "auth:refresh"
	resetKeyPrefix    = "auth:reset"
	loginRatePrefix   = "ratelimit:login"
	forgotRatePrefix  = "ratelimit:forgot"

	accessTTL   = 15 * time.Minute  // 900s
	refreshTTL  = time.Hour         // 3600s
	resetTTL    = 15 * time.Minute  // 900s
	loginRateTTL = 15 * time.Minute // 900s
	forgotRateTTL = time.Hour       // 3600s
)

type RedisTokenStore struct {
	rdb *redis.Client
}

func NewRedisTokenStore(rdb *redis.Client) *RedisTokenStore {
	return &RedisTokenStore{rdb: rdb}
}

func (s *RedisTokenStore) accessKey(userID, jti string) string {
	return fmt.Sprintf("%s:%s:%s", accessKeyPrefix, userID, jti)
}

func (s *RedisTokenStore) refreshKey(userID, jti string) string {
	return fmt.Sprintf("%s:%s:%s", refreshKeyPrefix, userID, jti)
}

func (s *RedisTokenStore) resetKey(resetToken string) string {
	return fmt.Sprintf("%s:%s", resetKeyPrefix, resetToken)
}

func (s *RedisTokenStore) loginRateKey(ip, email string) string {
	return fmt.Sprintf("%s:%s:%s", loginRatePrefix, ip, email)
}

func (s *RedisTokenStore) forgotRateKey(ip string) string {
	return fmt.Sprintf("%s:%s", forgotRatePrefix, ip)
}

// Access Token

func (s *RedisTokenStore) StoreAccessToken(ctx context.Context, userID, jti string) error {
	return s.rdb.Set(ctx, s.accessKey(userID, jti), "active", accessTTL).Err()
}

func (s *RedisTokenStore) HasAccessToken(ctx context.Context, userID, jti string) (bool, error) {
	n, err := s.rdb.Exists(ctx, s.accessKey(userID, jti)).Result()
	return n > 0, err
}

func (s *RedisTokenStore) DeleteAccessToken(ctx context.Context, userID, jti string) error {
	return s.rdb.Del(ctx, s.accessKey(userID, jti)).Err()
}

// Refresh Token

func (s *RedisTokenStore) StoreRefreshToken(ctx context.Context, userID, jti string) error {
	return s.rdb.Set(ctx, s.refreshKey(userID, jti), "active", refreshTTL).Err()
}

func (s *RedisTokenStore) HasRefreshToken(ctx context.Context, userID, jti string) (bool, error) {
	n, err := s.rdb.Exists(ctx, s.refreshKey(userID, jti)).Result()
	return n > 0, err
}

func (s *RedisTokenStore) DeleteRefreshToken(ctx context.Context, userID, jti string) error {
	return s.rdb.Del(ctx, s.refreshKey(userID, jti)).Err()
}

func (s *RedisTokenStore) RotateRefreshToken(ctx context.Context, userID, oldJTI, newJTI string) error {
	if err := s.rdb.Del(ctx, s.refreshKey(userID, oldJTI)).Err(); err != nil {
		return err
	}
	return s.rdb.Set(ctx, s.refreshKey(userID, newJTI), "active", refreshTTL).Err()
}

// Reset Password Token

func (s *RedisTokenStore) StoreResetToken(ctx context.Context, resetToken, userID string) error {
	return s.rdb.Set(ctx, s.resetKey(resetToken), userID, resetTTL).Err()
}

func (s *RedisTokenStore) GetResetTokenUserID(ctx context.Context, resetToken string) (string, error) {
	return s.rdb.Get(ctx, s.resetKey(resetToken)).Result()
}

func (s *RedisTokenStore) DeleteResetToken(ctx context.Context, resetToken string) error {
	return s.rdb.Del(ctx, s.resetKey(resetToken)).Err()
}

// Global logout: delete all access & refresh tokens for a user
func (s *RedisTokenStore) RevokeAllUserTokens(ctx context.Context, userID string) error {
	accessPattern := fmt.Sprintf("%s:%s:*", accessKeyPrefix, userID)
	refreshPattern := fmt.Sprintf("%s:%s:*", refreshKeyPrefix, userID)

	keys, err := s.rdb.Keys(ctx, accessPattern).Result()
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
			return err
		}
	}

	keys, err = s.rdb.Keys(ctx, refreshPattern).Result()
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
			return err
		}
	}
	return nil
}

// Rate Limiting

func (s *RedisTokenStore) IncrementLoginRate(ctx context.Context, ip, email string) (int64, error) {
	key := s.loginRateKey(ip, email)
	count, err := s.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if count == 1 {
		s.rdb.Expire(ctx, key, loginRateTTL)
	}
	return count, nil
}

func (s *RedisTokenStore) GetLoginRate(ctx context.Context, ip, email string) (int64, error) {
	return s.rdb.Get(ctx, s.loginRateKey(ip, email)).Int64()
}

func (s *RedisTokenStore) IncrementForgotRate(ctx context.Context, ip string) (int64, error) {
	key := s.forgotRateKey(ip)
	count, err := s.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if count == 1 {
		s.rdb.Expire(ctx, key, forgotRateTTL)
	}
	return count, nil
}
