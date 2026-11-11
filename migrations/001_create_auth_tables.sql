CREATE TABLE Users (
    UserID INTEGER PRIMARY KEY AUTOINCREMENT,
    Username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    PasswordHash TEXT NOT NULL,

    Role TEXT NOT NULL
        CHECK (Role IN ('admin', 'sales', 'owner')),

    EmployeeID INTEGER UNIQUE,
    IsActive INTEGER NOT NULL DEFAULT 1
        CHECK (IsActive IN (0, 1)),

    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),
    UpdatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (EmployeeID)
        REFERENCES Employees(EmployeeID)
        ON DELETE RESTRICT,

    CHECK (length(trim(Username)) BETWEEN 3 AND 100),
    CHECK (length(PasswordHash) > 0)
);

CREATE TABLE RefreshTokens (
    RefreshTokenID INTEGER PRIMARY KEY AUTOINCREMENT,
    UserID INTEGER NOT NULL,

    -- Simpan SHA-256 token, bukan token aslinya.
    TokenHash TEXT NOT NULL UNIQUE
        CHECK (length(TokenHash) = 64),

    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),
    ExpiresAt TEXT NOT NULL,
    RevokedAt TEXT,

    FOREIGN KEY (UserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT
);

CREATE INDEX idx_refresh_tokens_user_id
    ON RefreshTokens(UserID);
