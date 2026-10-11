-- name: GetPurchaseOperation :one
SELECT device_id::text AS device_id, request_hash, result
FROM purchase_operations WHERE business_id=$1 AND operation_id=$2;

-- name: LockPurchaseBusiness :one
SELECT id FROM businesses WHERE id=$1 FOR UPDATE;
