//go:build windows

/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// redirectStderr points the process's standard error handle and os.Stderr at
// f, so klog, the standard logger and processes started afterwards (credential
// plugins) write there. What the Go runtime writes through the handle it read
// at start-up is not covered (fix-unable-to-connect design D2).
func redirectStderr(f *os.File) (restore func(), err error) {
	prevHandle, err := windows.GetStdHandle(windows.STD_ERROR_HANDLE)
	if err != nil {
		return nil, err
	}
	if err := windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd())); err != nil {
		return nil, err
	}
	// os.Stderr is a plain variable: set before the first connection's
	// goroutines start and put back after they are closed (main.go), so no
	// reader runs at the same time
	prev := os.Stderr
	os.Stderr = f
	return func() {
		_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, prevHandle)
		os.Stderr = prev
	}, nil
}
