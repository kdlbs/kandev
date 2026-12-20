package main

import (
	"fmt"
	"github.com/kandev/kandev/internal/system/metrics"
	"os"
	"strings"
)

func main() {
	b, _ := os.ReadFile("/proc/self/status")
	for _, s := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(s, "Cpus_allowed_list:") {
			fmt.Println(s)
		}
	}
	fmt.Printf("%+v\n", *metrics.NewCollector().MachineFacts())
}
