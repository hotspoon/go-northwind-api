CREATE TABLE InventoryBalances (
    ProductID INTEGER PRIMARY KEY,
    PhysicalQty INTEGER NOT NULL DEFAULT 0,
    ReservedQty INTEGER NOT NULL DEFAULT 0,
    Version INTEGER NOT NULL DEFAULT 1
        CHECK (Version >= 1),
    UpdatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (ProductID)
        REFERENCES Products(ProductID)
        ON DELETE RESTRICT,

    CHECK (PhysicalQty >= 0),
    CHECK (ReservedQty >= 0),
    CHECK (PhysicalQty >= ReservedQty)
);

CREATE TABLE InventoryMutations (
    MutationID INTEGER PRIMARY KEY AUTOINCREMENT,
    ProductID INTEGER NOT NULL,

    MutationType TEXT NOT NULL
        CHECK (MutationType IN (
            'OPENING',
            'RECEIPT',
            'ADJUSTMENT_PLUS',
            'ADJUSTMENT_MINUS',
            'ORDER_RESERVE',
            'ORDER_RELEASE',
            'ORDER_SHIP'
        )),

    DeltaPhysicalQty INTEGER NOT NULL DEFAULT 0,
    DeltaReservedQty INTEGER NOT NULL DEFAULT 0,

    PhysicalAfter INTEGER NOT NULL,
    ReservedAfter INTEGER NOT NULL,

    ReferenceType TEXT NOT NULL,
    ReferenceID TEXT NOT NULL,
    Note TEXT,

    ActorUserID INTEGER,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (ProductID)
        REFERENCES Products(ProductID)
        ON DELETE RESTRICT,
    FOREIGN KEY (ActorUserID)
        REFERENCES Users(UserID)
        ON DELETE SET NULL,

    CHECK (PhysicalAfter >= 0),
    CHECK (ReservedAfter >= 0),
    CHECK (PhysicalAfter >= ReservedAfter),
    CHECK (
        MutationType = 'OPENING'
        OR DeltaPhysicalQty <> 0
        OR DeltaReservedQty <> 0
    )
);

CREATE UNIQUE INDEX ux_inventory_mutations_unique_event_per_product
ON InventoryMutations(ProductID, MutationType, ReferenceType, ReferenceID);

CREATE INDEX idx_inventory_mutations_product_created
ON InventoryMutations(ProductID, CreatedAt DESC);

CREATE INDEX idx_inventory_mutations_reference
ON InventoryMutations(ReferenceType, ReferenceID);
