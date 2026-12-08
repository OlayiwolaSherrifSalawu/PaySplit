// Package mask hides most of a sensitive value before it is shown to
// someone who doesn't need all of it, such as an admin (FR-31).
package mask

// AccountNumber keeps only the last 4 digits: "1234567890" becomes
// "******7890". Anything 4 characters or shorter is hidden completely,
// because showing it would show all of it.
func AccountNumber(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return "******" + s[len(s)-4:]
}
