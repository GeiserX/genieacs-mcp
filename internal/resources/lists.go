package resources

import (
	"context"

	"github.com/geiserx/genieacs-mcp/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterFilesList wires genieacs://files/list into the server.
func RegisterFilesList(s *server.MCPServer, acs *client.ACSClient) {
	addList(s, "genieacs://files/list", "Stored file list",
		"Returns a JSON array with the metadata of every file stored on GenieACS: firmware images, configuration files "+
			"and vendor files. Each entry has _id (the file name, which download_firmware takes as file_id), length, "+
			"uploadDate and metadata (fileType, oui, productClass, version). Use it to find the right firmware before "+
			"calling download_firmware. Returns an empty array when no file is stored.",
		acs.ListFiles)
}

// RegisterVirtualParameters wires genieacs://virtual_parameters/list into the server.
func RegisterVirtualParameters(s *server.MCPServer, acs *client.ACSClient) {
	addList(s, "genieacs://virtual_parameters/list", "Virtual parameter list",
		"Returns a JSON array of every virtual parameter on GenieACS, each with its _id (the name devices show as "+
			"VirtualParameters.<name>) and script (the JavaScript that computes it). Read it before changing one with "+
			"manage_virtual_parameter. Returns an empty array when none is defined.",
		acs.ListVirtualParameters)
}

// addList registers a fixed resource whose content is one NBI list.
func addList(s *server.MCPServer, uri, name, description string, list func(context.Context) ([]byte, error)) {
	res := mcp.NewResource(uri, name,
		mcp.WithResourceDescription(description),
		mcp.WithMIMEType("application/json"),
	)
	s.AddResource(res, func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		body, err := list(ctx)
		if err != nil {
			return nil, err
		}
		return []mcp.ResourceContents{
			mcp.TextResourceContents{URI: uri, MIMEType: "application/json", Text: string(body)},
		}, nil
	})
}
