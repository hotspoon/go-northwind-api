package repositories

import (
	"context"
	"database/sql"
	"time"
)

type UserRepository struct {
	DB *sql.DB
}

type LoginUser struct {
	ID           int64
	PasswordHash string
	Active       bool
}

type UserProfile struct {
	ID       int64  `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Active   bool   `json:"is_active"`
}

type SessionRefreshUser struct {
	SessionID string
	UserID    int64
	Username  string
	Role      string
	Active    bool
}

func (r *UserRepository) FindForLogin(ctx context.Context, username string) (LoginUser, error) {
	var user LoginUser

	err := r.DB.QueryRowContext(ctx, `
		SELECT UserID, PasswordHash,
		       (IsActive = 1 AND DisabledAt IS NULL)
		FROM Users
		WHERE lower(Username COLLATE "C") = lower($1 COLLATE "C")
	`, username).Scan(&user.ID, &user.PasswordHash, &user.Active)

	return user, err
}

func (r *UserRepository) FindProfileByID(ctx context.Context, userID int64) (UserProfile, error) {
	var user UserProfile

	err := r.DB.QueryRowContext(ctx, `
		SELECT UserID, Username, Role,
		       (IsActive = 1 AND DisabledAt IS NULL)
		FROM Users
		WHERE UserID = $1
	`, userID).Scan(&user.ID, &user.Username, &user.Role, &user.Active)

	return user, err
}

func (r *UserRepository) CreateSession(
	ctx context.Context,
	sessionID string,
	userID int64,
	refreshTokenHash string,
	expiresAt time.Time,
	userAgent string,
	ipAddress string,
) error {
	result, err := r.DB.ExecContext(ctx, `
		INSERT INTO UserSessions (
			SessionID, UserID, RefreshTokenHash, ExpiresAt, UserAgent, IPAddress
		) SELECT $1, $2, $3, $4, $5, $6
		WHERE EXISTS (SELECT 1 FROM Users WHERE UserID = $7 AND IsActive = 1 AND DisabledAt IS NULL)
	`, sessionID, userID, refreshTokenHash, expiresAt.UTC().Format(time.RFC3339Nano), userAgent, ipAddress, userID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *UserRepository) FindSessionForRefresh(
	ctx context.Context,
	refreshTokenHash string,
	now time.Time,
) (SessionRefreshUser, error) {
	var session SessionRefreshUser

	err := r.DB.QueryRowContext(ctx, `
		SELECT s.SessionID, s.UserID, u.Username, u.Role,
		       (u.IsActive = 1 AND u.DisabledAt IS NULL)
		FROM UserSessions s
		JOIN Users u ON u.UserID = s.UserID
		WHERE s.RefreshTokenHash = $1
		  AND s.RevokedAt IS NULL
		  AND s.ExpiresAt::timestamptz > $2::timestamptz
	`, refreshTokenHash, now.UTC().Format(time.RFC3339Nano)).
		Scan(&session.SessionID, &session.UserID, &session.Username, &session.Role, &session.Active)

	return session, err
}

func (r *UserRepository) RotateSessionRefreshToken(
	ctx context.Context,
	sessionID string,
	oldRefreshTokenHash string,
	newRefreshTokenHash string,
	expiresAt time.Time,
	userAgent string,
	ipAddress string,
) error {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE UserSessions
		SET RefreshTokenHash = $1,
		    ExpiresAt = $2,
		    UserAgent = $3,
		    IPAddress = $4
		WHERE SessionID = $5
		  AND RefreshTokenHash = $6
		  AND RevokedAt IS NULL
		  AND ExpiresAt::timestamptz > clock_timestamp()
		  AND EXISTS (SELECT 1 FROM Users u WHERE u.UserID = UserSessions.UserID AND u.IsActive = 1 AND u.DisabledAt IS NULL)
	`, newRefreshTokenHash, expiresAt.UTC().Format(time.RFC3339Nano), userAgent, ipAddress, sessionID, oldRefreshTokenHash)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

func (r *UserRepository) RevokeSessionByRefreshTokenHash(
	ctx context.Context,
	refreshTokenHash string,
	reason string,
) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE UserSessions
		SET RevokedAt = $1,
		    RevokedReason = $2
		WHERE RefreshTokenHash = $3
		  AND RevokedAt IS NULL
	`, time.Now().UTC().Format(time.RFC3339Nano), reason, refreshTokenHash)
	return err
}
