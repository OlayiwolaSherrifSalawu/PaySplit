// Spike: send one transactional email through Brevo's HTTP API.
//
//	make spike-brevo ARGS="-to you@example.com"
//
// MAIL_FROM must be a sender address you verified in Brevo
// (Senders, Domains & Dedicated IPs → Senders).
package main

import (
	"flag"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/cmd/spike/internal/spikehttp"
)

func main() {
	to := flag.String("to", "", "recipient email (use your own)")
	flag.Parse()
	if *to == "" {
		flag.Usage()
		return
	}

	spikehttp.Do("POST", "https://api.brevo.com/v3/smtp/email",
		map[string]string{"api-key": spikehttp.Env("BREVO_API_KEY"), "accept": "application/json"},
		map[string]any{
			"sender":      map[string]string{"name": "PaySplit", "email": spikehttp.Env("MAIL_FROM")},
			"to":          []map[string]string{{"email": *to}},
			"subject":     "PaySplit spike: email delivery works",
			"htmlContent": "<p>If you can read this, PaySplit can send transactional email through Brevo.</p>",
		})
}
