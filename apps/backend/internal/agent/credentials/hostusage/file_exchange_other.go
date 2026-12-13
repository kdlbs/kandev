//go:build !linux && !darwin

package hostusage

func exchangeFiles(string, string) error {
	return errSnapshotExchangeUnsupported
}
