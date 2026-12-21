//go:build !linux || !cgo

package main

func openWebKitWindow(_, _, _, _ string, _ bool, _ <-chan struct{}) error {
	return errWebKitUnavailable
}
