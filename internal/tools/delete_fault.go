package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/geiserx/genieacs-mcp/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewDeleteFault returns the delete_fault tool, which clears one fault record.
func NewDeleteFault(acs *client.ACSClient) (mcp.Tool, server.ToolHandlerFunc) {
	tool := newTool("delete_fault", hints("Clear device fault", false, true, true),
		mcp.WithDescription(
			"Clear one fault record of a CPE device in GenieACS. While a fault stands, GenieACS stops running the tasks or "+
				"provisions of that fault's channel on the device; clearing it lets them run again at the next inform. "+
				"Use it after fixing the cause (a missing file, a wrong parameter in a preset), or the fault comes back. "+
				"To run one faulted task again, retry_task is usually what you want. The fault id is \"<device id>:<channel>\", "+
				"exactly as the _id field of genieacs://faults/{device_id} lists it. "+
				"Example: delete_fault(fault_id=\"202BC1-BM632w-000001:default\").",
		),
		mcp.WithString("fault_id",
			mcp.Required(),
			mcp.MinLength(3),
			mcp.Description("The fault's _id, \"<device id>:<channel>\", from genieacs://faults/{device_id}."),
		),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		faultID, err := req.RequireString("fault_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if i := strings.LastIndex(faultID, ":"); i <= 0 || i == len(faultID)-1 {
			return mcp.NewToolResultError("fault_id must be \"<device id>:<channel>\", as the _id field of genieacs://faults/{device_id} shows it"), nil
		}
		resp, err := acs.DeleteFault(ctx, faultID)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("Fault %s cleared. ACS response: %s", faultID, string(resp))), nil
	}
	return tool, handler
}
