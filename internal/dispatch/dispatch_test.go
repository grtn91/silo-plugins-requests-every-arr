package dispatch

import (
	"context"
	"slices"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// recorder answers every RPC with its own name in the message.
type recorder struct {
	pluginv1.UnimplementedRequestRouterServer
	name  string
	calls *[]string
}

func (r recorder) Fulfill(context.Context, *pluginv1.FulfillRequest) (*pluginv1.FulfillResponse, error) {
	*r.calls = append(*r.calls, r.name+".Fulfill")
	return &pluginv1.FulfillResponse{Message: r.name}, nil
}

func (r recorder) CheckStatus(context.Context, *pluginv1.CheckStatusRequest) (*pluginv1.CheckStatusResponse, error) {
	*r.calls = append(*r.calls, r.name+".CheckStatus")
	return &pluginv1.CheckStatusResponse{}, nil
}

func (r recorder) ListConfigOptions(context.Context, *pluginv1.ListConfigOptionsRequest) (*pluginv1.ListConfigOptionsResponse, error) {
	*r.calls = append(*r.calls, r.name+".ListConfigOptions")
	return &pluginv1.ListConfigOptionsResponse{}, nil
}

func (r recorder) TestConnection(context.Context, *pluginv1.TestConnectionRequest) (*pluginv1.TestConnectionResponse, error) {
	*r.calls = append(*r.calls, r.name+".TestConnection")
	return &pluginv1.TestConnectionResponse{Message: r.name}, nil
}

func (r recorder) Validate(context.Context, *pluginv1.ValidateRequest) (*pluginv1.ValidateResponse, error) {
	*r.calls = append(*r.calls, r.name+".Validate")
	return &pluginv1.ValidateResponse{}, nil
}

func TestDispatchRoutesByCapability(t *testing.T) {
	var calls []string
	d := NewWith(map[string]pluginv1.RequestRouterServer{
		"a": recorder{name: "a", calls: &calls},
		"b": recorder{name: "b", calls: &calls},
	})
	ctx := context.Background()
	_, _ = d.Fulfill(ctx, &pluginv1.FulfillRequest{CapabilityId: "b"})
	_, _ = d.CheckStatus(ctx, &pluginv1.CheckStatusRequest{CapabilityId: "a"})
	_, _ = d.ListConfigOptions(ctx, &pluginv1.ListConfigOptionsRequest{CapabilityId: "b"})
	_, _ = d.TestConnection(ctx, &pluginv1.TestConnectionRequest{CapabilityId: "a"})
	_, _ = d.Validate(ctx, &pluginv1.ValidateRequest{CapabilityId: "b"})
	want := []string{"b.Fulfill", "a.CheckStatus", "b.ListConfigOptions", "a.TestConnection", "b.Validate"}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestDispatchRejectsUnknownCapability(t *testing.T) {
	d := New()
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"Fulfill":     func() error { _, err := d.Fulfill(ctx, &pluginv1.FulfillRequest{CapabilityId: "lidarr"}); return err },
		"CheckStatus": func() error { _, err := d.CheckStatus(ctx, &pluginv1.CheckStatusRequest{}); return err },
		"ListConfigOptions": func() error {
			_, err := d.ListConfigOptions(ctx, &pluginv1.ListConfigOptionsRequest{CapabilityId: "arr"})
			return err
		},
		"TestConnection": func() error {
			_, err := d.TestConnection(ctx, &pluginv1.TestConnectionRequest{CapabilityId: "x"})
			return err
		},
		"Validate": func() error { _, err := d.Validate(ctx, &pluginv1.ValidateRequest{CapabilityId: "x"}); return err },
	} {
		if status.Code(call()) != codes.InvalidArgument {
			t.Errorf("%s: want InvalidArgument", name)
		}
	}
}

func TestNewServesTheFourBackends(t *testing.T) {
	got := New().Capabilities()
	slices.Sort(got)
	if want := []string{"holyarrs", "radarr", "seerr", "sonarr"}; !slices.Equal(got, want) {
		t.Fatalf("capabilities = %v, want %v", got, want)
	}
}
