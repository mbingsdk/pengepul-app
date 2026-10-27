// Explicit, out-of-band pilot enrollment. Never prints a bearer.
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
	var r platformadmin.GrantRequest
	flag.StringVar(&r.Action, "action", "", "issue or revoke")
	flag.StringVar(&r.OperatorID, "operator-id", "", "Verified platform operator UUID (issue only; not a tenant user)")
	flag.StringVar(&r.OperatorReference, "operator", "", "Accountable platform operator reference")
	flag.StringVar(&r.GrantID, "grant-id", "", "Grant UUID to revoke")
	flag.StringVar(&r.Scope, "scope", "", "Explicit platform.tenants.read (issue only)")
	flag.StringVar(&r.ApprovedBy, "approved-by", "", "Independent approving administrator reference")
	flag.StringVar(&r.Approval, "approval", "", "Verified approval ticket")
	flag.StringVar(&r.Reason, "reason", "", "Required reason")
	expiry := flag.String("expires-at", "", "Explicit RFC3339 expiry")
	output := flag.String("output", "", "New private credential file (issue only)")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if r.Action == "issue" {
		t, e := time.Parse(time.RFC3339, *expiry)
		if e != nil {
			return errors.New("explicit expires-at required")
		}
		r.ExpiresAt = t
		hours, e := strconv.Atoi(os.Getenv("PLATFORM_PILOT_MAX_GRANT_HOURS"))
		if e != nil || hours < 1 || hours > 8 {
			return errors.New("set approved PLATFORM_PILOT_MAX_GRANT_HOURS (1..8), no default")
		}
		r.MaximumDuration = time.Duration(hours) * time.Hour
		if *output == "" {
			return errors.New("private output required")
		}
	} else if r.Action != "revoke" || *output != "" || *expiry != "" {
		return errors.New("invalid action or revoke arguments")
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
	credential, e := platformadmin.Provision(ctx, tx, r)
	if e != nil {
		return errors.New("provisioning rejected; verify platform identity, approval, scope and expiry")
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
		return errors.New("commit outcome uncertain; retain private file and reconcile grant before retrying")
	}
	fmt.Println("Platform access operation accepted. Credential is only in the private output file.")
	return nil
}
