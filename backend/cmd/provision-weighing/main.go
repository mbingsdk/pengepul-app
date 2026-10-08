// Operator-only pilot provisioning. Never expose this command as an HTTP route.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"pengepul.local/backend/internal/platform/database"
	"pengepul.local/backend/internal/weighing"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	name := flag.String("business-name", "", "Name for a new pilot business")
	business := flag.String("business-id", "", "Existing business UUID (requires user-id)")
	user := flag.String("user-id", "", "Existing member UUID")
	output := flag.String("output", "../.cache/weighing-device.json", "New credential file; never overwritten")
	revoke := flag.String("revoke-device", "", "Revoke device UUID within business-id")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if *revoke != "" {
		if !weighing.ValidID(*business) || !weighing.ValidID(*revoke) {
			return errors.New("business-id and revoke-device UUIDs required")
		}
		result, err := pool.Exec(ctx, "UPDATE weighing_devices SET revoked=true WHERE business_id=$1 AND id=$2", *business, *revoke)
		if err != nil {
			return errors.New("revocation failed")
		}
		fmt.Printf("Revoked %d device(s).\n", result.RowsAffected())
		return nil
	}
	if *business == "" && *name == "" {
		return errors.New("supply business-name, or an existing business-id and user-id")
	}
	if *business != "" && (!weighing.ValidID(*business) || !weighing.ValidID(*user)) {
		return errors.New("valid business-id and user-id required")
	}
	if err = os.MkdirAll(filepath.Dir(*output), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("credential output must be a new writable file")
	}
	defer file.Close()
	committed := false
	defer func() {
		if !committed {
			_ = file.Close() // Windows cannot remove a still-open credential file.
			_ = os.Remove(*output)
		}
	}()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if *business == "" {
		*business = weighing.NewID()
		*user = weighing.NewID()
		if _, err = tx.Exec(ctx, "INSERT INTO users(id) VALUES($1)", *user); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO businesses(id,name) VALUES($1,$2)", *business, *name); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'FIELD_WORKER')", *business, *user); err != nil {
			return err
		}
	}
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return err
	}
	token := hex.EncodeToString(secret)
	hash := sha256.Sum256([]byte(token))
	device := weighing.NewID()
	if _, err = tx.Exec(ctx, "INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,$4)", *business, device, *user, hash[:]); err != nil {
		return errors.New("device provisioning failed; verify business membership")
	}
	if err = json.NewEncoder(file).Encode(map[string]string{"business_id": *business, "user_id": *user, "device_id": device, "token": token}); err != nil {
		return err
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	fmt.Println("Device provisioned. Read the private output file locally; do not commit or share it.")
	return nil
}
