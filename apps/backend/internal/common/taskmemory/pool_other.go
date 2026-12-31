//go:build !linux

package taskmemory

func platformEnv(slice string) poolEnv {
	return poolEnv{slice: slice}
}

func writeOOMScoreAdj(int, int) {}

func collectProcessTree(string, int) ([]int, error) {
	return nil, ErrUnavailable
}
