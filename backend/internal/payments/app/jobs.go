// Package app holds the payments context's use cases.
package app

// KindProvisionAccount is the outbox job KYC approval enqueues. M3 adds its
// handler (create the customer's virtual salary account). Until then no
// worker claims it, so it waits safely in the jobs table.
const KindProvisionAccount = "payments.provision_account"

// ProvisionAccountJob is that job's payload; the JSON tags are the contract.
type ProvisionAccountJob struct {
	UserID string `json:"userId"`
}
