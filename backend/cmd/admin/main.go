// Command admin creates PaySplit administrators. There is no web route that
// can make an admin; only someone with the database credentials can.
//
//	make admin ARGS="create -email ops@example.com -first Ada -last Obi"        (DATABASE_URL from .env)
//	make admin-local ARGS="create -email ops@example.com -first Ada -last Obi"  (local docker Postgres)
//
// The password is typed at a hidden prompt, never passed as a flag, because
// flags end up in shell history and process listings.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 || os.Args[1] != "create" {
		return errors.New(`usage: admin create -email EMAIL -first FIRST -last LAST`)
	}
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	email := fs.String("email", "", "admin email")
	first := fs.String("first", "", "first name")
	last := fs.String("last", "", "last name")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	password, err := readPassword()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := database.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		return err
	}

	svc, err := app.NewService(postgres.NewStore(pool), argon2.Default(), time.Now, "")
	if err != nil {
		return err
	}
	admin, err := svc.CreateAdmin(ctx, *first, *last, *email, password)
	var ve app.ValidationError
	if errors.As(err, &ve) {
		for field, msg := range ve.Fields {
			fmt.Fprintf(os.Stderr, "  %s: %s\n", field, msg)
		}
		return errors.New("invalid input")
	}
	if err != nil {
		return err
	}
	fmt.Printf("admin created: %s (%s)\n", admin.Email, admin.ID)
	return nil
}

// readPassword prompts twice with echo off on a terminal. When stdin is not
// a terminal (e.g. piped in automation) it reads one line instead.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no password on stdin")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, "Password: ")
	p1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Confirm password: ")
	p2, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("passwords do not match")
	}
	return string(p1), nil
}
