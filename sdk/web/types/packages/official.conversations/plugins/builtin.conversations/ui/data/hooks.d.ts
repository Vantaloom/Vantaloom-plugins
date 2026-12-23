import type { ArtifactContentState, ConversationArtifact, ConversationFolder, ConversationLoadPhase, ConversationRecord, ConversationService, ConversationSnapshot, ConversationTimelineTick } from "../modules/conversation-data/api";
/** 会话数据服务（随服务插件换掉 / 停用而变）。 */
export declare function useConversations(): ConversationService;
/** 会话的事件（id 为 null 时给空的，不为了一个 null 去创建会话）。 */
export declare function useConversationEvents(id: string | null): ConversationSnapshot["events"];
export declare function useConversation(id: string): ConversationSnapshot;
export declare function useHomeConversationId(): string;
export declare function useConversationList(): ReadonlyArray<ConversationRecord>;
export declare function useConversationListStatus(): ConversationLoadPhase;
export declare function useConversationFolders(): ReadonlyArray<ConversationFolder>;
export declare function useConversationTags(): ReadonlyArray<string>;
export declare function useConversationTimeline(id: string): ReadonlyArray<ConversationTimelineTick> | null;
export declare function useConversationArtifacts(conversationId?: string): ReadonlyArray<ConversationArtifact>;
/** 这个会话的产物拉回来过了吗。 */
export declare function useConversationArtifactsReady(conversationId: string | undefined): boolean;
/** 一个产物的内容（id 为空时不读）。 */
export declare function useArtifactContent(artifactId: string | undefined, conversationId?: string): ArtifactContentState;
