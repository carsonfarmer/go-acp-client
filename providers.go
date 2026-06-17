package main

import (
	"context"
	"fmt"
)

func handleProviders(ctx context.Context, c *Client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("providers requires sub-command: list, set, or disable")
	}
	sub, args := args[0], args[1:]
	switch sub {
	case "list":
		providers, err := c.ListProviders(ctx)
		if err != nil {
			return err
		}
		for _, p := range providers {
			fmt.Printf("%-12s  %-10s  %s\n", p.ID, p.Supported[0], p.Current)
		}
		return nil
	case "set":
		if len(args) < 3 {
			return fmt.Errorf("providers set requires id, apiType, and baseUrl")
		}
		return c.SetProviders(ctx, args[0], args[1], args[2])
	case "disable":
		if len(args) < 1 {
			return fmt.Errorf("providers disable requires an id")
		}
		return c.DisableProviders(ctx, args[0])
	default:
		return fmt.Errorf("unknown providers sub-command: %s", sub)
	}
}
