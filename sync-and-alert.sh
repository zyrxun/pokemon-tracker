#!/usr/bin/env bash
# 30-min sync cycle: fetch prices → sync → drop-sync → alert
set -euo pipefail

TRACKER=~/claude-workspace/Pokemon/pokemon-tracker
TCGPLAYER=~/printing-press/library/tcgplayer/tcgplayer-pp-cli

# Load credentials from ~/.config/pokemon-tracker/env if present
ENV_FILE=~/.config/pokemon-tracker/env
if [[ -f "$ENV_FILE" ]]; then
  # shellcheck disable=SC1090
  source "$ENV_FILE"
fi

echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] Starting sync cycle"

"$TCGPLAYER" fetch-pokemon
"$TRACKER" sync
"$TRACKER" drop-sync
"$TRACKER" retail-sync
"$TRACKER" sentiment-sync
"$TRACKER" pricecharting-sync
"$TRACKER" alert
"$TRACKER" outcome-check

# Retrain model weekly once enough labeled data exists
WEIGHTS=~/.config/pokemon-tracker/model_weights.json
SENTINEL=~/.config/pokemon-tracker/model_trained_sentinel
if [[ ! -f "$WEIGHTS" ]] || find "$SENTINEL" -mtime +7 -print 2>/dev/null | grep -q .; then
  "$TRACKER" train-model && touch "$SENTINEL"
fi

echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] Sync cycle complete"
