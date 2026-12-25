// Command computer-use serves two desktop tools over the Model Context
// Protocol: AX, app-scoped accessibility observation and action, and GUI,
// full-desktop screenshots and absolute-pixel input. On Linux it drives the
// signed-in desktop session through an embedded Python AT-SPI2 and X11
// provider.
//
// Run "computer-use mcp" to start the stdio server, or "computer-use call"
// to invoke a tool once from the command line.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/contract"
	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/core"
	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/transport"

	// The provider installs the platform backend in init().
	_ "github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/provider"
)

// version is set at release build time from the repository VERSION file.
var version = "dev"

func main() {
	// A stdio reader may be blocked inside a tool when its host exits.
	// Only opt-in direct children follow the original parent, never a PID lookup.
	if runtime.GOOS == "darwin" && len(os.Args) > 1 && os.Args[1] == "mcp" {
		if raw := os.Getenv("COMPUTER_USE_MACOS_OWNER_PID"); raw != "" {
			owner, err := strconv.Atoi(raw)
			if err != nil || owner <= 1 || os.Getppid() != owner {
				fmt.Fprintln(os.Stderr, "invalid macOS MCP owner")
				os.Exit(1)
			}
			go func() {
				for os.Getppid() == owner {
					time.Sleep(100 * time.Millisecond)
				}
				// Closing the private socket also trips the native provider guard.
				os.Exit(1)
			}()
		}
	}
	contract.ServerVersion = version
	err := transport.RunCLI(os.Args[1:], os.Stdout)
	core.ShutdownPlatformRuntime()
	if err != nil {
		var exit *transport.ExitError
		if !errors.As(err, &exit) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(transport.ExitStatusOf(err))
	}
}
