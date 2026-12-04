package commands

import (
	"context"
	"fmt"
	"maps"
	"slices"

	v1 "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
	"github.com/spf13/cobra"
)

// Canvas state management commands use shared API client from api.go

// Canvas state management commands

var loadCmd = &cobra.Command{
	Use:   "load [file]",
	Short: "Load an SDL file into the server",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		err := withWorkspaceClient(func(client sdlv1connect.WorkspaceServiceClient, ctx context.Context) error {
			_, err := client.LoadFile(ctx, &v1.LoadFileRequest{
				WorkspaceId: workspaceID,
				SdlFilePath: args[0],
			})
			return err
		})

		if err != nil {
			fmt.Printf("❌ Failed to load file: %v\n", err)
			if err.Error() == "cannot connect to SDL server: failed to connect to gRPC server at localhost:9090: context deadline exceeded" {
				fmt.Printf("\nTo use SDL commands, first start the server:\n")
				fmt.Printf("   sdl serve\n")
			}
			return
		}

		fmt.Printf("✅ Loaded %s successfully (canvas: %s)\n", args[0], workspaceID)
	},
}

var useCmd = &cobra.Command{
	Use:   "use [system]",
	Short: "Select the active system",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		err := withWorkspaceClient(func(client sdlv1connect.WorkspaceServiceClient, ctx context.Context) error {
			_, err := client.UseSystem(ctx, &v1.UseSystemRequest{
				WorkspaceId: workspaceID,
				SystemName:  args[0],
			})
			return err
		})

		if err != nil {
			fmt.Printf("❌ Failed to use system: %v\n", err)
			return
		}

		fmt.Printf("✅ Now using system: %s\n", args[0])
	},
}

var setCmd = &cobra.Command{
	Use:   "set [parameter] [value]",
	Short: "Set a parameter value",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		err := withWorkspaceClient(func(client sdlv1connect.WorkspaceServiceClient, ctx context.Context) error {
			resp, err := client.SetParameter(ctx, &v1.SetParameterRequest{
				WorkspaceId: workspaceID,
				Path:        args[0],
				NewValue:    args[1],
			})
			if err != nil {
				return err
			}
			if !resp.Success {
				return fmt.Errorf("%s", resp.ErrorMessage)
			}
			return nil
		})

		if err != nil {
			fmt.Printf("❌ Failed to set parameter: %v\n", err)
			return
		}

		fmt.Printf("✅ Set %s = %s\n", args[0], args[1])
	},
}

var getCmd = &cobra.Command{
	Use:   "get [parameter]",
	Short: "View parameter values",
	Args:  cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		err := withWorkspaceClient(func(client sdlv1connect.WorkspaceServiceClient, ctx context.Context) error {
			path := ""
			if len(args) > 0 {
				path = args[0]
			}

			resp, err := client.GetParameters(ctx, &v1.GetParametersRequest{
				WorkspaceId: workspaceID,
				Path:        path,
			})
			if err != nil {
				return err
			}

			if len(resp.Parameters) == 0 {
				if path == "" {
					fmt.Println("No parameters set")
				} else {
					fmt.Printf("Parameter '%s' not found\n", path)
				}
				return nil
			}

			for _, key := range slices.Sorted(maps.Keys(resp.Parameters)) {
				fmt.Printf("%s = %s\n", key, resp.Parameters[key])
			}

			return nil
		})

		if err != nil {
			fmt.Printf("❌ Failed to get parameters: %v\n", err)
		}
	},
}

var infoCmd = &cobra.Command{
	Use:   "info",
	Short: "Show current canvas state",
	Run: func(cmd *cobra.Command, args []string) {
		err := withWorkspaceClient(func(client sdlv1connect.WorkspaceServiceClient, ctx context.Context) error {
			resp, err := client.GetWorkspace(ctx, &v1.GetWorkspaceRequest{
				Id: workspaceID,
			})
			if err != nil {
				return err
			}

			canvas := resp.Workspace
			fmt.Printf("SDL Canvas State:\n")
			fmt.Printf("🆔 Workspace ID: %s\n", canvas.Id)

			if canvas.ActiveDesign != "" {
				fmt.Printf("🎯 Active System: %s\n", canvas.ActiveDesign)
			}

			// TODO: When Canvas proto is updated to include generators and metrics
			// if len(canvas.Generators) > 0 {
			//     fmt.Printf("⚡ Generators: %d\n", len(canvas.Generators))
			// }
			// if len(canvas.Metrics) > 0 {
			//     fmt.Printf("📊 Metrics: %d\n", len(canvas.Metrics))
			// }

			return nil
		})

		if err != nil {
			fmt.Printf("❌ Failed to get canvas info: %v\n", err)
		}
	},
}

func init() {
	// Add commands to root (server flag is now persistent on root command)
	rootCmd.AddCommand(loadCmd)
	rootCmd.AddCommand(useCmd)
	rootCmd.AddCommand(setCmd)
	rootCmd.AddCommand(getCmd)
	rootCmd.AddCommand(infoCmd)
}
