package tools

import (
	"github.com/geiserx/genieacs-mcp/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewManageVirtualParameter returns the manage_virtual_parameter tool, which
// uploads, replaces or deletes a GenieACS virtual parameter script by name.
func NewManageVirtualParameter(acs *client.ACSClient) (mcp.Tool, server.ToolHandlerFunc) {
	tool := newTool("manage_virtual_parameter", hints("Create, replace or delete virtual parameter", false, true, true),
		mcp.WithDescription(
			"Create, replace or delete a GenieACS virtual parameter. A virtual parameter is a JavaScript script that GenieACS "+
				"runs for every device that has it declared, to give one name to a value that differs by data model "+
				"(for example the WAN IP under TR-098 and TR-181). Devices show it as VirtualParameters.<name>, readable with "+
				"get_parameter and searchable with search_devices. Replacing a script changes that value for every device, and "+
				"a script can write device parameters when it declares them, so treat it as code running on your ACS. "+
				"action=\"put\" uploads or overwrites the script (raw JavaScript, not JSON); action=\"delete\" removes it. "+
				"Read genieacs://virtual_parameters/list first. "+
				"Example script: const m = declare(\"Device.DeviceInfo.ModelName\", {value: Date.now()}); "+
				"return {writable: false, value: [m.value[0], \"xsd:string\"]};",
		),
		mcp.WithString("action",
			mcp.Required(),
			mcp.Enum("put", "delete"),
			mcp.Description("\"put\" creates or replaces the script, \"delete\" removes it."),
		),
		mcp.WithString("name",
			mcp.Required(),
			mcp.MinLength(1),
			mcp.Pattern(`^[^.]+$`),
			mcp.Description("The virtual parameter name, e.g. \"wanIp\"; devices show it as VirtualParameters.wanIp. It cannot contain a dot."),
		),
		mcp.WithString("script",
			mcp.Description("For action=\"put\": the JavaScript source. Ignored for \"delete\"."),
		),
	)
	return tool, scriptHandler("Virtual parameter", acs.PutVirtualParameter, acs.DeleteVirtualParameter)
}
