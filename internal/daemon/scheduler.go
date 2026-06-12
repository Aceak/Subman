package daemon

import (
	"os"
	"sync"
	"time"

	"github.com/neo/subman/internal/config"
	"github.com/neo/subman/internal/logger"
)

// Scheduler manages periodic subscription updates.
type Scheduler struct {
	cfg      *config.Config
	log      *logger.Logger
	updateCh chan string // IPC wake-up channel
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

// NewScheduler creates a new scheduler.
func NewScheduler(cfg *config.Config, log *logger.Logger, updateCh chan string) *Scheduler {
	return &Scheduler{
		cfg:      cfg,
		log:      log,
		updateCh: updateCh,
		stopCh:   make(chan struct{}),
	}
}

// Start begins the scheduling loop.
func (s *Scheduler) Start() {
	s.wg.Add(1)
	go s.loop()
	s.log.Info("scheduler started")
}

// Stop halts the scheduling loop.
func (s *Scheduler) Stop() {
	close(s.stopCh)
	s.wg.Wait()
	s.log.Info("scheduler stopped")
}

func (s *Scheduler) loop() {
	defer s.wg.Done()

	// On startup, download any missing config files
	s.checkMissingFiles()

	// Then run any subscriptions that are due for update
	s.runDueUpdates()

	for {
		nextWake := s.nextWakeTime()
		timer := time.NewTimer(nextWake)

		select {
		case <-s.stopCh:
			timer.Stop()
			return
		case <-s.updateCh:
			timer.Stop()
			// Config changed or manual trigger — recheck files and due updates
			s.checkMissingFiles()
			s.runDueUpdates()
			continue
		case <-timer.C:
			s.runDueUpdates()
		}
	}
}

func (s *Scheduler) nextWakeTime() time.Duration {
	minWait := 24 * time.Hour

	for i := range s.cfg.Subscriptions {
		sub := &s.cfg.Subscriptions[i]
		if sub.AutoUpdate == nil || !*sub.AutoUpdate {
			continue
		}
		if sub.NextUpdate == "" {
			// No next update set, schedule soon
			return 10 * time.Second
		}
		next, err := time.Parse(time.RFC3339, sub.NextUpdate)
		if err != nil {
			return 10 * time.Second
		}
		wait := time.Until(next)
		if wait < minWait {
			minWait = wait
		}
	}

	if minWait < 10*time.Second {
		return 10 * time.Second
	}
	return minWait
}

// checkMissingFiles downloads subscriptions whose output files don't exist on disk.
// Skips silently on download failure.
func (s *Scheduler) checkMissingFiles() {
	var missing []*config.Subscription

	for i := range s.cfg.Subscriptions {
		sub := &s.cfg.Subscriptions[i]
		outPath := s.cfg.OutputPath(sub)
		if _, err := os.Stat(outPath); os.IsNotExist(err) {
			missing = append(missing, sub)
		}
	}

	if len(missing) == 0 {
		return
	}

	s.log.Info("checking %d missing config files", len(missing))

	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup

	for _, sub := range missing {
		wg.Add(1)
		go func(sub *config.Subscription) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			status := updateOne(s.cfg, sub, s.log, false)
			if sub.LastStatus == "failed" {
				s.log.Warn("skip %s: %s", sub.Name, status)
			} else {
				s.log.Info("init download %s: %s", sub.Name, status)
			}
		}(sub)
	}
	wg.Wait()

	if err := s.cfg.Save(); err != nil {
		s.log.Error("save config after missing check: %v", err)
	}
}

func (s *Scheduler) runDueUpdates() {
	now := time.Now()
	var due []*config.Subscription

	for i := range s.cfg.Subscriptions {
		sub := &s.cfg.Subscriptions[i]
		if sub.AutoUpdate == nil || !*sub.AutoUpdate {
			continue
		}
		if sub.NextUpdate == "" {
			due = append(due, sub)
			continue
		}
		next, err := time.Parse(time.RFC3339, sub.NextUpdate)
		if err != nil || now.After(next) || now.Equal(next) {
			due = append(due, sub)
		}
	}

	if len(due) == 0 {
		return
	}

	s.log.Info("running %d due updates", len(due))

	// Parallel download, max 5 concurrent
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup

	cfg := s.cfg
	log := s.log
	for _, sub := range due {
		wg.Add(1)
		go func(sub *config.Subscription) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			status := updateOne(cfg, sub, log, false)
			log.Info("update %s: %s", sub.Name, status)
		}(sub)
	}
	wg.Wait()

	// Save updated state
	if err := s.cfg.Save(); err != nil {
		s.log.Error("save config after updates: %v", err)
	}
}
