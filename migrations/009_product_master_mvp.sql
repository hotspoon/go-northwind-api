-- Harga/satuan MVP sengaja NULL untuk legacy: tidak ada asumsi mata uang atau konversi kemasan.
ALTER TABLE Products ADD COLUMN UnitName TEXT
    CHECK (UnitName IS NULL OR length(trim(UnitName)) BETWEEN 1 AND 50);
ALTER TABLE Products ADD COLUMN UnitPriceRp INTEGER
    CHECK (UnitPriceRp IS NULL OR (typeof(UnitPriceRp) = 'integer' AND UnitPriceRp >= 0));

CREATE TRIGGER trg_products_minimum_insert
BEFORE INSERT ON Products
WHEN NEW.ReorderLevel IS NOT NULL AND (typeof(NEW.ReorderLevel) != 'integer' OR NEW.ReorderLevel < 0)
BEGIN
    SELECT RAISE(ABORT, 'invalid product minimum stock');
END;

CREATE TRIGGER trg_products_minimum_update
BEFORE UPDATE OF ReorderLevel ON Products
WHEN NEW.ReorderLevel IS NOT NULL AND (typeof(NEW.ReorderLevel) != 'integer' OR NEW.ReorderLevel < 0)
BEGIN
    SELECT RAISE(ABORT, 'invalid product minimum stock');
END;
