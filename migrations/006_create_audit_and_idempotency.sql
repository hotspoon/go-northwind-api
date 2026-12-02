CREATE TABLE AuditLogs (
    AuditLogID INTEGER PRIMARY KEY AUTOINCREMENT,
    ActorUserID INTEGER,
    Action TEXT NOT NULL,
    ObjectType TEXT NOT NULL,
    ObjectID TEXT NOT NULL,
    CorrelationID TEXT,
    MetadataJSON TEXT,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (ActorUserID)
        REFERENCES Users(UserID)
        ON DELETE SET NULL,

    CHECK (length(trim(Action)) > 0),
    CHECK (length(trim(ObjectType)) > 0),
    CHECK (length(trim(ObjectID)) > 0)
);

CREATE INDEX idx_auditlogs_object_created
ON AuditLogs(ObjectType, ObjectID, CreatedAt DESC);

CREATE INDEX idx_auditlogs_actor_created
ON AuditLogs(ActorUserID, CreatedAt DESC);

CREATE TABLE IdempotencyKeys (
    IdempotencyKeyID INTEGER PRIMARY KEY AUTOINCREMENT,
    Scope TEXT NOT NULL,
    Key TEXT NOT NULL,
    PayloadHash TEXT NOT NULL
        CHECK (length(PayloadHash) = 64),
    ResponseCode INTEGER NOT NULL,
    ResponseBody TEXT NOT NULL,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),
    ExpiresAt TEXT,

    UNIQUE (Scope, Key),
    CHECK (length(trim(Scope)) > 0),
    CHECK (length(trim(Key)) > 0)
);

CREATE INDEX idx_idempotency_scope_created
ON IdempotencyKeys(Scope, CreatedAt DESC);
