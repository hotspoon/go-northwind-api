ALTER TABLE Users
ADD COLUMN DisabledAt TEXT;

CREATE INDEX idx_users_role_active
ON Users(Role, IsActive);

CREATE TABLE UserSessions (
    SessionID TEXT PRIMARY KEY,
    UserID INTEGER NOT NULL,
    RefreshTokenHash TEXT NOT NULL UNIQUE
        CHECK (length(RefreshTokenHash) = 64),
    IssuedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),
    ExpiresAt TEXT NOT NULL,
    RevokedAt TEXT,
    RevokedReason TEXT,
    UserAgent TEXT,
    IPAddress TEXT,

    FOREIGN KEY (UserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT,

    CHECK (RevokedAt IS NULL OR RevokedAt >= IssuedAt)
);

CREATE INDEX idx_usersessions_user_expires
ON UserSessions(UserID, ExpiresAt);
