-- name: AuthenticateWeighingDevice :one
SELECT d.* FROM weighing_devices d
JOIN memberships m ON m.business_id=d.business_id AND m.user_id=d.user_id
WHERE d.token_hash=$1 AND NOT d.revoked AND m.role IN ('OWNER','ADMIN','FIELD_WORKER');

-- name: LockWeighingBusiness :one
SELECT id FROM businesses WHERE id=$1 FOR UPDATE;

-- name: GetWeighingOperation :one
SELECT * FROM weighing_operations WHERE business_id=$1 AND operation_id=$2;

-- name: RecordWeighingOperation :exec
INSERT INTO weighing_operations(business_id,operation_id,device_id,request_hash,result) VALUES($1,$2,$3,$4,$5);

-- name: GetWeighingCatalog :one
SELECT * FROM weighing_catalog WHERE business_id=$1 AND id=$2;

-- name: ListWeighingCatalog :many
SELECT * FROM weighing_catalog WHERE business_id=$1 AND id > sqlc.arg(after_id)::uuid ORDER BY id LIMIT 200;

-- name: SaveWeighingCatalog :exec
INSERT INTO weighing_catalog(business_id,id,kind,parent_id,name,code,phone,address,note,active,sort_order,tare_weight_grams,revision,created_at,updated_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$14)
ON CONFLICT (business_id,id) DO UPDATE SET name=EXCLUDED.name,code=EXCLUDED.code,phone=EXCLUDED.phone,address=EXCLUDED.address,
note=EXCLUDED.note,active=EXCLUDED.active,sort_order=EXCLUDED.sort_order,tare_weight_grams=EXCLUDED.tare_weight_grams,
revision=EXCLUDED.revision,updated_at=EXCLUDED.updated_at;

-- name: GetWeighingSession :one
SELECT * FROM weighing_sessions WHERE business_id=$1 AND id=$2;

-- name: ListWeighingSessions :many
SELECT * FROM weighing_sessions WHERE business_id=$1 AND id > sqlc.arg(after_id)::uuid ORDER BY id LIMIT 100;

-- name: CreateWeighingSession :exec
INSERT INTO weighing_sessions(business_id,id,supplier_id,user_id,device_id,expected_count,state,notes,revision,started_at)
VALUES($1,$2,$3,$4,$5,$6,'DRAFT',$7,1,$8);

-- name: AdvanceWeighingSession :exec
UPDATE weighing_sessions SET state=$3,revision=$4,finalized_at=$5 WHERE business_id=$1 AND id=$2;

-- name: ListWeighingEntries :many
SELECT * FROM weighing_entries WHERE business_id=$1 AND session_id=$2 ORDER BY sequence_number;

-- name: ListWeighingCorrections :many
SELECT * FROM weighing_corrections WHERE business_id=$1 AND session_id=$2 ORDER BY revision;

-- name: CreateWeighingEntry :exec
INSERT INTO weighing_entries(business_id,id,session_id,sequence_number,commodity_id,grade_id,preset_id,gross_weight_grams,tare_weight_grams,net_weight_grams,user_id,device_id,captured_at,revision)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14);

-- name: CreateWeighingCorrection :exec
INSERT INTO weighing_corrections(business_id,id,session_id,entry_id,commodity_id,grade_id,preset_id,gross_weight_grams,tare_weight_grams,net_weight_grams,status,reason,user_id,device_id,captured_at,revision)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16);
