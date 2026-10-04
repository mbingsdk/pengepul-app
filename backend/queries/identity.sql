-- name: GetMembership :one
SELECT business_id, user_id, role, created_at
FROM memberships
WHERE business_id = $1 AND user_id = $2;
