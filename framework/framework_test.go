package framework

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/feature"
	"github.com/JDarwind/go-framework/types"
)

func local() *types.Config {
	return &types.Config{ProjectConfig: &types.ProjectConfig{Server: types.Server{Host: "127.0.0.1", Port: "0"}}}
}

func component(name string, log *[]string, startErr error) Component {
	return Component{
		Name:  name,
		Start: func(context.Context, *types.Config) error { *log = append(*log, "start "+name); return startErr },
		Stop:  func(context.Context) error { *log = append(*log, "stop "+name); return nil },
	}
}

type fakeDB struct{ closed bool }

func (*fakeDB) Connect() error    { return nil }
func (d *fakeDB) Close() error    { d.closed = true; return nil }
func (*fakeDB) IsConnected() bool { return true }

func TestServeAndStop(t *testing.T) {
	var log []string
	db := &fakeDB{}
	if _, err := database.GetDatabaseManager().AddDatabaseToList(db, "fake"); err != nil {
		t.Fatal(err)
	}

	f := New(local, feature.Flags{feature.WebAPI: true})
	f.Use(component("a", &log, nil), component("b", &log, nil))
	f.Routes(func() (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }), nil
	})
	address := make(chan string, 1)
	f.ConfigureServer(func(s *http.Server) {
		s.BaseContext = func(l net.Listener) context.Context {
			address <- l.Addr().String()
			return context.Background()
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.RunContext(ctx) }()

	select {
	case a := <-address:
		response, err := http.Get("http://" + a + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if string(body) != "ok" {
			t.Fatalf("body: %s", body)
		}
	case err := <-done:
		t.Fatalf("stopped early: %v", err)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if want := []string{"start a", "start b", "stop b", "stop a"}; !slices.Equal(log, want) {
		t.Fatalf("order: %v", log)
	}
	if _, err := database.GetDatabaseManager().GetDatabaseConnection("fake"); !db.closed || err == nil {
		t.Fatal("database not closed")
	}
}

func TestFailedStartStopsOnlyTheStarted(t *testing.T) {
	var log []string
	boom := errors.New("boom")
	f := New(local, nil)
	f.Use(component("a", &log, nil), component("b", &log, boom), component("c", &log, nil))

	if err := f.RunContext(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("error: %v", err)
	}
	if want := []string{"start a", "start b", "stop a"}; !slices.Equal(log, want) {
		t.Fatalf("order: %v", log)
	}
}

func TestWebAPISwitch(t *testing.T) {
	on := New(local, feature.Flags{feature.WebAPI: true})
	if err := on.RunContext(context.Background()); err == nil || !strings.Contains(err.Error(), "no router") {
		t.Fatalf("on without routes: %v", err)
	}

	off := New(local, nil)
	off.Routes(func() (http.Handler, error) { t.Fatal("router built with webapi off"); return nil, nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := off.RunContext(ctx); err != nil {
		t.Fatalf("off: %v", err)
	}
}
