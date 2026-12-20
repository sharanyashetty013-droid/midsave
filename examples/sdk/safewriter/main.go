// safewriter is a correctly-instrumented reference workload.
//
// It writes numbered records to data.txt, appending each complete record and
// then fsyncing. Under power-cut testing, a crash at any persistence boundary
// leaves data.txt with a prefix of complete records. The checker passes for
// every crash point.
//
// Environment variables:
//   - MIDSAVE_TRACE_OUT: if set, the workload saves its recorded trace to this
//     path before exiting. Used by `midsave --mode power-cut` live recording.
//   - MIDSAVE_MAX_RECORDS: if set to a positive integer, caps the number of
//     records written. Used by CI to keep live-recording runs fast.
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/sharanyashetty013-droid/midsave/internal/sdk"
)

func main() {
	s := sdk.Start()
	defer s.Close()

	f, err := os.OpenFile("data.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Println("could not open file:", err)
		return
	}
	defer f.Close()

	limit := 1000
	if v := os.Getenv("MIDSAVE_MAX_RECORDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}

	for i := 1; i <= limit; i++ {
		rec := []byte(fmt.Sprintf("%d\n", i))
		if _, err := f.Write(rec); err != nil {
			fmt.Println("write failed:", err)
			return
		}
		s.Append("data.txt", rec)
		if err := f.Sync(); err != nil {
			fmt.Println("sync failed:", err)
			return
		}
		s.Fsync("data.txt")
		time.Sleep(50 * time.Millisecond)
	}

	if tracePath := os.Getenv("MIDSAVE_TRACE_OUT"); tracePath != "" {
		if err := s.Save(tracePath); err != nil {
			fmt.Println("could not save trace:", err)
			return
		}
	}
	fmt.Println("done")
}
