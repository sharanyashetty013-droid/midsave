// tornwriter is a deliberately-buggy reference workload.
//
// It writes each numbered record in two halves with a sleep in between, and
// fsyncs only after both halves. Under power-cut testing, a crash between the
// two Appends leaves a durable data.txt containing half a record. The checker
// catches it.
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

	for i := 1; i <= 1000; i++ {
		line := strconv.Itoa(i)
		half := len(line) / 2

		first := line[:half]
		if _, err := f.WriteString(first); err != nil {
			fmt.Println("write failed:", err)
			return
		}
		s.Append("data.txt", []byte(first))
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
	fmt.Println("done")
}
