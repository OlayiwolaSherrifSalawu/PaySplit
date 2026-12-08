// Command vapidkeys prints a new VAPID key pair for web push. Run it
// yourself, once, and put the values in .env and in Render's environment:
//
//	go run ./cmd/vapidkeys
//
// The private key is a secret: don't commit it or paste it anywhere else.
// Changing the keys later makes every browser subscribe again.
package main

import (
	"fmt"
	"os"

	wp "github.com/SherClockHolmes/webpush-go"
)

func main() {
	private, public, err := wp.GenerateVAPIDKeys()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vapidkeys:", err)
		os.Exit(1)
	}
	fmt.Printf("VAPID_PUBLIC_KEY=%s\nVAPID_PRIVATE_KEY=%s\n", public, private)
}
