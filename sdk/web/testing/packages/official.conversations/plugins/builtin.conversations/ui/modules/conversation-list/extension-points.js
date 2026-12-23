const CONVERSATION_LIST_SEAMS = {
  /** 面板整块（override 即可换掉一整块面板）。 */
  conversationsPanel: "sidebar.panel.conversations",
  projectsPanel: "sidebar.panel.projects",
  /** 会话行（会话面板与工程里的会话共用）。props: ConversationRowProps */
  conversationRow: "sidebar.conversation.row",
  /**
   * 「新建对话」「新建自定义智能体」两个加号点开的下拉菜单的内容。props: NewConversationMenuProps
   * 默认：能连别的机器时「选机器 ▸ 那台的运行时」，否则直接列本机的 agent 运行时（缝 agentRuntimeItems）。
   */
  newConversationMenu: "sidebar.new-conversation.menu",
  /**
   * 一台机器上能选的 agent 运行时（一项项 DropdownMenuItem），选了调 pick。props: AgentRuntimeItemsProps
   * 默认只有 Vantaloom 自己；ACP 插件把它换成 Vantaloom + 那台机器上经 ACP 接的（Claude Code / Codex …）。
   */
  agentRuntimeItems: "sidebar.new-conversation.runtimes"
};
const CONVERSATIONS_RAIL_ID = "home";
const CONVERSATION_LIST_SLOTS = {
  /** 会话面板标题「会话」右边紧挨着的小图标按钮（收件箱）。用 HeaderIconButton。context: void */
  conversationsHeaderTitle: "sidebar.conversations.header-title",
  /** 会话面板标题行右侧的图标按钮（核心：新建自定义智能体 / 新建对话）。用 HeaderIconButton。context: void */
  conversationsHeaderActions: "sidebar.conversations.header-actions",
  /** 会话面板「…」视图菜单里「操作」一节的附加项（DropdownMenuItem）。context: void */
  conversationsViewMenu: "sidebar.conversations.view-menu",
  /** 工程面板标题行右侧的图标按钮（builtin.projects：新建工程）。用 HeaderIconButton。context: void */
  projectsHeaderActions: "sidebar.projects.header-actions",
  /** 工程面板「…」视图菜单里「操作」一节的附加项（DropdownMenuItem）。context: void */
  projectsViewMenu: "sidebar.projects.view-menu",
  /** 工程面板空白处右键菜单最前面的项（builtin.projects：新建工程）。context: ProjectsPanelMenuContext */
  projectsPanelMenu: "sidebar.projects.panel-menu",
  /** 工程行右侧、鼠标悬停才出现的按钮（builtin.projects：工程名右边的「+」在工程里新建会话）。
   *  用 RowHoverButton。context: ProjectContext */
  projectActions: "sidebar.project.actions",
  /** 工程的菜单（行尾悬停的 ··· 与右键菜单共用一份；builtin.projects：工程设置、删除工程）。
   *  context: ProjectMenuContext（用里面的 Item / Separator 写菜单项） */
  projectMenu: "sidebar.project.menu",
  /** 会话行的 ··· 菜单与右键菜单（两处共用一份）。context: ConversationMenuContext */
  conversationMenu: "sidebar.conversation.menu",
  /** 会话行里紧跟在会话名后面的小标（与字同高，例如占用很高的提醒图标）。context: ConversationTitleAfterContext */
  conversationTitleAfter: "sidebar.conversation.title-after",
  /**
   * 新建会话菜单里一个智能体项的右键菜单（例如「新建临时会话」）。只有「新建对话」那个加号的菜单带（NewConversationButton
   * 的 runtimeItemMenu）；没有贡献时智能体项不带右键菜单。context: AgentRuntimeItemMenuContext
   */
  agentRuntimeItemMenu: "sidebar.new-conversation.runtime-item-menu"
};
const CONVERSATION_CATEGORIES = "sidebar.conversation.categories";
const DEFAULT_ROW_APPEARANCE = {
  statusDot: true,
  badges: false,
  pr: false,
  lastActive: false,
  machine: true
};
function pickRowAppearance(appearance) {
  const out = { ...DEFAULT_ROW_APPEARANCE };
  for (const key of Object.keys(out)) {
    if (typeof appearance[key] === "boolean") out[key] = appearance[key];
  }
  return out;
}
export {
  CONVERSATIONS_RAIL_ID,
  CONVERSATION_CATEGORIES,
  CONVERSATION_LIST_SEAMS,
  CONVERSATION_LIST_SLOTS,
  DEFAULT_ROW_APPEARANCE,
  pickRowAppearance
};
