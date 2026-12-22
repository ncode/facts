package facts_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/ncode/facts"
)

func ExampleWithExternalSelector() {
	dir, err := os.MkdirTemp("", "inventory")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "site.json"), []byte(`{"site":"lab"}`), 0600); err != nil {
		panic(err)
	}
	exactlyOne := func(ctx context.Context, files []facts.ExternalSource) ([]facts.ExternalSourceID, error) {
		if len(files) != 1 {
			return nil, errors.New("expected exactly one inventory file")
		}
		return []facts.ExternalSourceID{files[0].ID}, nil
	}
	eng, err := facts.New(facts.WithoutCoreFacts(), facts.WithExternalDirs(dir), facts.WithExternalSelector(exactlyOne))
	if err != nil {
		panic(err)
	}
	snap, err := eng.Discover(context.Background())
	if err != nil {
		panic(err)
	}
	fmt.Println(snap.Tree()["site"])
	// Output: lab
}

func ExampleWithExternalExecutor() {
	run := func(ctx context.Context, file facts.ExternalSource, stdout, stderr io.Writer) error {
		if file.Kind != facts.ExternalExecutable {
			return errors.New("only direct executables supported")
		}
		cmd := exec.CommandContext(ctx, file.Path)
		cmd.Env = []string{"FACTER_EXTERNAL_FACTS_RUNNING=1"}
		cmd.WaitDelay = time.Second
		cmd.Stdout, cmd.Stderr = stdout, stderr
		return cmd.Run()
	}
	eng, err := facts.New(facts.WithoutCoreFacts(), facts.WithExternalDirs("inventory.d"), facts.WithExternalExecutor(run))
	if err != nil {
		panic(err)
	}
	snap, err := eng.Discover(context.Background())
	if err != nil {
		panic(err)
	}
	fmt.Println(snap.Tree())
}

func ExampleWithExternalFormat() {
	dir, err := os.MkdirTemp("", "inventory")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	name := "collector"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0700); err != nil {
		panic(err)
	}
	run := func(ctx context.Context, file facts.ExternalSource, stdout, stderr io.Writer) error {
		_, err := io.WriteString(stdout, `{"healthy":true}`)
		return err
	}
	eng, err := facts.New(facts.WithoutCoreFacts(), facts.WithExternalDirs(dir), facts.WithExternalExecutor(run), facts.WithExternalFormat(facts.JSONOnly))
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	snap, err := eng.Discover(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(snap.Tree()["healthy"])
	// Output: true
}
