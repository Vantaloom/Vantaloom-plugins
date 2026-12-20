package convlife

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	conversationsv1 "vantaloom.dev/proto/gen/vantaloom/plugins/conversations/v1"
	"vantaloom.dev/proto/gen/vantaloom/plugins/conversations/v1/conversationsv1connect"
)

type fakeStore struct {
	conversationsv1connect.UnimplementedConversationsServiceHandler
	mu   sync.Mutex
	fail bool
}

func (f *fakeStore) ListConversations(_ context.Context, req *connect.Request[conversationsv1.ListConversationsRequest]) (*connect.Response[conversationsv1.ListConversationsResponse], error) {
	f.mu.Lock()
	fail := f.fail
	f.mu.Unlock()
	if fail {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("starting"))
	}
	if req.Msg.GetPage().GetCursor() == "" {
		return connect.NewResponse(&conversationsv1.ListConversationsResponse{
			Items: []*conversationsv1.ConversationItem{{Id: "c-1"}}, PageMeta: &commonv1.PageMeta{HasMore: true, NextCursor: "p2"},
		}), nil
	}
	return connect.NewResponse(&conversationsv1.ListConversationsResponse{Items: []*conversationsv1.ConversationItem{{Id: "c-2"}}}), nil
}

func (f *fakeStore) WatchConversations(ctx context.Context, _ *connect.Request[conversationsv1.WatchConversationsRequest], stream *connect.ServerStream[conversationsv1.WatchConversationsResponse]) error {
	if err := stream.Send(&conversationsv1.WatchConversationsResponse{
		Kind: conversationsv1.ConversationDeltaKind_CONVERSATION_DELTA_KIND_CONVERSATION_UPSERT, ConversationId: "c-1",
	}); err != nil {
		return err
	}
	if err := stream.Send(&conversationsv1.WatchConversationsResponse{
		Kind: conversationsv1.ConversationDeltaKind_CONVERSATION_DELTA_KIND_CONVERSATION_REMOVE, ConversationId: "c-9",
	}); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

func serve(t *testing.T, f *fakeStore) conversationsv1connect.ConversationsServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	path, h := conversationsv1connect.NewConversationsServiceHandler(f)
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return conversationsv1connect.NewConversationsServiceClient(srv.Client(), srv.URL)
}

func TestAllConversationIDsReadsEveryPage(t *testing.T) {
	f := &fakeStore{}
	cli := serve(t, f)
	ids, err := AllConversationIDs(context.Background(), cli)
	if err != nil || len(ids) != 2 || !ids["c-1"] || !ids["c-2"] {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
	f.fail = true
	if ids, err := AllConversationIDs(context.Background(), cli); err == nil || ids != nil {
		t.Fatalf("an unreadable list must be an error and no list: %v %v", ids, err)
	}
}

func TestFollowReconcilesThenReportsRemovals(t *testing.T) {
	cli := serve(t, &fakeStore{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reconciled := make(chan map[string]bool, 1)
	removed := make(chan string, 1)
	go Follow(ctx, "test", cli,
		func(_ context.Context, existing map[string]bool) { reconciled <- existing },
		func(_ context.Context, id string) { removed <- id })
	select {
	case existing := <-reconciled:
		if !existing["c-1"] || !existing["c-2"] {
			t.Fatalf("reconcile got %v", existing)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no reconcile on connect")
	}
	select {
	case id := <-removed:
		if id != "c-9" {
			t.Fatalf("removed %q (an upsert is not a removal)", id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the removal was not reported")
	}
}
