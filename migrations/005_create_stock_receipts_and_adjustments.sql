CREATE TABLE StockReceipts (
    StockReceiptID INTEGER PRIMARY KEY AUTOINCREMENT,
    ReceiptRefNo TEXT NOT NULL UNIQUE
        CHECK (length(trim(ReceiptRefNo)) > 0),

    SupplierID INTEGER NOT NULL,
    ReceiptDate TEXT NOT NULL,
    Note TEXT,

    CreatedByUserID INTEGER NOT NULL,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (SupplierID)
        REFERENCES Suppliers(SupplierID)
        ON DELETE RESTRICT,
    FOREIGN KEY (CreatedByUserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT
);

CREATE INDEX idx_stock_receipts_supplier_date
ON StockReceipts(SupplierID, ReceiptDate DESC);

CREATE TABLE StockReceiptItems (
    StockReceiptItemID INTEGER PRIMARY KEY AUTOINCREMENT,
    StockReceiptID INTEGER NOT NULL,
    ProductID INTEGER NOT NULL,
    Quantity INTEGER NOT NULL
        CHECK (Quantity > 0),

    FOREIGN KEY (StockReceiptID)
        REFERENCES StockReceipts(StockReceiptID)
        ON DELETE RESTRICT,
    FOREIGN KEY (ProductID)
        REFERENCES Products(ProductID)
        ON DELETE RESTRICT,

    UNIQUE (StockReceiptID, ProductID)
);

CREATE INDEX idx_stock_receipt_items_receipt
ON StockReceiptItems(StockReceiptID);

CREATE TABLE StockAdjustments (
    StockAdjustmentID INTEGER PRIMARY KEY AUTOINCREMENT,
    AdjustmentRefNo TEXT NOT NULL UNIQUE
        CHECK (length(trim(AdjustmentRefNo)) > 0),

    AdjustmentDate TEXT NOT NULL,
    Reason TEXT NOT NULL
        CHECK (length(trim(Reason)) > 0),
    SourceReceiptID INTEGER,

    CreatedByUserID INTEGER NOT NULL,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (SourceReceiptID)
        REFERENCES StockReceipts(StockReceiptID)
        ON DELETE RESTRICT,
    FOREIGN KEY (CreatedByUserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT
);

CREATE INDEX idx_stock_adjustments_date
ON StockAdjustments(AdjustmentDate DESC);

CREATE TABLE StockAdjustmentItems (
    StockAdjustmentItemID INTEGER PRIMARY KEY AUTOINCREMENT,
    StockAdjustmentID INTEGER NOT NULL,
    ProductID INTEGER NOT NULL,
    DeltaQty INTEGER NOT NULL
        CHECK (DeltaQty <> 0),

    FOREIGN KEY (StockAdjustmentID)
        REFERENCES StockAdjustments(StockAdjustmentID)
        ON DELETE RESTRICT,
    FOREIGN KEY (ProductID)
        REFERENCES Products(ProductID)
        ON DELETE RESTRICT,

    UNIQUE (StockAdjustmentID, ProductID)
);

CREATE INDEX idx_stock_adjustment_items_adjustment
ON StockAdjustmentItems(StockAdjustmentID);
