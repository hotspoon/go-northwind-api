package repositories

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

var (
	ErrReceiptConflict = errors.New("idempotency key or receipt reference conflict")
	ErrReceiptStock    = errors.New("product balance missing or stock limit exceeded")
	ErrReceiptRelation = errors.New("supplier or product missing or inactive")
)

type ReceiptRepository struct{ DB *sql.DB }

func (r *ReceiptRepository) List(ctx context.Context, limit, offset int) ([]models.ReceiptSummary, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT StockReceiptID,ReceiptRefNo,SupplierID,ReceiptDate,COALESCE(Note,''),CreatedByUserID,CreatedAt
 FROM StockReceipts ORDER BY ReceiptDate DESC, StockReceiptID DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.ReceiptSummary, 0)
	for rows.Next() {
		var item models.ReceiptSummary
		if err := rows.Scan(&item.ID, &item.Reference, &item.SupplierID, &item.Date, &item.Note, &item.ActorID, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *ReceiptRepository) Create(ctx context.Context, key string, input models.ReceiptRequest) (json.RawMessage, error) {
	actor := access.FromContext(ctx)
	if actor.Role != "admin" {
		return nil, ErrForbidden
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	scope := "stock-receipts:create:" + strconv.FormatInt(actor.ID, 10)
	var body json.RawMessage
	err = writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		var previousHash, previousBody string
		err := conn.QueryRowContext(ctx, "SELECT PayloadHash,ResponseBody FROM IdempotencyKeys WHERE Scope=$1 AND Key=$2", scope, key).Scan(&previousHash, &previousBody)
		if err == nil {
			if previousHash != hash {
				return ErrReceiptConflict
			}
			body = json.RawMessage(previousBody)
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var exists bool
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM Suppliers WHERE SupplierID=$1 AND IsActive=1)", input.SupplierID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrReceiptRelation
		}

		receipt := models.ReceiptResult{ReceiptSummary: models.ReceiptSummary{Reference: input.Reference, SupplierID: input.SupplierID, Date: input.Date, Note: input.Note, ActorID: actor.ID}, Items: input.Items}
		err = conn.QueryRowContext(ctx, `INSERT INTO StockReceipts(ReceiptRefNo,SupplierID,ReceiptDate,Note,CreatedByUserID)
   VALUES($1,$2,$3,$4,$5) ON CONFLICT(ReceiptRefNo) DO NOTHING RETURNING StockReceiptID,CreatedAt`,
			input.Reference, input.SupplierID, input.Date, input.Note, actor.ID).Scan(&receipt.ID, &receipt.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrReceiptConflict
		}
		if err != nil {
			return err
		}
		items := slices.Clone(input.Items)
		slices.SortFunc(items, func(a, b models.ReceiptItem) int { return cmp.Compare(a.ProductID, b.ProductID) })
		for _, item := range items {
			if err := receiveItem(ctx, conn, receipt, item); err != nil {
				return err
			}
		}
		if err := businessAudit(ctx, conn, "stock_receipt.created", "stock_receipt", strconv.FormatInt(receipt.ID, 10), nil, receipt); err != nil {
			return err
		}
		body, err = json.Marshal(receipt)
		if err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, `INSERT INTO IdempotencyKeys(Scope,Key,PayloadHash,ResponseCode,ResponseBody) VALUES($1,$2,$3,201,$4)`, scope, key, hash, string(body))
		return err
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

func receiveItem(ctx context.Context, conn *sql.Tx, receipt models.ReceiptResult, item models.ReceiptItem) error {
	var active bool
	err := conn.QueryRowContext(ctx, bindSQL(`SELECT (`+productActive+`) FROM Products p WHERE p.ProductID=?`), item.ProductID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrReceiptRelation
	}
	if err != nil {
		return err
	}
	if !active {
		return ErrReceiptRelation
	}
	var physical, reserved int64
	err = conn.QueryRowContext(ctx, `UPDATE InventoryBalances SET PhysicalQty=PhysicalQty+$1,Version=Version+1,
 UpdatedAt=utc_text_now() WHERE ProductID=$2 AND PhysicalQty<=$3 AND Version<$4
 RETURNING PhysicalQty,ReservedQty`, item.Quantity, item.ProductID, math.MaxInt64-item.Quantity, int64(math.MaxInt64)).Scan(&physical, &reserved)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrReceiptStock
	}
	if err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO StockReceiptItems(StockReceiptID,ProductID,Quantity) VALUES($1,$2,$3)", receipt.ID, item.ProductID, item.Quantity); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO InventoryMutations(ProductID,MutationType,DeltaPhysicalQty,DeltaReservedQty,PhysicalAfter,ReservedAfter,ReferenceType,ReferenceID,Note,ActorUserID)
 VALUES($1,'RECEIPT',$2,0,$3,$4,'StockReceipt',$5,$6,$7)`, item.ProductID, item.Quantity, physical, reserved, strconv.FormatInt(receipt.ID, 10), receipt.Note, receipt.ActorID)
	return err
}
