// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newSourceCmd(flags *rootFlags) *cobra.Command {
	parent := &cobra.Command{
		Use:   "source",
		Short: "Manage source CLI integrations (tcgplayer, cardmarket, trademe)",
	}
	parent.AddCommand(newSourceListCmd(flags))
	parent.AddCommand(newSourceEnableCmd(flags, true))
	parent.AddCommand(newSourceEnableCmd(flags, false))
	parent.AddCommand(newSourceSetFXCmd(flags))
	return parent
}

func newSourceListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured source CLIs",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			if err := seedSources(cmd.Context(), db); err != nil {
				return err
			}

			sources, err := db.GetSources(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading sources: %w", err)
			}

			if flags.asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(sources)
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tENABLED\tFX RATE\tBINARY")
			for _, s := range sources {
				enabled := "yes"
				if !s.Enabled {
					enabled = "no"
				}
				fmt.Fprintf(tw, "%s\t%s\t%.4f\t%s\n", s.Name, enabled, s.FXRate, s.BinaryPath)
			}
			return tw.Flush()
		},
	}
}

func newSourceEnableCmd(flags *rootFlags, enable bool) *cobra.Command {
	use := "enable <name>"
	short := "Enable a source CLI"
	if !enable {
		use = "disable <name>"
		short = "Disable a source CLI"
	}
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			enabled := 0
			if enable {
				enabled = 1
			}
			_, err = db.DB().ExecContext(cmd.Context(), `UPDATE sources SET enabled=? WHERE name=?`, enabled, args[0])
			if err != nil {
				return fmt.Errorf("updating source: %w", err)
			}
			action := "enabled"
			if !enable {
				action = "disabled"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n", args[0], action)
			return nil
		},
	}
}

func newSourceSetFXCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "set-fx-rate <name> <rate>",
		Short: "Set the NZD FX rate for a source (e.g. 1.65 for USD→NZD)",
		Args:  cobra.ExactArgs(2),
		Example: strings.TrimSpace(`
  pokemon-tracker source set-fx-rate tcgplayer 1.65
  pokemon-tracker source set-fx-rate cardmarket 1.78`),
		RunE: func(cmd *cobra.Command, args []string) error {
			rate, err := strconv.ParseFloat(args[1], 64)
			if err != nil {
				return fmt.Errorf("invalid rate %q: %w", args[1], err)
			}
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			_, err = db.DB().ExecContext(cmd.Context(), `UPDATE sources SET fx_rate=? WHERE name=?`, rate, args[0])
			if err != nil {
				return fmt.Errorf("updating fx rate: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s FX rate set to %.4f\n", args[0], rate)
			return nil
		},
	}
}
