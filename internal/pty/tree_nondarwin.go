//go:build unix && !darwin

package pty

// killExtraTree is a no-op on Linux because IAPro-SDK/ospty already terminates
// session and descendant background jobs via /proc.
func killExtraTree(int) {}
