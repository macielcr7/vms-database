package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	createiamuser "github.com/macielcr7/vms-database/internal/application/usecase/iam/user"
	"github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	mysqlrole "github.com/macielcr7/vms-database/internal/infra/repository/iam/role/mysql"
	mysqluser "github.com/macielcr7/vms-database/internal/infra/repository/iam/user/mysql"
	"github.com/macielcr7/vms-database/internal/infra/security"
)

func createUser(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, dsn string) error {
	flags := flag.NewFlagSet("create-user", flag.ContinueOnError)
	flags.SetOutput(stderr)
	emailFlag := flags.String("email", "", "account email")
	usernameFlag := flags.String("username", "", "login name (defaults to the email)")
	nameFlag := flags.String("name", "", "account full name")
	roleFlag := flags.String("role", "", "name of an active role")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	email := strings.ToLower(strings.TrimSpace(*emailFlag))
	username := strings.TrimSpace(*usernameFlag)
	if username == "" {
		username = email
	}
	name := strings.TrimSpace(*nameFlag)
	roleName := strings.TrimSpace(*roleFlag)
	if flags.NArg() != 0 || email == "" || name == "" || roleName == "" {
		return errors.New("create-user requires --email, --name and --role")
	}
	if strings.TrimSpace(dsn) == "" {
		return errors.New("MYSQL_DSN is required")
	}
	password, err := readProvisionPassword(stdin)
	if err != nil {
		return err
	}

	db, err := mysqldb.Open(dsn)
	if err != nil {
		return fmt.Errorf("open MySQL: %w", err)
	}
	defer db.Close()

	role, err := mysqlrole.New(db).GetByName(ctx, roleName)
	if err != nil {
		return fmt.Errorf("get role: %w", err)
	}
	if role.Status != iam.EntityStatusActive {
		return errors.New("create-user requires an active role")
	}

	users := mysqluser.New(db)
	create := createiamuser.CreateUseCase{Repo: users, Hasher: security.BcryptPasswordHasher{}}
	item, err := create.Execute(ctx, createiamuser.CreateInput{
		Username:            username,
		Email:               email,
		Password:            password,
		FullName:            name,
		RoleID:              role.ID,
		ForcePasswordChange: true,
	})
	if err == nil {
		_, writeErr := fmt.Fprintf(stdout, "Created account %d\n", item.ID)
		return writeErr
	}
	if !errors.Is(err, portscommon.ErrConflict) {
		return fmt.Errorf("create account: %w", err)
	}

	matched, err := users.GetAuthByUsernameOrEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("find existing account: %w", err)
	}
	existing, err := users.Get(ctx, matched.ID)
	if err != nil {
		return fmt.Errorf("read existing account: %w", err)
	}
	if !strings.EqualFold(existing.Username, username) || !strings.EqualFold(existing.Email, email) ||
		existing.RoleID != role.ID || existing.CondominiumID != 0 {
		return fmt.Errorf("existing account differs in identity or role: %w", portscommon.ErrConflict)
	}

	if existing.Status != iam.EntityStatusActive {
		return fmt.Errorf("existing account is inactive: %w", portscommon.ErrConflict)
	}

	_, err = fmt.Fprintf(stdout, "Kept existing account %d\n", existing.ID)
	return err
}

func readProvisionPassword(stdin io.Reader) (string, error) {
	const maxPasswordBytes = 72 // bcrypt's input limit.
	input, err := io.ReadAll(io.LimitReader(stdin, maxPasswordBytes+3))
	if err != nil {
		return "", fmt.Errorf("read password from standard input: %w", err)
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(input), "\n"), "\r")
	if password == "" || len(password) > maxPasswordBytes || strings.ContainsAny(password, "\r\n\x00") {
		return "", errors.New("provide one password of 1 to 72 bytes on standard input")
	}
	return password, nil
}
