package commands

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	goal "github.com/panyam/goapplib"
	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
	"github.com/panyam/sdl/lib/loader"
	"github.com/panyam/sdl/services/devenvbe"
	"github.com/panyam/sdl/web/server"
	skhttp "github.com/panyam/servicekit/http"
	"github.com/spf13/cobra"
)

var (
	showLogs      = true
	showStats     = true
	statsInterval = 30 * time.Second
	loadFiles     []string
)

// Serve command
var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the SDL server with web dashboard",
	Long: `Start the SDL server that hosts the simulation engine, web dashboard, and API endpoints.

The server provides:
- The workspace service over Connect on the web port (default :6060), which the CLI uses
- The web dashboard on the same port
- Server statistics and health monitoring

Example:
  # Terminal 1: Start server
  sdl serve

  # Terminal 2: Use CLI commands
  sdl load examples/contacts/contacts.sdl
  sdl use ContactsSystem
  sdl gen start
  sdl gen update lookups 50 --apply-flows
`,
	Run: func(cmd *cobra.Command, args []string) {
		// The loader resolves @stdlib/ itself; everything else comes from the local filesystem
		cfs := loader.NewCompositeFS()
		cfs.SetFallback(loader.NewLocalFS("")) // handles relative and absolute paths
		fsResolver := loader.NewFileSystemResolver(cfs)
		wsSvc := devenvbe.NewWorkspaceService(fsResolver)

		// The landing page and the RPC service share one workspace catalog
		sdlApp, _, _ := server.NewSdlApp()
		wsSvc.Workspaces = sdlApp.WorkspaceSvc
		path, rpc := sdlv1connect.NewWorkspaceServiceHandler(wsSvc)
		sdlApp.RPCRoutes = map[string]http.Handler{path: rpc}

		// Build HTTP handler
		handler := goal.CORS(sdlApp.Handler())

		log.Println("HTTP address:", gatewayAddress)
		goal.PrintStartupMessage(gatewayAddress)

		srv := &http.Server{
			Addr:    gatewayAddress,
			Handler: handler,
		}

		// ListenAndServeGraceful owns the process lifetime:
		// on SIGTERM/SIGINT → drain HTTP → exit
		if err := skhttp.ListenAndServeGraceful(srv,
			skhttp.WithDrainTimeout(10*time.Second),
		); err != nil {
			slog.Error("Server error", "error", err)
			os.Exit(1)
		}
		slog.Info("Server stopped")
	},
}

func init() {
	// Port and host are now handled by persistent flags in root.go
	serveCmd.Flags().BoolVar(&showLogs, "logs", true, "Show server logs")
	serveCmd.Flags().BoolVar(&showStats, "stats", true, "Show periodic statistics")
	serveCmd.Flags().DurationVar(&statsInterval, "stats-interval", 5*time.Second, "Statistics display interval")
	serveCmd.Flags().StringSliceVar(&loadFiles, "load", []string{}, "Initial SDL files to load on server startup")
	rootCmd.AddCommand(serveCmd)
}
