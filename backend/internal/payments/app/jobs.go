// Package app holds the payments context's use cases.
package app

// KindProvisionAccount is the outbox job KYC approval enqueues: create the
// customer's salary account with the provider.
const KindProvisionAccount = "payments.provision_account"

// ProvisionAccountJob is that job's payload; the JSON tags are the contract
// with kyc/app (pinned by a test there). IDSealed is the BVN/NIN sealed with
// the ID key (shared/sealed): the provider needs it, we never store it.
type ProvisionAccountJob struct {
	UserID   string `json:"userId"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	IDType   string `json:"idType"`
	IDSealed string `json:"idSealed"`
}
