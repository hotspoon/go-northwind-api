package repositories

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

var (
	ErrAdjustmentConflict = errors.New("idempotency key or adjustment reference conflict")
	ErrAdjustmentStock    = errors.New("product balance missing or adjustment violates stock limits")
	ErrAdjustmentRelation = errors.New("product or source receipt invalid")
)

type AdjustmentRepository struct{ DB *sql.DB }

func (r *AdjustmentRepository) List(ctx context.Context, limit, offset int) ([]models.AdjustmentSummary, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT StockAdjustmentID,AdjustmentRefNo,AdjustmentDate,Reason,SourceReceiptID,CreatedByUserID,CreatedAt
 FROM StockAdjustments ORDER BY AdjustmentDate DESC, StockAdjustmentID DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.AdjustmentSummary, 0)
	for rows.Next() {
		var item models.AdjustmentSummary
		if err := rows.Scan(&item.ID, &item.Reference, &item.Date, &item.Reason, &item.SourceReceiptID, &item.ActorID, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *AdjustmentRepository) Create(ctx context.Context, key string, input models.AdjustmentRequest) (json.RawMessage, error) {
	actor := access.FromContext(ctx)
	if actor.Role != "admin" {
		return nil, ErrForbidden
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	scope := "stock-adjustments:create:" + strconv.FormatInt(actor.ID, 10)
	var body json.RawMessage
	err = writeBusiness(ctx, r.DB, func(conn *sql.Conn) error {
		var previousHash, previousBody string
		err := conn.QueryRowContext(ctx, "SELECT PayloadHash,ResponseBody FROM IdempotencyKeys WHERE Scope=? AND Key=?", scope, key).Scan(&previousHash, &previousBody)
		if err == nil {
			if previousHash != hash {
				return ErrAdjustmentConflict
			}
			body = json.RawMessage(previousBody)
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if input.SourceReceiptID != nil {
			for _, item := range input.Items {
				var exists bool
				err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM StockReceiptItems WHERE StockReceiptID=? AND ProductID=?)", *input.SourceReceiptID, item.ProductID).Scan(&exists)
				if err != nil {
					return err
				}
				if !exists {
					return ErrAdjustmentRelation
				}
			}
		}
		adjustment := models.AdjustmentResult{AdjustmentSummary: models.AdjustmentSummary{
			Reference: input.Reference, Date: input.Date, Reason: input.Reason, SourceReceiptID: input.SourceReceiptID, ActorID: actor.ID,
		}, Items: input.Items}
		err = conn.QueryRowContext(ctx, `INSERT INTO StockAdjustments(AdjustmentRefNo,AdjustmentDate,Reason,SourceReceiptID,CreatedByUserID)
   VALUES(?,?,?,?,?) ON CONFLICT(AdjustmentRefNo) DO NOTHING RETURNING StockAdjustmentID,CreatedAt`,
			input.Reference, input.Date, input.Reason, input.SourceReceiptID, actor.ID).Scan(&adjustment.ID, &adjustment.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAdjustmentConflict
		}
		if err != nil {
			return err
		}
		for _, item := range input.Items {
			if err := adjustItem(ctx, conn, adjustment, item); err != nil {
				return err
			}
		}
		if err := businessAudit(ctx, conn, "stock_adjustment.created", "stock_adjustment", strconv.FormatInt(adjustment.ID, 10), nil, adjustment); err != nil {
			return err
		}
		body, err = json.Marshal(adjustment)
		if err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, `INSERT INTO IdempotencyKeys(Scope,Key,PayloadHash,ResponseCode,ResponseBody) VALUES(?,?,?,201,?)`, scope, key, hash, string(body))
		return err
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

func adjustItem(ctx context.Context, conn *sql.Conn, adjustment models.AdjustmentResult, item models.AdjustmentItem) error {
	var physical, reserved, version int64
	err := conn.QueryRowContext(ctx, `SELECT b.PhysicalQty,b.ReservedQty,b.Version FROM Products p LEFT JOIN InventoryBalances b ON b.ProductID=p.ProductID WHERE p.ProductID=? AND b.ProductID IS NOT NULL`, item.ProductID).Scan(&physical, &reserved, &version)
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM Products WHERE ProductID=?)", item.ProductID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrAdjustmentRelation
		}
		return ErrAdjustmentStock
	}
	if err != nil {
		return err
	}
	if item.DeltaQty < reserved-physical || item.DeltaQty > math.MaxInt64-physical || version == math.MaxInt64 {
		return ErrAdjustmentStock
	}
	next := physical + item.DeltaQty
	if _, err := conn.ExecContext(ctx, `UPDATE InventoryBalances SET PhysicalQty=?,Version=Version+1,UpdatedAt=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE ProductID=?`, next, item.ProductID); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO StockAdjustmentItems(StockAdjustmentID,ProductID,DeltaQty) VALUES(?,?,?)", adjustment.ID, item.ProductID, item.DeltaQty); err != nil {
		return err
	}
	kind := "ADJUSTMENT_PLUS"
	if item.DeltaQty < 0 {
		kind = "ADJUSTMENT_MINUS"
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO InventoryMutations(ProductID,MutationType,DeltaPhysicalQty,DeltaReservedQty,PhysicalAfter,ReservedAfter,ReferenceType,ReferenceID,Note,ActorUserID)
 VALUES(?,?,?,0,?,?,'StockAdjustment',?,?,?)`, item.ProductID, kind, item.DeltaQty, next, reserved, strconv.FormatInt(adjustment.ID, 10), adjustment.Reason, adjustment.ActorID)
	return err
}
