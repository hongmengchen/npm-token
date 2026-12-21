package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

//go:embed plugin.json
var pluginManifest []byte

//go:embed v2/plugin.json
var harnessDeskManifest []byte

// Handle metadata before any configuration, authentication or UI initialization.
func pluginInfo(args []string, out io.Writer) bool {
	if len(args) != 1 {
		return false
	}
	if args[0] == "--hd-manifest-v2" {
		_, err := out.Write(harnessDeskManifest)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return true
	}
	if args[0] == "--hd-check-v2" {
		_, _ = fmt.Fprintln(out, `{"protocol":2,"status":"unknown","message":"暂时无法确认凭据状态"}`)
		return true
	}
	if args[0] != "--plugin-manifest" {
		return false
	}
	var manifest map[string]any
	if err := json.Unmarshal(pluginManifest, &manifest); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	manifest["version"] = version
	encoded, err := json.Marshal(manifest)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err = out.Write(encoded); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return true
}

func inDesk() bool {
	return os.Getenv("HARNESS_DESK_PLUGIN") == "npm-token"
}

func exitHint() string {
	if inDesk() {
		return "返回 Harness Desk"
	}
	if os.Getenv("HMCK_PLUGIN_PROTOCOL") == "1" {
		return "返回 Harness Terminal"
	}
	return "退出"
}
