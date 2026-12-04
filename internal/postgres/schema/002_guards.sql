CREATE FUNCTION guard_sales_order() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.Status <> OLD.Status AND NOT (
        (OLD.Status = 'Draft' AND NEW.Status IN ('Confirmed', 'Cancelled'))
        OR (OLD.Status = 'Confirmed' AND NEW.Status IN ('Shipped', 'Cancelled'))
        OR (OLD.Status = 'Shipped' AND NEW.Status = 'Completed')
    ) THEN
        RAISE EXCEPTION 'invalid order status transition' USING ERRCODE = '23514';
    END IF;
    IF OLD.Status <> 'Draft' AND
        ROW(NEW.CustomerID, NEW.CustomerNameSnapshot, NEW.ShipNameSnapshot,
            NEW.ShipAddressSnapshot, NEW.ShipCitySnapshot, NEW.ShipRegionSnapshot,
            NEW.ShipPostalCodeSnapshot, NEW.ShipCountrySnapshot, NEW.OrderDate,
            NEW.RequiredDate, NEW.ShippingCostRp) IS DISTINCT FROM
        ROW(OLD.CustomerID, OLD.CustomerNameSnapshot, OLD.ShipNameSnapshot,
            OLD.ShipAddressSnapshot, OLD.ShipCitySnapshot, OLD.ShipRegionSnapshot,
            OLD.ShipPostalCodeSnapshot, OLD.ShipCountrySnapshot, OLD.OrderDate,
            OLD.RequiredDate, OLD.ShippingCostRp) THEN
        RAISE EXCEPTION 'order core fields are locked after confirmation' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_sales_orders_guard BEFORE UPDATE ON SalesOrders
FOR EACH ROW EXECUTE FUNCTION guard_sales_order();

CREATE FUNCTION guard_sales_order_item() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    parent_id bigint;
    parent_status text;
BEGIN
    IF TG_OP = 'INSERT' THEN
        parent_id := NEW.SalesOrderID;
    ELSE
        parent_id := OLD.SalesOrderID;
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.SalesOrderID <> OLD.SalesOrderID THEN
        RAISE EXCEPTION 'order item cannot change parent' USING ERRCODE = '23514';
    END IF;
    SELECT Status INTO parent_status FROM SalesOrders
        WHERE SalesOrderID = parent_id FOR UPDATE;
    IF parent_status IS DISTINCT FROM 'Draft' THEN
        RAISE EXCEPTION 'order items can only be modified while order is Draft' USING ERRCODE = '23514';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_sales_order_items_guard BEFORE INSERT OR UPDATE OR DELETE ON SalesOrderItems
FOR EACH ROW EXECUTE FUNCTION guard_sales_order_item();
