package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

type SwarmType int

const (
	SwarmStatus SwarmType = iota
	SwarmSync
	SwarmPrune
)

type Job struct {
	Path string
	Type SwarmType
}

type Result struct {
	Path    string
	Success bool
	Output  string
	Err     error
}

type Fleet struct {
	NumWorkers int
	Jobs       chan Job
	Results    chan Result
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
}

func NewFleet(numWorkers int) *Fleet {
	ctx, cancel := context.WithCancel(context.Background())
	return &Fleet{
		NumWorkers: numWorkers,
		Jobs:       make(chan Job, 1000),
		Results:    make(chan Result, 1000),
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (f *Fleet) Start() {
	for i := 0; i < f.NumWorkers; i++ {
		f.wg.Add(1)
		go f.worker()
	}

	go func() {
		f.wg.Wait()
		close(f.Results)
	}()
}

func (f *Fleet) Stop() {
	f.cancel()
}

func (f *Fleet) worker() {
	defer f.wg.Done()
	for {
		select {
		case <-f.ctx.Done():
			return
		case job, ok := <-f.Jobs:
			if !ok {
				return
			}
			result := f.execute(job)
			select {
			case f.Results <- result:
			case <-f.ctx.Done():
				return
			}
		}
	}
}

func runGit(ctx context.Context, repoPath string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoPath
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(errBuf.String())
		if message == "" {
			message = strings.TrimSpace(outBuf.String())
		}
		if message != "" {
			return "", fmt.Errorf("git %s: %w: %s", args[0], err, message)
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(outBuf.String()), nil
}

func pruneGoneBranches(ctx context.Context, repoPath string) (string, error) {
	if _, err := runGit(ctx, repoPath, "fetch", "-p"); err != nil {
		return "", err
	}
	refs, err := runGit(ctx, repoPath, "for-each-ref", "--format=%(refname:short) %(upstream:track)", "refs/heads")
	if err != nil {
		return "", err
	}
	var pruned []string
	for _, line := range strings.Split(refs, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasSuffix(line, "[gone]") {
			continue
		}
		branch := strings.TrimSpace(strings.TrimSuffix(line, "[gone]"))
		if branch == "" {
			continue
		}
		if _, err := runGit(ctx, repoPath, "branch", "-D", branch); err != nil {
			return "", err
		}
		pruned = append(pruned, branch)
	}
	if len(pruned) == 0 {
		return "Clean", nil
	}
	return fmt.Sprintf("Pruned %d branch(es)", len(pruned)), nil
}

func (f *Fleet) execute(job Job) Result {
	var output string
	var err error

	switch job.Type {
	case SwarmStatus:
		output, err = runGit(f.ctx, job.Path, "status", "--porcelain")
	case SwarmSync:
		output, err = runGit(f.ctx, job.Path, "pull", "--rebase", "--autostash")
	case SwarmPrune:
		output, err = pruneGoneBranches(f.ctx, job.Path)
	default:
		return Result{Path: job.Path, Success: false, Err: fmt.Errorf("unknown swarm type")}
	}

	customOutput := output
	if job.Type == SwarmStatus {
		if output == "" && err == nil {
			customOutput = "Clean"
		} else if err == nil {
			customOutput = "Changes pending"
		}
	} else if job.Type == SwarmSync {
		if err == nil {
			customOutput = "Synced"
		} else {
			customOutput = "Failed"
		}
	} else if err != nil {
		customOutput = "Failed"
	}

	return Result{
		Path:    job.Path,
		Success: err == nil,
		Output:  customOutput,
		Err:     err,
	}
}
