package strategy

import (
	"fmt"
	"log"
	"sync"

	"21-king/internal/rules"
)

// CompleteFunc is called after a job writes the published chart.
type CompleteFunc func(name string, chartPath string)

// Runner runs at most one strategy job in-process (sequential, resumable).
type Runner struct {
	Root       string
	OnComplete CompleteFunc

	mu      sync.Mutex
	current string
}

func NewRunner(root string) *Runner {
	if root == "" {
		root = DefaultJobsRoot()
	}
	return &Runner{Root: root}
}

// Start begins or resumes a job in the background. Returns current snapshot.
func (r *Runner) Start(ruleset rules.TableRules) (ProgressSnapshot, error) {
	job, err := OpenOrCreate(r.Root, ruleset)
	if err != nil {
		return ProgressSnapshot{}, err
	}
	snap, err := Snapshot(job.Dir)
	if err != nil {
		return ProgressSnapshot{}, err
	}
	if snap.Meta.Status == StatusCompleted {
		return snap, nil
	}

	r.mu.Lock()
	if r.current != "" && r.current != ruleset.Name {
		cur := r.current
		r.mu.Unlock()
		return snap, fmt.Errorf("another job is running (%s); wait or resume that one", cur)
	}
	if r.current == ruleset.Name {
		r.mu.Unlock()
		return snap, nil
	}
	r.current = ruleset.Name
	r.mu.Unlock()

	go func() {
		defer func() {
			r.mu.Lock()
			r.current = ""
			r.mu.Unlock()
		}()
		log.Printf("strategy job %s starting (resumable, sequential)", ruleset.Name)
		if err := job.Run(func(format string, args ...any) {
			log.Printf(format, args...)
		}); err != nil {
			log.Printf("strategy job %s failed: %v", ruleset.Name, err)
			return
		}
		if r.OnComplete != nil {
			r.OnComplete(ruleset.Name, PublishedChartPath(ruleset.Name))
		}
		log.Printf("strategy job %s finished", ruleset.Name)
	}()

	return Snapshot(job.Dir)
}

// Status returns progress for a named job.
func (r *Runner) Status(name string) (ProgressSnapshot, error) {
	return Snapshot(JobDir(r.Root, name))
}
