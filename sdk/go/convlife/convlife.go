// Package convlife keeps a plugin's per-conversation data in step with the conversation store (R13–R15): a plugin
// that keeps something per conversation (browsing data, agent runtime folders, folder bindings…) drops it when the
// conversation is deleted, and catches up on deletions made while it was not running. Reading the list is all or
// nothing: a list that cannot be read whole drops nothing.
package convlife

import (
	"context"
	"errors"
	"log"
	"time"

	"connectrpc.com/connect"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	conversationsv1 "vantaloom.dev/proto/gen/vantaloom/plugins/conversations/v1"
)

// Lister is the part of the conversations client AllConversationIDs needs.
type Lister interface {
	ListConversations(context.Context, *connect.Request[conversationsv1.ListConversationsRequest]) (*connect.Response[conversationsv1.ListConversationsResponse], error)
}

// Watcher is the part of the conversations client Follow needs.
type Watcher interface {
	Lister
	WatchConversations(context.Context, *connect.Request[conversationsv1.WatchConversationsRequest]) (*connect.ServerStreamForClient[conversationsv1.WatchConversationsResponse], error)
}

// AllConversationIDs reads the whole conversation list (archived included), page by page.
func AllConversationIDs(ctx context.Context, client Lister) (map[string]bool, error) {
	out := map[string]bool{}
	cursor := ""
	for range 1000 {
		lCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		res, err := client.ListConversations(lCtx, connect.NewRequest(&conversationsv1.ListConversationsRequest{
			Target:          &commonv1.NodeTarget{NodeId: "local"},
			Page:            &commonv1.PageRequest{Cursor: cursor, Limit: 500},
			IncludeArchived: true,
		}))
		cancel()
		if err != nil {
			return nil, err
		}
		for _, c := range res.Msg.GetItems() {
			out[c.GetId()] = true
		}
		meta := res.Msg.GetPageMeta()
		if !meta.GetHasMore() || meta.GetNextCursor() == "" || meta.GetNextCursor() == cursor {
			return out, nil
		}
		cursor = meta.GetNextCursor()
	}
	return nil, errors.New("the conversation list did not end")
}

// Follow runs until ctx ends: each time the conversation store's directory stream (re)connects, reconcile gets the
// whole list of existing conversations (to drop what belongs to ones deleted meanwhile); every conversation removed
// afterwards is passed to removed. It reconnects on its own; name labels its log lines.
func Follow(ctx context.Context, name string, client Watcher, reconcile func(ctx context.Context, existing map[string]bool), removed func(ctx context.Context, conversationID string)) {
	backoff := time.Second
	for ctx.Err() == nil {
		stream, err := client.WatchConversations(ctx, connect.NewRequest(&conversationsv1.WatchConversationsRequest{
			Target: &commonv1.NodeTarget{NodeId: "local"}, DirectoryOnly: true,
		}))
		if err == nil {
			backoff = time.Second
			if existing, lErr := AllConversationIDs(ctx, client); lErr != nil {
				log.Printf("[%s] list the conversations to drop data of deleted ones: %v", name, lErr)
			} else if reconcile != nil {
				reconcile(ctx, existing)
			}
			for stream.Receive() {
				msg := stream.Msg()
				if msg.GetKind() == conversationsv1.ConversationDeltaKind_CONVERSATION_DELTA_KIND_CONVERSATION_REMOVE && removed != nil {
					removed(ctx, msg.GetConversationId())
				}
			}
			err = stream.Err()
			_ = stream.Close()
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("[%s] conversation directory stream: %v (reconnecting)", name, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}
