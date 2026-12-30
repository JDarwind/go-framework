// Package framework starts and stops an application: features, the application's own
// components and the web server. The application only says what it needs.
//
//	f := framework.New(project.Config, features.All())
//	f.Routes(func() (http.Handler, error) { return routes.NewRouter(), nil })
//	err := f.Run()
package framework

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JDarwind/go-framework/config"
	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/feature"
	"github.com/JDarwind/go-framework/server"
	"github.com/JDarwind/go-framework/types"
)

// shutdownTimeout bounds the web server shutdown and, separately, the components' one.
const shutdownTimeout = 10 * time.Second

// Component is something the application adds to the framework. It is always on.
type Component struct {
	// Name identifies the component in errors.
	Name string
	// Start runs after the features, in the order of Use. ctx ends when the application stops.
	Start func(ctx context.Context, cfg *types.Config) error
	// Stop runs after the web server has stopped, in reverse order, only if Start succeeded.
	Stop func(ctx context.Context) error
}

// Framework is one application. Create it with New.
type Framework struct {
	config     *types.Config
	flags      feature.Flags
	components []Component
	routes     func() (http.Handler, error)
	configure  []func(*http.Server)
}

// New loads .env and the configuration returned by configFn.
func New(configFn func() *types.Config, flags feature.Flags) *Framework {
	cfg := config.NewConfigManager(&config.ConfigOptions{Config: configFn}).GetConfig()
	return &Framework{config: cfg, flags: flags}
}

// Config returns the loaded configuration.
func (f *Framework) Config() *types.Config {
	return f.config
}

// Use adds components.
func (f *Framework) Use(components ...Component) {
	f.components = append(f.components, components...)
}

// Routes sets the router of the feature.WebAPI feature. build is called after every
// component has started, so it can use what they created.
func (f *Framework) Routes(build func() (http.Handler, error)) {
	f.routes = build
}

// ConfigureServer changes the web server after the framework has set its defaults.
func (f *Framework) ConfigureServer(configure func(*http.Server)) {
	f.configure = append(f.configure, configure)
}

// Run is RunContext until SIGINT or SIGTERM. A second signal kills the process.
func (f *Framework) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)
	return f.RunContext(ctx)
}

// RunContext starts the features, the components and the web server, waits for ctx to
// end or the server to fail, then stops everything in reverse order. What was started
// is stopped also when the startup fails.
func (f *Framework) RunContext(ctx context.Context) (err error) {
	defer func() { err = errors.Join(err, database.CloseAll()) }()
	if err := feature.Start(f.config, f.flags); err != nil {
		return err
	}

	started := 0
	defer func() { err = errors.Join(err, f.stop(f.components[:started])) }()
	for _, component := range f.components {
		if component.Start != nil {
			if err := component.Start(ctx, f.config); err != nil {
				return fmt.Errorf("component %s: %w", component.Name, err)
			}
		}
		started++
	}

	if !f.flags[feature.WebAPI] {
		<-ctx.Done()
		return nil
	}
	if err := f.serve(ctx); err != nil {
		return fmt.Errorf("feature %s: %w", feature.WebAPI, err)
	}
	return nil
}

func (f *Framework) serve(ctx context.Context) error {
	if f.routes == nil {
		return errors.New("no router: call Routes before Run")
	}
	router, err := f.routes()
	if err != nil {
		return err
	}

	settings := f.config.ProjectConfig.Server
	httpServer := &http.Server{
		Addr:              net.JoinHostPort(settings.Host, settings.Port),
		Handler:           server.InitMuxWithRoutes(router),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	for _, configure := range f.configure {
		configure(httpServer)
	}

	listener, err := net.Listen("tcp", httpServer.Addr)
	if err != nil {
		return err
	}
	slog.Info("web server listening", "address", listener.Addr().String())

	failed := make(chan error, 1)
	go func() { failed <- httpServer.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err = httpServer.Shutdown(shutdown)
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("web server shutdown timed out, closing the open connections")
		return httpServer.Close()
	}
	return err
}

func (f *Framework) stop(components []Component) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	var errs []error
	for i := len(components) - 1; i >= 0; i-- {
		if components[i].Stop == nil {
			continue
		}
		if err := components[i].Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("component %s: %w", components[i].Name, err))
		}
	}
	return errors.Join(errs...)
}
