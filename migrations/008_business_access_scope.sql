-- Tidak menebak kepemilikan akun dari EmployeeID dan tidak mengubah status/data transaksi lama.
ALTER TABLE Customers ADD COLUMN SalesUserID INTEGER REFERENCES Users(UserID) ON DELETE RESTRICT;
ALTER TABLE Customers ADD COLUMN IsActive INTEGER NOT NULL DEFAULT 1 CHECK(IsActive IN (0,1));
ALTER TABLE Orders ADD COLUMN SalesUserID INTEGER REFERENCES Users(UserID) ON DELETE RESTRICT;
ALTER TABLE Categories ADD COLUMN IsActive INTEGER NOT NULL DEFAULT 1 CHECK(IsActive IN (0,1));
ALTER TABLE Suppliers ADD COLUMN IsActive INTEGER NOT NULL DEFAULT 1 CHECK(IsActive IN (0,1));
ALTER TABLE Shippers ADD COLUMN IsActive INTEGER NOT NULL DEFAULT 1 CHECK(IsActive IN (0,1));
CREATE INDEX idx_customers_sales_user ON Customers(SalesUserID);
CREATE INDEX idx_orders_sales_user ON Orders(SalesUserID,OrderID);
