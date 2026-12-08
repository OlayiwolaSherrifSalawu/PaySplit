package monnify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

type reservedAccount struct {
	AccountReference string `json:"accountReference"`
	Accounts         []struct {
		AccountName   string `json:"accountName"`
		AccountNumber string `json:"accountNumber"`
		BankCode      string `json:"bankCode"`
		BankName      string `json:"bankName"`
	} `json:"accounts"`
}

// ReserveAccount creates the customer's reserved account. Monnify refuses a
// reference it has seen ("You cannot reserve an account with the same
// reference", 422), which happens when our job retries after Monnify
// succeeded but before we saved the result. Then we fetch the existing one.
func (c *Client) ReserveAccount(ctx context.Context, r app.ReserveRequest) (app.VirtualAccount, error) {
	body := map[string]any{
		"accountReference":     r.Reference,
		"accountName":          r.Name,
		"currencyCode":         "NGN",
		"contractCode":         c.ContractCode,
		"customerEmail":        r.Email,
		"customerName":         r.Name,
		"getAllAvailableBanks": true,
	}
	switch r.IDType {
	case "bvn":
		body["bvn"] = r.IDNumber
	case "nin":
		body["nin"] = r.IDNumber
	default:
		return app.VirtualAccount{}, errors.New("monnify: reserve needs a bvn or nin")
	}
	status, env, err := c.call(ctx, http.MethodPost, "/api/v2/bank-transfer/reserved-accounts", body)
	if err != nil {
		return app.VirtualAccount{}, err
	}
	if status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(env.ResponseMessage), "same reference") {
		return c.getAccount(ctx, r.Reference)
	}
	return parseReserved(status, env)
}

func (c *Client) getAccount(ctx context.Context, ref string) (app.VirtualAccount, error) {
	status, env, err := c.call(ctx, http.MethodGet, "/api/v2/bank-transfer/reserved-accounts/"+url.PathEscape(ref), nil)
	if err != nil {
		return app.VirtualAccount{}, err
	}
	return parseReserved(status, env)
}

func parseReserved(status int, env envelope) (app.VirtualAccount, error) {
	var ra reservedAccount
	if status != http.StatusOK || !env.RequestSuccessful || json.Unmarshal(env.ResponseBody, &ra) != nil {
		return app.VirtualAccount{}, unavailable("reserved account status %d", status)
	}
	if len(ra.Accounts) == 0 || ra.Accounts[0].AccountNumber == "" {
		return app.VirtualAccount{}, unavailable("reserved account has no bank account")
	}
	a := ra.Accounts[0] // Monnify offers several partner banks; we show the first
	return app.VirtualAccount{Provider: "monnify", Reference: ra.AccountReference,
		BankName: a.BankName, BankCode: a.BankCode, AccountNumber: a.AccountNumber, AccountName: a.AccountName}, nil
}

// Banks lists Nigerian banks, sorted by name. The list rarely changes, so
// it is cached for a day.
func (c *Client) Banks(ctx context.Context) ([]app.Bank, error) {
	c.banksMu.Lock()
	defer c.banksMu.Unlock()
	if c.banks != nil && c.Now().Sub(c.banksAt) < 24*time.Hour {
		return c.banks, nil
	}
	status, env, err := c.call(ctx, http.MethodGet, "/api/v1/banks", nil)
	if err != nil {
		return nil, err
	}
	var banks []app.Bank
	if status != http.StatusOK || !env.RequestSuccessful || json.Unmarshal(env.ResponseBody, &banks) != nil || len(banks) == 0 {
		return nil, unavailable("banks status %d", status)
	}
	sort.Slice(banks, func(i, j int) bool { return strings.ToLower(banks[i].Name) < strings.ToLower(banks[j].Name) })
	c.banks, c.banksAt = banks, c.Now()
	return banks, nil
}

// ResolveAccountName asks the bank whose account this is, so a customer can
// check a beneficiary before saving it. (Monnify's v1 endpoint is retired.)
func (c *Client) ResolveAccountName(ctx context.Context, bankCode, number string) (string, error) {
	q := url.Values{"accountNumber": {number}, "bankCode": {bankCode}}
	status, env, err := c.call(ctx, http.MethodGet, "/api/v2/disbursements/account/validate?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	if !env.RequestSuccessful && strings.Contains(strings.ToLower(env.ResponseMessage), "invalid account") {
		return "", app.ErrAccountNotFound
	}
	var body struct {
		AccountName string `json:"accountName"`
	}
	if status != http.StatusOK || !env.RequestSuccessful || json.Unmarshal(env.ResponseBody, &body) != nil || body.AccountName == "" {
		return "", unavailable("validate status %d", status)
	}
	return strings.Join(strings.Fields(body.AccountName), " "), nil
}
