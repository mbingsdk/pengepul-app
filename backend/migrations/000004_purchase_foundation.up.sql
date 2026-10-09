-- M1 only: relational/domain foundation. No purchase HTTP routes or grants are issued.
CREATE TABLE purchases (
 business_id UUID NOT NULL, id UUID NOT NULL, weighing_session_id UUID NOT NULL,
 supplier_id UUID NOT NULL, device_id UUID NOT NULL, user_id UUID NOT NULL,
 state TEXT NOT NULL CHECK (state IN ('DRAFT','REVIEW','FINALIZED','CANCELED')),
 revision BIGINT NOT NULL CHECK (revision > 0), source_version_id UUID NOT NULL,
 reviewed_revision BIGINT, review_hash TEXT,
 finalized_version_id UUID, latest_version_id UUID, finalized_at TIMESTAMPTZ,
 reason TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY (business_id,id), UNIQUE (business_id,weighing_session_id),
 FOREIGN KEY (business_id,weighing_session_id) REFERENCES weighing_sessions(business_id,id),
 FOREIGN KEY (business_id,supplier_id) REFERENCES weighing_catalog(business_id,id),
 FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id),
 FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id),
 CHECK ((state='FINALIZED')=(finalized_version_id IS NOT NULL)),
 CHECK ((state='FINALIZED')=(latest_version_id IS NOT NULL)),
 CHECK ((state='FINALIZED')=(finalized_at IS NOT NULL)),
 CHECK ((state IN ('REVIEW','FINALIZED'))=(review_hash IS NOT NULL)),
 CHECK ((review_hash IS NULL)=(reviewed_revision IS NULL)),
 CHECK (review_hash IS NULL OR review_hash ~ '^[0-9a-f]{64}$'),
 CHECK (reviewed_revision IS NULL OR reviewed_revision BETWEEN 1 AND revision),
 CHECK (state<>'REVIEW' OR reviewed_revision=revision),
 CHECK (state<>'CANCELED' OR length(trim(reason))>0)
);

CREATE TABLE purchase_source_versions (
 business_id UUID NOT NULL, id UUID NOT NULL, purchase_id UUID NOT NULL,
 session_id UUID NOT NULL, source_revision BIGINT NOT NULL CHECK (source_revision>0),
 source_hash TEXT NOT NULL CHECK (source_hash ~ '^[0-9a-f]{64}$'),
 hash_version TEXT NOT NULL DEFAULT 'weighing-source-v1' CHECK (hash_version='weighing-source-v1'),
 supplier_name TEXT NOT NULL CHECK (length(trim(supplier_name))>0),
 entry_count INTEGER NOT NULL CHECK (entry_count BETWEEN 1 AND 10000),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY (business_id,id), UNIQUE (business_id,purchase_id,id),
 UNIQUE (business_id,purchase_id,source_revision),
 UNIQUE (business_id,purchase_id,id,session_id),
 FOREIGN KEY (business_id,purchase_id) REFERENCES purchases(business_id,id),
 FOREIGN KEY (business_id,session_id) REFERENCES weighing_sessions(business_id,id)
);
CREATE TABLE purchase_source_entries (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, source_version_id UUID NOT NULL,
 session_id UUID NOT NULL, entry_id UUID NOT NULL, correction_id UUID,
 sequence_number INTEGER NOT NULL CHECK (sequence_number BETWEEN 1 AND 10000),
 commodity_id UUID NOT NULL, grade_id UUID NOT NULL, preset_id UUID,
 commodity_name TEXT NOT NULL, grade_name TEXT NOT NULL, preset_name TEXT,
 gross_grams BIGINT NOT NULL CHECK (gross_grams>=0),
 tare_grams BIGINT NOT NULL CHECK (tare_grams>=0 AND tare_grams<=gross_grams),
 net_grams BIGINT NOT NULL CHECK (net_grams=gross_grams-tare_grams),
 status TEXT NOT NULL CHECK (status IN ('ACTIVE','CANCELED')),
 PRIMARY KEY (business_id,source_version_id,entry_id),
 UNIQUE (business_id,source_version_id,sequence_number),
 FOREIGN KEY (business_id,purchase_id,source_version_id,session_id) REFERENCES purchase_source_versions(business_id,purchase_id,id,session_id),
 FOREIGN KEY (business_id,session_id,entry_id) REFERENCES weighing_entries(business_id,session_id,id),
 FOREIGN KEY (business_id,correction_id) REFERENCES weighing_corrections(business_id,id),
 FOREIGN KEY (business_id,grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id),
 FOREIGN KEY (business_id,preset_id) REFERENCES weighing_catalog(business_id,id)
);
ALTER TABLE purchases ADD FOREIGN KEY (business_id,id,source_version_id)
 REFERENCES purchase_source_versions(business_id,purchase_id,id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE purchase_price_segments (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, id UUID NOT NULL,
 commodity_id UUID NOT NULL, grade_id UUID NOT NULL, label TEXT NOT NULL DEFAULT '',
 PRIMARY KEY (business_id,id), UNIQUE (business_id,purchase_id,id),
 FOREIGN KEY (business_id,purchase_id) REFERENCES purchases(business_id,id),
 FOREIGN KEY (business_id,grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id)
);
CREATE TABLE purchase_price_versions (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, id UUID NOT NULL, segment_id UUID NOT NULL,
 predecessor_id UUID, status TEXT NOT NULL CHECK (status IN ('PROVISIONAL','FINAL')),
 unit_price_rupiah_per_kg BIGINT CHECK (unit_price_rupiah_per_kg>=0),
 reason TEXT NOT NULL DEFAULT '', zero_confirmed BOOLEAN NOT NULL DEFAULT false,
 user_id UUID NOT NULL, device_id UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY (business_id,id), UNIQUE (business_id,purchase_id,segment_id,id),
 FOREIGN KEY (business_id,purchase_id,segment_id) REFERENCES purchase_price_segments(business_id,purchase_id,id),
 FOREIGN KEY (business_id,purchase_id,segment_id,predecessor_id) REFERENCES purchase_price_versions(business_id,purchase_id,segment_id,id),
 FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id),
 CHECK (status<>'FINAL' OR unit_price_rupiah_per_kg IS NOT NULL),
 CHECK (unit_price_rupiah_per_kg IS DISTINCT FROM 0 OR (zero_confirmed AND length(trim(reason))>0)),
 CHECK (predecessor_id IS NULL OR (predecessor_id<>id AND length(trim(reason))>0))
);

CREATE TABLE purchase_versions (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, id UUID NOT NULL,
 kind TEXT NOT NULL CHECK (kind IN ('BASE_FINAL','ADJUSTMENT')), prior_version_id UUID,
 adjustment_id UUID, adjustment_kind TEXT CHECK (adjustment_kind IN ('WEIGHING','PRICE')),
 source_version_id UUID NOT NULL, reviewed_revision BIGINT NOT NULL CHECK (reviewed_revision>0),
 review_hash TEXT NOT NULL CHECK (review_hash ~ '^[0-9a-f]{64}$'),
 rounding_policy TEXT NOT NULL DEFAULT 'IDR_PER_SEGMENT_HALF_UP_V1' CHECK (rounding_policy='IDR_PER_SEGMENT_HALF_UP_V1'),
 subtotal_rupiah BIGINT NOT NULL CHECK (subtotal_rupiah>=0),
 grand_total_rupiah BIGINT NOT NULL CHECK (grand_total_rupiah=subtotal_rupiah),
 delta_rupiah BIGINT NOT NULL,
 reason TEXT NOT NULL DEFAULT '', user_id UUID NOT NULL, device_id UUID NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY (business_id,id), UNIQUE (business_id,purchase_id,id),
 UNIQUE (business_id,purchase_id,reviewed_revision), UNIQUE (business_id,purchase_id,prior_version_id),
 UNIQUE (business_id,adjustment_id), UNIQUE (business_id,purchase_id,id,source_version_id),
 FOREIGN KEY (business_id,purchase_id) REFERENCES purchases(business_id,id),
 FOREIGN KEY (business_id,purchase_id,prior_version_id) REFERENCES purchase_versions(business_id,purchase_id,id),
 FOREIGN KEY (business_id,purchase_id,source_version_id) REFERENCES purchase_source_versions(business_id,purchase_id,id),
 FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id),
 CHECK ((kind='BASE_FINAL' AND prior_version_id IS NULL AND adjustment_id IS NULL AND adjustment_kind IS NULL AND delta_rupiah=0)
     OR (kind='ADJUSTMENT' AND prior_version_id IS NOT NULL AND prior_version_id<>id AND adjustment_id IS NOT NULL AND adjustment_kind IS NOT NULL AND length(trim(reason))>0))
);
CREATE UNIQUE INDEX purchase_one_base ON purchase_versions(business_id,purchase_id) WHERE kind='BASE_FINAL';
CREATE TABLE purchase_version_lines (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, version_id UUID NOT NULL, segment_id UUID NOT NULL,
 price_version_id UUID NOT NULL, commodity_name TEXT NOT NULL, grade_name TEXT NOT NULL,
 package_count INTEGER NOT NULL CHECK (package_count>0), net_grams BIGINT NOT NULL CHECK (net_grams>=0),
 unit_price_rupiah_per_kg BIGINT NOT NULL CHECK (unit_price_rupiah_per_kg>=0),
 remainder INTEGER NOT NULL CHECK (remainder BETWEEN 0 AND 999), subtotal_rupiah BIGINT NOT NULL CHECK (subtotal_rupiah>=0),
 PRIMARY KEY (business_id,version_id,segment_id),
 FOREIGN KEY (business_id,purchase_id,version_id) REFERENCES purchase_versions(business_id,purchase_id,id),
 FOREIGN KEY (business_id,purchase_id,segment_id,price_version_id) REFERENCES purchase_price_versions(business_id,purchase_id,segment_id,id),
 CHECK (remainder=mod(net_grams::numeric*unit_price_rupiah_per_kg,1000)),
 CHECK (subtotal_rupiah=div(net_grams::numeric*unit_price_rupiah_per_kg+500,1000))
);
CREATE TABLE purchase_version_entries (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, version_id UUID NOT NULL,
 source_version_id UUID NOT NULL, entry_id UUID NOT NULL, segment_id UUID NOT NULL,
 PRIMARY KEY (business_id,version_id,entry_id),
 FOREIGN KEY (business_id,purchase_id,version_id,source_version_id) REFERENCES purchase_versions(business_id,purchase_id,id,source_version_id),
 FOREIGN KEY (business_id,source_version_id,entry_id) REFERENCES purchase_source_entries(business_id,source_version_id,entry_id),
 FOREIGN KEY (business_id,version_id,segment_id) REFERENCES purchase_version_lines(business_id,version_id,segment_id)
);
ALTER TABLE purchases ADD FOREIGN KEY (business_id,id,finalized_version_id)
 REFERENCES purchase_versions(business_id,purchase_id,id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE purchases ADD FOREIGN KEY (business_id,id,latest_version_id)
 REFERENCES purchase_versions(business_id,purchase_id,id) DEFERRABLE INITIALLY DEFERRED;

-- Storage only; M2 must implement verified issuance. There is deliberately no TTL default or backfill.
CREATE TABLE purchase_device_grants (
 business_id UUID NOT NULL, device_id UUID NOT NULL, user_id UUID NOT NULL,
 issued_role TEXT NOT NULL CHECK (issued_role IN ('OWNER','ADMIN')),
 issued_at TIMESTAMPTZ NOT NULL, expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at>issued_at),
 revoked_at TIMESTAMPTZ, operator_reference TEXT NOT NULL CHECK (length(trim(operator_reference))>0),
 approval_reference TEXT NOT NULL CHECK (length(trim(approval_reference))>0),
 PRIMARY KEY (business_id,device_id),
 FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id),
 FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id)
);

CREATE FUNCTION purchase_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'purchase history is immutable' USING ERRCODE='23514'; END $$;

CREATE FUNCTION purchase_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s weighing_sessions; d weighing_devices;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 IF TG_OP='INSERT' THEN
  SELECT * INTO s FROM weighing_sessions WHERE business_id=NEW.business_id AND id=NEW.weighing_session_id;
  SELECT * INTO d FROM weighing_devices WHERE business_id=NEW.business_id AND id=NEW.device_id;
  IF s.state IS DISTINCT FROM 'FINALIZED' OR s.supplier_id IS DISTINCT FROM NEW.supplier_id OR d.user_id IS DISTINCT FROM NEW.user_id
    OR NEW.state<>'DRAFT' OR NEW.revision<>1 THEN
   RAISE EXCEPTION 'invalid purchase origin' USING ERRCODE='23514';
  END IF;
 ELSE
  IF (NEW.business_id,NEW.id,NEW.weighing_session_id,NEW.supplier_id,NEW.device_id,NEW.user_id,NEW.created_at)
     IS DISTINCT FROM (OLD.business_id,OLD.id,OLD.weighing_session_id,OLD.supplier_id,OLD.device_id,OLD.user_id,OLD.created_at)
     OR NEW.revision::numeric<>OLD.revision::numeric+1 THEN
   RAISE EXCEPTION 'purchase identity/revision immutable' USING ERRCODE='23514';
  END IF;
  IF NOT ((OLD.state='DRAFT' AND NEW.state IN ('DRAFT','REVIEW','CANCELED')) OR
    (OLD.state='REVIEW' AND NEW.state IN ('DRAFT','FINALIZED','CANCELED')) OR
    (OLD.state='CANCELED' AND NEW.state='DRAFT' AND length(trim(NEW.reason))>0) OR
    (OLD.state='FINALIZED' AND NEW.state='FINALIZED')) THEN
   RAISE EXCEPTION 'invalid purchase transition' USING ERRCODE='23514';
  END IF;
  IF OLD.state='FINALIZED' AND (NEW.finalized_version_id,NEW.finalized_at,NEW.review_hash,NEW.reviewed_revision)
    IS DISTINCT FROM (OLD.finalized_version_id,OLD.finalized_at,OLD.review_hash,OLD.reviewed_revision) THEN
   RAISE EXCEPTION 'base final is immutable' USING ERRCODE='23514';
  END IF;
  IF OLD.state='REVIEW' AND NEW.state='FINALIZED' AND (NEW.review_hash,NEW.reviewed_revision,NEW.source_version_id)
    IS DISTINCT FROM (OLD.review_hash,OLD.reviewed_revision,OLD.source_version_id) THEN
   RAISE EXCEPTION 'review changed' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchases_guard BEFORE INSERT OR UPDATE ON purchases FOR EACH ROW EXECUTE FUNCTION purchase_guard();
CREATE TRIGGER purchases_no_delete BEFORE DELETE ON purchases FOR EACH ROW EXECUTE FUNCTION purchase_immutable();

-- Immutable parents and children must be assembled in one transaction; later INSERTs
-- into a sealed snapshot are as invalid as UPDATE/DELETE. Caller-supplied xid is ignored.
CREATE FUNCTION purchase_seal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE parent_xid xid8;
BEGIN
 IF TG_TABLE_NAME IN ('purchase_source_versions','purchase_versions') THEN
  PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
  PERFORM 1 FROM purchases WHERE business_id=NEW.business_id AND id=NEW.purchase_id FOR UPDATE;
  NEW.sealed_transaction=pg_current_xact_id(); RETURN NEW;
 ELSIF TG_TABLE_NAME='purchase_source_entries' THEN
  SELECT sealed_transaction INTO parent_xid FROM purchase_source_versions WHERE business_id=NEW.business_id AND id=NEW.source_version_id;
 ELSE
  SELECT sealed_transaction INTO parent_xid FROM purchase_versions WHERE business_id=NEW.business_id AND id=NEW.version_id;
 END IF;
 IF parent_xid IS DISTINCT FROM pg_current_xact_id() THEN
  RAISE EXCEPTION 'snapshot already sealed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

CREATE FUNCTION purchase_check_actor() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE d weighing_devices; r TEXT;
BEGIN
 SELECT * INTO d FROM weighing_devices WHERE business_id=NEW.business_id AND id=NEW.device_id;
 IF d.user_id IS DISTINCT FROM NEW.user_id THEN RAISE EXCEPTION 'device/user mismatch' USING ERRCODE='23514'; END IF;
 IF TG_TABLE_NAME='purchase_device_grants' THEN
  SELECT role INTO r FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.user_id;
  IF r IS DISTINCT FROM NEW.issued_role OR d.revoked THEN RAISE EXCEPTION 'invalid elevated grant' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_grant_actor BEFORE INSERT OR UPDATE ON purchase_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_check_actor();
CREATE TRIGGER purchase_price_actor BEFORE INSERT ON purchase_price_versions FOR EACH ROW EXECUTE FUNCTION purchase_check_actor();
CREATE TRIGGER purchase_version_actor BEFORE INSERT ON purchase_versions FOR EACH ROW EXECUTE FUNCTION purchase_check_actor();

DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['purchase_source_versions','purchase_source_entries','purchase_price_segments','purchase_price_versions','purchase_versions','purchase_version_lines','purchase_version_entries'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION purchase_immutable()', t||'_immutable',t);
 END LOOP;
 FOREACH t IN ARRAY ARRAY['purchase_source_versions','purchase_source_entries','purchase_versions','purchase_version_lines','purchase_version_entries'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE INSERT ON %I FOR EACH ROW EXECUTE FUNCTION purchase_seal()',t||'_seal',t);
 END LOOP;
END $$;
