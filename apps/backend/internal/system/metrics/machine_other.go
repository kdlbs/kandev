//go:build !linux

package metrics

func (c *Collector) MachineFacts() *MachineFacts { return nil }
