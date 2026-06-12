package daemon

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/neo/subman/internal/config"
	"github.com/neo/subman/internal/logger"
	"github.com/neo/subman/internal/state"
)

// Run starts the daemon process.
func Run(configPath string) error {
	dir := dirFromConfig(configPath)

	// Write state file
	statePath := dir + "/state.json"
	if err := state.Write(statePath, os.Getpid(), "0.1.0"); err != nil {
		return err
	}
	defer os.Remove(statePath)

	// Init logger
	logPath := dir + "/daemon.log"
	log, err := logger.New(logPath)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer log.Close()

	log.Info("daemon starting, config: %s", configPath)

	// Load config
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Error("load config: %v", err)
		return err
	}

	// Start IPC server
	ipc := NewIPCServer(sockFilePath(configPath), cfg, log)
	go func() {
		if err := ipc.Listen(); err != nil {
			log.Error("ipc server: %v", err)
		}
	}()

	// Start scheduler
	sched := NewScheduler(cfg, log, ipc.updateCh)
	sched.Start()

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	select {
	case sig := <-sigCh:
		log.Info("received %v, shutting down", sig)
	case <-ipc.shutdownCh:
		log.Info("received shutdown via IPC")
	}

	sched.Stop()
	ipc.Close()
	log.Info("daemon stopped")

	return nil
}

func sockFilePath(configPath string) string {
	dir := dirFromConfig(configPath)
	return dir + "/daemon.sock"
}

func dirFromConfig(configPath string) string {
	for i := len(configPath) - 1; i >= 0; i-- {
		if configPath[i] == '/' {
			return configPath[:i]
		}
	}
	return "."
}
