package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const prefix = "DEMO-HIST-"

type product struct {
	id, supplier int64
	name, unit   string
	price        int
}

type customer struct {
	id, name, address, city string
	sales                   int64
}

func main() {
	path := flag.String("db", "", "Path eksplisit SQLite development yang sudah memiliki data demo")
	backup := flag.String("backup", "", "Path file cadangan SQLite baru sebelum seed")
	flag.Parse()
	if err := seed(*path, *backup); err != nil {
		log.Fatal(err)
	}
}

func seed(path, backup string) error {
	if path == "" || strings.EqualFold(filepath.Base(path), "northwind.db") {
		return errors.New("isi -db dengan database development yang sudah dimigrasi")
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return errors.New("file database development tidak ditemukan")
	}
	db, err := sql.Open("sqlite", filepath.ToSlash(path)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if backup == "" {
		return errors.New("isi -backup dengan path baru untuk salinan database sebelum seed")
	}
	if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
		return errors.New("path cadangan sudah ada atau tidak dapat diperiksa")
	}
	if _, err := db.Exec("VACUUM INTO ?", backup); err != nil {
		return fmt.Errorf("membuat cadangan SQLite: %w", err)
	}

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existing int
	if err := tx.QueryRow("SELECT COUNT(*) FROM SalesOrders WHERE OrderNumber LIKE ?", prefix+"%").Scan(&existing); err != nil {
		return err
	}
	if existing != 0 {
		return errors.New("histori demo sudah ada")
	}

	var admin, shipper int64
	if err := tx.QueryRow("SELECT UserID FROM Users WHERE Role='admin' AND DisabledAt IS NULL ORDER BY UserID LIMIT 1").Scan(&admin); err != nil {
		return err
	}
	if err := tx.QueryRow("SELECT ShipperID FROM Shippers WHERE CompanyName='Lintas Kota Demo' AND IsActive=1").Scan(&shipper); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT c.CustomerID,c.CompanyName,c.Address,c.City,c.SalesUserID
		FROM Customers c JOIN Users u ON u.UserID=c.SalesUserID
		WHERE c.IsActive=1 AND u.DisabledAt IS NULL AND u.Username IN ('demo-sales-barat','demo-sales-timur')
		AND c.CompanyName LIKE '% (Demo)' ORDER BY c.CompanyName,c.CustomerID`)
	if err != nil {
		return err
	}
	var customers []customer
	for rows.Next() {
		var c customer
		if err := rows.Scan(&c.id, &c.name, &c.address, &c.city, &c.sales); err != nil {
			rows.Close()
			return err
		}
		customers = append(customers, c)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	if len(customers) < 2 {
		return errors.New("pelanggan seed demo belum tersedia")
	}

	zone := time.FixedZone("WIB", 7*3600)
	now := time.Now().In(zone)
	currentMonth := time.Date(now.Year(), now.Month(), 1, 9, 0, 0, 0, zone)
	firstMonth := currentMonth.AddDate(0, -5, 0)

	products := []product{
		{name: "Demo | Beras pulen 10 kg", unit: "karung", price: 143000},
		{name: "Demo | Kopi bubuk 250 g × 12", unit: "dus", price: 176000},
		{name: "Demo | Biskuit gandum 300 g × 12", unit: "dus", price: 212000},
	}
	sources := []string{"Demo | Beras Setra 5 kg", "Demo | Kopi susu 200 ml × 12", "Demo | Biskuit kelapa 300 g"}
	for i := range products {
		p := &products[i]
		var category int64
		if err := tx.QueryRow("SELECT SupplierID,CategoryID FROM Products WHERE ProductName=?", sources[i]).Scan(&p.supplier, &category); err != nil {
			return err
		}
		p.id, err = insert(tx, `INSERT INTO Products(ProductName,SupplierID,CategoryID,UnitName,UnitPriceRp,ReorderLevel,Discontinued,UnitsInStock,UnitsOnOrder)
			VALUES(?,?,?,?,?,0,0,0,0)`, p.name, p.supplier, category, p.unit, p.price)
		if err != nil {
			return err
		}
		if err := exec(tx, "INSERT INTO InventoryBalances(ProductID,UpdatedAt) VALUES(?,?)", p.id, stamp(firstMonth)); err != nil {
			return err
		}
		if err := audit(tx, admin, "product.created", "product", p.id, firstMonth, map[string]any{"product_name": p.name}); err != nil {
			return err
		}
	}

	type bucket struct {
		Month       string
		Orders, Net int
	}
	var summary []bucket
	counts := []int{2, 3, 4, 3, 5}
	index := 0
	for m, count := range counts {
		month := firstMonth.AddDate(0, m, 0)
		b := bucket{Month: month.Format("2006-01"), Orders: count}
		for j := 0; j < count; j++ {
			index++
			day := month.AddDate(0, 0, 2+j*4)
			p := products[(m+j)%len(products)]
			c := customers[(index-1)%len(customers)]
			qty := 2 + (m*2+j*3)%10
			discount := []int{0, 500, 750, 1000}[index%4]
			shipping := []int{15000, 25000, 35000, 45000}[index%4]
			net, err := addOrder(tx, p, c, admin, shipper, day, index, qty, discount, shipping)
			if err != nil {
				return fmt.Errorf("pesanan historis %d: %w", index, err)
			}
			b.Net += net
		}
		summary = append(summary, b)
	}
	for _, p := range products {
		var physical, reserved int
		if err := tx.QueryRow(`SELECT b.PhysicalQty-COALESCE(SUM(m.DeltaPhysicalQty),0),
			b.ReservedQty-COALESCE(SUM(m.DeltaReservedQty),0)
			FROM InventoryBalances b LEFT JOIN InventoryMutations m ON m.ProductID=b.ProductID
			WHERE b.ProductID=? GROUP BY b.ProductID`, p.id).Scan(&physical, &reserved); err != nil {
			return err
		}
		if physical != 0 || reserved != 0 {
			return fmt.Errorf("saldo produk demo %d tidak cocok dengan mutasi", p.id)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, b := range summary {
		fmt.Printf("%s: %d pesanan selesai, neto Rp%d\n", b.Month, b.Orders, b.Net)
	}
	return nil
}

func addOrder(tx *sql.Tx, p product, c customer, admin, shipper int64, day time.Time, index, qty, discount, shipping int) (int, error) {
	number := fmt.Sprintf("%s%s-%03d", prefix, day.Format("200601"), index)
	placed := day.Add(2 * time.Hour)
	confirmed := placed.Add(45 * time.Minute)
	shipped := confirmed.Add(3 * time.Hour)
	completed := shipped.Add(21 * time.Hour)
	subtotal := p.price * qty
	off := (subtotal*discount + 5000) / 10000
	net := subtotal - off

	receipt, err := insert(tx, `INSERT INTO StockReceipts(ReceiptRefNo,SupplierID,ReceiptDate,Note,CreatedByUserID,CreatedAt)
		VALUES(?,?,?,'Persediaan transaksi histori sintetis',?,?)`, number+"-TERIMA", p.supplier, day.Format(time.DateOnly), admin, stamp(day))
	if err != nil {
		return 0, err
	}
	if err := exec(tx, "INSERT INTO StockReceiptItems(StockReceiptID,ProductID,Quantity) VALUES(?,?,?)", receipt, p.id, qty); err != nil {
		return 0, err
	}
	if err := movement(tx, p.id, "RECEIPT", qty, 0, qty, 0, "StockReceipt", receipt, admin, day); err != nil {
		return 0, err
	}
	if err := audit(tx, admin, "stock_receipt.created", "stock_receipt", receipt, day, map[string]any{"ref": number + "-TERIMA", "quantity": qty}); err != nil {
		return 0, err
	}

	id, err := insert(tx, `INSERT INTO SalesOrders(OrderNumber,CustomerID,SalesUserID,CustomerNameSnapshot,ShipNameSnapshot,ShipAddressSnapshot,
		ShipCitySnapshot,ShipCountrySnapshot,OrderDate,RequiredDate,ItemsSubtotalRp,ItemsDiscountRp,ShippingCostRp,GrandTotalRp,
		CreatedByUserID,UpdatedByUserID,CreatedAt,UpdatedAt) VALUES(?,?,?,?,?,?,?,'Indonesia',?,?,?,?,?,?,?,?,?,?)`,
		number, c.id, c.sales, c.name, c.name, c.address, c.city, placed.Format(time.DateOnly), completed.Format(time.DateOnly),
		subtotal, off, shipping, net+shipping, c.sales, c.sales, stamp(placed), stamp(placed))
	if err != nil {
		return 0, err
	}
	if err := exec(tx, `INSERT INTO SalesOrderItems(SalesOrderID,ProductID,ProductNameSnapshot,UnitNameSnapshot,UnitPriceRp,Quantity,DiscountBps,DiscountAmountRp,LineNetRp)
		VALUES(?,?,?,?,?,?,?,?,?)`, id, p.id, p.name, p.unit, p.price, qty, discount, off, net); err != nil {
		return 0, err
	}
	if err := audit(tx, c.sales, "sales_order.draft_created", "sales_order", id, placed, map[string]any{"status": "Draft", "order_number": number}); err != nil {
		return 0, err
	}

	if err := exec(tx, "UPDATE SalesOrders SET Status='Confirmed',ConfirmedAt=?,Version=2,UpdatedAt=?,UpdatedByUserID=? WHERE SalesOrderID=?", stamp(confirmed), stamp(confirmed), admin, id); err != nil {
		return 0, err
	}
	if err := event(tx, id, admin, "Draft", "Confirmed", "confirm", confirmed); err != nil {
		return 0, err
	}
	if err := movement(tx, p.id, "ORDER_RESERVE", 0, qty, qty, qty, "SalesOrder", id, admin, confirmed); err != nil {
		return 0, err
	}

	if err := exec(tx, "UPDATE SalesOrders SET Status='Shipped',ShippedAt=?,ShipperID=?,ShippingRefNo=?,Version=3,UpdatedAt=? WHERE SalesOrderID=?", stamp(shipped), shipper, number+"-RESI", stamp(shipped), id); err != nil {
		return 0, err
	}
	if err := event(tx, id, admin, "Confirmed", "Shipped", "ship", shipped); err != nil {
		return 0, err
	}
	if err := movement(tx, p.id, "ORDER_SHIP", -qty, -qty, 0, 0, "SalesOrder", id, admin, shipped); err != nil {
		return 0, err
	}
	if err := exec(tx, "UPDATE InventoryBalances SET Version=Version+3,UpdatedAt=? WHERE ProductID=? AND PhysicalQty=0 AND ReservedQty=0", stamp(shipped), p.id); err != nil {
		return 0, err
	}

	if err := exec(tx, "UPDATE SalesOrders SET Status='Completed',CompletedAt=?,Version=4,UpdatedAt=? WHERE SalesOrderID=?", stamp(completed), stamp(completed), id); err != nil {
		return 0, err
	}
	if err := event(tx, id, admin, "Shipped", "Completed", "complete", completed); err != nil {
		return 0, err
	}
	return net, nil
}

func event(tx *sql.Tx, id, actor int64, from, to, action string, at time.Time) error {
	if err := exec(tx, `INSERT INTO SalesOrderStatusHistory(SalesOrderID,FromStatus,ToStatus,Action,ActorUserID,CreatedAt)
		VALUES(?,?,?,?,?,?)`, id, from, to, action, actor, stamp(at)); err != nil {
		return err
	}
	return audit(tx, actor, "sales_order."+action, "sales_order", id, at, map[string]any{"from_status": from, "to_status": to})
}

func audit(tx *sql.Tx, actor int64, action, object string, id int64, at time.Time, metadata map[string]any) error {
	metadata["synthetic"] = true
	body, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return exec(tx, "INSERT INTO AuditLogs(ActorUserID,Action,ObjectType,ObjectID,MetadataJSON,CreatedAt) VALUES(?,?,?,?,?,?)", actor, action, object, strconv.FormatInt(id, 10), string(body), stamp(at))
}

func movement(tx *sql.Tx, productID int64, kind string, delta, reserved, physicalAfter, reservedAfter int, refType string, refID, actor int64, at time.Time) error {
	return exec(tx, `INSERT INTO InventoryMutations(ProductID,MutationType,DeltaPhysicalQty,DeltaReservedQty,PhysicalAfter,ReservedAfter,
		ReferenceType,ReferenceID,Note,ActorUserID,CreatedAt) VALUES(?,?,?,?,?,?,?,?,'Histori sintetis',?,?)`,
		productID, kind, delta, reserved, physicalAfter, reservedAfter, refType, strconv.FormatInt(refID, 10), actor, stamp(at))
}

func insert(tx *sql.Tx, query string, args ...any) (int64, error) {
	result, err := tx.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}
func exec(tx *sql.Tx, query string, args ...any) error {
	_, err := tx.Exec(query, args...)
	return err
}
func stamp(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000Z") }
