package main

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	webdb "github.com/ChevalRouting/routier/pkg/db"
	"github.com/spf13/cobra"
)

func newAPIKeysCommand() *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:     "api-key",
		Aliases: []string{"api-keys"},
		Short:   "manage web API keys",
	}

	cmd.PersistentFlags().StringVar(&dbPath, "db", "/var/lib/routier/web.db", "path to SQLite database")
	cmd.AddCommand(newAPIKeysListCommand(&dbPath), newAPIKeysCreateCommand(&dbPath), newAPIKeysRevokeCommand(&dbPath))
	return cmd
}

func newAPIKeysListCommand(dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list API keys without their tokens",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runAPIKeysList(cmd, *dbPath)
		},
	}
}

func newAPIKeysCreateCommand(dbPath *string) *cobra.Command {
	var (
		readOnly  bool
		createdBy string
	)
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "create an API key and print its token once on stdout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAPIKeysCreate(cmd, *dbPath, args[0], createdBy, readOnly)
		},
	}

	cmd.Flags().BoolVar(&readOnly, "read-only", false, "restrict the key to reads with secrets redacted")
	cmd.Flags().StringVar(&createdBy, "user", "routier", "Unix user the key acts as")
	return cmd
}

func newAPIKeysRevokeCommand(dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "revoke <id>",
		Short: "revoke an API key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAPIKeysRevoke(cmd, *dbPath, args[0])
		},
	}
}

func runAPIKeysList(cmd *cobra.Command, dbPath string) error {
	db, err := webdb.InitDB(cmd.Context(), dbPath)
	if err != nil {
		return err
	}

	defer func(action func() error) { _ = action() }(db.Close)

	keys, err := webdb.ListAPIKeys(cmd.Context(), db)
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tNAME\tPREFIX\tUSER\tACCESS\tCREATED\tREVOKED")
	for _, key := range keys {
		access := "full"
		if key.ReadOnly {
			access = "read-only"
		}

		revoked := "-"
		if key.RevokedAt != nil {
			revoked = time.Unix(*key.RevokedAt, 0).Format(time.DateTime)
		}

		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", key.ID, key.Name, key.Prefix, key.CreatedBy, access, time.Unix(key.CreatedAt, 0).Format(time.DateTime), revoked)
	}

	return w.Flush()
}

func runAPIKeysCreate(cmd *cobra.Command, dbPath, name, createdBy string, readOnly bool) error {
	db, err := webdb.InitDB(cmd.Context(), dbPath)
	if err != nil {
		return err
	}

	defer func(action func() error) { _ = action() }(db.Close)

	key, token, err := webdb.NewAPIKey(cmd.Context(), db, name, createdBy, readOnly)
	if err != nil {
		return fmt.Errorf("create api key %s: %w", name, err)
	}

	_, _ = fmt.Fprintf(os.Stderr, "created api key %s (%s)\n", key.Name, key.ID)
	_, err = fmt.Fprintln(os.Stdout, token)
	return err
}

func runAPIKeysRevoke(cmd *cobra.Command, dbPath, id string) error {
	db, err := webdb.InitDB(cmd.Context(), dbPath)
	if err != nil {
		return err
	}

	defer func(action func() error) { _ = action() }(db.Close)

	return webdb.RevokeAPIKey(cmd.Context(), db, id)
}
