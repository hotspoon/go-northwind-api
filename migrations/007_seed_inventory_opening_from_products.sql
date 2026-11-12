INSERT INTO InventoryBalances (
    ProductID,
    PhysicalQty,
    ReservedQty,
    Version,
    UpdatedAt
)
SELECT
    p.ProductID,
    CASE
        WHEN COALESCE(p.UnitsInStock, 0) < 0 THEN 0
        ELSE COALESCE(p.UnitsInStock, 0)
    END AS PhysicalQty,
    0 AS ReservedQty,
    1 AS Version,
    strftime('%Y-%m-%dT%H:%M:%fZ', 'now') AS UpdatedAt
FROM Products p
WHERE NOT EXISTS (
    SELECT 1
    FROM InventoryBalances b
    WHERE b.ProductID = p.ProductID
);

INSERT INTO InventoryMutations (
    ProductID,
    MutationType,
    DeltaPhysicalQty,
    DeltaReservedQty,
    PhysicalAfter,
    ReservedAfter,
    ReferenceType,
    ReferenceID,
    Note,
    ActorUserID,
    CreatedAt
)
SELECT
    b.ProductID,
    'OPENING' AS MutationType,
    b.PhysicalQty AS DeltaPhysicalQty,
    0 AS DeltaReservedQty,
    b.PhysicalQty AS PhysicalAfter,
    b.ReservedQty AS ReservedAfter,
    'Opening' AS ReferenceType,
    printf('PRODUCT-%d', b.ProductID) AS ReferenceID,
    'Seed saldo awal dari Products.UnitsInStock' AS Note,
    NULL AS ActorUserID,
    strftime('%Y-%m-%dT%H:%M:%fZ', 'now') AS CreatedAt
FROM InventoryBalances b
WHERE NOT EXISTS (
    SELECT 1
    FROM InventoryMutations m
    WHERE m.ProductID = b.ProductID
      AND m.MutationType = 'OPENING'
      AND m.ReferenceType = 'Opening'
      AND m.ReferenceID = printf('PRODUCT-%d', b.ProductID)
);
