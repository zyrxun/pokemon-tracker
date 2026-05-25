// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

const minTrainingSamples = 30

func newTrainModelCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "train-model",
		Short: "Train a logistic regression model to predict hype_spike true positives",
		Long: `Loads all labeled signal_outcomes rows and trains a logistic regression
(gradient descent, pure Go) to predict whether a hype_spike alert will be followed
by a >10% price rise within 7 days.

Features (5): sentiment_score, divergence, velocity, supply_rising (0/1), sentiment_delta
Label: 1 = price rose >10% within 7d (true positive), 0 = false positive

Requires ` + fmt.Sprintf("%d", minTrainingSamples) + ` labeled rows. Weights are written to:
  ~/.config/pokemon-tracker/model_weights.json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			rows, err := db.GetLabeledOutcomes(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading labeled outcomes: %w", err)
			}
			if len(rows) < minTrainingSamples {
				fmt.Fprintf(cmd.OutOrStdout(),
					"insufficient data (%d/%d labeled outcomes needed)\n", len(rows), minTrainingSamples)
				return nil
			}

			// Build feature matrix and label vector
			X := make([][]float64, len(rows))
			y := make([]float64, len(rows))
			for i, r := range rows {
				sr := 0.0
				if r.SupplyRisingAtAlert == 1 {
					sr = 1.0
				}
				X[i] = []float64{
					r.SentimentAtAlert,
					r.DivergenceAtAlert,
					r.VelocityAtAlert,
					sr,
					r.SentimentDeltaAtAlert,
				}
				if r.OutcomeLabel != nil {
					y[i] = float64(*r.OutcomeLabel)
				}
			}

			// Feature standardisation
			means, stds := computeFeatureStats(X)
			Xnorm := make([][]float64, len(X))
			for i, row := range X {
				Xnorm[i] = make([]float64, 5)
				for j := 0; j < 5; j++ {
					if stds[j] > 0 {
						Xnorm[i][j] = (row[j] - means[j]) / stds[j]
					}
				}
			}

			// Gradient descent logistic regression
			var w [5]float64
			var bias float64
			lr := 0.1
			n := float64(len(y))

			for epoch := 0; epoch < 200; epoch++ {
				var gradW [5]float64
				var gradBias float64
				for i := range Xnorm {
					dot := bias
					for j := 0; j < 5; j++ {
						dot += w[j] * Xnorm[i][j]
					}
					pred := sigmoid(dot)
					e := pred - y[i]
					gradBias += e
					for j := 0; j < 5; j++ {
						gradW[j] += e * Xnorm[i][j]
					}
				}
				bias -= lr * (gradBias / n)
				for j := 0; j < 5; j++ {
					w[j] -= lr * (gradW[j] / n)
				}
			}

			// Training accuracy
			correct := 0
			for i := range Xnorm {
				dot := bias
				for j := 0; j < 5; j++ {
					dot += w[j] * Xnorm[i][j]
				}
				pred := 0
				if sigmoid(dot) >= 0.5 {
					pred = 1
				}
				if float64(pred) == y[i] {
					correct++
				}
			}
			accuracy := float64(correct) / n * 100

			// Write weights
			weights := modelWeights{
				Weights: w,
				Bias:    bias,
				Means:   means,
				Stds:    stds,
			}
			home, _ := os.UserHomeDir()
			outPath := filepath.Join(home, ".config", "pokemon-tracker", "model_weights.json")
			data, err := json.MarshalIndent(weights, "", "  ")
			if err != nil {
				return fmt.Errorf("marshalling weights: %w", err)
			}
			if !flags.dryRun {
				if err := os.WriteFile(outPath, data, 0o644); err != nil {
					return fmt.Errorf("writing weights: %w", err)
				}
			}

			featureNames := [5]string{"sentiment", "divergence", "velocity", "supply_rising", "sent_delta"}
			fmt.Fprintf(cmd.OutOrStdout(), "trained on %d samples, accuracy: %.1f%%%s\n",
				len(rows), accuracy, dryRunSuffix(flags))
			for i, name := range featureNames {
				fmt.Fprintf(cmd.OutOrStdout(), "  w[%-13s] = %+.4f\n", name, w[i])
			}
			fmt.Fprintf(cmd.OutOrStdout(), "  bias           = %+.4f\n", bias)
			if !flags.dryRun {
				fmt.Fprintf(cmd.OutOrStdout(), "  written to: %s\n", outPath)
			}
			return nil
		},
	}
	return cmd
}
