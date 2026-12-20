// tornwriter is a deliberately-buggy reference workload.
//
// It writes each numbered record in two halves with an fsync between them.
// The fsync after the first half promotes the partial record to durable
// state. Under power-cut testing, a crash after that barrier and before the
// second half is durable leaves a durable data.txt containing half a record.
// The checker catches it.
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
		line := strconv.Itoa(i)
		half := len(line) / 2

		first := line[:half]
		if _, err := f.WriteString(first); err != nil {
			fmt.Println("write failed:", err)
			return
		}
		s.Append("data.txt", []byte(first))
		if err := f.Sync(); err != nil {
			fmt.Println("sync failed:", err)
			return
		}
		s.Fsync("data.txt") // <-- barrier between halves
		time.Sleep(50 * time.Millisecond)

		second := line[half:] + "\n"
		if _, err := f.WriteString(second); err != nil {
			fmt.Println("write failed:", err)
			return
		}
		s.Append("data.txt", []byte(second))

		if err := f.Sync(); err != nil {
			fmt.Println("sync failed:", err)
			return
		}
		s.Fsync("data.txt")
	}

	if tracePath := os.Getenv("MIDSAVE_TRACE_OUT"); tracePath != "" {
		if err := s.Save(tracePath); err != nil {
			fmt.Println("could not save trace:", err)
			return
		}
	}
	fmt.Println("done")
}
