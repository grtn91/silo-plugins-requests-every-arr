// Package dispatch serves the plugin's four request_router.v1 capabilities
// from one gRPC server. Every RPC names the capability it is for, and the
// dispatcher hands it to that backend's router unchanged.
package dispatch

import (
	"context"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	arrrouter "github.com/grtn91/silo-plugins-requests-every-arr/internal/router/arr"
	holyarrsrouter "github.com/grtn91/silo-plugins-requests-every-arr/internal/router/holyarrs"
	seerrrouter "github.com/grtn91/silo-plugins-requests-every-arr/internal/router/seerr"
)

// The capability ids, as manifest.json declares them.
const (
	CapabilitySeerr    = "seerr"
	CapabilityRadarr   = "radarr"
	CapabilitySonarr   = "sonarr"
	CapabilityHolyArrs = "holyarrs"
)

// Server routes each RPC to the router of its capability.
type Server struct {
	pluginv1.UnimplementedRequestRouterServer
	routers map[string]pluginv1.RequestRouterServer
}

// New returns a dispatcher over the four backends.
func New() *Server {
	return NewWith(map[string]pluginv1.RequestRouterServer{
		CapabilitySeerr:    seerrrouter.New(),
		CapabilityRadarr:   arrrouter.NewRadarr(),
		CapabilitySonarr:   arrrouter.NewSonarr(),
		CapabilityHolyArrs: holyarrsrouter.New(),
	})
}

// NewWith returns a dispatcher over the given routers, keyed by capability id.
func NewWith(routers map[string]pluginv1.RequestRouterServer) *Server {
	return &Server{routers: routers}
}

// Capabilities lists the capability ids the dispatcher serves.
func (s *Server) Capabilities() []string {
	out := make([]string, 0, len(s.routers))
	for id := range s.routers {
		out = append(out, id)
	}
	return out
}

func (s *Server) router(capabilityID string) (pluginv1.RequestRouterServer, error) {
	if r, ok := s.routers[capabilityID]; ok {
		return r, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "unknown request_router capability %q", capabilityID)
}

func (s *Server) Fulfill(ctx context.Context, req *pluginv1.FulfillRequest) (*pluginv1.FulfillResponse, error) {
	r, err := s.router(req.GetCapabilityId())
	if err != nil {
		return nil, err
	}
	return r.Fulfill(ctx, req)
}

func (s *Server) CheckStatus(ctx context.Context, req *pluginv1.CheckStatusRequest) (*pluginv1.CheckStatusResponse, error) {
	r, err := s.router(req.GetCapabilityId())
	if err != nil {
		return nil, err
	}
	return r.CheckStatus(ctx, req)
}

func (s *Server) ListConfigOptions(ctx context.Context, req *pluginv1.ListConfigOptionsRequest) (*pluginv1.ListConfigOptionsResponse, error) {
	r, err := s.router(req.GetCapabilityId())
	if err != nil {
		return nil, err
	}
	return r.ListConfigOptions(ctx, req)
}

func (s *Server) TestConnection(ctx context.Context, req *pluginv1.TestConnectionRequest) (*pluginv1.TestConnectionResponse, error) {
	r, err := s.router(req.GetCapabilityId())
	if err != nil {
		return nil, err
	}
	return r.TestConnection(ctx, req)
}

func (s *Server) Validate(ctx context.Context, req *pluginv1.ValidateRequest) (*pluginv1.ValidateResponse, error) {
	r, err := s.router(req.GetCapabilityId())
	if err != nil {
		return nil, err
	}
	return r.Validate(ctx, req)
}
