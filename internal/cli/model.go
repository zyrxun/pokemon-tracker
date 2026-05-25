// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"math"
	"os"
)

type modelWeights struct {
	Weights [5]float64 `json:"weights"`
	Bias    float64    `json:"bias"`
	Means   [5]float64 `json:"means"`
	Stds    [5]float64 `json:"stds"`
}

// loadModelWeights reads model_weights.json. Returns nil, nil if the file does not exist.
func loadModelWeights(path string) (*modelWeights, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var m modelWeights
	return &m, json.Unmarshal(data, &m)
}

func sigmoid(x float64) float64 {
	return 1.0 / (1.0 + math.Exp(-x))
}

// spikeProbability normalises raw features using the stored mean/std before scoring.
// Feature order: [sentiment_score, divergence, velocity, supply_rising(0/1), sentiment_delta]
func spikeProbability(m *modelWeights, sentScore, divergence, velocity float64, supplyRising bool, sentDelta float64) float64 {
	sr := 0.0
	if supplyRising {
		sr = 1.0
	}
	raw := [5]float64{sentScore, divergence, velocity, sr, sentDelta}
	dot := m.Bias
	for i, r := range raw {
		norm := r
		if m.Stds[i] > 0 {
			norm = (r - m.Means[i]) / m.Stds[i]
		}
		dot += m.Weights[i] * norm
	}
	return sigmoid(dot)
}

// computeFeatureStats returns per-column mean and stddev for an n×5 feature matrix.
// Shared between train.go and any future evaluation code.
func computeFeatureStats(X [][]float64) (means, stds [5]float64) {
	n := float64(len(X))
	if n == 0 {
		return
	}
	for _, row := range X {
		for j := 0; j < 5; j++ {
			means[j] += row[j]
		}
	}
	for j := 0; j < 5; j++ {
		means[j] /= n
	}
	for _, row := range X {
		for j := 0; j < 5; j++ {
			d := row[j] - means[j]
			stds[j] += d * d
		}
	}
	for j := 0; j < 5; j++ {
		stds[j] = math.Sqrt(stds[j] / n)
	}
	return
}
