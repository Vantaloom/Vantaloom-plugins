package runtimectl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"connectrpc.com/connect"

	runtimev1 "vantaloom.dev/proto/gen/vantaloom/runtime/v1"
	"vantaloom.dev/proto/gen/vantaloom/runtime/v1/runtimev1connect"
	"vantaloom.dev/sdk/go/transport"
)

func TestValidate(t *testing.T) {
	ok := []struct {
		gc    int32
		limit int64
	}{{100, 0}, {10, 0}, {2000, 0}, {50, MinMemoryLimit}, {GCOff, 512 << 20}}
	for _, c := range ok {
		if err := Validate(c.gc, c.limit); err != nil {
			t.Errorf("Validate(%d, %d) = %v", c.gc, c.limit, err)
		}
	}
	bad := []struct {
		gc    int32
		limit int64
	}{{9, 0}, {2001, 0}, {0, 0}, {-2, 512 << 20}, {100, 1 << 20}, {GCOff, 0}}
	for _, c := range bad {
		if err := Validate(c.gc, c.limit); err == nil {
			t.Errorf("Validate(%d, %d) accepted", c.gc, c.limit)
		}
	}
}

func TestParseEnv(t *testing.T) {
	for in, want := range map[string]int32{"": 100, "off": GCOff, "50": 50, "junk": 100, "-1": GCOff, " 200 ": 200} {
		if got := ParseGOGC(in); got != want {
			t.Errorf("ParseGOGC(%q) = %d, want %d", in, got, want)
		}
	}
	for in, want := range map[string]int64{"": 0, "off": 0, "1024": 1024, "512MiB": 512 << 20, "2GiB": 2 << 30, "4KiB": 4096, "7B": 7, "x": 0, "-5": 0} {
		if got := ParseGOMEMLIMIT(in); got != want {
			t.Errorf("ParseGOMEMLIMIT(%q) = %d, want %d", in, got, want)
		}
	}
	if g, m := EnvValues(GCOff, 256<<20); g != "off" || ParseGOMEMLIMIT(m) != 256<<20 {
		t.Fatalf("EnvValues(off, 256 MiB) = %q, %q", g, m)
	}
	if g, m := EnvValues(150, 0); g != "150" || m != "off" || ParseGOGC(g) != 150 || ParseGOMEMLIMIT(m) != 0 {
		t.Fatalf("EnvValues(150, none) = %q, %q", g, m)
	}
}

// The service as the kernel reaches it: set GOGC and a limit, read them back, collect, and put the process back.
func TestServiceRoundTrip(t *testing.T) {
	orig := Stats()
	t.Cleanup(func() { _ = Apply(orig.GetGcPercent(), orig.GetMemoryLimitBytes()) })

	mux := http.NewServeMux()
	Mount(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := runtimev1connect.NewPluginRuntimeServiceClient(srv.Client(), srv.URL, transport.DefaultConnectOptions()...)
	ctx := context.Background()

	set, err := client.SetGcTuning(ctx, connect.NewRequest(&runtimev1.SetGcTuningRequest{GcPercent: 50, MemoryLimitBytes: 1 << 30}))
	if err != nil {
		t.Fatal(err)
	}
	if set.Msg.GetStats().GetGcPercent() != 50 || set.Msg.GetStats().GetMemoryLimitBytes() != 1<<30 {
		t.Fatalf("after set: %+v", set.Msg.GetStats())
	}
	got, err := client.GetRuntimeStats(ctx, connect.NewRequest(&runtimev1.GetRuntimeStatsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Msg.GetStats(); s.GetPid() != int32(os.Getpid()) || s.GetGcPercent() != 50 || s.GetHeapAllocBytes() == 0 {
		t.Fatalf("stats: %+v", s)
	}
	if _, err := client.SetGcTuning(ctx, connect.NewRequest(&runtimev1.SetGcTuningRequest{GcPercent: GCOff})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("GOGC off without a limit: %v", err)
	}
	if Stats().GetGcPercent() != 50 {
		t.Fatal("a refused setting changed the process")
	}

	gc, err := client.CollectGarbage(ctx, connect.NewRequest(&runtimev1.CollectGarbageRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if gc.Msg.GetAfter().GetNumGc() <= gc.Msg.GetBefore().GetNumGc() {
		t.Fatalf("no collection ran: before %d after %d", gc.Msg.GetBefore().GetNumGc(), gc.Msg.GetAfter().GetNumGc())
	}

	if _, err := client.SetGcTuning(ctx, connect.NewRequest(&runtimev1.SetGcTuningRequest{GcPercent: 100})); err != nil {
		t.Fatal(err)
	}
	if s := Stats(); s.GetGcPercent() != 100 || s.GetMemoryLimitBytes() != 0 {
		t.Fatalf("back to the defaults: %+v", s)
	}
}
