package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/mail"
	"os"
	"regexp"
	"time"

	dbmysql "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	provisioning "github.com/macielcr7/vms-database/internal/infra/repository/iam/provisioning/mysql"
)

func verifyAccounts(ctx context.Context, db *dbmysql.DB, mode string) error {
	switch mode {
	case "", "development":
		return nil
	case "production":
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		report, err := provisioning.Audit(ctx, db.DB)
		if err != nil {
			return errors.New("could not audit production accounts; verify migrations and database availability")
		}
		return report.Check()
	default:
		return errors.New("unknown VMS_ACCOUNT_MODE")
	}
}

func runAccounts(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	const usage = "usage: accounts audit | accounts init --username NAME --email EMAIL [--retire-demo] < password-file | accounts retire-demo"
	if len(args) == 0 {
		return errors.New(usage)
	}
	var admin *provisioning.Admin
	var retire bool
	switch args[0] {
	case "audit", "retire-demo":
		if len(args) != 1 {
			return errors.New(usage)
		}
		retire = args[0] == "retire-demo"
	case "init":
		admin = &provisioning.Admin{}
		fs := flag.NewFlagSet("init", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&admin.Username, "username", "", "")
		fs.StringVar(&admin.Email, "email", "", "")
		fs.BoolVar(&retire, "retire-demo", false, "")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
			return errors.New(usage)
		}
		addr, err := mail.ParseAddress(admin.Email)
		if err != nil || len(admin.Email) > 100 || addr.Address != admin.Email || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,49}$`).MatchString(admin.Username) {
			return errors.New("invalid administrator name or email")
		}
		raw, err := io.ReadAll(io.LimitReader(in, 75))
		if err != nil {
			return errors.New("cannot read bootstrap password")
		}
		defer clear(raw)
		admin.Password = bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r"))
		if bytes.ContainsAny(admin.Password, "\x00\r\n") || len(bytes.TrimSpace(admin.Password)) < 16 || len(admin.Password) > 72 {
			return errors.New("provide one password of 16-72 bytes on stdin")
		}
	default:
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := dbmysql.OpenContext(ctx, os.Getenv("MYSQL_DSN"))
	if err != nil {
		return errors.New("cannot connect to account database")
	}
	defer db.Close()
	if args[0] != "audit" {
		err = provisioning.Provision(ctx, db.DB, admin, retire)
		if errors.Is(err, provisioning.ErrUnsafe) || errors.Is(err, provisioning.ErrConflict) {
			return err
		}
		if err != nil {
			return errors.New("account transaction failed; check schema and identity uniqueness")
		}
	}
	r, err := provisioning.Audit(ctx, db.DB)
	if err != nil {
		return errors.New("account audit failed")
	}
	if err = json.NewEncoder(out).Encode(r); err != nil {
		return err
	}
	return r.Check()
}
