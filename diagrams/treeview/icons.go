package treeview

import (
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/types"
)

const builtinPack = "mermaid-treeview"

var builtinGlyphs = map[string]string{
	"folder": "M3 6.5A1.5 1.5 0 0 1 4.5 5h4.6l2.4 2.5h8A1.5 1.5 0 0 1 21 9v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18z",
	"file":   "M6.5 3h7L19 8.5v11a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 5 19.5v-15A1.5 1.5 0 0 1 6.5 3zM13.5 3v5.5H19",
}

type iconConfig struct {
	showIcons       bool
	defaultIconPack string
	filenameIcons   core.Config
	extensionIcons  core.Config
}

func detectIcon(name string, cfg iconConfig) string {
	if byName, ok := types.ConfigString(cfg.filenameIcons, name); ok && byName != "" {
		return byName
	}
	dot := strings.LastIndexByte(name, '.')
	if dot > 0 {
		ext := strings.ToLower(name[dot:])
		if v, ok := types.ConfigString(cfg.extensionIcons, ext); ok && v != "" {
			return v
		}
		if v, ok := types.ConfigString(cfg.extensionIcons, ext[1:]); ok && v != "" {
			return v
		}
	}
	return ""
}

func qualifyIcon(icon, defaultPack string) string {
	if strings.ContainsRune(icon, ':') {
		return icon
	}
	if _, ok := builtinGlyphs[icon]; ok || defaultPack == "" {
		return builtinPack + ":" + icon
	}
	return defaultPack + ":" + icon
}

func getNodeIcon(node *TreeNode, cfg iconConfig) (string, bool) {
	if node.Icon == "none" {
		return "", false
	}
	if node.Icon != "" {
		return qualifyIcon(node.Icon, cfg.defaultIconPack), true
	}
	if !cfg.showIcons {
		return "", false
	}
	if node.NodeType == "file" {
		detected := detectIcon(node.Name, cfg)
		if detected == "none" {
			return "", false
		}
		if detected != "" {
			return qualifyIcon(detected, cfg.defaultIconPack), true
		}
	}
	if node.NodeType == "directory" {
		return builtinPack + ":folder", true
	}
	return builtinPack + ":file", true
}

func loadIconConfig(config core.Config) iconConfig {
	c := types.ConfigRecord(config, "treeView")
	if c == nil {
		return iconConfig{}
	}
	show, _ := types.ConfigGet(c, "showIcons")
	pack, _ := types.ConfigString(c, "defaultIconPack")
	return iconConfig{
		showIcons:       types.Truthy(show),
		defaultIconPack: pack,
		filenameIcons:   types.ConfigRecord(c, "filenameIcons"),
		extensionIcons:  types.ConfigRecord(c, "extensionIcons"),
	}
}
