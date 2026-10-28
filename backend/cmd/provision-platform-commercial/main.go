// Trusted pilot identity enrollment; bearers are written only to a private file.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"lame.local/backend/internal/platform/database"
	"lame.local/backend/internal/platform/privatefile"
	"lame.local/backend/internal/platformadmin"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	var r platformadmin.CommercialGrantRequest
	flag.StringVar(&r.Action, "action", "", "issue or revoke")
	flag.StringVar(&r.PrincipalID, "principal-id", "", "Existing verified person UUID (issue)")
	flag.StringVar(&r.GrantID, "grant-id", "", "Commercial grant UUID (revoke)")
	flag.StringVar(&r.Scope, "scope", "", "Explicit platform.plan_publication.propose / platform.plan_publication.approve / platform.subscriptions.assign")
	flag.StringVar(&r.RegisteredBy, "registered-by", "", "Accountable trusted enrollment administrator")
	flag.StringVar(&r.Evidence, "evidence", "", "Verified identity/issuance/revocation ticket; not a proposal approval")
	expiry := flag.String("expires-at", "", "Explicit RFC3339 expiry (issue)")
	output := flag.String("output", "", "New private credential file (issue)")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if r.Action == "issue" {
		t, e := time.Parse(time.RFC3339, *expiry)
		if e != nil {
			return errors.New("explicit expiry required")
		}
		r.ExpiresAt = t
		hours, e := strconv.Atoi(os.Getenv("PLATFORM_PILOT_MAX_GRANT_HOURS"))
		if e != nil || hours < 1 || hours > 8 {
			return errors.New("explicit approved PLATFORM_PILOT_MAX_GRANT_HOURS (1..8) required")
		}
		r.MaximumDuration = time.Duration(hours) * time.Hour
		if *output == "" {
			return errors.New("private output required")
		}
	} else if r.Action != "revoke" || *output != "" || *expiry != "" {
		return errors.New("invalid action arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, e := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return e
	}
	defer pool.Close()
	var f *os.File
	attemptedCommit := false
	if r.Action == "issue" {
		f, e = privatefile.Create(*output)
		if e != nil {
			return e
		}
		defer func() {
			_ = f.Close()
			if !attemptedCommit {
				_ = os.Remove(*output)
			}
		}()
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	credential, e := platformadmin.CommercialProvision(ctx, tx, r)
	if e != nil {
		return errors.New("commercial enrollment rejected; verify registered person, scope, expiry and evidence")
	}
	if f != nil {
		if e = json.NewEncoder(f).Encode(credential); e != nil {
			return errors.New("private credential write failed")
		}
		if e = f.Sync(); e != nil {
			return errors.New("private credential sync failed")
		}
	}
	attemptedCommit = true
	if e = tx.Commit(ctx); e != nil {
		return errors.New("commit outcome uncertain; retain private output and reconcile before retrying")
	}
	fmt.Println("Commercial grant operation accepted. No publication or subscription has been created.")
	return nil
}
