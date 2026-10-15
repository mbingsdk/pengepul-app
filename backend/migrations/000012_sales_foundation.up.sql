-- Commercial preparation only. No FINALIZED state, stock or receivable posting.
CREATE TABLE sales_customers (
 business_id UUID NOT NULL REFERENCES businesses(id), id UUID NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 PRIMARY KEY(business_id,id)
);
CREATE TABLE sales_customer_versions (
 business_id UUID NOT NULL, customer_id UUID NOT NULL, revision BIGINT NOT NULL CHECK(revision>0),
 operation_id UUID NOT NULL CHECK(operation_id<>'00000000-0000-0000-0000-000000000000'),
 name TEXT NOT NULL CHECK(name ~ '[^[:space:]]' AND octet_length(name)<=500),
 phone TEXT CHECK(phone IS NULL OR (phone ~ '[^[:space:]]' AND octet_length(phone)<=100)),
 address TEXT NOT NULL CHECK(octet_length(address)<=4000), notes TEXT NOT NULL CHECK(octet_length(notes)<=4000), active BOOLEAN NOT NULL,
 actor_id UUID NOT NULL, reason TEXT NOT NULL CHECK(reason ~ '[^[:space:]]' AND octet_length(reason)<=1000),
 request_hash TEXT NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'), created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,customer_id,revision), UNIQUE(business_id,operation_id),
 FOREIGN KEY(business_id,customer_id) REFERENCES sales_customers(business_id,id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE sales (
 business_id UUID NOT NULL REFERENCES businesses(id), id UUID NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 PRIMARY KEY(business_id,id)
);
CREATE TABLE sales_drafts (
 business_id UUID NOT NULL, sale_id UUID NOT NULL, revision BIGINT NOT NULL CHECK(revision>0), customer_id UUID NOT NULL,
 operation_id UUID NOT NULL CHECK(operation_id<>'00000000-0000-0000-0000-000000000000'), actor_id UUID NOT NULL,
 reason TEXT NOT NULL CHECK(reason ~ '[^[:space:]]' AND octet_length(reason)<=1000),
 request_hash TEXT NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(), created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,sale_id,revision), UNIQUE(business_id,operation_id),
 FOREIGN KEY(business_id,sale_id) REFERENCES sales(business_id,id),
 FOREIGN KEY(business_id,customer_id) REFERENCES sales_customers(business_id,id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE sales_draft_segments (
 business_id UUID NOT NULL, sale_id UUID NOT NULL, draft_revision BIGINT NOT NULL, id UUID NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 commodity_id UUID NOT NULL, grade_id UUID NOT NULL, grams BIGINT NOT NULL CHECK(grams>0),
 rupiah_per_kg BIGINT CHECK(rupiah_per_kg>=0), zero_confirmed BOOLEAN NOT NULL, zero_reason TEXT NOT NULL CHECK(octet_length(zero_reason)<=1000),
 PRIMARY KEY(business_id,sale_id,draft_revision,id),
 FOREIGN KEY(business_id,sale_id,draft_revision) REFERENCES sales_drafts(business_id,sale_id,revision),
 FOREIGN KEY(business_id,grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id),
 CHECK(rupiah_per_kg IS DISTINCT FROM 0 OR (zero_confirmed AND zero_reason ~ '[^[:space:]]')),
 CHECK(rupiah_per_kg IS NOT DISTINCT FROM 0 OR (NOT zero_confirmed AND zero_reason=''))
);
CREATE TABLE sales_reviews (
 business_id UUID NOT NULL, id UUID NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'), sale_id UUID NOT NULL,
 draft_revision BIGINT NOT NULL, customer_id UUID NOT NULL, customer_revision BIGINT NOT NULL, actor_id UUID NOT NULL,
 canonical TEXT NOT NULL, review_hash TEXT NOT NULL CHECK(review_hash ~ '^[0-9a-f]{64}$'),
 subtotal_rupiah BIGINT NOT NULL CHECK(subtotal_rupiah>=0), grand_total_rupiah BIGINT NOT NULL CHECK(grand_total_rupiah=subtotal_rupiah),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,id),
 FOREIGN KEY(business_id,sale_id,draft_revision) REFERENCES sales_drafts(business_id,sale_id,revision),
 FOREIGN KEY(business_id,customer_id,customer_revision) REFERENCES sales_customer_versions(business_id,customer_id,revision),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);

CREATE FUNCTION sales_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 RAISE EXCEPTION 'sales commercial history is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['sales_customers','sales_customer_versions','sales','sales_drafts','sales_draft_segments','sales_reviews'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION sales_immutable()',t||'_immutable',t);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION sales_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;

-- Internal entry points must supply a verified actor; no bearer/grant is inferred.
CREATE FUNCTION sales_lock(b UUID, actor UUID) RETURNS void LANGUAGE plpgsql AS $$
DECLARE r TEXT;
BEGIN
 PERFORM 1 FROM businesses WHERE id=b FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown business' USING ERRCODE='23503'; END IF;
 SELECT role INTO r FROM memberships WHERE business_id=b AND user_id=actor FOR SHARE;
 IF NOT FOUND OR r NOT IN ('OWNER','ADMIN') THEN RAISE EXCEPTION 'sales actor denied' USING ERRCODE='42501'; END IF;
END $$;
CREATE FUNCTION sales_revision_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE prior BIGINT;
BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.actor_id);
 IF TG_TABLE_NAME='sales_customer_versions' THEN
  SELECT coalesce(max(revision),0) INTO prior FROM sales_customer_versions WHERE business_id=NEW.business_id AND customer_id=NEW.customer_id;
 ELSE
  SELECT coalesce(max(revision),0) INTO prior FROM sales_drafts WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id;
  IF NOT coalesce((SELECT active FROM sales_customer_versions WHERE business_id=NEW.business_id AND customer_id=NEW.customer_id ORDER BY revision DESC LIMIT 1),false) THEN
   RAISE EXCEPTION 'missing or inactive customer' USING ERRCODE='23503';
  END IF;
  NEW.sealed_transaction=pg_current_xact_id();
 END IF;
 IF NEW.revision::numeric<>prior::numeric+1 THEN RAISE EXCEPTION 'stale revision' USING ERRCODE='23514'; END IF;
 NEW.created_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER sales_customer_revision BEFORE INSERT ON sales_customer_versions FOR EACH ROW EXECUTE FUNCTION sales_revision_guard();
CREATE TRIGGER sales_draft_revision BEFORE INSERT ON sales_drafts FOR EACH ROW EXECUTE FUNCTION sales_revision_guard();
CREATE FUNCTION sales_segment_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM sales_drafts WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id AND revision=NEW.draft_revision AND sealed_transaction=pg_current_xact_id())
  OR EXISTS(SELECT 1 FROM sales_reviews WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id AND draft_revision=NEW.draft_revision) THEN
  RAISE EXCEPTION 'draft snapshot sealed' USING ERRCODE='23514'; END IF;
 IF NOT EXISTS(SELECT 1 FROM weighing_catalog g JOIN weighing_catalog c ON (c.business_id,c.id)=(g.business_id,g.parent_id)
  WHERE g.business_id=NEW.business_id AND g.id=NEW.grade_id AND g.parent_id=NEW.commodity_id AND g.kind='GRADE' AND c.kind='COMMODITY') THEN
  RAISE EXCEPTION 'foreign or invalid commodity/grade' USING ERRCODE='23503'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER sales_segment_guard BEFORE INSERT ON sales_draft_segments FOR EACH ROW EXECUTE FUNCTION sales_segment_guard();

-- Versioned UTF-8 canonical text, shared with Go; free text is hex encoded.
CREATE FUNCTION sales_review_document(b UUID, s UUID, rev BIGINT) RETURNS TABLE(canonical TEXT,total BIGINT,customer_id UUID,customer_revision BIGINT)
LANGUAGE plpgsql AS $$
DECLARE d sales_drafts%ROWTYPE; c sales_customer_versions%ROWTYPE; l sales_draft_segments%ROWTYPE;
 doc TEXT; amount NUMERIC; sum_amount NUMERIC=0; sum_grams NUMERIC=0; count_lines INT=0;
BEGIN
 SELECT * INTO STRICT d FROM sales_drafts WHERE business_id=b AND sale_id=s AND revision=rev;
 SELECT * INTO STRICT c FROM sales_customer_versions v WHERE v.business_id=b AND v.customer_id=d.customer_id ORDER BY v.revision DESC LIMIT 1;
 IF NOT c.active THEN RAISE EXCEPTION 'inactive customer' USING ERRCODE='23514'; END IF;
 doc='sales-review-v1'||E'\n'||b||E'\n'||s||E'\n'||rev||E'\n'||c.customer_id||E'\n'||c.revision||E'\n'||
  encode(convert_to(c.name,'UTF8'),'hex')||E'\n'||CASE WHEN c.phone IS NULL THEN '-' ELSE encode(convert_to(c.phone,'UTF8'),'hex') END||E'\n'||
  encode(convert_to(c.address,'UTF8'),'hex')||E'\n'||encode(convert_to(c.notes,'UTF8'),'hex')||E'\nIDR_PER_SEGMENT_HALF_UP_V1\n';
 FOR l IN SELECT * FROM sales_draft_segments WHERE business_id=b AND sale_id=s AND draft_revision=rev ORDER BY id LOOP
  IF l.rupiah_per_kg IS NULL THEN RAISE EXCEPTION 'unpriced sale' USING ERRCODE='23514'; END IF;
  amount=div(l.grams::numeric*l.rupiah_per_kg+500,1000); PERFORM amount::bigint;
  sum_amount=sum_amount+amount; sum_grams=sum_grams+l.grams; count_lines=count_lines+1;
  doc=doc||l.id||'|'||l.commodity_id||'|'||l.grade_id||'|'||l.grams||'|'||l.rupiah_per_kg||'|'||l.zero_confirmed::int||'|'||encode(convert_to(l.zero_reason,'UTF8'),'hex')||'|'||amount||E'\n';
 END LOOP;
 IF count_lines=0 THEN RAISE EXCEPTION 'empty sale' USING ERRCODE='23514'; END IF;
 PERFORM sum_grams::bigint; total=sum_amount::bigint;
 canonical=doc||'TOTAL|'||total||E'\n'; customer_id=c.customer_id;customer_revision=c.revision; RETURN NEXT;
END $$;
CREATE FUNCTION sales_review_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE expected RECORD;
BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.actor_id);
 IF NEW.draft_revision IS DISTINCT FROM (SELECT max(revision) FROM sales_drafts WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id) THEN
  RAISE EXCEPTION 'stale review' USING ERRCODE='23514'; END IF;
 SELECT * INTO STRICT expected FROM sales_review_document(NEW.business_id,NEW.sale_id,NEW.draft_revision);
 IF (NEW.canonical,NEW.review_hash,NEW.customer_id,NEW.customer_revision,NEW.subtotal_rupiah,NEW.grand_total_rupiah) IS DISTINCT FROM
  (expected.canonical,encode(sha256(convert_to(expected.canonical,'UTF8')),'hex'),expected.customer_id,expected.customer_revision,expected.total,expected.total) THEN
  RAISE EXCEPTION 'review differs from current commercial snapshot' USING ERRCODE='23514'; END IF;
 NEW.created_at=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER sales_review_guard BEFORE INSERT ON sales_reviews FOR EACH ROW EXECUTE FUNCTION sales_review_guard();
