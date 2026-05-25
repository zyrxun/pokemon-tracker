// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func newWebhookServerCmd(flags *rootFlags) *cobra.Command {
	var port int
	var token string
	var endpointURL string

	cmd := &cobra.Command{
		Use:   "webhook-server",
		Short: "Run the eBay Marketplace Account Deletion webhook endpoint",
		Long: `Starts an HTTP server that satisfies eBay's mandatory Marketplace Account
Deletion (MAD) webhook requirement.

eBay will:
  1. Send GET /?challenge_code=<code> to verify you own the endpoint
  2. Send POST with JSON payload when a user deletes their eBay account

Setup:
  1. Run this server and expose it publicly (e.g. via ngrok or Cloudflare Tunnel)
  2. In developer.ebay.com → "Alert Notifications" register the public URL
  3. Set the same verification token in eBay's dashboard and via --token (or EBAY_VERIFICATION_TOKEN env)
  4. Click "Send Test Notification" — eBay will GET the endpoint and verify the hash

Example (with ngrok):
  pokemon-tracker webhook-server --token mysecrettoken --endpoint https://abc123.ngrok.io/ebay/deletion
  ngrok http 8080`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if token == "" {
				token = os.Getenv("EBAY_VERIFICATION_TOKEN")
			}
			if token == "" {
				return fmt.Errorf("--token or EBAY_VERIFICATION_TOKEN required (set the same value in the eBay developer dashboard)")
			}
			if endpointURL == "" {
				return fmt.Errorf("--endpoint required — must match exactly the URL you register in the eBay developer dashboard")
			}
			endpointURL = strings.TrimRight(endpointURL, "/")

			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case http.MethodGet:
					// eBay challenge verification
					code := r.URL.Query().Get("challenge_code")
					if code == "" {
						w.WriteHeader(http.StatusOK)
						fmt.Fprintln(w, "pokemon-tracker eBay webhook active")
						return
					}
					// challengeResponse = sha256(challengeCode + verificationToken + endpointURL)
					h := sha256.New()
					h.Write([]byte(code + token + endpointURL))
					hash := fmt.Sprintf("%x", h.Sum(nil))
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]string{"challengeResponse": hash})
					logf(flags, "GET challenge %s → responded with hash %s", code[:8]+"…", hash[:12]+"…")

				case http.MethodPost:
					// Account deletion notification — we don't store eBay user data,
					// so acknowledge and discard.
					var payload map[string]any
					_ = json.NewDecoder(r.Body).Decode(&payload)
					r.Body.Close()
					w.WriteHeader(http.StatusOK)
					if userID, ok := payload["userId"]; ok {
						logf(flags, "POST account deletion for userId=%v (no user data stored — nothing to delete)", userID)
					} else {
						logf(flags, "POST deletion notification received (no user data stored)")
					}

				default:
					http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				}
			})

			addr := fmt.Sprintf(":%d", port)
			logf(flags, "eBay webhook server listening on %s", addr)
			logf(flags, "endpoint URL: %s", endpointURL)
			logf(flags, "verification token: %s…", token[:min(8, len(token))])
			return http.ListenAndServe(addr, mux)
		},
	}

	cmd.Flags().IntVar(&port, "port", 8080, "Port to listen on")
	cmd.Flags().StringVar(&token, "token", "", "eBay verification token (set this same value in the eBay developer dashboard)")
	cmd.Flags().StringVar(&endpointURL, "endpoint", "", "Full public URL of this endpoint as registered in eBay dashboard (e.g. https://abc.ngrok.io/ebay/deletion)")
	return cmd
}

