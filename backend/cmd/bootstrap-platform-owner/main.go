// bootstrap-platform-owner is a database-operator command, never an HTTP endpoint.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"golang.org/x/term"
	"lame.local/backend/internal/identity"
	"lame.local/backend/internal/platform/database"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	email := flag.String("email", "", "Platform owner email")
	phone := flag.String("phone", "", "Required E.164 contact")
	interactive := flag.Bool("interactive", false, "Read password from a terminal without echo")
	verify := flag.Bool("verify", false, "Inspect bootstrap identity without returning any secret")
	disable := flag.String("disable-account", "", "Disable a specific account UUID and revoke sessions")
	reason := flag.String("reason", "", "Required incident reason for disable")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments; passwords must never be command arguments")
	}
	if !*verify && *disable == "" && (!*interactive || !term.IsTerminal(int(os.Stdin.Fd()))) {
		return errors.New("--interactive requires a real terminal; password piping is refused")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, e := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return errors.New("database operator connection unavailable")
	}
	defer pool.Close()
	s := identity.Store{Pool: pool}
	if *verify {
		a, e := s.BootstrapStatus(ctx)
		if e != nil {
			return errors.New("bootstrap verification failed")
		}
		return json.NewEncoder(os.Stdout).Encode(a)
	}
	if *disable != "" {
		if e = s.Disable(ctx, *disable, *reason); e != nil {
			return errors.New("account disable failed")
		}
		fmt.Println("Account disabled; sessions revoked.")
		return nil
	}
	if _, e = identity.Email(*email); e != nil || !identity.Phone(*phone) {
		return errors.New("valid email and E.164 phone required")
	}
	fmt.Fprint(os.Stderr, "Password (minimum 15 characters): ")
	first, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if e != nil {
		return errors.New("password input failed")
	}
	defer clear(first)
	fmt.Fprint(os.Stderr, "Confirm password: ")
	second, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if e != nil {
		return errors.New("password confirmation failed")
	}
	defer clear(second)
	if string(first) != string(second) {
		return errors.New("passwords do not match")
	}
	id, e := s.Bootstrap(ctx, *email, *phone, string(first))
	if e != nil {
		return errors.New("bootstrap refused: verify operator rights, password policy, and existing owner; no credentials changed")
	}
	fmt.Println("Platform owner created:", id, "; contact verification required. No SaaS or tenant module grants issued.")
	return nil
}
