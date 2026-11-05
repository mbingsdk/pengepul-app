// provision-account-device delivers a fresh, explicitly approved module grant
// only to a registered account installation; no bearer is printed or exported.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"lame.local/backend/internal/identity"
	"lame.local/backend/internal/platform/database"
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
	business := flag.String("business-id", "", "Approved business UUID")
	account := flag.String("account-id", "", "Verified tenant account UUID")
	installation := flag.String("installation-id", "", "Registered installation UUID; not another device")
	module := flag.String("module", "", "FIELD/PURCHASE/FINANCE/INVENTORY/SALES")
	role := flag.String("role", "", "Existing membership role")
	scopes := flag.String("scopes", "", "Explicit comma-separated module scopes")
	operator := flag.String("operator", "", "Accountability reference")
	approval := flag.String("approval", "", "Independent approval reference")
	reason := flag.String("reason", "", "Required reason")
	expiry := flag.String("expires-at", "", "Explicit RFC3339 deadline; no default")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	key, e := base64.StdEncoding.DecodeString(os.Getenv("AUTH_ENROLLMENT_KEY"))
	if e != nil || len(key) != 32 {
		return errors.New("private AUTH_ENROLLMENT_KEY required")
	}
	maximum, e := strconv.Atoi(os.Getenv("AUTH_DEVICE_MAX_GRANT_HOURS"))
	if e != nil || maximum < 1 || maximum > 720 {
		return errors.New("explicit AUTH_DEVICE_MAX_GRANT_HOURS policy (1..720) required")
	}
	end, e := time.Parse(time.RFC3339, *expiry)
	if e != nil {
		return errors.New("explicit expires-at required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, e := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return errors.New("database operator connection unavailable")
	}
	defer pool.Close()
	id, e := (identity.Store{Pool: pool, EnrollmentKey: key}).ProvisionAccountDevice(ctx, identity.EnrollmentGrant{BusinessID: *business, AccountID: *account, InstallationID: *installation, Module: *module, Role: *role, Capabilities: strings.Split(*scopes, ","), Operator: *operator, Approval: *approval, Reason: *reason, ExpiresAt: end, MaximumDuration: time.Duration(maximum) * time.Hour})
	if e != nil {
		return errors.New("device provisioning refused; verify identity, installation, independent scope approval, role and expiry")
	}
	fmt.Println("Authorized enrollment recorded:", id, "; no cutover or credential output.")
	return nil
}
