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
	"time"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

var (
	ErrOrderTransitionConflict = errors.New("order status, stock, or idempotency conflict")
	ErrOrderTransitionInput    = errors.New("invalid transition input or inactive customer, product, or shipper")
)

const orderTimestamp = "2006-01-02T15:04:05.000000000Z"

type OrderTransition struct {
	Action        string
	Reason        string
	ShipperID     int64
	ShippingRefNo string
	EventAt       time.Time
}

func (r *DraftRepository) Transition(ctx context.Context, id int64, key string, input OrderTransition) (json.RawMessage, error) {
	actor := access.FromContext(ctx)
	if actor.Role != "admin" {
		return nil, ErrForbidden
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	scope := fmt.Sprintf("sales-orders:%s:%d:%d", input.Action, id, actor.ID)
	var body json.RawMessage
	err = writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		var previousHash, previousBody string
		err := conn.QueryRowContext(ctx, "SELECT PayloadHash,ResponseBody FROM IdempotencyKeys WHERE Scope=$1 AND Key=$2", scope, key).Scan(&previousHash, &previousBody)
		if err == nil {
			if previousHash != hash {
				return ErrOrderTransitionConflict
			}
			body = json.RawMessage(previousBody)
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := lockSalesOrder(ctx, conn, id); err != nil {
			return err
		}
		before, err := readSalesOrder(ctx, conn, id)
		if err != nil {
			return err
		}
		if before.Version == math.MaxInt64 {
			return ErrOrderTransitionConflict
		}
		now := time.Now().UTC()
		after, err := applyOrderTransition(ctx, conn, before, input, now)
		if err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, `INSERT INTO SalesOrderStatusHistory(SalesOrderID,FromStatus,ToStatus,Action,Reason,ActorUserID)
 VALUES($1,$2,$3,$4,NULLIF($5,''),$6)`, id, before.Status, after.Status, input.Action, input.Reason, actor.ID)
		if err != nil {
			return err
		}
		if err = businessAudit(ctx, conn, "sales_order."+input.Action, "sales_order", strconv.FormatInt(id, 10), before, after); err != nil {
			return err
		}
		result := models.SalesOrderTransitionResult{SalesOrderID: id, Status: after.Status, Version: after.Version}
		body, err = json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, "INSERT INTO IdempotencyKeys(Scope,Key,PayloadHash,ResponseCode,ResponseBody) VALUES($1,$2,$3,200,$4)", scope, key, hash, string(body))
		return err
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

func applyOrderTransition(ctx context.Context, conn *sql.Tx, before models.SalesOrderDetail, input OrderTransition, now time.Time) (models.SalesOrderDetail, error) {
	after := before
	timestamp := now.Format(orderTimestamp)
	var movement string
	switch input.Action {
	case "confirm":
		if before.Status != "Draft" || len(before.Items) == 0 {
			return after, ErrOrderTransitionConflict
		}
		if err := validateConfirmRelations(ctx, conn, before); err != nil {
			return after, err
		}
		after.Status, after.ConfirmedAt = "Confirmed", &timestamp
		movement = "ORDER_RESERVE"
	case "cancel":
		if before.Status != "Draft" && before.Status != "Confirmed" {
			return after, ErrOrderTransitionConflict
		}
		if input.Reason == "" {
			return after, ErrOrderTransitionInput
		}
		after.Status, after.CancelledAt, after.CancelReason = "Cancelled", &timestamp, &input.Reason
		if before.Status == "Confirmed" {
			movement = "ORDER_RELEASE"
		}
	case "ship":
		if before.Status != "Confirmed" {
			return after, ErrOrderTransitionConflict
		}
		var active bool
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM Shippers WHERE ShipperID=$1 AND IsActive=1)", input.ShipperID).Scan(&active); err != nil {
			return after, err
		}
		if !active || !validOrderEvent(input.EventAt, before.ConfirmedAt, now) {
			return after, ErrOrderTransitionInput
		}
		shipped := input.EventAt.UTC().Format(orderTimestamp)
		after.Status, after.ShippedAt, after.ShipperID = "Shipped", &shipped, &input.ShipperID
		if input.ShippingRefNo != "" {
			after.ShippingRefNo = &input.ShippingRefNo
		}
		movement = "ORDER_SHIP"
	case "complete":
		if before.Status != "Shipped" {
			return after, ErrOrderTransitionConflict
		}
		if !validOrderEvent(input.EventAt, before.ShippedAt, now) {
			return after, ErrOrderTransitionInput
		}
		completed := input.EventAt.UTC().Format(orderTimestamp)
		after.Status, after.CompletedAt = "Completed", &completed
	default:
		return after, ErrOrderTransitionInput
	}
	if movement != "" {
		if len(before.Items) == 0 {
			return after, ErrOrderTransitionConflict
		}
		items := slices.Clone(before.Items)
		slices.SortFunc(items, func(a, b models.DraftItem) int {
			return cmp.Compare(a.ProductID, b.ProductID)
		})
		for _, item := range items {
			if err := applyOrderStock(ctx, conn, before.ID, item, movement, input.Reason); err != nil {
				return after, err
			}
		}
	}
	err := conn.QueryRowContext(ctx, `UPDATE SalesOrders SET Status=$1,ConfirmedAt=$2,ShippedAt=$3,CompletedAt=$4,CancelledAt=$5,CancelReason=$6,
 ShipperID=$7,ShippingRefNo=$8,Version=Version+1,UpdatedByUserID=$9,UpdatedAt=$10
 WHERE SalesOrderID=$11 AND Status=$12 AND Version=$13 RETURNING Version`,
		after.Status, after.ConfirmedAt, after.ShippedAt, after.CompletedAt, after.CancelledAt, after.CancelReason, after.ShipperID, after.ShippingRefNo,
		access.FromContext(ctx).ID, timestamp, before.ID, before.Status, before.Version).Scan(&after.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return after, ErrOrderTransitionConflict
	}
	return after, err
}

func validOrderEvent(event time.Time, previous *string, now time.Time) bool {
	if previous == nil || event.IsZero() || event.After(now) {
		return false
	}
	start, err := time.Parse(time.RFC3339Nano, *previous)
	return err == nil && !event.Before(start)
}

func validateConfirmRelations(ctx context.Context, conn *sql.Tx, order models.SalesOrderDetail) error {
	var active bool
	if err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM Customers WHERE CustomerID=$1 AND IsActive=1)", order.CustomerID).Scan(&active); err != nil {
		return err
	}
	if !active {
		return ErrOrderTransitionInput
	}
	for _, item := range order.Items {
		if err := conn.QueryRowContext(ctx, bindSQL(`SELECT EXISTS(SELECT 1 FROM Products p WHERE p.ProductID=? AND (`+productActive+`))`), item.ProductID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return ErrOrderTransitionInput
		}
	}
	return nil
}

func applyOrderStock(ctx context.Context, conn *sql.Tx, orderID int64, item models.DraftItem, kind, reason string) error {
	ref := strconv.FormatInt(orderID, 10)
	deltaPhysical, deltaReserved := int64(0), item.Quantity
	if kind != "ORDER_RESERVE" {
		var reserved bool
		err := conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM InventoryMutations WHERE ProductID=$1 AND MutationType='ORDER_RESERVE'
 AND ReferenceType='SalesOrder' AND ReferenceID=$2 AND DeltaReservedQty=$3)`, item.ProductID, ref, item.Quantity).Scan(&reserved)
		if err != nil {
			return err
		}
		if !reserved {
			return ErrOrderTransitionConflict
		}
		deltaReserved = -item.Quantity
		if kind == "ORDER_SHIP" {
			deltaPhysical = -item.Quantity
		}
	}
	var physical, reserved int64
	err := conn.QueryRowContext(ctx, `UPDATE InventoryBalances SET PhysicalQty=PhysicalQty+$1,ReservedQty=ReservedQty+$2,
 Version=Version+1,UpdatedAt=utc_text_now()
 WHERE ProductID=$3 AND Version<$4 AND
 (($2::bigint>0 AND PhysicalQty-ReservedQty>=$2) OR ($2::bigint<0 AND ReservedQty>=-($2::bigint)))
 RETURNING PhysicalQty,ReservedQty`, deltaPhysical, deltaReserved, item.ProductID, int64(math.MaxInt64)).Scan(&physical, &reserved)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOrderTransitionConflict
	}
	if err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO InventoryMutations(ProductID,MutationType,DeltaPhysicalQty,DeltaReservedQty,PhysicalAfter,ReservedAfter,ReferenceType,ReferenceID,Note,ActorUserID)
 VALUES($1,$2,$3,$4,$5,$6,'SalesOrder',$7,NULLIF($8,''),$9)`, item.ProductID, kind, deltaPhysical, deltaReserved, physical, reserved, ref, reason, access.FromContext(ctx).ID)
	return err
}

func readOrderHistory(ctx context.Context, db draftReader, order *models.SalesOrderDetail) error {
	rows, err := db.QueryContext(ctx, `SELECT FromStatus,ToStatus,Action,Reason,ActorUserID,CreatedAt FROM SalesOrderStatusHistory
 WHERE SalesOrderID=$1 ORDER BY HistoryID`, order.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var event models.SalesOrderStatusEvent
		if err := rows.Scan(&event.FromStatus, &event.ToStatus, &event.Action, &event.Reason, &event.ActorUserID, &event.CreatedAt); err != nil {
			return err
		}
		order.StatusHistory = append(order.StatusHistory, event)
	}
	return rows.Err()
}
