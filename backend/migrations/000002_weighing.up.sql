CREATE TABLE weighing_devices (
    business_id UUID NOT NULL,
    id UUID NOT NULL,
    user_id UUID NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    revoked BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (business_id, id),
    FOREIGN KEY (business_id, user_id) REFERENCES memberships(business_id, user_id)
);

CREATE TABLE weighing_catalog (
    business_id UUID NOT NULL REFERENCES businesses(id),
    id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('SUPPLIER','COMMODITY','GRADE','PRESET')),
    parent_id UUID,
    parent_kind TEXT GENERATED ALWAYS AS (CASE WHEN kind='GRADE' THEN 'COMMODITY'::text END) STORED,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 160),
    code TEXT NOT NULL DEFAULT '' CHECK (length(code) <= 40),
    phone TEXT NOT NULL DEFAULT '' CHECK (length(phone) <= 40),
    address TEXT NOT NULL DEFAULT '' CHECK (length(address) <= 500),
    note TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 1000),
    active BOOLEAN NOT NULL DEFAULT true,
    sort_order INTEGER NOT NULL DEFAULT 0,
    tare_weight_grams BIGINT NOT NULL DEFAULT 0 CHECK (tare_weight_grams >= 0),
    revision BIGINT NOT NULL CHECK (revision > 0),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (business_id,id),
    UNIQUE (business_id,id,kind),
    UNIQUE (business_id,id,parent_id),
    CHECK ((kind='GRADE') = (parent_id IS NOT NULL)),
    CHECK (kind='PRESET' OR tare_weight_grams=0),
    FOREIGN KEY (business_id,parent_id,parent_kind) REFERENCES weighing_catalog(business_id,id,kind)
);
CREATE INDEX weighing_catalog_search ON weighing_catalog(business_id,kind,active,sort_order,name);

CREATE TABLE weighing_sessions (
    business_id UUID NOT NULL,
    id UUID NOT NULL,
    supplier_id UUID NOT NULL,
    supplier_kind TEXT GENERATED ALWAYS AS ('SUPPLIER'::text) STORED,
    user_id UUID NOT NULL,
    device_id UUID NOT NULL,
    expected_count INTEGER CHECK (expected_count BETWEEN 1 AND 10000),
    state TEXT NOT NULL CHECK (state IN ('DRAFT','IN_PROGRESS','REVIEW','FINALIZED','CANCELED')),
    notes TEXT NOT NULL DEFAULT '' CHECK (length(notes)<=1000),
    revision BIGINT NOT NULL CHECK (revision > 0),
    started_at TIMESTAMPTZ NOT NULL,
    finalized_at TIMESTAMPTZ,
    PRIMARY KEY (business_id,id),
    CHECK ((state='FINALIZED') = (finalized_at IS NOT NULL)),
    FOREIGN KEY (business_id,supplier_id,supplier_kind) REFERENCES weighing_catalog(business_id,id,kind),
    FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id),
    FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id)
);
CREATE INDEX weighing_sessions_history ON weighing_sessions(business_id,started_at DESC,id);

CREATE TABLE weighing_entries (
    business_id UUID NOT NULL,
    id UUID NOT NULL,
    session_id UUID NOT NULL,
    sequence_number INTEGER NOT NULL CHECK (sequence_number BETWEEN 1 AND 10000),
    commodity_id UUID NOT NULL,
    grade_id UUID NOT NULL,
    preset_id UUID,
    preset_kind TEXT GENERATED ALWAYS AS ('PRESET'::text) STORED,
    gross_weight_grams BIGINT NOT NULL CHECK (gross_weight_grams >= 0),
    tare_weight_grams BIGINT NOT NULL CHECK (tare_weight_grams >= 0 AND tare_weight_grams <= gross_weight_grams),
    net_weight_grams BIGINT NOT NULL CHECK (net_weight_grams = gross_weight_grams - tare_weight_grams),
    user_id UUID NOT NULL,
    device_id UUID NOT NULL,
    captured_at TIMESTAMPTZ NOT NULL,
    revision BIGINT NOT NULL CHECK (revision > 0),
    PRIMARY KEY (business_id,id),
    UNIQUE (business_id,session_id,id),
    UNIQUE (business_id,session_id,sequence_number),
    FOREIGN KEY (business_id,session_id) REFERENCES weighing_sessions(business_id,id),
    FOREIGN KEY (business_id,grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id),
    FOREIGN KEY (business_id,preset_id,preset_kind) REFERENCES weighing_catalog(business_id,id,kind),
    FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id),
    FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id)
);

CREATE TABLE weighing_corrections (
    business_id UUID NOT NULL,
    id UUID NOT NULL,
    session_id UUID NOT NULL,
    entry_id UUID NOT NULL,
    commodity_id UUID NOT NULL,
    grade_id UUID NOT NULL,
    preset_id UUID,
    preset_kind TEXT GENERATED ALWAYS AS ('PRESET'::text) STORED,
    gross_weight_grams BIGINT NOT NULL CHECK (gross_weight_grams>=0),
    tare_weight_grams BIGINT NOT NULL CHECK (tare_weight_grams>=0 AND tare_weight_grams<=gross_weight_grams),
    net_weight_grams BIGINT NOT NULL CHECK (net_weight_grams=gross_weight_grams-tare_weight_grams),
    status TEXT NOT NULL CHECK (status IN ('ACTIVE','CANCELED')),
    reason TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
    user_id UUID NOT NULL,
    device_id UUID NOT NULL,
    captured_at TIMESTAMPTZ NOT NULL,
    revision BIGINT NOT NULL CHECK (revision>0),
    PRIMARY KEY (business_id,id),
    UNIQUE (business_id,session_id,revision),
    FOREIGN KEY (business_id,session_id,entry_id) REFERENCES weighing_entries(business_id,session_id,id),
    FOREIGN KEY (business_id,grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id),
    FOREIGN KEY (business_id,preset_id,preset_kind) REFERENCES weighing_catalog(business_id,id,kind),
    FOREIGN KEY (business_id,user_id) REFERENCES memberships(business_id,user_id),
    FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id)
);
CREATE INDEX weighing_corrections_effective ON weighing_corrections(business_id,entry_id,revision DESC);

CREATE TABLE weighing_operations (
    business_id UUID NOT NULL,
    operation_id UUID NOT NULL,
    device_id UUID NOT NULL,
    request_hash BYTEA NOT NULL CHECK (octet_length(request_hash)=32),
    result JSONB NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (business_id,operation_id),
    FOREIGN KEY (business_id,device_id) REFERENCES weighing_devices(business_id,id)
);

CREATE FUNCTION weighing_reject_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'weighing audit records are immutable' USING ERRCODE='23514';
END $$;
CREATE TRIGGER weighing_entries_immutable BEFORE UPDATE OR DELETE ON weighing_entries
    FOR EACH ROW EXECUTE FUNCTION weighing_reject_rewrite();
CREATE TRIGGER weighing_corrections_immutable BEFORE UPDATE OR DELETE ON weighing_corrections
    FOR EACH ROW EXECUTE FUNCTION weighing_reject_rewrite();
CREATE TRIGGER weighing_operations_immutable BEFORE UPDATE OR DELETE ON weighing_operations
    FOR EACH ROW EXECUTE FUNCTION weighing_reject_rewrite();

CREATE FUNCTION weighing_protect_session() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state IN ('FINALIZED','CANCELED') AND
       (NEW.state,NEW.supplier_id,NEW.device_id,NEW.user_id,NEW.expected_count,NEW.notes,NEW.started_at,NEW.finalized_at)
       IS DISTINCT FROM
       (OLD.state,OLD.supplier_id,OLD.device_id,OLD.user_id,OLD.expected_count,OLD.notes,OLD.started_at,OLD.finalized_at) THEN
        RAISE EXCEPTION 'closed weighing session is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER weighing_sessions_guard BEFORE UPDATE ON weighing_sessions
    FOR EACH ROW EXECUTE FUNCTION weighing_protect_session();
