//go:build darwin

package pty

import (
	"os"
	"syscall"
)

func killExtraTree(leader int) {
	if leader <= 0 {
		return
	}
	self := os.Getpid()
	for range 2 {
		for _, pid := range relatedProcesses(leader) {
			if pid > 1 && pid != self {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
}

func descendants(root int, parent map[int]int) []int {
	children := map[int][]int{}
	for pid, ppid := range parent {
		children[ppid] = append(children[ppid], pid)
	}
	var out []int
	queue := []int{root}
	seen := map[int]bool{root: true}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, c := range children[next] {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
				queue = append(queue, c)
			}
		}
	}
	return out
}
