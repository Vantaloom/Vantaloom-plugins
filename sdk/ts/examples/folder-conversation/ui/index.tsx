import { SquarePenIcon } from "lucide-react"
import type { Context } from "@vantaloom/workbench-kernel"
import type { ContextMenuExtensionProps } from "@vantaloom/ui/components/context-menu"
import { toast } from "@vantaloom/ui/components/sonner"
import { resolveInitialConversationPool } from "@vantaloom/plugin-sdk/plugins/acp/api"
import { NewConversationContextSubMenu } from "@vantaloom/plugin-sdk/plugins/conversation-list/api"
import type { NewConversationTarget } from "@vantaloom/plugin-sdk/plugins/conversation-list/extension-points"
import { SHELL_SLOTS } from "@vantaloom/plugin-sdk/plugins/shell/extension-points"
import { isSidebarFolderTarget } from "@vantaloom/plugin-sdk/plugins/sidebar/extension-points"
import { registerMessages, t } from "@vantaloom/plugin-sdk/shared/i18n"
import { MESSAGES, NS } from "./i18n"

export const inject = ["ui", "conversations", "shell", "machines"]

export function apply(ctx: Context) {
  ctx.effect(() => registerMessages(NS, MESSAGES))
  ctx.ui.contributeSlot<ContextMenuExtensionProps>(SHELL_SLOTS.contextMenu, {
    id: "folder-conversation.create",
    render({ target, menuKind }) {
      if (menuKind !== "context" || !isSidebarFolderTarget(target) || target.scope !== "conversations") return null
      const folderId = target.id
      if (!folderId) return null

      const create = (agent: NewConversationTarget) => {
        if (!ctx.conversations.folders().some((folder) => folder.id === folderId)) {
          toast.error(t(NS, "missing"))
          return
        }
        const pool = agent.trackMode && agent.connectionPoolKey
          ? agent
          : resolveInitialConversationPool(ctx, agent.runtime, agent.machine)
        const record = ctx.conversations.create({
          machine: agent.machine,
          runtime: agent.runtime,
          runtimeName: agent.runtimeName,
          launchConfigJson: agent.launchConfigJson,
          trackMode: pool.trackMode,
          connectionPoolKey: pool.connectionPoolKey,
          temporary: agent.temporary,
        })
        ctx.conversations.update(record.id, { folderId })
        target.expand()
        ctx.shell.navigate(`/conversations/${record.id}`)
      }
      return <NewConversationContextSubMenu icon={<SquarePenIcon />} label={t(NS, "create")} onPick={create} />
    },
  })
}
