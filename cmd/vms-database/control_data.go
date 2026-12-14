package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"time"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	controldata "github.com/macielcr7/vms-database/internal/infra/repository/system/control_data/mysql"
)

func runControlData(ctx context.Context, args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("control-data", flag.ContinueOnError)
	flags.SetOutput(stderr)
	class := flags.String("class", "", "sessions, lockouts, idempotency, activity, webhooks or bulk-jobs")
	before := flags.String("before", "", "RFC3339 cutoff for a batch; omit for inventory")
	limit := flags.Int("limit", 0, "row budget, including child rows when pruning a job")
	apply := flags.Bool("apply", false, "delete one batch instead of previewing it")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if flags.NArg() != 0 || (*apply && *before == "") {
		return errors.New("control-data requires flags; apply requires an explicit cutoff")
	}
	var cutoff time.Time
	if *before != "" {
		if *class == "" {
			return errors.New("a cutoff requires a control-data class")
		}
		var err error
		cutoff, err = time.Parse(time.RFC3339, *before)
		if err != nil {
			return err
		}
	}

	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		return errors.New("missing env MYSQL_DSN")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := mysqldb.OpenContext(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	repo := controldata.New(db)
	encoder := json.NewEncoder(out)
	if cutoff.IsZero() {
		items, err := repo.Measure(ctx, *class)
		if err != nil {
			return err
		}
		return encoder.Encode(items)
	}
	batch, err := repo.Prune(ctx, *class, cutoff, *limit, *apply)
	if err != nil {
		return err
	}
	return encoder.Encode(batch)
}
