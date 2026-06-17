package main

import (
	"context"
	"fmt"
	"strings"

	acp "github.com/carsonfarmer/go-acp-sdk"
)

func handleConfig(ctx context.Context, c *Client, args []string) error {
	if len(args) == 0 {
		resp, err := c.ResumeSession(ctx)
		if err != nil {
			return fmt.Errorf("resume session: %w", err)
		}
		if resp.Models != nil && resp.Models.CurrentModelID != "" {
			fmt.Printf("model: %s\n", resp.Models.CurrentModelID)
		}
		if resp.Modes != nil && resp.Modes.CurrentModeID != "" {
			fmt.Printf("mode: %s\n", resp.Modes.CurrentModeID)
		}
		for _, o := range resp.ConfigOptions {
			if o.Select != nil {
				if string(o.Select.ID) == "model" || string(o.Select.ID) == "mode" {
					continue
				}
				fmt.Printf("%s: %s\n", o.Select.ID, o.Select.CurrentValue)
			}
			if o.Boolean != nil {
				v := "off"
				if o.Boolean.CurrentValue {
					v = "on"
				}
				fmt.Printf("%s: %s\n", o.Boolean.ID, v)
			}
		}
		return nil
	}

	switch sub := args[0]; sub {
	case "get":
		if len(args) < 2 {
			return fmt.Errorf("get requires a key")
		}
		return configGet(ctx, c, args[1])
	case "set":
		if len(args) < 3 {
			return fmt.Errorf("set requires a key and value")
		}
		return configSet(ctx, c, args[1], args[2])
	case "list":
		if len(args) < 2 {
			return fmt.Errorf("list requires a key")
		}
		return configList(ctx, c, args)
	default:
		return fmt.Errorf("unknown config sub-command: %s (use get, set, or list)", sub)
	}
}

func configGet(ctx context.Context, c *Client, key string) error {
	resp, err := c.ResumeSession(ctx)
	if err != nil {
		return fmt.Errorf("resume session: %w", err)
	}
	switch key {
	case "model":
		if resp.Models == nil || resp.Models.CurrentModelID == "" {
			fmt.Println("(no model set)")
		} else {
			fmt.Println(resp.Models.CurrentModelID)
		}
	case "mode":
		if resp.Modes == nil || resp.Modes.CurrentModeID == "" {
			fmt.Println("(no mode set)")
		} else {
			fmt.Println(resp.Modes.CurrentModeID)
		}
	default:
		for _, o := range resp.ConfigOptions {
			if o.Select != nil && string(o.Select.ID) == key {
				fmt.Println(o.Select.CurrentValue)
				return nil
			}
			if o.Boolean != nil && string(o.Boolean.ID) == key {
				v := "off"
				if o.Boolean.CurrentValue {
					v = "on"
				}
				fmt.Println(v)
				return nil
			}
		}
		return fmt.Errorf("unknown config key: %s", key)
	}
	return nil
}

func configSet(ctx context.Context, c *Client, key, val string) error {
	switch key {
	case "model":
		return c.SetModel(ctx, acp.ModelID(val))
	case "mode":
		return c.SetMode(ctx, acp.SessionModeID(val))
	default:
		return c.SetConfigOption(ctx, key, val)
	}
}

func configList(ctx context.Context, c *Client, args []string) error {
	key := args[1]
	resp, err := c.ResumeSession(ctx)
	if err != nil {
		return fmt.Errorf("resume session: %w", err)
	}

	filter := ""
	for i := 2; i < len(args); i++ {
		if args[i] == "--filter" && i+1 < len(args) {
			filter = args[i+1]
			i++
		}
	}

	switch key {
	case "model":
		if resp.Models == nil {
			return nil
		}
		for _, m := range resp.Models.AvailableModels {
			if filter == "" || strings.Contains(string(m.ModelID), filter) {
				fmt.Printf("%-40s %s\n", m.ModelID, m.Name)
			}
		}
	case "mode":
		if resp.Modes == nil || resp.Modes.AvailableModes == nil {
			return nil
		}
		for _, m := range resp.Modes.AvailableModes {
			fmt.Printf("%-20s %s\n", m.ID, m.Name)
		}
	default:
		return fmt.Errorf("cannot list %s", key)
	}
	return nil
}
