// Saves rclone remotes nonstop and records each one rclone reported as saved.
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	os.Remove("test.conf")
	os.Remove("saved.txt")
	log, err := os.Create("saved.txt")
	if err != nil {
		panic(err)
	}
	for i := 0; ; i++ {
		name := fmt.Sprintf("r%d", i)
		cmd := exec.Command("rclone", "--config", "test.conf", "config", "create", name, "alias", "remote=/tmp")
		if err := cmd.Run(); err != nil {
			panic(err)
		}
		fmt.Fprintln(log, name)
	}
}
