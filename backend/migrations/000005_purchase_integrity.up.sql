-- Deferred cross-row guards: validate a complete immutable snapshot at COMMIT.
-- PostgreSQL NUMERIC is used only for exact intermediates, never floating point.
CREATE FUNCTION purchase_source_canonical(b UUID, v UUID) RETURNS TEXT LANGUAGE sql STABLE AS $$
 SELECT format('{"version":"weighing-source-v1","business_id":"%s","session_id":"%s","session_revision":%s,"supplier_id":"%s","entries":[%s]}',
 s.business_id,s.session_id,s.source_revision,p.supplier_id,
 coalesce((SELECT string_agg(replace(json_build_array(e.entry_id,e.correction_id,e.sequence_number,e.commodity_id,e.grade_id,e.preset_id,e.gross_grams,e.tare_grams,e.net_grams,e.status)::text, ', ', ','), ',' ORDER BY e.sequence_number)
 FROM purchase_source_entries e WHERE e.business_id=b AND e.source_version_id=v),''))
 FROM purchase_source_versions s JOIN purchases p ON p.business_id=s.business_id AND p.id=s.purchase_id
 WHERE s.business_id=b AND s.id=v
$$;

CREATE FUNCTION purchase_review_canonical(b UUID, v UUID) RETURNS TEXT LANGUAGE sql STABLE AS $$
 SELECT format('{"version":"purchase-review-v1","business_id":"%s","purchase_id":"%s","reviewed_revision":%s,"source_hash":"%s","rounding_policy_version":"%s","review_kind":"%s","adjustment_id":%s,"base_commercial_version_id":%s,"segments":[%s],"subtotal_rupiah":%s,"grand_total_rupiah":%s}',
 h.business_id,h.purchase_id,h.reviewed_revision,s.source_hash,h.rounding_policy,h.kind,
 coalesce(to_json(h.adjustment_id)::text,'null'),coalesce(to_json(h.prior_version_id)::text,'null'),
 coalesce((SELECT string_agg(replace(json_build_array(l.segment_id,g.commodity_id,g.grade_id,l.price_version_id,r.status,l.unit_price_rupiah_per_kg,
 (SELECT json_agg(e.entry_id ORDER BY e.entry_id) FROM purchase_version_entries e WHERE e.business_id=b AND e.version_id=v AND e.segment_id=l.segment_id),l.net_grams,l.subtotal_rupiah)::text, ', ', ','), ',' ORDER BY l.segment_id)
 FROM purchase_version_lines l JOIN purchase_price_segments g ON g.business_id=l.business_id AND g.id=l.segment_id
 JOIN purchase_price_versions r ON r.business_id=l.business_id AND r.id=l.price_version_id
 WHERE l.business_id=b AND l.version_id=v),''),h.subtotal_rupiah,h.grand_total_rupiah)
 FROM purchase_versions h JOIN purchase_source_versions s ON s.business_id=h.business_id AND s.id=h.source_version_id WHERE h.business_id=b AND h.id=v
$$;

CREATE FUNCTION purchase_validate_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE p purchases; s weighing_sessions; n BIGINT; total NUMERIC;
BEGIN
 SELECT * INTO p FROM purchases WHERE business_id=NEW.business_id AND id=NEW.purchase_id;
 SELECT * INTO s FROM weighing_sessions WHERE business_id=NEW.business_id AND id=NEW.session_id FOR UPDATE;
 IF s.state IS DISTINCT FROM 'FINALIZED' OR NEW.session_id<>p.weighing_session_id OR NEW.source_revision<>s.revision THEN
  RAISE EXCEPTION 'source must be current finalized weighing' USING ERRCODE='23514';
 END IF;
 SELECT count(*) INTO n FROM weighing_entries WHERE business_id=NEW.business_id AND session_id=NEW.session_id;
 IF n<>NEW.entry_count OR n<>(SELECT count(*) FROM purchase_source_entries WHERE business_id=NEW.business_id AND source_version_id=NEW.id) THEN
  RAISE EXCEPTION 'incomplete source manifest' USING ERRCODE='23514';
 END IF;
 IF EXISTS (
  SELECT 1 FROM purchase_source_entries e JOIN weighing_entries w ON w.business_id=e.business_id AND w.id=e.entry_id
  LEFT JOIN LATERAL (SELECT * FROM weighing_corrections c WHERE c.business_id=w.business_id AND c.entry_id=w.id AND c.revision<=NEW.source_revision ORDER BY c.revision DESC LIMIT 1) c ON true
  WHERE e.business_id=NEW.business_id AND e.source_version_id=NEW.id AND
  (e.sequence_number,e.correction_id,e.commodity_id,e.grade_id,e.preset_id,e.gross_grams,e.tare_grams,e.net_grams,e.status)
  IS DISTINCT FROM
  (w.sequence_number,c.id,coalesce(c.commodity_id,w.commodity_id),coalesce(c.grade_id,w.grade_id),CASE WHEN c.id IS NULL THEN w.preset_id ELSE c.preset_id END,
   coalesce(c.gross_weight_grams,w.gross_weight_grams),coalesce(c.tare_weight_grams,w.tare_weight_grams),coalesce(c.net_weight_grams,w.net_weight_grams),coalesce(c.status,'ACTIVE'))
 ) THEN RAISE EXCEPTION 'source differs from effective weighing' USING ERRCODE='23514'; END IF;
 SELECT coalesce(sum(net_grams),0) INTO total FROM purchase_source_entries WHERE business_id=NEW.business_id AND source_version_id=NEW.id AND status='ACTIVE';
 IF total>9223372036854775807 OR NEW.source_hash<>encode(sha256(convert_to(purchase_source_canonical(NEW.business_id,NEW.id),'UTF8')),'hex') THEN
  RAISE EXCEPTION 'invalid source total/hash' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER purchase_source_complete AFTER INSERT ON purchase_source_versions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION purchase_validate_source();

CREATE FUNCTION purchase_validate_version() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE p purchases; src purchase_source_versions; prev purchase_versions; total NUMERIC; active_count BIGINT;
BEGIN
 SELECT * INTO p FROM purchases WHERE business_id=NEW.business_id AND id=NEW.purchase_id;
 SELECT * INTO src FROM purchase_source_versions WHERE business_id=NEW.business_id AND id=NEW.source_version_id;
 IF p.state<>'FINALIZED' OR p.latest_version_id IS DISTINCT FROM NEW.id OR src.source_revision<>(SELECT revision FROM weighing_sessions WHERE business_id=NEW.business_id AND id=p.weighing_session_id) THEN
  RAISE EXCEPTION 'finalization requires current source' USING ERRCODE='23514';
 END IF;
 IF NEW.kind='BASE_FINAL' THEN
  IF p.finalized_version_id<>NEW.id OR NEW.review_hash<>p.review_hash OR NEW.reviewed_revision<>p.reviewed_revision THEN
   RAISE EXCEPTION 'base review mismatch' USING ERRCODE='23514';
  END IF;
 ELSE
  SELECT * INTO prev FROM purchase_versions WHERE business_id=NEW.business_id AND id=NEW.prior_version_id;
  IF prev.reviewed_revision>=NEW.reviewed_revision OR NEW.delta_rupiah::numeric<>NEW.grand_total_rupiah::numeric-prev.grand_total_rupiah THEN
   RAISE EXCEPTION 'invalid adjustment chain/delta' USING ERRCODE='23514';
  END IF;
 END IF;
 SELECT count(*) INTO active_count FROM purchase_source_entries WHERE business_id=NEW.business_id AND source_version_id=NEW.source_version_id AND status='ACTIVE';
 IF active_count<>(SELECT count(*) FROM purchase_version_entries WHERE business_id=NEW.business_id AND version_id=NEW.id) THEN
  RAISE EXCEPTION 'incomplete priced membership' USING ERRCODE='23514';
 END IF;
 IF EXISTS (SELECT 1 FROM purchase_version_entries e
  JOIN purchase_source_entries s ON s.business_id=e.business_id AND s.source_version_id=e.source_version_id AND s.entry_id=e.entry_id
  JOIN purchase_price_segments g ON g.business_id=e.business_id AND g.id=e.segment_id
  WHERE e.business_id=NEW.business_id AND e.version_id=NEW.id AND (s.status<>'ACTIVE' OR (s.commodity_id,s.grade_id) IS DISTINCT FROM (g.commodity_id,g.grade_id))) THEN
  RAISE EXCEPTION 'invalid line membership/category' USING ERRCODE='23514';
 END IF;
 IF EXISTS (SELECT 1 FROM purchase_version_lines l JOIN purchase_price_versions r ON r.business_id=l.business_id AND r.id=l.price_version_id
  LEFT JOIN LATERAL (SELECT count(*) AS n,sum(s.net_grams) AS grams FROM purchase_version_entries e JOIN purchase_source_entries s ON s.business_id=e.business_id AND s.source_version_id=e.source_version_id AND s.entry_id=e.entry_id
   WHERE e.business_id=l.business_id AND e.version_id=l.version_id AND e.segment_id=l.segment_id) a ON true
  WHERE l.business_id=NEW.business_id AND l.version_id=NEW.id AND (r.status<>'FINAL' OR l.unit_price_rupiah_per_kg IS DISTINCT FROM r.unit_price_rupiah_per_kg OR l.package_count<>a.n OR l.net_grams IS DISTINCT FROM a.grams)) THEN
  RAISE EXCEPTION 'invalid final price/line sum' USING ERRCODE='23514';
 END IF;
 SELECT coalesce(sum(subtotal_rupiah),0) INTO total FROM purchase_version_lines WHERE business_id=NEW.business_id AND version_id=NEW.id;
 IF total<>NEW.grand_total_rupiah OR NEW.review_hash<>encode(sha256(convert_to(purchase_review_canonical(NEW.business_id,NEW.id),'UTF8')),'hex') THEN
  RAISE EXCEPTION 'invalid total/review digest' USING ERRCODE='23514';
 END IF;
 IF NEW.kind='BASE_FINAL' AND (SELECT coalesce(sum(net_grams),0) FROM purchase_version_lines WHERE business_id=NEW.business_id AND version_id=NEW.id)<=0 THEN
  RAISE EXCEPTION 'initial purchase needs positive weight' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER purchase_version_complete AFTER INSERT ON purchase_versions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION purchase_validate_version();

CREATE FUNCTION purchase_validate_header() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE p purchases; src purchase_source_versions; latest purchase_versions;
BEGIN
 -- Read final transaction state, not an intermediate NEW queued by an earlier edit.
 SELECT * INTO p FROM purchases WHERE business_id=NEW.business_id AND id=NEW.id;
 SELECT * INTO src FROM purchase_source_versions WHERE business_id=p.business_id AND id=p.source_version_id;
 IF TG_OP='INSERT' AND (SELECT coalesce(sum(net_grams),0) FROM purchase_source_entries WHERE business_id=p.business_id AND source_version_id=NEW.source_version_id AND status='ACTIVE')<=0 THEN
  RAISE EXCEPTION 'initial purchase needs positive source' USING ERRCODE='23514';
 END IF;
 IF p.state='REVIEW' AND src.source_revision<>(SELECT revision FROM weighing_sessions WHERE business_id=p.business_id AND id=p.weighing_session_id) THEN
  RAISE EXCEPTION 'stale source review' USING ERRCODE='23514';
 END IF;
 IF p.state='FINALIZED' THEN
  SELECT * INTO latest FROM purchase_versions WHERE business_id=p.business_id AND purchase_id=p.id ORDER BY reviewed_revision DESC LIMIT 1;
  IF latest.id IS DISTINCT FROM p.latest_version_id OR latest.source_version_id IS DISTINCT FROM p.source_version_id OR latest.reviewed_revision>=p.revision THEN
   RAISE EXCEPTION 'invalid latest commercial version' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER purchase_header_complete AFTER INSERT OR UPDATE ON purchases DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION purchase_validate_header();
