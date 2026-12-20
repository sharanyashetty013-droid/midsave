// safewriter is a correctly-instrumented reference workload.
//
// It writes numbered records to data.txt, appending each complete record and
// then fsyncing. Under power-cut testing, a crash at any persistence boundary
// leaves data.txt with a prefix of complete records. The checker passes for
// every crash point.
package main

import (
	"fmt"
	"os"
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
	fmt.Println("done")
}
