// Operator-only enrollment, never an HTTP endpoint. Approval is verified out of band.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"lame.local/backend/internal/platform/database"
	"lame.local/backend/internal/platform/privatefile"
	"lame.local/backend/internal/supplierfinance"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	var r supplierfinance.GrantRequest
	flag.StringVar(&r.Action, "action", "", "issue or revoke")
	flag.StringVar(&r.BusinessID, "business-id", "", "Verified existing business UUID")
	flag.StringVar(&r.UserID, "user-id", "", "Existing verified OWNER/ADMIN user UUID")
	flag.StringVar(&r.Role, "role", "", "Explicit OWNER or ADMIN")
	flag.StringVar(&r.DeviceID, "device-id", "", "Previously granted finance device; revoke only")
	flag.StringVar(&r.Operator, "operator", "", "Accountable operator reference")
	flag.StringVar(&r.Approval, "approval", "", "Independent owner verification/delegation reference")
	flag.StringVar(&r.Reason, "reason", "", "Required enrollment or access-change reason")
	expiry := flag.String("expires-at", "", "Explicit RFC3339 expiry, issue only")
	output := flag.String("output", "", "New private credential file; issue only")
	capabilities := flag.String("capabilities", "", "Explicit comma-separated finance.read,payment.record,advance.record,advance.apply scopes")
	flag.Parse()
	if *capabilities != "" {
		r.Capabilities = strings.Split(*capabilities, ",")
	}
	if r.Action != "revoke" {
		t, e := time.Parse(time.RFC3339, *expiry)
		if e != nil {
			return errors.New("explicit expires-at required")
		}
		r.ExpiresAt = t
		hours, e := strconv.Atoi(os.Getenv("FINANCE_PILOT_MAX_GRANT_HOURS"))
		if e != nil || hours < 1 || hours > 720 {
			return errors.New("set approved FINANCE_PILOT_MAX_GRANT_HOURS (1..720); no default policy")
		}
		r.MaximumDuration = time.Duration(hours) * time.Hour
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, e := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return e
	}
	defer pool.Close()
	var file *os.File
	attemptedCommit := false
	if r.Action == "issue" {
		if *output == "" {
			return errors.New("explicit output file required")
		}
		file, e = privatefile.Create(*output)
		if e != nil {
			return e
		}
		defer func() {
			_ = file.Close()
			if !attemptedCommit {
				_ = os.Remove(*output)
			}
		}()
	} else if *output != "" {
		return errors.New("output is only valid for initial issuance")
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	credential, e := supplierfinance.Provision(ctx, tx, r)
	if e != nil {
		return errors.New("provisioning rejected; verify scoped identity, role, expiry and approval")
	}
	if file != nil {
		if e = json.NewEncoder(file).Encode(credential); e != nil {
			return e
		}
		if e = file.Sync(); e != nil {
			return e
		}
	}
	attemptedCommit = true
	if e = tx.Commit(ctx); e != nil {
		return errors.New("commit outcome requires operator reconciliation; retain private output and inspect grant before retrying")
	}
	fmt.Println("Supplier finance access operation accepted. No credential is printed; verify the private output locally.")
	return nil
}
