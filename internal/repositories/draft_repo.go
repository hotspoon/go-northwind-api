package repositories

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

var (
	ErrDraftInput    = errors.New("invalid draft, unavailable customer/product, or rupiah total overflow")
	ErrDraftConflict = errors.New("draft version, status, or idempotency conflict")
)

type DraftRepository struct{ DB *sql.DB }

func (r *DraftRepository) Create(ctx context.Context, key string, input models.DraftInput) (json.RawMessage, error) {
	actor := access.FromContext(ctx)
	if actor.Role != "admin" && actor.Role != "sales" {
		return nil, ErrForbidden
	}
	if err := checkDraftRole(actor.Role, input); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	scope := "sales-orders:create:" + strconv.FormatInt(actor.ID, 10)
	var body json.RawMessage
	err = writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		var previousHash, previousBody string
		err := conn.QueryRowContext(ctx, "SELECT PayloadHash,ResponseBody FROM IdempotencyKeys WHERE Scope=$1 AND Key=$2", scope, key).Scan(&previousHash, &previousBody)
		if err == nil {
			if hash != previousHash {
				return ErrDraftConflict
			}
			body = json.RawMessage(previousBody)
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		order := models.SalesOrderDetail{OrderDate: time.Now().In(time.FixedZone("Asia/Jakarta", 7*3600)).Format(time.DateOnly), Status: "Draft", Version: 1, SalesUserID: actor.ID}
		result, err := prepareDraft(ctx, conn, order, input)
		if err != nil {
			return err
		}
		var number [16]byte
		if _, err = rand.Read(number[:]); err != nil {
			return err
		}
		result.OrderNumber = fmt.Sprintf("SO-%x", number)
		a := result.ShippingAddress
		err = conn.QueryRowContext(ctx, `INSERT INTO SalesOrders(OrderNumber,CustomerID,SalesUserID,CustomerNameSnapshot,ShipNameSnapshot,ShipAddressSnapshot,ShipCitySnapshot,ShipCountrySnapshot,ShipRegionSnapshot,ShipPostalCodeSnapshot,OrderDate,RequiredDate,ItemsSubtotalRp,ItemsDiscountRp,ShippingCostRp,GrandTotalRp,CreatedByUserID,UpdatedByUserID)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18) RETURNING SalesOrderID`, result.OrderNumber, result.CustomerID, result.SalesUserID, result.CustomerNameSnapshot, a.Name, a.Address, a.City, a.Country, a.Region, a.PostalCode, result.OrderDate, result.RequiredDate, result.ItemsSubtotalRp, result.ItemsDiscountRp, result.ShippingCostRp, result.GrandTotalRp, actor.ID, actor.ID).Scan(&result.ID)
		if err != nil {
			return err
		}
		if err = insertDraftItems(ctx, conn, result.SalesOrderDetail); err != nil {
			return err
		}
		if err = businessAudit(ctx, conn, "sales_order.created", "sales_order", strconv.FormatInt(result.ID, 10), nil, result.SalesOrderDetail); err != nil {
			return err
		}
		body, err = json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, "INSERT INTO IdempotencyKeys(Scope,Key,PayloadHash,ResponseCode,ResponseBody) VALUES($1,$2,$3,201,$4)", scope, key, hash, string(body))
		return err
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

func checkDraftRole(role string, input models.DraftInput) error {
	if role != "sales" {
		return nil
	}
	if input.ShippingCostRp != nil {
		return ErrForbidden
	}
	for _, item := range input.Items {
		if item.DiscountBps != nil {
			return ErrForbidden
		}
	}
	return nil
}

func prepareDraft(ctx context.Context, conn *sql.Tx, order models.SalesOrderDetail, input models.DraftInput) (models.DraftResult, error) {
	if input.RequiredDate < order.OrderDate {
		return models.DraftResult{}, ErrDraftInput
	}
	var name string
	err := conn.QueryRowContext(ctx, "SELECT COALESCE(CompanyName,'') FROM Customers WHERE CustomerID=$1 AND IsActive=1", input.CustomerID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return models.DraftResult{}, ErrDraftInput
	}
	if err != nil {
		return models.DraftResult{}, err
	}
	if order.CustomerID != input.CustomerID {
		order.CustomerNameSnapshot = name
	}
	previous := make(map[int64]models.DraftItem, len(order.Items))
	for _, item := range order.Items {
		previous[item.ProductID] = item
	}
	order.CustomerID, order.RequiredDate, order.ShippingAddress = input.CustomerID, input.RequiredDate, input.ShippingAddress
	if input.ShippingCostRp != nil {
		order.ShippingCostRp = *input.ShippingCostRp
	}
	order.Items = make([]models.DraftItem, 0, len(input.Items))
	order.ItemsSubtotalRp, order.ItemsDiscountRp = 0, 0
	result := models.DraftResult{SalesOrderDetail: order, Warnings: make([]models.DraftWarning, 0)}
	for _, in := range input.Items {
		item, warning, err := prepareDraftItem(ctx, conn, in, previous)
		if err != nil {
			return models.DraftResult{}, err
		}
		gross := item.LineNetRp + item.DiscountAmountRp
		if result.ItemsSubtotalRp > math.MaxInt64-gross {
			return models.DraftResult{}, ErrDraftInput
		}
		result.ItemsSubtotalRp += gross
		result.ItemsDiscountRp += item.DiscountAmountRp
		result.Items = append(result.Items, item)
		if warning != nil {
			result.Warnings = append(result.Warnings, *warning)
		}
	}
	net := result.ItemsSubtotalRp - result.ItemsDiscountRp
	if result.ShippingCostRp > math.MaxInt64-net {
		return models.DraftResult{}, ErrDraftInput
	}
	result.GrandTotalRp = net + result.ShippingCostRp
	return result, nil
}

func prepareDraftItem(ctx context.Context, conn *sql.Tx, in models.DraftItemInput, previous map[int64]models.DraftItem) (models.DraftItem, *models.DraftWarning, error) {
	var name string
	var unit *string
	var price, available *int64
	err := conn.QueryRowContext(ctx, bindSQL(`SELECT COALESCE(p.ProductName,''),p.UnitName,p.UnitPriceRp,b.PhysicalQty-b.ReservedQty
 FROM Products p LEFT JOIN InventoryBalances b ON b.ProductID=p.ProductID WHERE p.ProductID=? AND (`+productActive+`)`), in.ProductID).Scan(&name, &unit, &price, &available)
	if errors.Is(err, sql.ErrNoRows) {
		return models.DraftItem{}, nil, ErrDraftInput
	}
	if err != nil {
		return models.DraftItem{}, nil, err
	}
	item, found := previous[in.ProductID]
	if !found {
		if price == nil {
			return models.DraftItem{}, nil, ErrDraftInput
		}
		item = models.DraftItem{ProductID: in.ProductID, ProductNameSnapshot: name, UnitNameSnapshot: unit, UnitPriceRp: *price}
	}
	item.Quantity = in.Quantity
	if in.DiscountBps != nil {
		item.DiscountBps = *in.DiscountBps
	}
	if item.Quantity <= 0 || item.UnitPriceRp < 0 || item.UnitPriceRp > math.MaxInt64/item.Quantity {
		return models.DraftItem{}, nil, ErrDraftInput
	}
	gross := item.UnitPriceRp * item.Quantity
	// Pecah perkalian supaya pembulatan rupiah tidak mengalami overflow.
	item.DiscountAmountRp = (gross/10000)*item.DiscountBps + ((gross%10000)*item.DiscountBps+5000)/10000
	item.LineNetRp = gross - item.DiscountAmountRp
	var warning *models.DraftWarning
	if available == nil {
		warning = &models.DraftWarning{ProductID: in.ProductID, Code: "balance_missing"}
	} else if *available < in.Quantity {
		warning = &models.DraftWarning{ProductID: in.ProductID, Code: "insufficient_stock", AvailableQty: available}
	}
	return item, warning, nil
}

func insertDraftItems(ctx context.Context, conn *sql.Tx, order models.SalesOrderDetail) error {
	for _, item := range order.Items {
		_, err := conn.ExecContext(ctx, `INSERT INTO SalesOrderItems(SalesOrderID,ProductID,ProductNameSnapshot,UnitNameSnapshot,UnitPriceRp,Quantity,DiscountBps,DiscountAmountRp,LineNetRp) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, order.ID, item.ProductID, item.ProductNameSnapshot, item.UnitNameSnapshot, item.UnitPriceRp, item.Quantity, item.DiscountBps, item.DiscountAmountRp, item.LineNetRp)
		if err != nil {
			return err
		}
	}
	return nil
}

type draftReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (r *DraftRepository) Get(ctx context.Context, id int64) (models.SalesOrderDetail, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return models.SalesOrderDetail{}, err
	}
	defer tx.Rollback()
	result, err := readSalesOrder(ctx, tx, id)
	if err != nil {
		return models.SalesOrderDetail{}, err
	}
	if err := readOrderHistory(ctx, tx, &result); err != nil {
		return models.SalesOrderDetail{}, err
	}
	return result, tx.Commit()
}

func readSalesOrder(ctx context.Context, db draftReader, id int64) (models.SalesOrderDetail, error) {
	var order models.SalesOrderDetail
	a := &order.ShippingAddress
	scope := access.SalesScope(ctx)
	err := db.QueryRowContext(ctx, `SELECT SalesOrderID,OrderNumber,Status,Version,CustomerID,SalesUserID,OrderDate,RequiredDate,CustomerNameSnapshot,
 ShipNameSnapshot,ShipAddressSnapshot,ShipCitySnapshot,ShipCountrySnapshot,ShipRegionSnapshot,ShipPostalCodeSnapshot,
 ItemsSubtotalRp,ItemsDiscountRp,ShippingCostRp,GrandTotalRp,ConfirmedAt,ShippedAt,CompletedAt,CancelledAt,CancelReason,ShipperID,ShippingRefNo
 FROM SalesOrders WHERE SalesOrderID=$1 AND ($2=0 OR SalesUserID=$3)`, id, scope, scope).
		Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Version, &order.CustomerID, &order.SalesUserID, &order.OrderDate, &order.RequiredDate, &order.CustomerNameSnapshot,
			&a.Name, &a.Address, &a.City, &a.Country, &a.Region, &a.PostalCode, &order.ItemsSubtotalRp, &order.ItemsDiscountRp, &order.ShippingCostRp, &order.GrandTotalRp,
			&order.ConfirmedAt, &order.ShippedAt, &order.CompletedAt, &order.CancelledAt, &order.CancelReason, &order.ShipperID, &order.ShippingRefNo)
	if err != nil {
		return order, err
	}
	rows, err := db.QueryContext(ctx, `SELECT ProductID,ProductNameSnapshot,UnitNameSnapshot,UnitPriceRp,Quantity,DiscountBps,DiscountAmountRp,LineNetRp
 FROM SalesOrderItems WHERE SalesOrderID=$1 ORDER BY SalesOrderItemID`, id)
	if err != nil {
		return order, err
	}
	defer rows.Close()
	order.Items = make([]models.DraftItem, 0)
	for rows.Next() {
		var item models.DraftItem
		if err := rows.Scan(&item.ProductID, &item.ProductNameSnapshot, &item.UnitNameSnapshot, &item.UnitPriceRp, &item.Quantity, &item.DiscountBps, &item.DiscountAmountRp, &item.LineNetRp); err != nil {
			return order, err
		}
		order.Items = append(order.Items, item)
	}
	return order, rows.Err()
}

func lockSalesOrder(ctx context.Context, tx *sql.Tx, id int64) error {
	scope := access.SalesScope(ctx)
	var lockedID int64
	return tx.QueryRowContext(ctx, `SELECT SalesOrderID FROM SalesOrders
		WHERE SalesOrderID=$1 AND ($2=0 OR SalesUserID=$2) FOR UPDATE`, id, scope).Scan(&lockedID)
}

func (r *DraftRepository) Update(ctx context.Context, id int64, input models.DraftUpdate) (models.DraftResult, error) {
	actor := access.FromContext(ctx)
	if actor.Role != "admin" && actor.Role != "sales" {
		return models.DraftResult{}, ErrForbidden
	}
	if err := checkDraftRole(actor.Role, input.DraftInput); err != nil {
		return models.DraftResult{}, err
	}
	var result models.DraftResult
	err := writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		if err := lockSalesOrder(ctx, conn, id); err != nil {
			return err
		}
		before, err := readSalesOrder(ctx, conn, id)
		if err != nil {
			return err
		}
		if before.Status != "Draft" || before.Version != input.Version || before.Version == math.MaxInt64 {
			return ErrDraftConflict
		}
		result, err = prepareDraft(ctx, conn, before, input.DraftInput)
		if err != nil {
			return err
		}
		a := result.ShippingAddress
		err = conn.QueryRowContext(ctx, `UPDATE SalesOrders SET CustomerID=$1,CustomerNameSnapshot=$2,ShipNameSnapshot=$3,ShipAddressSnapshot=$4,ShipCitySnapshot=$5,ShipCountrySnapshot=$6,
   ShipRegionSnapshot=$7,ShipPostalCodeSnapshot=$8,RequiredDate=$9,ItemsSubtotalRp=$10,ItemsDiscountRp=$11,ShippingCostRp=$12,GrandTotalRp=$13,
   Version=Version+1,UpdatedByUserID=$14,UpdatedAt=utc_text_now()
   WHERE SalesOrderID=$15 AND Status='Draft' AND Version=$16 RETURNING Version`,
			result.CustomerID, result.CustomerNameSnapshot, a.Name, a.Address, a.City, a.Country, a.Region, a.PostalCode, result.RequiredDate,
			result.ItemsSubtotalRp, result.ItemsDiscountRp, result.ShippingCostRp, result.GrandTotalRp, actor.ID, id, input.Version).Scan(&result.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrDraftConflict
		}
		if err != nil {
			return err
		}
		if _, err = conn.ExecContext(ctx, "DELETE FROM SalesOrderItems WHERE SalesOrderID=$1", id); err != nil {
			return err
		}
		if err = insertDraftItems(ctx, conn, result.SalesOrderDetail); err != nil {
			return err
		}
		return businessAudit(ctx, conn, "sales_order.updated", "sales_order", strconv.FormatInt(id, 10), before, result.SalesOrderDetail)
	})
	if err != nil {
		return models.DraftResult{}, err
	}
	return result, nil
}
