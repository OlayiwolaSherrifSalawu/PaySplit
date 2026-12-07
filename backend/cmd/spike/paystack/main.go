// Spike: Paystack TEST mode — dedicated virtual accounts, bank lookup and
// transfers. Uses PAYSTACK_SECRET_KEY (must start with sk_test_).
//
//	make spike-paystack ARGS="dva -email you@example.com -first Ada -last Obi -phone +2348012345678"
//	make spike-paystack ARGS="banks"
//	make spike-paystack ARGS="resolve -account 0001234567 -bank 058"
//	make spike-paystack ARGS="transfer -account 0001234567 -bank 058 -name 'Ada Obi' -amount 100000 -ref spike-tx-001"
//	make spike-paystack ARGS="verify -ref spike-tx-001"
//	make spike-paystack ARGS="balance"
//
// Amounts are in kobo (100000 = ₦1,000).
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/cmd/spike/internal/spikehttp"
)

const base = "https://api.paystack.co"

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: paystack <dva|banks|resolve|transfer|verify|balance> [flags]")
		os.Exit(2)
	}
	key := spikehttp.Env("PAYSTACK_SECRET_KEY")
	if !strings.HasPrefix(key, "sk_test_") {
		fmt.Fprintln(os.Stderr, "refusing to run: PAYSTACK_SECRET_KEY is not a TEST key (sk_test_...)")
		os.Exit(2)
	}
	auth := map[string]string{"Authorization": "Bearer " + key}

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)

	switch cmd {
	case "dva":
		email := fs.String("email", "", "customer email")
		first := fs.String("first", "", "first name")
		last := fs.String("last", "", "last name")
		phone := fs.String("phone", "", "phone, e.g. +2348012345678")
		bank := fs.String("bank", "test-bank", "preferred_bank (test mode: test-bank)")
		spikehttp.Must(fs.Parse(args))

		// Step 1: a DVA belongs to a Paystack customer.
		cust, _ := spikehttp.Do("POST", base+"/customer", auth, map[string]any{
			"email": *email, "first_name": *first, "last_name": *last, "phone": *phone,
		})
		code := dig(cust, "data", "customer_code")
		if code == "" {
			fmt.Println("no customer_code returned; stopping")
			return
		}
		// Step 2: assign a dedicated virtual account to that customer.
		spikehttp.Do("POST", base+"/dedicated_account", auth, map[string]any{
			"customer": code, "preferred_bank": *bank,
		})

	case "banks":
		spikehttp.Do("GET", base+"/bank?country=nigeria&perPage=100", auth, nil)

	case "resolve":
		acct := fs.String("account", "", "account number")
		bank := fs.String("bank", "", "bank code")
		spikehttp.Must(fs.Parse(args))
		q := url.Values{"account_number": {*acct}, "bank_code": {*bank}}
		spikehttp.Do("GET", base+"/bank/resolve?"+q.Encode(), auth, nil)

	case "transfer":
		acct := fs.String("account", "", "recipient account number")
		bank := fs.String("bank", "", "recipient bank code")
		name := fs.String("name", "Spike Recipient", "recipient name")
		amount := fs.Int64("amount", 0, "amount in kobo")
		ref := fs.String("ref", "", "our idempotency reference (reuse it to test duplicate handling)")
		spikehttp.Must(fs.Parse(args))

		rcp, _ := spikehttp.Do("POST", base+"/transferrecipient", auth, map[string]any{
			"type": "nuban", "name": *name, "account_number": *acct, "bank_code": *bank, "currency": "NGN",
		})
		rcode := dig(rcp, "data", "recipient_code")
		if rcode == "" {
			fmt.Println("no recipient_code returned; stopping")
			return
		}
		spikehttp.Do("POST", base+"/transfer", auth, map[string]any{
			"source": "balance", "amount": *amount, "recipient": rcode,
			"reference": *ref, "reason": "PaySplit spike transfer",
		})

	case "verify":
		ref := fs.String("ref", "", "transfer reference")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("GET", base+"/transfer/verify/"+url.PathEscape(*ref), auth, nil)

	case "balance":
		spikehttp.Do("GET", base+"/balance", auth, nil)

	default:
		fmt.Println("unknown command:", cmd)
		os.Exit(2)
	}
}

// dig walks nested JSON maps: dig(m, "data", "customer_code").
func dig(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = obj[k]
	}
	s, _ := cur.(string)
	return s
}
