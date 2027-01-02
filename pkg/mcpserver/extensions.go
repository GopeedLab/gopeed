package mcpserver

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/GopeedLab/gopeed/pkg/download"
	restmodel "github.com/GopeedLab/gopeed/pkg/rest/model"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type extensionID struct {
	Identity string `json:"identity" jsonschema:"Installed extension identity returned by install_extension or list_extensions"`
}

type installExtensionInput struct {
	Path string `json:"path,omitempty" jsonschema:"Absolute path to a folder containing manifest.json on the Gopeed host. The extension loads from this folder in development mode."`
	URL  string `json:"url,omitempty" jsonschema:"Git repository URL reachable from Gopeed. Append #subdirectory if the manifest is below the repository root."`
}

type extensionSummary struct {
	download.ExtensionInfo
	Enabled bool `json:"enabled"`
	DevMode bool `json:"devMode"`
}

func summarizeExtension(ext *download.Extension) extensionSummary {
	return extensionSummary{ExtensionInfo: *download.NewExtensionInfo(ext), Enabled: !ext.Disabled, DevMode: ext.DevMode}
}

type listExtensionsOutput struct {
	Extensions []extensionSummary `json:"extensions"`
}

type getExtensionInput struct {
	extensionID
	IncludeSettingValues bool `json:"includeSettingValues,omitempty" jsonschema:"Include configured values when needed. These may contain credentials."`
}

type extensionDetails struct {
	extensionSummary
	Description string               `json:"description,omitempty"`
	DevPath     string               `json:"devPath,omitempty"`
	Repository  *download.Repository `json:"repository,omitempty"`
	Scripts     []*download.Script   `json:"scripts,omitempty"`
	Settings    []*download.Setting  `json:"settings,omitempty"`
}

type extensionSettingsInput struct {
	extensionID
	Settings map[string]any `json:"settings" jsonschema:"Map of declared setting names to values of their manifest types. Supply only the settings to change."`
}

type extensionEnabledInput struct {
	extensionID
	Enabled bool `json:"enabled" jsonschema:"True to enable this extension or false to disable it"`
}

type extensionUpdateOutput struct {
	extensionID
	NewVersion string `json:"newVersion" jsonschema:"Version offered by the manifest repository or an empty string when none is available"`
}

func registerExtensionTools(server *mcp.Server, d *download.Downloader) {
	closedWorld, openWorld := false, true
	readLocal := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld}
	writeLocal := &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closedWorld}

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_extensions",
		Title:       "List installed extensions",
		Description: "List installed Gopeed extensions with identities, versions, and enabled states.",
		Annotations: readLocal,
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ *struct{}) (*mcp.CallToolResult, *listExtensionsOutput, error) {
		installed := d.GetExtensions()
		out := &listExtensionsOutput{Extensions: make([]extensionSummary, 0, len(installed))}
		for _, ext := range installed {
			out.Extensions = append(out.Extensions, summarizeExtension(ext))
		}
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:         "get_extension",
		Title:        "Inspect an installed extension",
		Description:  "Get an installed extension's version, enabled state, scripts, URL match rules, settings definitions, and installation source.",
		OutputSchema: toolOutputSchema[extensionDetails](),
		Annotations:  readLocal,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *getExtensionInput) (*mcp.CallToolResult, *extensionDetails, error) {
		ext, err := d.GetExtension(in.Identity)
		if err != nil {
			return nil, nil, err
		}
		if in.IncludeSettingValues {
			ext = restmodel.MaskExtensionPasswordSettings(ext)
		} else {
			for _, setting := range ext.Settings {
				setting.Value = nil
			}
		}
		return nil, &extensionDetails{
			extensionSummary: summarizeExtension(ext),
			Description:      ext.Description,
			DevPath:          ext.DevPath,
			Repository:       ext.Repository,
			Scripts:          ext.Scripts,
			Settings:         ext.Settings,
		}, nil
	})

	sourceSchema := toolInputSchema[installExtensionInput](nil)
	sourceSchema.OneOf = []*jsonschema.Schema{{Required: []string{"path"}}, {Required: []string{"url"}}}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "install_extension",
		Title:       "Install an extension",
		Description: "Install or refresh an extension from exactly one host folder or Git URL. Returns its identity for get_extension and later management.",
		InputSchema: sourceSchema,
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &openWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *installExtensionInput) (*mcp.CallToolResult, *extensionID, error) {
		var ext *download.Extension
		var err error
		switch {
		case in.Path != "":
			if !filepath.IsAbs(in.Path) {
				return nil, nil, fmt.Errorf("path must be absolute on the Gopeed host")
			}
			ext, err = d.InstallExtensionByFolder(in.Path, true)
		case in.URL != "":
			ext, err = d.InstallExtensionByGit(in.URL)
		default:
			return nil, nil, fmt.Errorf("provide a host path or Git URL")
		}
		if err != nil {
			return nil, nil, err
		}
		return nil, &extensionID{ext.Identity}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "set_extension_enabled",
		Title:       "Enable or disable an extension",
		Description: "Set whether Gopeed runs this extension on matching events.",
		Annotations: writeLocal,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *extensionEnabledInput) (*mcp.CallToolResult, *extensionEnabledInput, error) {
		if err := d.SwitchExtension(in.Identity, in.Enabled); err != nil {
			return nil, nil, err
		}
		return nil, in, nil
	})

	settingsSchema := toolInputSchema[extensionSettingsInput](nil)
	settingsSchema.Properties["settings"] = &jsonschema.Schema{Type: "object", MinProperties: new(1),
		AdditionalProperties: &jsonschema.Schema{Types: []string{"string", "number", "boolean", "null", "array"},
			Items: &jsonschema.Schema{Types: []string{"string", "number"}}}}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_extension_settings",
		Title:       "Update extension settings",
		Description: "Change selected settings declared by the extension. Use get_extension to discover names and types. For multiple settings supply an array of distinct declared values. A null clears an optional value.",
		InputSchema: settingsSchema,
		Annotations: writeLocal,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *extensionSettingsInput) (*mcp.CallToolResult, *extensionID, error) {
		ext, err := d.GetExtension(in.Identity)
		if err != nil {
			return nil, nil, err
		}
		if err := validateExtensionSettings(ext.Settings, in.Settings); err != nil {
			return nil, nil, err
		}
		if err := d.UpdateExtensionSettings(in.Identity, restmodel.FilterMaskedExtensionSettings(ext, in.Settings)); err != nil {
			return nil, nil, err
		}
		return nil, &in.extensionID, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "check_extension_update",
		Title:       "Check for an extension update",
		Description: "Check the extension manifest's Git repository for a different version. An empty newVersion means no candidate is available.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &openWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *extensionID) (*mcp.CallToolResult, *extensionUpdateOutput, error) {
		version, err := d.UpgradeCheckExtension(in.Identity)
		if err != nil {
			return nil, nil, err
		}
		return nil, &extensionUpdateOutput{extensionID: *in, NewVersion: version}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_extension",
		Title:       "Update an installed extension",
		Description: "Update a Git installation from the repository in its manifest. Refresh a development folder with install_extension and its host path.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &openWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *extensionID) (*mcp.CallToolResult, *extensionID, error) {
		ext, err := d.GetExtension(in.Identity)
		if err != nil {
			return nil, nil, err
		}
		if ext.DevMode {
			return nil, nil, fmt.Errorf("refresh this development extension with install_extension and its host path")
		}
		if ext.Repository == nil || ext.Repository.Url == "" {
			return nil, nil, fmt.Errorf("extension manifest does not declare a Git repository")
		}
		if err := d.UpgradeExtension(in.Identity); err != nil {
			return nil, nil, err
		}
		return nil, in, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "uninstall_extension",
		Title:       "Uninstall an extension",
		Description: "Uninstall an extension and delete its settings, extension storage, and WebView profile. Gopeed keeps development source folders.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: &closedWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in *extensionID) (*mcp.CallToolResult, *extensionID, error) {
		if err := d.DeleteExtension(in.Identity); err != nil {
			return nil, nil, err
		}
		return nil, in, nil
	})
}

func validateExtensionSettings(definitions []*download.Setting, changes map[string]any) error {
	fields := make(map[string]*download.Setting, len(definitions))
	for _, setting := range definitions {
		fields[setting.Name] = setting
	}
	for key, value := range changes {
		field, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown extension setting %q", key)
		}
		if field.Multiple {
			// The downloader validates the entire selection against the current manifest.
			continue
		}
		want := field.Type
		var got download.SettingType
		switch value.(type) {
		case nil:
			continue
		case string:
			got = download.SettingTypeString
		case float64:
			got = download.SettingTypeNumber
		case bool:
			got = download.SettingTypeBoolean
		}
		if want != got && !(want == download.SettingTypePassword && got == download.SettingTypeString) {
			return fmt.Errorf("setting %q requires a %s", key, want)
		}
	}
	return nil
}
