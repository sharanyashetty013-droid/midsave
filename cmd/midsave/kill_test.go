package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestHelperTree is not a real test. It acts as the app: the parent starts
// a child, and the child keeps writing to a file.
func TestHelperTree(t *testing.T) {
	switch os.Getenv("TREE_ROLE") {
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestHelperTree$")
		child.Env = append(os.Environ(), "TREE_ROLE=child")
		if err := child.Run(); err != nil {
			os.Exit(1)
		}
	case "child":
		f, err := os.OpenFile(os.Getenv("TREE_FILE"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			os.Exit(1)
		}
		defer f.Close()
		for i := 0; i < 100; i++ { // gives up after about 5s
			f.WriteString("x")
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func size(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func TestKillTreeKillsChild(t *testing.T) {
	file := filepath.Join(t.TempDir(), "child.txt")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperTree$")
	cmd.Env = append(os.Environ(), "TREE_ROLE=parent", "TREE_FILE="+file)
	ownGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for size(file) == 0 {
		if time.Now().After(deadline) {
			killTree(cmd)
			t.Fatal("child never started writing")
		}
		time.Sleep(20 * time.Millisecond)
	}

	killTree(cmd)
	_ = cmd.Wait()

	time.Sleep(300 * time.Millisecond)
	before := size(file)
	time.Sleep(500 * time.Millisecond)
	if after := size(file); after != before {
		t.Fatalf("child still writing after kill: %d -> %d bytes", before, after)
	}
}
