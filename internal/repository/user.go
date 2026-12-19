package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"

	"auth-go/internal/model"
)

func generateUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" + hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) DB() *sql.DB {
	return r.db
}

func (r *UserRepository) CreateUser(ctx context.Context, fullName, email, passwordHash string) (*model.User, error) {
	id := generateUUID()
	query := `INSERT INTO users (id, full_name, email, password_hash, email_verified_at) VALUES (?, ?, ?, ?, NULL)`
	if _, err := r.db.ExecContext(ctx, query, id, fullName, email, passwordHash); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return r.GetUserByID(ctx, id)
}

func (r *UserRepository) CreateUserInTx(ctx context.Context, tx *sql.Tx, fullName, email, passwordHash string) (*model.User, error) {
	id := generateUUID()
	query := `INSERT INTO users (id, full_name, email, password_hash, is_active, email_verified_at) VALUES (?, ?, ?, ?, TRUE, NOW())`
	if _, err := tx.ExecContext(ctx, query, id, fullName, email, passwordHash); err != nil {
		return nil, fmt.Errorf("create user in tx: %w", err)
	}
	return r.GetUserByID(ctx, id)
}

func (r *UserRepository) InsertAuthLogInTx(ctx context.Context, tx *sql.Tx, log AuthLog) error {
	query := `INSERT INTO auth_logs (user_id, action, ip_address, user_agent, status) VALUES (?, ?, ?, ?, ?)`
	var userID interface{} = nil
	if log.UserID != nil {
		userID = *log.UserID
	}
	_, err := tx.ExecContext(ctx, query, userID, log.Action, log.IPAddress, log.UserAgent, log.Status)
	return err
}

func (r *UserRepository) GetUserByID(ctx context.Context, id string) (*model.User, error) {
	var u model.User
	query := `SELECT id, full_name, email, password_hash, is_active, created_at, updated_at FROM users WHERE id = ?`
	if err := r.db.QueryRowContext(ctx, query, id).Scan(
		&u.ID, &u.FullName, &u.Email, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	query := `SELECT id, full_name, email, password_hash, is_active, created_at, updated_at FROM users WHERE email = ?`
	if err := r.db.QueryRowContext(ctx, query, email).Scan(
		&u.ID, &u.FullName, &u.Email, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	query := `UPDATE users SET password_hash = ? WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, passwordHash, id)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

type AuthLog struct {
	UserID    *string
	Action    string
	IPAddress string
	UserAgent string
	Status    string
}

func (r *UserRepository) InsertAuthLog(ctx context.Context, log AuthLog) error {
	query := `INSERT INTO auth_logs (user_id, action, ip_address, user_agent, status) VALUES (?, ?, ?, ?, ?)`
	var userID interface{} = nil
	if log.UserID != nil {
		userID = *log.UserID
	}
	_, err := r.db.ExecContext(ctx, query, userID, log.Action, log.IPAddress, log.UserAgent, log.Status)
	return err
}
