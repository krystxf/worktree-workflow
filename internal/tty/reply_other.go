//go:build !darwin && !linux

package tty

// DiscardLateColorReply does nothing on this platform.
func DiscardLateColorReply() {}
