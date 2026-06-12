package cli

import (
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// ipcClient communicates with the daemon over Unix socket.
type ipcClient struct {
	conn net.Conn
	enc  *json.Encoder
	dec  *json.Decoder
}

type ipcRequest struct {
	ID     string      `json:"id"`
	Method string      `json:"method"`
	Params interface{} `json:"params,omitempty"`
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

func (e *ipcError) Error() string {
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

func newIPCClient(sockPath string) (*ipcClient, error) {
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		return nil, err
	}
	return &ipcClient{
		conn: conn,
		enc:  json.NewEncoder(conn),
		dec:  json.NewDecoder(conn),
	}, nil
}

func (c *ipcClient) Call(method string, params interface{}) (string, error) {
	req := ipcRequest{
		ID:     fmt.Sprintf("%d", time.Now().UnixNano()),
		Method: method,
		Params: params,
	}
	if err := c.enc.Encode(req); err != nil {
		return "", fmt.Errorf("send: %w", err)
	}

	var resp ipcResponse
	if err := c.dec.Decode(&resp); err != nil {
		return "", fmt.Errorf("recv: %w", err)
	}

	if resp.Error != nil {
		return "", resp.Error
	}

	// Unwrap JSON string
	var s string
	if err := json.Unmarshal(resp.Result, &s); err != nil {
		return string(resp.Result), nil
	}
	return s, nil
}

func (c *ipcClient) Close() error {
	return c.conn.Close()
}
