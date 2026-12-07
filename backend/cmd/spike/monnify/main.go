// Spike: Monnify SANDBOX — reserved (virtual) accounts for salary pay-ins and
// single disbursements for payouts. Endpoints are written from prior knowledge
// of Monnify's API; the sandbox's real responses are what confirm them.
//
//	make spike-monnify ARGS="login"
//	make spike-monnify ARGS="reserve -ref user-001 -name 'Test Salary' -email you@example.com -bvn 22222222222"
//	make spike-monnify ARGS="get -ref user-001"
//	make spike-monnify ARGS="banks"
//	make spike-monnify ARGS="validate -account 0123456789 -bank 058"
//	make spike-monnify ARGS="wallet"
//	make spike-monnify ARGS="disburse -kobo 100000 -ref paysplit-spike-tx-001 -bank 058 -account 0123456789"
//	make spike-monnify ARGS="status -ref paysplit-spike-tx-001"
//	make spike-monnify ARGS="otp -ref paysplit-spike-tx-001 -code 123456"
//
// Money: PaySplit stores integer kobo; Monnify takes naira (decimal). We convert
// exactly at this boundary with integer math — never via float64.
package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/cmd/spike/internal/spikehttp"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: monnify <login|reserve|get|banks|validate|wallet|disburse|status|otp> [flags]")
		os.Exit(2)
	}
	base := spikehttp.EnvOr("MONNIFY_BASE_URL", "https://sandbox.monnify.com")
	if base != "https://sandbox.monnify.com" {
		fmt.Fprintln(os.Stderr, "refusing to run: MONNIFY_BASE_URL is not the sandbox")
		os.Exit(2)
	}
	auth := map[string]string{"Authorization": "Bearer " + login(base)}

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)

	switch cmd {
	case "login":
		fmt.Println("login OK (token obtained, not printed)")

	case "reserve":
		ref := fs.String("ref", "", "our unique accountReference (e.g. the PaySplit user ID)")
		name := fs.String("name", "", "account / customer name")
		email := fs.String("email", "", "customer email")
		bvn := fs.String("bvn", "", "customer BVN (Monnify requires BVN or NIN)")
		nin := fs.String("nin", "", "customer NIN")
		spikehttp.Must(fs.Parse(args))
		body := map[string]any{
			"accountReference":     *ref,
			"accountName":          *name,
			"currencyCode":         "NGN",
			"contractCode":         spikehttp.Env("MONNIFY_CONTRACT_CODE"),
			"customerEmail":        *email,
			"customerName":         *name,
			"getAllAvailableBanks": true,
		}
		if *bvn != "" {
			body["bvn"] = *bvn
		}
		if *nin != "" {
			body["nin"] = *nin
		}
		spikehttp.Do("POST", base+"/api/v2/bank-transfer/reserved-accounts", auth, body)

	case "get":
		ref := fs.String("ref", "", "accountReference")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("GET", base+"/api/v2/bank-transfer/reserved-accounts/"+url.PathEscape(*ref), auth, nil)

	case "banks":
		spikehttp.Do("GET", base+"/api/v1/banks", auth, nil)

	case "validate":
		acct := fs.String("account", "", "account number")
		bank := fs.String("bank", "", "bank code")
		spikehttp.Must(fs.Parse(args))
		q := url.Values{"accountNumber": {*acct}, "bankCode": {*bank}}
		spikehttp.Do("GET", base+"/api/v1/disbursements/account/validate?"+q.Encode(), auth, nil)

	case "wallet":
		q := url.Values{"accountNumber": {spikehttp.Env("MONNIFY_WALLET_ACCOUNT")}}
		spikehttp.Do("GET", base+"/api/v2/disbursements/wallet-balance?"+q.Encode(), auth, nil)

	case "disburse":
		kobo := fs.Int64("kobo", 0, "amount in kobo (100000 = ₦1,000.00)")
		ref := fs.String("ref", "", "our idempotency reference (reuse it to test duplicates)")
		bank := fs.String("bank", "", "destination bank code")
		acct := fs.String("account", "", "destination account number")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("POST", base+"/api/v2/disbursements/single", auth, map[string]any{
			"amount":                   json.Number(koboToNaira(*kobo)), // numeric literal, no float
			"reference":                *ref,
			"narration":                "PaySplit spike transfer",
			"destinationBankCode":      *bank,
			"destinationAccountNumber": *acct,
			"currency":                 "NGN",
			"sourceAccountNumber":      spikehttp.Env("MONNIFY_WALLET_ACCOUNT"),
		})

	case "status":
		ref := fs.String("ref", "", "disbursement reference")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("GET", base+"/api/v2/disbursements/single/summary?reference="+url.QueryEscape(*ref), auth, nil)

	case "otp":
		ref := fs.String("ref", "", "disbursement reference")
		code := fs.String("code", "", "OTP / authorization code")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("POST", base+"/api/v2/disbursements/single/validate-otp", auth, map[string]any{
			"reference": *ref, "authorizationCode": *code,
		})

	default:
		fmt.Println("unknown command:", cmd)
		os.Exit(2)
	}
}

// login exchanges API key + secret key for a short-lived bearer token.
// Basic auth = base64("apiKey:secretKey"). The token is never printed.
func login(base string) string {
	creds := spikehttp.Env("MONNIFY_API_KEY") + ":" + spikehttp.Env("MONNIFY_SECRET_KEY")
	res, status := spikehttp.DoSilent("POST", base+"/api/v1/auth/login",
		map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(creds))}, nil)
	body, _ := res["responseBody"].(map[string]any)
	token, _ := body["accessToken"].(string)
	if token == "" {
		fmt.Fprintf(os.Stderr, "login failed (HTTP %d): %v\n", status, res["responseMessage"])
		os.Exit(1)
	}
	fmt.Printf("token expires in %vs\n", body["expiresIn"])
	return token
}

// koboToNaira renders integer kobo as an exact naira decimal string, e.g.
// 100050 -> "1000.50". Integer math only: float64 can't represent most
// decimal fractions exactly, so 0.1 + 0.2 != 0.3 — unacceptable for money.
func koboToNaira(kobo int64) string {
	sign := ""
	if kobo < 0 {
		sign, kobo = "-", -kobo
	}
	return fmt.Sprintf("%s%d.%02d", sign, kobo/100, kobo%100)
}
