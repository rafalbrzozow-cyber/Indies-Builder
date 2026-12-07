package main

// A look inside the timing check, switched on with INDIES_SYNC_DEBUG=1. Used
// when judging whether the coarse second look agrees with the fine one.

import (
	"fmt"
	"os"
)

func debugSync() bool {
	return os.Getenv("INDIES_SYNC_DEBUG") != ""
}

func printSyncDebug(fine syncReport, coarse syncReport, ok bool) {
	fmt.Fprintf(os.Stderr, "sync debug: fine %.3f s (fit %.4f, at zero %.4f) | coarse %.3f s (fit %.4f, ok %v)\n",
		fine.Shift, fine.Fit, fine.FitAtZero, coarse.Shift, coarse.Fit, ok)
}
