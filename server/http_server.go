package server

import (
	"github.com/JDarwind/go-framework/config"
	"github.com/JDarwind/go-framework/network/httpkit"
	"log/slog"
	"net/http"
	"os"
	"strings"
)

// InitMuxWithRoutes mounts router under the configured prefix, applies httpkit.Instrument
// and makes the JSON logger of httpkit the default one of slog and log.
func InitMuxWithRoutes(router http.Handler) *http.ServeMux {
	slog.SetDefault(httpkit.NewLogger(os.Stdout))

	cfg := config.GetConfigManager().GetConfig()

	server := http.NewServeMux()
	root := http.NewServeMux()
	root.Handle("/", httpkit.Instrument(server))

	rawPrefix := strings.TrimSpace(cfg.ProjectConfig.Server.Prefix)
	if rawPrefix == "" || rawPrefix == "/" {
		server.Handle("/", router)
		return root
	}

	prefix := strings.TrimRight(rawPrefix, "/")

	server.Handle(prefix+"/", http.StripPrefix(prefix, router))

	server.Handle(prefix, http.RedirectHandler(prefix+"/", http.StatusMovedPermanently))

	return root
}
