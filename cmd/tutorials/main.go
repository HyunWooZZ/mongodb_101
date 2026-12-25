// Tutorials runs the commands of the guides' hands-on parts against the lab,
// exactly as they are written there. CI does it after a level has been
// played: some tutorials look at the data that their level leaves behind.
//
//	go run ./cmd/tutorials L18-nobody-notices [more levels]
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mongodb101/internal/quest"
	"mongodb101/internal/tutorial"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "::error::"+err.Error())
		os.Exit(1)
	}
}

func run(names []string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	levels, err := quest.LoadLevels(root)
	if err != nil {
		return err
	}
	// The lab's mongosh and machine.
	if err := os.Setenv("PATH", filepath.Join(root, "bin")+":"+os.Getenv("PATH")); err != nil {
		return err
	}
	for _, name := range names {
		id, _, _ := strings.Cut(name, "-")
		l, err := quest.FindLevel(levels, id)
		if err != nil {
			return err
		}
		guide, err := os.ReadFile(filepath.Join(root, l.Guide))
		if err != nil {
			return err
		}
		sections, err := tutorial.Parse(string(guide))
		if err != nil {
			return fmt.Errorf("%s: %w", l.Guide, err)
		}
		for _, s := range sections {
			start := time.Now()
			fmt.Printf("::group::tutorial %s\n", s.Title)
			r := &tutorial.Runner{Out: os.Stdout}
			err := r.Run(context.Background(), s)
			fmt.Println("::endgroup::")
			if err != nil {
				return fmt.Errorf("%s, %s: %w", l.Guide, s.Title, err)
			}
			fmt.Printf("✅ tutorial %s: works as written (%s)\n", s.Title, time.Since(start).Round(time.Second))
		}
	}
	return nil
}
