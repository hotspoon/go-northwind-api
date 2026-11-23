package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

var (
	ErrUserConflict = errors.New("account conflict")
	ErrForbidden    = errors.New("forbidden")
)

type UserChange struct {
	Username     *string
	Role         *string
	Active       *bool
	PasswordHash *string
}

func (r *UserRepository) ListUsers(ctx context.Context, limit, offset int) ([]UserProfile, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT UserID,Username,Role,(IsActive=1 AND DisabledAt IS NULL) FROM Users ORDER BY UserID LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]UserProfile, 0)
	for rows.Next() {
		var u UserProfile
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.Active); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// SaveUser menyimpan akun, pencabutan sesi, dan audit dalam satu transaksi tulis.
func (r *UserRepository) SaveUser(ctx context.Context, actorID, id int64, change UserChange) (UserProfile, error) {
	var result UserProfile
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return result, err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return result, err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	var allowed bool
	err = conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM Users WHERE UserID=? AND Role='admin' AND IsActive=1 AND DisabledAt IS NULL)`, actorID).Scan(&allowed)
	if err != nil {
		return result, err
	}
	if !allowed {
		return result, ErrForbidden
	}
	var before *UserProfile
	if id != 0 {
		err = conn.QueryRowContext(ctx, `SELECT UserID,Username,Role,(IsActive=1 AND DisabledAt IS NULL) FROM Users WHERE UserID=?`, id).Scan(&result.ID, &result.Username, &result.Role, &result.Active)
		if err != nil {
			return result, err
		}
		old := result
		before = &old
	} else {
		result.Active = true
	}
	if change.Username != nil {
		result.Username = *change.Username
	}
	if change.Role != nil {
		result.Role = *change.Role
	}
	if change.Active != nil {
		result.Active = *change.Active
	}
	var duplicate bool
	err = conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM Users WHERE Username=? AND UserID<>?)`, result.Username, id).Scan(&duplicate)
	if err != nil {
		return result, err
	}
	if duplicate {
		return result, ErrUserConflict
	}
	if before != nil && before.Role == "admin" && before.Active && (result.Role != "admin" || !result.Active) {
		var others int
		if err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM Users WHERE UserID<>? AND Role='admin' AND IsActive=1 AND DisabledAt IS NULL`, id).Scan(&others); err != nil {
			return result, err
		}
		if others == 0 {
			return result, ErrUserConflict
		}
	}
	action := "user.updated"
	if id == 0 {
		action = "user.created"
		res, e := conn.ExecContext(ctx, `INSERT INTO Users(Username,PasswordHash,Role,IsActive,DisabledAt) VALUES(?,?,?,?,CASE WHEN ? THEN NULL ELSE strftime('%Y-%m-%dT%H:%M:%fZ','now') END)`, result.Username, *change.PasswordHash, result.Role, result.Active, result.Active)
		if e != nil {
			return result, e
		}
		result.ID, err = res.LastInsertId()
		if err != nil {
			return result, err
		}
	} else {
		_, err = conn.ExecContext(ctx, `UPDATE Users SET Username=?,Role=?,IsActive=?,DisabledAt=CASE WHEN ? THEN NULL ELSE COALESCE(DisabledAt,strftime('%Y-%m-%dT%H:%M:%fZ','now')) END,PasswordHash=COALESCE(?,PasswordHash),UpdatedAt=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE UserID=?`, result.Username, result.Role, result.Active, result.Active, change.PasswordHash, id)
		if err != nil {
			return result, err
		}
	}
	if !result.Active || change.PasswordHash != nil && id != 0 {
		_, err = conn.ExecContext(ctx, `UPDATE UserSessions SET RevokedAt=strftime('%Y-%m-%dT%H:%M:%fZ','now'),RevokedReason='account_changed' WHERE UserID=? AND RevokedAt IS NULL`, result.ID)
		if err != nil {
			return result, err
		}
	}
	metadata, err := json.Marshal(struct {
		Before          *UserProfile `json:"before"`
		After           UserProfile  `json:"after"`
		PasswordChanged bool         `json:"password_changed"`
	}{before, result, change.PasswordHash != nil})
	if err != nil {
		return result, err
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO AuditLogs(ActorUserID,Action,ObjectType,ObjectID,MetadataJSON) VALUES(?,?,'user',?,?)`, actorID, action, strconv.FormatInt(result.ID, 10), string(metadata))
	if err != nil {
		return result, err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return result, err
}
