package mcp

import (
	"context"
	"strings"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func (s *Server) registerConfigPromptTransferTools() {
	export := mcp.NewTool("export_shared_prompts_kandev",
		mcp.WithDescription("Export saved prompts as a portable document (type kandev_prompts, version 1), returned as JSON text. Without names it returns every prompt, built-ins first then by name. With names it returns only those prompts in list order and fails if a name does not exist. Surrounding whitespace in names is ignored."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithArray("names",
			mcp.Items(map[string]any{typeKey: stringType}),
			mcp.Description("Optional exact saved prompt names to export. Surrounding whitespace is ignored. Omit to export every prompt."),
		),
	)
	s.mcpServer.AddTool(export, s.wrapHandler(export.Name, s.exportSharedPromptsHandler()))

	importTool := mcp.NewTool("import_shared_prompts_kandev",
		mcp.WithDescription("Import saved prompts from a portable document: the YAML or JSON envelope produced by export_shared_prompts_kandev (type kandev_prompts, version 1). New names are created as manual prompts; names that already exist are skipped unchanged. The whole document is validated before anything is created. Requires org.config.manage. Returns the created and skipped names."),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString(documentArg, mcp.Required(), mcp.Description("The portable prompt document as a YAML or JSON string.")),
	)
	s.mcpServer.AddTool(importTool, s.wrapHandler(importTool.Name, s.importSharedPromptsHandler()))
}

// exportSharedPromptsHandler type-checks the optional names argument and
// forwards it unchanged; a missing names argument exports every prompt. The
// backend handler owns name trimming and document assembly.
func (s *Server) exportSharedPromptsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw, present := req.GetArguments()["names"]
		if !present {
			return s.forwardToBackend(ctx, ws.ActionMCPExportSharedPrompts, nil)
		}
		list, ok := raw.([]interface{})
		if !ok {
			return mcp.NewToolResultError("names must be an array of strings"), nil
		}
		names := make([]string, 0, len(list))
		for _, item := range list {
			name, ok := item.(string)
			if !ok {
				return mcp.NewToolResultError("names must be an array of strings"), nil
			}
			names = append(names, name)
		}
		return s.forwardToBackend(ctx, ws.ActionMCPExportSharedPrompts, map[string]interface{}{"names": names})
	}
}

// importSharedPromptsHandler forwards the document verbatim; the backend
// handler owns whole-document validation and the create/skip rules.
func (s *Server) importSharedPromptsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		document := req.GetString(documentArg, "")
		if strings.TrimSpace(document) == "" {
			return mcp.NewToolResultError("document is required"), nil
		}
		return s.forwardToBackend(ctx, ws.ActionMCPImportSharedPrompts, map[string]interface{}{documentArg: document})
	}
}
