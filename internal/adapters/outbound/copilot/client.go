package copilot

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"sync"

	"github.com/harness-gateway/harness-gateway/internal/buildinfo"
	sdk "github.com/microsoft/copilot-sdk/go/v2"
	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

// Each operation owns its client/process. Authentication stays in the CLI.
// Cancellation closes the bridge to unblock pending I/O. The operation owner
// retires the SDK and collects errors only after SDK calls return.
func (h *Harness) connect(ctx context.Context) (*sdk.Client, *rpc.ServerRPC, *cliBridge, func() error, error) {
	path := h.Path
	if path == "" {
		path = "copilot"
	}
	resolved, err := exec.LookPath(path)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("find copilot: %w", err)
	}
	bridge, err := startBridge(ctx, resolved, h.Directory)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("start copilot: %w", err)
	}
	client := sdk.NewClient(&sdk.ClientOptions{
		Mode: sdk.ModeEmpty, Runtime: bridgeConnection(bridge),
		ClientInfo: &sdk.ClientInfo{ApplicationName: "Harness-Gateway", ApplicationVersion: buildinfo.Version},
	})
	// Cancellation only closes our transport. SDK operations may still be
	// reading client fields; retire the SDK after those operations have returned.
	stopClient := sync.OnceValue(func() error {
		closeErr := bridge.Close()
		client.ForceStop()
		return errors.Join(bridge.Err(), closeErr)
	})
	stopOnCancel := context.AfterFunc(ctx, func() { _ = bridge.Close() })
	stop := func() error { stopOnCancel(); return stopClient() }
	if err := client.Start(ctx); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("start copilot: %w", errors.Join(ctx.Err(), err, stop()))
	}
	connection := client.RPC
	if err := ctx.Err(); err != nil {
		_ = stop()
		return nil, nil, nil, nil, err
	}
	if connection == nil {
		return nil, nil, nil, nil, errors.Join(fmt.Errorf("copilot connection closed during startup"), stop())
	}
	return client, connection, bridge, stop, nil
}

func (h *Harness) Models(ctx context.Context) (ids []string, err error) {
	client, _, _, stop, err := h.connect(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, stop()) }()
	models, err := client.ListModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("copilot model discovery: %w", err)
	}
	ids = make([]string, 0, len(models))
	for _, model := range models {
		if model.Policy != nil && model.Policy.State == "disabled" {
			continue
		}
		if model.ID != "" {
			ids = append(ids, model.ID)
		}
	}
	return ids, nil
}

func bridgeConnection(bridge *cliBridge) sdk.TCPConnection {
	return sdk.TCPConnection{Host: "127.0.0.1", Port: bridge.listener.Addr().(*net.TCPAddr).Port, ConnectionToken: bridge.token}
}

func sessionOptions(model, directory, state string) *sdk.CreateSessionOptions {
	return &sdk.CreateSessionOptions{
		Model: model, WorkingDirectory: directory, ConfigDirectory: state,
		EnableConfigDiscovery: sdk.Bool(false),
		State: sdk.SessionStateOptions{
			EnableCrossSessionStore: sdk.Bool(false),
			InfiniteSessions:        &sdk.InfiniteSessionConfig{Enabled: sdk.Bool(false)},
		},
		Events:       sdk.SessionEventOptions{Streaming: sdk.Bool(true)},
		Tools:        sdk.SessionToolOptions{AvailableTools: []string{}},
		Instructions: sdk.CreateSessionInstructionOptions{SkipCustomInstructions: sdk.Bool(true)},
		Skills:       sdk.SessionSkillOptions{Enabled: sdk.Bool(false)},
		Hooks:        sdk.SessionHookOptions{EnableRepositoryHooks: sdk.Bool(false)},
	}
}

// CheckProtocol initializes the CLI without creating a session or running inference.
func (h *Harness) CheckProtocol(ctx context.Context) error {
	_, _, _, stop, err := h.connect(ctx)
	if err != nil {
		return err
	}
	return stop()
}
