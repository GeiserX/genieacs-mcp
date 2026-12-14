package tools

import (
	"context"

	"github.com/geiserx/genieacs-mcp/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewFactoryReset returns the factory_reset tool.
func NewFactoryReset(acs *client.ACSClient) (mcp.Tool, server.ToolHandlerFunc) {
	tool := newTool("factory_reset", hints("Factory reset device", false, true, false),
		mcp.WithDescription(
			"Reset a CPE device to its factory defaults through GenieACS. The device wipes its configuration (Wi-Fi names "+
				"and keys, PPPoE credentials, port forwards) and reboots, and the subscriber loses service until GenieACS "+
				"provisions it again at its next inform (bootstrap). Use it only when the user explicitly asks for a factory "+
				"reset of this device; a reboot_device is enough to recover most devices. "+
				"GenieACS queues the task and sends a connection request at once: status \"done\" means the device accepted it "+
				"in that session, \"queued\" means it runs at the device's next inform. "+
				"Example: factory_reset(device_id=\"202BC1-BM632w-000001\").",
		),
		deviceIDParam(),
		mcp.WithOutputSchema[TaskOutput](),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		devID, err := req.RequireString("device_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		res, err := acs.FactoryReset(ctx, devID)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return taskResult(devID, "Factory reset", res), nil
	}
	return tool, handler
}
