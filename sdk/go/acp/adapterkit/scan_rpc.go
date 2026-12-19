package adapterkit

import (
	"context"

	"connectrpc.com/connect"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

// ScanExternalSessions streams real-time scan progress (`scanned / total / current_label`) for manual
// on-demand session & legacy project discovery (`S101-07`). When an adapter only implements `ListExternalSessions`,
// it falls back cleanly to a single completed progress frame.
func (h *Handler) ScanExternalSessions(
	ctx context.Context,
	req *connect.Request[acphostv1.AcpAdapterServiceScanExternalSessionsRequest],
	stream *connect.ServerStream[acphostv1.AcpAdapterServiceScanExternalSessionsResponse],
) error {
	if h.spec.ScanExternalSessions != nil {
		err := h.spec.ScanExternalSessions(ctx, req.Msg, func(msg *acphostv1.AcpAdapterServiceScanExternalSessionsResponse) error {
			return stream.Send(msg)
		})
		if err != nil {
			return connect.NewError(connect.CodeInternal, err)
		}
		return nil
	}
	if h.spec.ListExternalSessions == nil {
		return stream.Send(&acphostv1.AcpAdapterServiceScanExternalSessionsResponse{Done: true})
	}
	res, err := h.spec.ListExternalSessions(ctx, &acphostv1.AcpAdapterServiceListExternalSessionsRequest{
		WorkspaceCwd: req.Msg.GetWorkspaceCwd(),
		Limit:        500,
		Query:        req.Msg.GetQuery(),
		ExtraBinDirs: req.Msg.GetExtraBinDirs(),
		UserOverride: req.Msg.GetUserOverride(),
	})
	if err != nil {
		return connect.NewError(connect.CodeInternal, err)
	}
	total := uint32(len(res.GetSessions()))
	return stream.Send(&acphostv1.AcpAdapterServiceScanExternalSessionsResponse{
		Scanned:        total,
		Total:          total,
		Done:           true,
		Sessions:       res.GetSessions(),
		LegacyProjects: res.GetLegacyProjects(),
		StoreDirs:      res.GetStoreDirs(),
	})
}
