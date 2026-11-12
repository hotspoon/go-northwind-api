CREATE TABLE SalesOrders (
    SalesOrderID INTEGER PRIMARY KEY AUTOINCREMENT,
    OrderNumber TEXT NOT NULL UNIQUE
        CHECK (length(trim(OrderNumber)) > 0),

    CustomerID TEXT NOT NULL,
    SalesUserID INTEGER NOT NULL,
    Status TEXT NOT NULL DEFAULT 'Draft'
        CHECK (Status IN ('Draft', 'Confirmed', 'Shipped', 'Completed', 'Cancelled')),

    CustomerNameSnapshot TEXT NOT NULL,
    ShipNameSnapshot TEXT NOT NULL,
    ShipAddressSnapshot TEXT NOT NULL,
    ShipCitySnapshot TEXT NOT NULL,
    ShipRegionSnapshot TEXT,
    ShipPostalCodeSnapshot TEXT,
    ShipCountrySnapshot TEXT NOT NULL,

    OrderDate TEXT NOT NULL,
    RequiredDate TEXT NOT NULL
        CHECK (RequiredDate >= OrderDate),

    ConfirmedAt TEXT,
    ShippedAt TEXT,
    CompletedAt TEXT,
    CancelledAt TEXT,

    ShipperID INTEGER,
    ShippingRefNo TEXT,

    ItemsSubtotalRp INTEGER NOT NULL DEFAULT 0
        CHECK (ItemsSubtotalRp >= 0),
    ItemsDiscountRp INTEGER NOT NULL DEFAULT 0
        CHECK (ItemsDiscountRp >= 0),
    ShippingCostRp INTEGER NOT NULL DEFAULT 0
        CHECK (ShippingCostRp >= 0),
    GrandTotalRp INTEGER NOT NULL DEFAULT 0
        CHECK (GrandTotalRp >= 0),

    Version INTEGER NOT NULL DEFAULT 1
        CHECK (Version >= 1),

    CreatedByUserID INTEGER NOT NULL,
    UpdatedByUserID INTEGER NOT NULL,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),
    UpdatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    CancelReason TEXT,

    FOREIGN KEY (CustomerID)
        REFERENCES Customers(CustomerID)
        ON DELETE RESTRICT,
    FOREIGN KEY (SalesUserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT,
    FOREIGN KEY (ShipperID)
        REFERENCES Shippers(ShipperID)
        ON DELETE RESTRICT,
    FOREIGN KEY (CreatedByUserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT,
    FOREIGN KEY (UpdatedByUserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT,

    CHECK (
        (Status = 'Draft' AND ConfirmedAt IS NULL AND ShippedAt IS NULL AND CompletedAt IS NULL AND CancelledAt IS NULL)
        OR
        (Status = 'Confirmed' AND ConfirmedAt IS NOT NULL AND ShippedAt IS NULL AND CompletedAt IS NULL AND CancelledAt IS NULL)
        OR
        (Status = 'Shipped' AND ConfirmedAt IS NOT NULL AND ShippedAt IS NOT NULL AND CompletedAt IS NULL AND CancelledAt IS NULL)
        OR
        (Status = 'Completed' AND ConfirmedAt IS NOT NULL AND ShippedAt IS NOT NULL AND CompletedAt IS NOT NULL AND CancelledAt IS NULL)
        OR
        (Status = 'Cancelled' AND CancelledAt IS NOT NULL AND ShippedAt IS NULL AND CompletedAt IS NULL)
    ),

    CHECK (CompletedAt IS NULL OR CompletedAt >= ShippedAt),
    CHECK ((Status != 'Shipped' AND Status != 'Completed') OR ShipperID IS NOT NULL),
    CHECK (Status != 'Cancelled' OR length(trim(COALESCE(CancelReason, ''))) > 0)
);

CREATE INDEX idx_sales_orders_status_order_date
ON SalesOrders(Status, OrderDate DESC);

CREATE INDEX idx_sales_orders_sales_user_order_date
ON SalesOrders(SalesUserID, OrderDate DESC);

CREATE TABLE SalesOrderItems (
    SalesOrderItemID INTEGER PRIMARY KEY AUTOINCREMENT,
    SalesOrderID INTEGER NOT NULL,
    ProductID INTEGER NOT NULL,

    ProductNameSnapshot TEXT NOT NULL,
    UnitNameSnapshot TEXT,

    UnitPriceRp INTEGER NOT NULL
        CHECK (UnitPriceRp >= 0),
    Quantity INTEGER NOT NULL
        CHECK (Quantity > 0),
    DiscountBps INTEGER NOT NULL DEFAULT 0
        CHECK (DiscountBps BETWEEN 0 AND 10000),
    DiscountAmountRp INTEGER NOT NULL DEFAULT 0
        CHECK (DiscountAmountRp >= 0),
    LineNetRp INTEGER NOT NULL DEFAULT 0
        CHECK (LineNetRp >= 0),

    FOREIGN KEY (SalesOrderID)
        REFERENCES SalesOrders(SalesOrderID)
        ON DELETE RESTRICT,
    FOREIGN KEY (ProductID)
        REFERENCES Products(ProductID)
        ON DELETE RESTRICT,

    UNIQUE (SalesOrderID, ProductID)
);

CREATE INDEX idx_sales_order_items_order
ON SalesOrderItems(SalesOrderID);

CREATE INDEX idx_sales_order_items_product
ON SalesOrderItems(ProductID);

CREATE TABLE SalesOrderStatusHistory (
    HistoryID INTEGER PRIMARY KEY AUTOINCREMENT,
    SalesOrderID INTEGER NOT NULL,
    FromStatus TEXT,
    ToStatus TEXT NOT NULL
        CHECK (ToStatus IN ('Draft', 'Confirmed', 'Shipped', 'Completed', 'Cancelled')),
    Action TEXT NOT NULL,
    Reason TEXT,
    ActorUserID INTEGER NOT NULL,
    CreatedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    ),

    FOREIGN KEY (SalesOrderID)
        REFERENCES SalesOrders(SalesOrderID)
        ON DELETE RESTRICT,
    FOREIGN KEY (ActorUserID)
        REFERENCES Users(UserID)
        ON DELETE RESTRICT
);

CREATE INDEX idx_sales_order_status_history_order_created
ON SalesOrderStatusHistory(SalesOrderID, CreatedAt DESC);

CREATE TRIGGER trg_sales_orders_validate_status_transition
BEFORE UPDATE OF Status ON SalesOrders
FOR EACH ROW
BEGIN
    SELECT CASE
        WHEN NOT (
            (OLD.Status = 'Draft' AND NEW.Status IN ('Draft', 'Confirmed', 'Cancelled'))
            OR (OLD.Status = 'Confirmed' AND NEW.Status IN ('Confirmed', 'Shipped', 'Cancelled'))
            OR (OLD.Status = 'Shipped' AND NEW.Status IN ('Shipped', 'Completed'))
            OR (OLD.Status = 'Completed' AND NEW.Status = 'Completed')
            OR (OLD.Status = 'Cancelled' AND NEW.Status = 'Cancelled')
        )
        THEN RAISE(ABORT, 'invalid order status transition')
    END;
END;

CREATE TRIGGER trg_sales_orders_lock_core_fields_after_confirmed
BEFORE UPDATE ON SalesOrders
FOR EACH ROW
WHEN OLD.Status IN ('Confirmed', 'Shipped', 'Completed', 'Cancelled')
BEGIN
    SELECT CASE
        WHEN (
            NEW.CustomerID IS NOT OLD.CustomerID
            OR NEW.CustomerNameSnapshot IS NOT OLD.CustomerNameSnapshot
            OR NEW.ShipNameSnapshot IS NOT OLD.ShipNameSnapshot
            OR NEW.ShipAddressSnapshot IS NOT OLD.ShipAddressSnapshot
            OR NEW.ShipCitySnapshot IS NOT OLD.ShipCitySnapshot
            OR NEW.ShipRegionSnapshot IS NOT OLD.ShipRegionSnapshot
            OR NEW.ShipPostalCodeSnapshot IS NOT OLD.ShipPostalCodeSnapshot
            OR NEW.ShipCountrySnapshot IS NOT OLD.ShipCountrySnapshot
            OR NEW.OrderDate IS NOT OLD.OrderDate
            OR NEW.RequiredDate IS NOT OLD.RequiredDate
            OR NEW.ShippingCostRp IS NOT OLD.ShippingCostRp
        )
        THEN RAISE(ABORT, 'order core fields are locked after confirmation')
    END;
END;

CREATE TRIGGER trg_sales_order_items_insert_only_in_draft
BEFORE INSERT ON SalesOrderItems
FOR EACH ROW
BEGIN
    SELECT CASE
        WHEN COALESCE((SELECT Status FROM SalesOrders WHERE SalesOrderID = NEW.SalesOrderID), '') <> 'Draft'
        THEN RAISE(ABORT, 'order items can only be modified while order is Draft')
    END;
END;

CREATE TRIGGER trg_sales_order_items_update_only_in_draft
BEFORE UPDATE ON SalesOrderItems
FOR EACH ROW
BEGIN
    SELECT CASE
        WHEN COALESCE((SELECT Status FROM SalesOrders WHERE SalesOrderID = OLD.SalesOrderID), '') <> 'Draft'
        THEN RAISE(ABORT, 'order items can only be modified while order is Draft')
    END;
END;

CREATE TRIGGER trg_sales_order_items_delete_only_in_draft
BEFORE DELETE ON SalesOrderItems
FOR EACH ROW
BEGIN
    SELECT CASE
        WHEN COALESCE((SELECT Status FROM SalesOrders WHERE SalesOrderID = OLD.SalesOrderID), '') <> 'Draft'
        THEN RAISE(ABORT, 'order items can only be modified while order is Draft')
    END;
END;
