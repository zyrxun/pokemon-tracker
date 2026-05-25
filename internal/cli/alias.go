// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"
	"strings"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newAliasCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "alias",
		Short: "Manage product name aliases (retail name → canonical TCGPlayer name)",
	}
	cmd.AddCommand(newAliasAddCmd(flags))
	cmd.AddCommand(newAliasRemoveCmd(flags))
	cmd.AddCommand(newAliasListCmd(flags))
	return cmd
}

func newAliasAddCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:     "add <retail-name> <canonical-name>",
		Short:   "Pin a retail product name to a canonical name",
		Example: `  pokemon-tracker alias add "Pokemon TCG - Prismatic Evolutions ETB" "Prismatic Evolutions Elite Trainer Box"`,
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()
			if err := db.UpsertAlias(cmd.Context(), args[0], args[1]); err != nil {
				return fmt.Errorf("saving alias: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "alias saved: %q → %q\n", args[0], args[1])
			return nil
		},
	}
}

func newAliasRemoveCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <retail-name>",
		Short:   "Remove an alias",
		Example: `  pokemon-tracker alias remove "Pokemon TCG - Prismatic Evolutions ETB"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()
			if err := db.DeleteAlias(cmd.Context(), args[0]); err != nil {
				return fmt.Errorf("removing alias: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "alias removed: %q\n", args[0])
			return nil
		},
	}
}

func newAliasListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all product aliases",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()
			aliases, err := db.ListAliases(cmd.Context())
			if err != nil {
				return fmt.Errorf("listing aliases: %w", err)
			}
			if len(aliases) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no aliases configured")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-60s  %s\n", "RETAIL NAME", "CANONICAL NAME")
			fmt.Fprintln(cmd.OutOrStdout(), strings.Repeat("─", 100))
			for _, a := range aliases {
				fmt.Fprintf(cmd.OutOrStdout(), "%-60s  %s\n", a.RetailName, a.CanonicalName)
			}
			return nil
		},
	}
}
