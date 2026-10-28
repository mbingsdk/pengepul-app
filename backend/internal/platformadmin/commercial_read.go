package platformadmin

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func hexDigest(b []byte) string { return hex.EncodeToString(b) }
func commercialCursor(resource, after string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(resource + ":" + after))
}
func commercialAfter(resource, cursor string) (string, error) {
	if cursor == "" {
		return "", nil
	}
	if len(cursor) > 512 {
		return "", ErrRequest
	}
	b, e := base64.RawURLEncoding.DecodeString(cursor)
	if e != nil || !strings.HasPrefix(string(b), resource+":") {
		return "", ErrRequest
	}
	after := strings.TrimPrefix(string(b), resource+":")
	if !canonicalID(after) || commercialCursor(resource, after) != cursor {
		return "", ErrRequest
	}
	return after, nil
}
func commercialReadAudit(ctx context.Context, tx pgx.Tx, grant, business string, publication bool) error {
	if publication {
		_, e := tx.Exec(ctx, `INSERT INTO platform_commercial_audit(action,plan_read_grant_id,reference) VALUES('publication.read',$1,'publication evidence read; no entitlement enforcement')`, grant)
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO platform_commercial_audit(action,directory_grant_id,business_id,reference) VALUES('subscription.read',$1,$2,'subscription interval and history read; enforcement off')`, grant, business)
	return e
}
func (s Store) PublicationEvidence(ctx context.Context, token, plan, version, cursor string, limit int) (PublicationPage, error) {
	var empty PublicationPage
	if !commercialVersion(plan, version, strings.Repeat("a", 64)) || limit < 1 || limit > 100 {
		return empty, ErrRequest
	}
	after, e := commercialAfter("proposal/"+plan+"/"+version, cursor)
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := planAuthorize(ctx, tx, token, PlanReadScope)
	if e != nil {
		return empty, e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_plan_versions WHERE plan_id=$1 AND version=$2::bigint)`, plan, version).Scan(&exists); e != nil {
		return empty, e
	}
	if !exists {
		return empty, ErrNotFound
	}
	out := PublicationPage{Proposals: []PublicationProposal{}, Offers: []PlanVersion{}, AccessExpiresAt: a.expiry}
	rows, e := tx.Query(ctx, `SELECT o.operation_id::text,o.plan_id::text,o.version::text,o.snapshot_hash,o.principal_id::text,o.recorded_at,p.expires_at,p.zero_price_confirmed,p.reason,g.revoked_at,g.expires_at,pub.operation_id::text,pub.proposal_id::text,pubo.recorded_at,statement_timestamp() FROM platform_plan_publication_proposals p JOIN platform_commercial_operations o ON o.operation_id=p.operation_id JOIN platform_commercial_grants g ON g.id=o.grant_id LEFT JOIN platform_plan_publications pub ON pub.plan_id=o.plan_id AND pub.version=o.version LEFT JOIN platform_commercial_operations pubo ON pubo.operation_id=pub.operation_id WHERE o.plan_id=$1 AND o.version=$2::bigint AND ($3='' OR o.operation_id>NULLIF($3,'')::uuid) ORDER BY o.operation_id LIMIT $4`, plan, version, after, limit+1)
	if e != nil {
		return empty, e
	}
	defer rows.Close()
	for rows.Next() {
		var p PublicationProposal
		var digest []byte
		var revoked, pubAt *time.Time
		var grantExpiry time.Time
		var pubID, pubProposal *string
		var observed time.Time
		if e = rows.Scan(&p.ID, &p.PlanID, &p.Version, &digest, &p.ProposerID, &p.RecordedAt, &p.ExpiresAt, &p.ZeroPriceConfirmed, &p.Reason, &revoked, &grantExpiry, &pubID, &pubProposal, &pubAt, &observed); e != nil {
			return empty, e
		}
		p.SnapshotDigest = hexDigest(digest)
		p.State = "PENDING"
		if !p.ExpiresAt.After(observed) || !grantExpiry.After(observed) {
			p.State = "EXPIRED"
		}
		if revoked != nil {
			p.State = "REVOKED"
		}
		if pubID != nil && pubAt != nil && pubProposal != nil {
			p.Publication = &PublicationRef{*pubID, pubAt.UTC()}
			p.State = "SUPERSEDED"
			if *pubProposal == p.ID {
				p.State = "PUBLISHED"
			}
		}
		p.RecordedAt = p.RecordedAt.UTC()
		p.ExpiresAt = p.ExpiresAt.UTC()
		out.Proposals = append(out.Proposals, p)
	}
	if e = rows.Err(); e != nil {
		return empty, e
	}
	rows.Close()
	if len(out.Proposals) > limit {
		out.Proposals = out.Proposals[:limit]
		out.NextCursor = commercialCursor("proposal/"+plan+"/"+version, out.Proposals[limit-1].ID)
	}
	if e = commercialReadAudit(ctx, tx, a.grant, "", true); e != nil {
		return empty, e
	}
	out.ObservedAt, e = finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return out, e
}
func (s Store) PublishedOffers(ctx context.Context, token, cursor string, limit int) (PublicationPage, error) {
	var empty PublicationPage
	if limit < 1 || limit > 100 {
		return empty, ErrRequest
	}
	after, e := commercialAfter("offers", cursor)
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := planAuthorize(ctx, tx, token, PlanReadScope)
	if e != nil {
		return empty, e
	}
	out := PublicationPage{Offers: []PlanVersion{}, Proposals: []PublicationProposal{}, AccessExpiresAt: a.expiry}
	cols := strings.Split(planColumns, ",")
	for i := range cols {
		cols[i] = "v." + cols[i]
	}
	rows, e := tx.Query(ctx, `SELECT `+strings.Join(cols, ",")+` FROM platform_plan_versions v JOIN platform_plan_publications p ON p.plan_id=v.plan_id AND p.version=v.version WHERE ($1='' OR p.operation_id>NULLIF($1,'')::uuid) ORDER BY p.operation_id LIMIT $2`, after, limit+1)
	if e != nil {
		return empty, e
	}
	defer rows.Close()
	for rows.Next() {
		p, e := scanPlan(rows)
		if e != nil {
			return empty, e
		}
		out.Offers = append(out.Offers, p.PlanVersion)
	}
	if e = rows.Err(); e != nil {
		return empty, e
	}
	rows.Close()
	if e = enrichPublications(ctx, tx, out.Offers); e != nil {
		return empty, e
	}
	if len(out.Offers) > limit {
		out.Offers = out.Offers[:limit]
		out.NextCursor = commercialCursor("offers", out.Offers[limit-1].Publication.OperationID)
	}
	if e = commercialReadAudit(ctx, tx, a.grant, "", true); e != nil {
		return empty, e
	}
	out.ObservedAt, e = finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return out, e
}
func (s Store) Subscription(ctx context.Context, token, business string) (SubscriptionPage, error) {
	var empty SubscriptionPage
	if !canonicalID(business) {
		return empty, ErrRequest
	}
	if !validToken(token) {
		return empty, ErrAccess
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := authorizeRead(ctx, tx, token)
	if e != nil {
		return empty, e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM businesses WHERE id=$1)`, business).Scan(&exists); e != nil {
		return empty, e
	}
	if !exists {
		return empty, ErrNotFound
	}
	out := SubscriptionPage{BusinessID: business, Status: "NOT_ASSIGNED", History: []CommercialReceipt{}, AccessExpiresAt: a.expiry}
	r, e := scanCommercial(tx.QueryRow(ctx, commercialReceiptSQL+` WHERE o.business_id=$1 AND o.kind='ASSIGN'`, business))
	if e == nil {
		out.History = append(out.History, r)
		p, e := scanPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM platform_plan_versions WHERE plan_id=$1 AND version=$2::bigint`, r.PlanID, r.Version))
		if e != nil {
			return empty, e
		}
		versions := []PlanVersion{p.PlanVersion}
		if e = enrichPublications(ctx, tx, versions); e != nil {
			return empty, e
		}
		if versions[0].Publication == nil || versions[0].Publication.OperationID != r.PublicationID || r.SnapshotDigest != versions[0].SnapshotDigest {
			return empty, ErrCommercialState
		}
		out.Offer = &versions[0]
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	if e = commercialReadAudit(ctx, tx, a.grant, business, false); e != nil {
		return empty, e
	}
	now, e := finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	out.ObservedAt = now
	if len(out.History) > 0 {
		r = out.History[0]
		if r.StartedAt == nil || r.EndsAt == nil {
			return empty, ErrCommercialState
		}
		out.Status = "ACTIVE"
		if now.Before(*r.StartedAt) {
			out.Status = "UNKNOWN"
		} else if !now.Before(*r.EndsAt) {
			out.Status = "EXPIRED"
		}
	}
	return out, nil
}
