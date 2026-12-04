package sandbox

import (
	"encoding/hex"
	"strings"
)

func validApprovalDigest(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32 && value == strings.ToLower(value)
}
