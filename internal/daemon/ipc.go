package daemon

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/neo/subman/internal/config"
	"github.com/neo/subman/internal/logger"
)

type ipcRequest struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type ipcResponse struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *ipcError       `json:"error,omitempty"`
}

type ipcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// IPCServer handles CLI-to-daemon communication over Unix socket.
type IPCServer struct {
	sockPath   string
	cfg        *config.Config
	log        *logger.Logger
	listener   net.Listener
	updateCh   chan string // signal scheduler to wake up
	shutdownCh chan struct{}
}

// NewIPCServer creates a new IPC server.
func NewIPCServer(sockPath string, cfg *config.Config, log *logger.Logger) *IPCServer {
	return &IPCServer{
		sockPath:   sockPath,
		cfg:        cfg,
		log:        log,
		updateCh:   make(chan string, 16),
		shutdownCh: make(chan struct{}),
	}
}

// Listen starts listening on the Unix socket.
func (s *IPCServer) Listen() error {
	os.Remove(s.sockPath)
	ln, err := net.Listen("unix", s.sockPath)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	s.listener = ln

	s.log.Info("ipc listening on %s", s.sockPath)

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-s.shutdownCh:
				return nil
			default:
				s.log.Error("accept: %v", err)
				continue
			}
		}
		go s.handleConn(conn)
	}
}

func (s *IPCServer) handleConn(conn net.Conn) {
	defer conn.Close()

	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)

	var req ipcRequest
	if err := dec.Decode(&req); err != nil {
		s.log.Error("ipc decode: %v", err)
		return
	}

	s.log.Info("ipc request: %s", req.Method)

	var resp ipcResponse
	resp.ID = req.ID

	switch req.Method {
	case "ping":
		resp.Result, _ = json.Marshal("pong")

	case "reload":
		// Reload config from disk, then wake scheduler
		newCfg, err := config.Load(s.cfg.Path())
		if err != nil {
			resp.Error = &ipcError{Code: -1, Message: err.Error()}
		} else {
			s.cfg.Defaults = newCfg.Defaults
			s.cfg.Subscriptions = newCfg.Subscriptions
			resp.Result, _ = json.Marshal("ok")
			select {
			case s.updateCh <- "":
			default:
			}
		}

	case "update":
		type updateParams struct {
			Name string `json:"name"`
		}
		var params updateParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &ipcError{Code: -1, Message: "invalid params"}
		} else {
			sub := s.cfg.FindSubscription(params.Name)
			if sub == nil {
				resp.Error = &ipcError{Code: -2, Message: fmt.Sprintf("subscription %q not found", params.Name)}
			} else {
				result := updateOne(s.cfg, sub, s.log, false)
				s.log.Info("ipc update %s: %s", params.Name, result)
				select {
				case s.updateCh <- params.Name:
				default:
				}
				if err := s.cfg.Save(); err != nil {
					s.log.Error("save after update: %v", err)
				}
				resp.Result, _ = json.Marshal(result)
			}
		}

	case "update_all":
		type resultEntry struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		}
		var results []resultEntry
		var mu sync.Mutex
		sem := make(chan struct{}, 5)
		var wg sync.WaitGroup

		for i := range s.cfg.Subscriptions {
			wg.Add(1)
			go func(sub *config.Subscription) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				status := updateOne(s.cfg, sub, s.log, false)
				mu.Lock()
				results = append(results, resultEntry{Name: sub.Name, Status: status})
				mu.Unlock()
			}(&s.cfg.Subscriptions[i])
		}
		wg.Wait()

		resp.Result, _ = json.Marshal(results)
		s.cfg.Save()

	case "shutdown":
		resp.Result, _ = json.Marshal("bye")
		enc.Encode(resp)
		close(s.shutdownCh)
		return

	default:
		resp.Error = &ipcError{Code: -3, Message: fmt.Sprintf("unknown method: %s", req.Method)}
	}

	if err := enc.Encode(resp); err != nil {
		s.log.Error("ipc encode: %v", err)
	}
}

// Close shuts down the IPC server.
func (s *IPCServer) Close() {
	if s.listener != nil {
		s.listener.Close()
	}
	os.Remove(s.sockPath)
}
