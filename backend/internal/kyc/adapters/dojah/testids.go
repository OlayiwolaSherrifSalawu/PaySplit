package dojah

import "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"

// SandboxTestIDs are the IDs Dojah publishes for its sandbox. They belong to
// nobody, so any number of accounts may verify with them there.
var SandboxTestIDs = []domain.TestID{
	{Type: domain.IDTypeNIN, Number: "70123456789"},
	{Type: domain.IDTypeBVN, Number: "22222222222"},
}
