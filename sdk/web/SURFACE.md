# 插件公开面

接口版本 1.1。本文件由 `node apps/workbench/scripts/plugin-surface.mjs gen` 生成，别手改。

外部插件和内置插件用的是同一批模块、同一个实例。「扩展点」一节列出所有能登记、能包、能换的位置：
`ctx.ui.contribute(列表, 条目)` 往列表里加一条，`ctx.ui.contributeSlot(插槽, …)` 往插槽里放界面，
`ctx.ui.override(缝, 组件)` / `ctx.ui.wrap(缝, 组件)` 换掉或包住一整块，`ctx.ui.decorate(列表或插槽, 条目 id, …)` 改别人登记的一条。

## 扩展点

### @vantaloom/plugin-sdk/plugins/acp/extension-points

- `ACP_AGENT_KINDS` = `acp.agent-kinds`

### @vantaloom/plugin-sdk/plugins/appearance/extension-points

- `APPEARANCE_SLOTS.menu` = `appearance.menu`

### @vantaloom/plugin-sdk/plugins/companion-chat/extension-points

- `CHAT_PANEL_SEAM` = `companion.panel.chat`　缝：对话面板整块。

### @vantaloom/plugin-sdk/plugins/companion-files/extension-points

- `FILES_PANEL_SEAM` = `companion.panel.files`　缝：文件面板整块。
- `FILE_NODE_ACTIONS` = `companion.files.node-actions`
- `FILES_SLOTS.toolbar` = `companion.files.toolbar`　搜索框右边的按钮。context: FilesToolbarContext。
- `FILES_EVENTS.reveal` = `companion-files/reveal`　在「文件」卡片里定位到这一项（打开卡片、展开上面的文件夹、选中它）。路径相对工作根，或带工作根的完整路径。

### @vantaloom/plugin-sdk/plugins/companion-git/extension-points

- `GIT_PANEL_SEAM` = `companion.panel.git`　缝：Git 面板整块。

### @vantaloom/plugin-sdk/plugins/companion-trace/extension-points

- `TRACE_PANEL_SEAM` = `companion.panel.trace`　缝：轨迹面板整块。
- `TRACE_KINDS` = `companion.trace.kinds`　贡献列表：一种调用在轨迹里的样子。
- `TRACE_KIND_ANY` = `*`　kinds 里写它 = 认任何事件 kind（再用 match 细分），排在认具体 kind 的条目后面。
- `TRACE_SLOTS.toolbar` = `companion.trace.toolbar`　搜索框右边的按钮（筛选、跟随最新之后）。context: TraceToolbarContext。
- `TRACE_SLOTS.detailFooter` = `companion.trace.detailFooter`　工具详情最下面（详情之后、同一块滚动里），比如这条调用的审批记录（L75）。context: TraceDetailProps。
- `TRACE_EVENTS.reveal` = `companion-trace/reveal`　打开右侧「轨迹」卡片，选中这个会话里的这一条事件（对话流里计划调用那一行点了就发这个）。

### @vantaloom/plugin-sdk/plugins/companion/extension-points

- `COMPANION_SEAMS.railItem` = `shell.rightRail.item`　右轨上的一个按钮。props: CompanionRailButtonProps
- `COMPANION_SEAMS.panelHeader` = `companion.panel.header`　面板顶部标题行。props: CompanionPanelHeaderProps
- `COMPANION_SLOTS.railFooter` = `rightRail.footer`　右轨底部（按钮列下方，贴底）。context: void

### @vantaloom/plugin-sdk/plugins/composer/extension-points

- `COMPOSER_DROP_ATTR` = `data-vtl-drop-composer`
- `COMPOSER_DROP_TARGET_ID` = `composer`

### @vantaloom/plugin-sdk/plugins/conversation-data/extension-points

- `CONVERSATION_DELETE_GUARDS` = `conversation-data.delete-guards`　删会话之前的关卡（贡献列表）：每个关卡看一眼这个会话，可以先问用户（L62：会话名下还开着终端时先弹窗）。 关卡按 order 依次问；有一个给 null 就不删了。都放行时按它们的计划删。

### @vantaloom/plugin-sdk/plugins/conversation-flow/extension-points

- `FLOW_ROWS` = `conversation.flow-rows`
- `FLOW_EVENT_FILTERS` = `conversation.flow-event-filters`　不在对话流里单独占行的事件（由别的行代为展示——比如提问工具的调用由提问那一行展示）；轨迹里照常可见。 entry: FlowEventFilterEntry
- `FLOW_ROW_ANY` = `*`　写在 kinds 里表示「任何 kind」：在所有按 kind 登记的条目之后才试。
- `FLOW_ROUND_LAYOUTS` = `conversation.flow-round-layouts`　每一轮（一条用户消息到下一条之间）里各块排在哪。按 order 从小到大依次交给每个登记的插件，后一个拿到前一个的结果。 entry: FlowRoundLayoutEntry 例：把「工作中」放到最后一句话下面—— arrange: (blocks) => [...blocks.filter((b) => b.part !== "status"), ...blocks.filter((b) => b.part === "status")]
- `FLOW_ROW_ACTIONS` = `conversation.flow-row-actions`　右键对话流里一行时的菜单项（贡献列表）：接在那一行自己的菜单后面（提问、回复、命令结果）。内置的「引用进消息」 也是这么登记的；fork、回退、检查调用、翻译这类由提供它们的插件各自登记。同 group 的挨在一起，组与组之间一道分隔线； 同 id 后登记的取代先登记的。
- `FLOW_SLOTS.roundHeadInline` = `conversation-flow.round-head.inline`　组头那一行后面的小件（计划的「◯ 步骤 x/y」）。context: RoundHeadContext
- `FLOW_SLOTS.roundHeadBelow` = `conversation-flow.round-head.below`　组头下面、组内容上面的一块（计划的任务卡）；组收起时也在。context: RoundHeadContext

### @vantaloom/plugin-sdk/plugins/conversation-list/extension-points

- `CONVERSATION_LIST_SEAMS.conversationsPanel` = `sidebar.panel.conversations`　面板整块（override 即可换掉一整块面板）。
- `CONVERSATION_LIST_SEAMS.projectsPanel` = `sidebar.panel.projects`
- `CONVERSATION_LIST_SEAMS.conversationRow` = `sidebar.conversation.row`　会话行（会话面板与工程里的会话共用）。props: ConversationRowProps
- `CONVERSATION_LIST_SEAMS.newConversationMenu` = `sidebar.new-conversation.menu`　「新建对话」「新建自定义智能体」两个加号点开的下拉菜单的内容。props: NewConversationMenuProps 默认：本机的 agent 运行时（缝 agentRuntimeItems）；多机互联把它换成「选机器 ▸ 那台的运行时」。
- `CONVERSATION_LIST_SEAMS.agentRuntimeItems` = `sidebar.new-conversation.runtimes`　一台机器上能选的 agent 运行时（一项项 DropdownMenuItem），选了调 pick。props: AgentRuntimeItemsProps 默认只有 Vantaloom 自己；ACP 插件把它换成 Vantaloom + 那台机器上经 ACP 接的（Claude Code / Codex …）。
- `CONVERSATIONS_RAIL_ID` = `home`　会话面板在左轨上的按钮 id（内核 shell 的 activePanelRailId / hoveredRailId 是它时，内侧栏正显示会话面板）。
- `CONVERSATION_LIST_SLOTS.conversationsHeaderTitle` = `sidebar.conversations.header-title`　会话面板标题「会话」右边紧挨着的小图标按钮（收件箱）。用 HeaderIconButton。context: void
- `CONVERSATION_LIST_SLOTS.conversationsHeaderActions` = `sidebar.conversations.header-actions`　会话面板标题行右侧的图标按钮（核心：新建自定义智能体 / 新建对话）。用 HeaderIconButton。context: void
- `CONVERSATION_LIST_SLOTS.conversationsViewMenu` = `sidebar.conversations.view-menu`　会话面板「…」视图菜单里「操作」一节的附加项（DropdownMenuItem）。context: void
- `CONVERSATION_LIST_SLOTS.projectsHeaderActions` = `sidebar.projects.header-actions`　工程面板标题行右侧的图标按钮（builtin.projects：新建工程）。用 HeaderIconButton。context: void
- `CONVERSATION_LIST_SLOTS.projectsViewMenu` = `sidebar.projects.view-menu`　工程面板「…」视图菜单里「操作」一节的附加项（DropdownMenuItem）。context: void
- `CONVERSATION_LIST_SLOTS.projectsPanelMenu` = `sidebar.projects.panel-menu`　工程面板空白处右键菜单最前面的项（builtin.projects：新建工程）。context: ProjectsPanelMenuContext
- `CONVERSATION_LIST_SLOTS.projectActions` = `sidebar.project.actions`　工程行右侧、鼠标悬停才出现的按钮（builtin.projects：工程名右边的「+」在工程里新建会话）。 用 RowHoverButton。context: ProjectContext
- `CONVERSATION_LIST_SLOTS.projectMenu` = `sidebar.project.menu`　工程的菜单（行尾悬停的 ··· 与右键菜单共用一份；builtin.projects：工程设置、删除工程）。 context: ProjectMenuContext（用里面的 Item / Separator 写菜单项）
- `CONVERSATION_LIST_SLOTS.conversationMenu` = `sidebar.conversation.menu`　会话行的 ··· 菜单与右键菜单（两处共用一份）。context: ConversationMenuContext
- `CONVERSATION_LIST_SLOTS.conversationTitleAfter` = `sidebar.conversation.title-after`　会话行里紧跟在会话名后面的小标（与字同高，例如占用很高的提醒图标）。context: ConversationTitleAfterContext
- `CONVERSATION_LIST_SLOTS.agentRuntimeItemMenu` = `sidebar.new-conversation.runtime-item-menu`　新建会话菜单里一个智能体项的右键菜单（例如「新建临时会话」）。只有「新建对话」那个加号的菜单带（NewConversationButton 的 runtimeItemMenu）；没有贡献时智能体项不带右键菜单。context: AgentRuntimeItemMenuContext
- `CONVERSATION_CATEGORIES` = `sidebar.conversation.categories`　贡献列表：会话面板里另列一栏的一类会话（L65 临时会话）。命中的会话不进「正在运行 / 置顶 / 最近」，在自己的一栏里按文件夹树 + 散放列出 （没归档的；归档的照旧只在「已归档」里）；子会话跟着父会话。各栏排在「最近」之后、「已归档」之前，没有会话时不出现。 文件夹里有某一栏的会话就在那一栏出现；「最近」只列有普通会话或一个会话都没有的文件夹。entry: ConversationCategoryEntry

### @vantaloom/plugin-sdk/plugins/conversation-settings/extension-points

- `CONVERSATION_SETTINGS_PAGES` = `conversation-settings.pages`
- `CONVERSATION_SETTINGS_EVENTS.open` = `conversation-settings/open`
- `CONVERSATION_SETTINGS_EVENTS.close` = `conversation-settings/close`

### @vantaloom/plugin-sdk/plugins/conversation/extension-points

- `CONVERSATION_SEAMS.view` = `conversation.view`　整个主画布视图（对话 + 分隔线 + 标签页区）。props: ConversationViewProps
- `CONVERSATION_SEAMS.header` = `conversation.header`　对话这半边的顶栏。props: ConversationPaneProps
- `CONVERSATION_SEAMS.title` = `conversation.header.title`　顶栏左边的标题（默认：单击就地改名）。props: ConversationTitleProps
- `CONVERSATION_SEAMS.panel` = `conversation.panel`　对话流 + 输入框（旧版拼装层）。props: ConversationPaneProps
- `CONVERSATION_SEAMS.flow` = `conversation.flow`　对话流本身（默认 = 旧版 AgentConversationFlow）。props: 它自己的 props（含 ref）
- `CONVERSATION_SEAMS.row` = `conversation.row`　对话流里的一行（默认 = 按登记表 FLOW_ROWS 挑行来画）。props: ConversationEventProps
- `CONVERSATION_SEAMS.composer` = `conversation.composer`　输入框（默认 = 旧版 AgentInputComposer）。props: 它自己的 props
- `CONVERSATION_SLOTS.headerBadges` = `conversation.header.badges`　顶栏标题紧后面的小标（默认：「已完成」）。context: ConversationHeaderContext
- `CONVERSATION_SLOTS.headerMeta` = `conversation.header.meta`　顶栏标题后面的小件（关联 PR、分支…）。context: ConversationPaneProps
- `CONVERSATION_SLOTS.headerActions` = `conversation.header.actions`　顶栏右侧的图标按钮（属性 / 「…」之前）。用 shared/pane-icon-button。context: ConversationPaneProps
- `CONVERSATION_SLOTS.headerMenu` = `conversation.header.menu`　「…」菜单「更多」里的附加项（DropdownMenuItem）。context: ConversationPaneProps
- `CONVERSATION_SLOTS.headerProperties` = `conversation.header.properties`　属性菜单里的一行（DropdownMenuItem / DropdownMenuSub）。context: ConversationHeaderContext
- `CONVERSATION_SLOTS.composerContextBar` = `conversation.composer.context-bar`　输入框上方的芯片条（默认：旧版的「本机 / workspace / 加文件夹」）。context: ComposerSlotContext
- `CONVERSATION_SLOTS.composerCorner` = `conversation.composer.corner`　输入框右上角的浮层（默认：旧版的桌宠）。context: ComposerSlotContext
- `CONVERSATION_SLOTS.composerDock` = `conversation.composer.dock`　停靠在输入框正上方的卡片（需要用户回应的请求、后台命令面板……）：贴着输入框、宽度同输入框，多个时按 order 从上往下叠； 卡片自己负责进出场（DockPop）。旁问的窄版输入框上方也有。context: ComposerSlotContext
- `CONVERSATION_SLOTS.composerToolbar` = `conversation.composer.toolbar`　输入框工具栏的附加按钮（旧版是插件命令的位置）。context: ComposerSlotContext
- `CONVERSATION_SLOTS.flowOverlay` = `conversation.flow.overlay`　盖在对话流上的浮层（默认：右侧的轮次时间轴）：贴着对话这一块、不随内容滚动，下边让开输入框；浮层本身不接 指针事件，里面要点的部分自己打开 pointer-events。窄版（旁问）不画。context: FlowOverlayContext
- `CONVERSATION_SLOTS.flowFooter` = `conversation.flow.footer`　对话流最下面、跟着内容滚动的一块（默认：收件箱里还没交给智能体的插话、条件发送的消息、通知）。 context: FlowFooterContext
- `CONVERSATION_LISTS.models` = `conversation.models`　输入框能选的模型（第一项是新会话的默认）。entry: ComposerOptionEntry
- `CONVERSATION_LISTS.efforts` = `conversation.efforts`　输入框的思考强度档位。entry: ComposerOptionEntry
- `CONVERSATION_LISTS.permissionModes` = `conversation.permission-modes`　输入框的权限模式（审批 / 自动 / 危险……，由提供会话数据的插件登记）。entry: PermissionModeEntry
- `CONVERSATION_LISTS.commandSources` = `conversation.command-sources`　输入框里「/」「@」弹出的补全从哪来（技能、文件、会话……各插件一条）；一条都没有时不弹。entry: ComposerCommandSource
- `CONVERSATION_LISTS.identity` = `conversation.identity`　每条回复挂的头像与名字颜色（取第一个）。entry: ConversationIdentityEntry
- `CONVERSATION_LISTS.sessionSections` = `conversation.session-sections`　「…」会话菜单的分区（平铺一段 / 一个二级菜单）。entry: SessionMenuSectionEntry
- `CONVERSATION_LISTS.sessionActions` = `conversation.session-actions`　「…」会话菜单的条目（按 section 归到分区里，能被菜单顶上的搜索搜到；同 id 后登记的取代先登记的）。entry: SessionActionEntry
- `CONVERSATION_LISTS.sessionStats` = `conversation.session-stats`　「…」会话菜单最底下的统计行。entry: SessionStatEntry
- `CONVERSATION_LISTS.sessionMenuBadges` = `conversation.session-menu-badges`　「…」按钮右上角的提醒红点（资源占用很高之类）：外部存储，哪个会话该亮、提示气泡里写什么；任何一条亮就画红点， 各条的提示依次接在按钮名字后面。entry: SessionMenuBadgeEntry
- `CONVERSATION_LISTS.rollbackActions` = `conversation.rollback-actions`　用户消息「回退」菜单里的动作（点回退按钮弹出、每项长按确认）。内置「回退上下文」；经 Git 回退、经快照引擎同时回退 文件之类由各自的插件登记。entry: RollbackActionEntry
- `CONVERSATION_LISTS.composerLocks` = `conversation.composer-locks`　谁能把输入框锁上（锁着时不能输入、不能发送、不能加附件；草稿原样留着）。智能体在等这个会话回答提问时由 「需要你的输入」锁上（H3）。entry: ComposerLockEntry
- `CONVERSATION_LISTS.localImageLoaders` = `conversation.local-image-loaders`　对话流行内图片（![alt](target) / 图片链接）指向本机或工作区 / 智能体目录路径时的异步读取器（L88）。 entry: LocalImageLoaderEntry
- `SESSION_SECTIONS.main` = `main`
- `SESSION_SECTIONS.openIn` = `open-in`
- `SESSION_SECTIONS.copy` = `copy`
- `SESSION_SECTIONS.more` = `more`
- `SESSION_SECTIONS.feedback` = `feedback`
- `SESSION_SECTIONS.insight` = `insight`
- `CONVERSATION_EVENTS.openFile` = `conversation/open-file`　文件名 → 右侧「文件」标签。
- `CONVERSATION_EVENTS.openDiff` = `conversation/open-diff`　编辑行的「+N −M」→ 右侧「改动」标签，选中这份文件。
- `CONVERSATION_EVENTS.openCommand` = `conversation/open-command`　命令卡片的「在侧边打开」→ 一条命令一个标签。
- `CONVERSATION_EVENTS.openFolder` = `conversation/open-folder`　探索的文件夹 → 右外栏「文件」卡片。
- `CONVERSATION_EVENTS.openPullRequest` = `conversation/open-pull-request`　顶栏的关联 PR → 「拉取请求」标签。
- `CONVERSATION_EVENTS.insertIntoComposer` = `conversation/insert-into-composer`　往这一组（= 会话）的输入框里加一段文字（接在草稿后面、隔一个空格），再把光标放到末尾。 文件标签的「在对话框内引用」发 `@"路径"`（输入框认得的文件引用写法）。
- `CONVERSATION_EVENTS.openFileRef` = `conversation/open-file-ref`　回复里的文件引用（L68）：点的时候才去找（工作文件夹、草稿区），找到在标签页打开（带行号跳到那一行），找不到提示。
- `CONVERSATION_EVENTS.revealFileRef` = `conversation/reveal-file-ref`　文件引用 / 产物的源文件：「文件」卡片里定位（展开上层文件夹、选中）；不在工作文件夹里或找不到时提示。
- `CONVERSATION_EVENTS.openArtifact` = `conversation/open-artifact`　产物标记 / 产物卡片（L68）：侧边打开这个产物的预览标签页。

### @vantaloom/plugin-sdk/plugins/downloads/extension-points

- `DOWNLOAD_PEERS` = `downloads.peers`　贡献列表：还有哪些设备（多机互联登记一条）。有它时能看到别的设备上的下载、能和它们互传文件；没有时只管本机，也不出互传的入口。 entry: DownloadPeersEntry

### @vantaloom/plugin-sdk/plugins/drag-drop/extension-points

- `DRAG_SERVICE` = `drag`
- `DROP_TARGETS` = `drag-drop.targets`
- `FOLDER_TREE_DRAG_ATTRS.sidebar` = `data-vtl-drag-sidebar`
- `FOLDER_TREE_DRAG_ATTRS.rowId` = `data-vtl-drag-row`
- `FOLDER_TREE_DRAG_ATTRS.rowKind` = `data-vtl-drag-row-kind`
- `FOLDER_TREE_DRAG_ATTRS.rowSection` = `data-vtl-drag-section`
- `FOLDER_TREE_DRAG_ATTRS.rowFolder` = `data-vtl-drag-parent-folder`
- `FOLDER_TREE_DRAG_ATTRS.folderBox` = `data-vtl-drop-folder-box`
- `FOLDER_TREE_DRAG_ATTRS.folderHeader` = `data-vtl-drop-folder`
- `FOLDER_TREE_DRAG_ATTRS.folderName` = `data-vtl-drop-folder-name`

### @vantaloom/plugin-sdk/plugins/file-viewer/extension-points

- `FILE_PREVIEWERS` = `file-viewer.previewers`
- `FILE_QUICK_LISTS` = `file-viewer.quick-lists`
- `FILE_VIEWER_SLOTS.headerActions` = `file-viewer.header-actions`　表头右边的按钮。context: FileTabContext。
- `FILE_VIEWER_EVENTS.openDiffTab` = `file-viewer/open-diff-tab`　在多标签栏里新建一个独立的单文件差异标签页（从右侧 Git 面板或改动面板右键打开）。

### @vantaloom/plugin-sdk/plugins/flow-rows-plan/extension-points

- `PLAN_VIEWERS` = `flow-rows-plan.viewers`

### @vantaloom/plugin-sdk/plugins/inbox/extension-points

- `INBOX_LISTS.sources` = `inbox.sources`　通知从哪来。entry: InboxSource

### @vantaloom/plugin-sdk/plugins/input-requests/extension-points

- `INPUT_REQUEST_LISTS.sources` = `input-requests.sources`　待用户回应的请求从哪来。entry: InputRequestSource
- `INPUT_REQUEST_LISTS.feeds` = `input-requests.feeds`　跨会话「现在在等用户的事件」从哪来（主会话的卡里排子代理的请求、收件箱都靠它，不去翻每个会话的事件）。 entry: PendingEventFeed。本插件自带一条：acp-host 与 harness 的主题（远端机器按需拉 RPC）。

### @vantaloom/plugin-sdk/plugins/loomnet/extension-points

- `LOOMNET_TRANSPORT_PANELS` = `loomnet.transport-panels`

### @vantaloom/plugin-sdk/plugins/settings/extension-points

- `SETTINGS_DIALOGS` = `settings.dialogs`
- `SETTINGS_PAGE_GROUPS.general` = `general`
- `SETTINGS_PAGE_GROUPS.agent` = `agent`
- `SETTINGS_PAGE_GROUPS.resources` = `resources`
- `SETTINGS_DIALOG_IDS.settings` = `settings`
- `SETTINGS_DIALOG_IDS.extensions` = `extensions`
- `SETTINGS_DIALOG_IDS.help` = `help`
- `SETTINGS_SEAMS.machineBar` = `settings.machine-bar`
- `SETTINGS_EVENTS.open` = `settings/open`
- `SETTINGS_EVENTS.close` = `settings/close`
- `SETTINGS_EVENTS.visibilityChanged` = `settings/visibility-changed`

### @vantaloom/plugin-sdk/plugins/shell/extension-points

- `SHELL_SEAMS.frame` = `shell.frame`　整个外框（顶栏 + 左轨 + 内侧栏 + 主画布 + 右轨 / 伴随卡片）。
- `SHELL_SEAMS.titlebar` = `shell.titlebar`　顶栏。
- `SHELL_SEAMS.titlebarButton` = `shell.titlebar.button`　顶栏上的一个图标按钮。
- `SHELL_SEAMS.windowControls` = `shell.titlebar.windowControls`　顶栏右端的窗口按钮。
- `SHELL_SEAMS.sidebar` = `shell.sidebar`　左外侧边栏（左轨）。
- `SHELL_SEAMS.sidebarItem` = `shell.sidebar.item`　左轨上的一个按钮。
- `SHELL_SEAMS.innerSidebar` = `shell.innerSidebar`　左内侧边栏的外框（固定展开 / 悬停浮出、面板分层）。
- `SHELL_SEAMS.main` = `shell.main`　主画布（按路由挑视图，见 STAGE_VIEWS）。
- `SHELL_SEAMS.rightRail` = `shell.rightRail`　右外侧边栏整条（默认由 core.companion 提供）。
- `SHELL_SEAMS.companion` = `shell.companion`　伴随卡片的外框（默认由 core.companion 提供）。
- `SHELL_SLOTS.titlebarLeftLeading` = `titlebar.leftLeading`　顶栏最左（品牌图标 / 内侧栏切换）。
- `SHELL_SLOTS.titlebarLeftActions` = `titlebar.leftActions`　顶栏左侧按钮组（前后页、机器状态…）。
- `SHELL_SLOTS.titlebarLeftTrailing` = `titlebar.leftTrailing`　模式切换之后。
- `SHELL_SLOTS.titlebarCenter` = `titlebar.center`　顶栏正中（搜索框）。
- `SHELL_SLOTS.titlebarStatus` = `titlebar.status`　顶栏右侧状态区（自动归档、系统健康…）。
- `SHELL_SLOTS.sidebarMoreMenu` = `sidebar.moreMenu`　左轨「更多」菜单里的附加项。
- `SHELL_SLOTS.sidebarPinned` = `sidebar.pinned`　左轨的置顶区。
- `SHELL_SLOTS.sidebarFooterExtra` = `sidebar.footerExtra`　左轨底部的附加按钮。
- `SHELL_SLOTS.stageOverlay` = `stage.overlay`　悬浮在主画布上、不占布局的浮层（全局弹窗的宿主等）。
- `SHELL_SLOTS.innerSidebarAside` = `innerSidebar.aside`　左内侧边栏右边浮出的二级面板（收件箱）。和内侧栏在同一个定位容器里：面板 absolute 贴在 left = INNER_SIDEBAR_WIDTH（api.ts）处、与内侧栏同高；不论内侧栏固定还是悬浮，它都是浮层、不推主画布。 指针在面板上时用 ctx.shell 的 enterFlyoutSurface / scheduleCloseHoverPanel / retainHoverPanel 挽留悬浮的内侧栏。
- `SEARCH_PROVIDERS` = `shell.search-providers`　顶栏搜索框（全局搜索）的结果来源：各插件按输入的字给结果，一个来源的结果归一组（组按 order 排）。 内置只有侧栏登记的「会话」；设置页、命令、文件……由各自的插件登记。同 id 后登记的取代先登记的。
- `KEYBINDINGS` = `shell.keybindings`　全局快捷键（外框只挂一个监听）。按键写法：修饰键 Ctrl / Alt / Shift / Meta / Mod（Ctrl 或 ⌘）加一个键，用 + 连起来， 键是字母、数字、Space、\、[、] 之类（按物理键位比，和输入法、大小写无关），如 "Mod+K"、"Alt+Shift+\"。 修饰键要完全一致。同 id 后登记的取代先登记的——改键 = 用同一个 id 再登记一条。
- `STAGE_VIEWS` = `stage.views`　主画布按路由挑一个视图（第一个 match 的）；都不认就显示路由占位。

### @vantaloom/plugin-sdk/plugins/sidebar-panels/extension-points

- `REVIEW_PANEL_SEAM` = `sidebar.panel.review`　缝：审查面板整块。

### @vantaloom/plugin-sdk/plugins/sidebar/extension-points

- `SIDEBAR_SEAMS.panelHeader` = `sidebar.panel.header`　面板顶部标题行。props: PanelHeaderProps
- `SIDEBAR_SEAMS.accountFooter` = `sidebar.account.footer`　内侧栏底部账号栏。
- `SIDEBAR_SLOTS.accountMenu` = `sidebar.account.menu`　账号栏下拉菜单（主题项之前）。context: void，内容用 DropdownMenuItem

### @vantaloom/plugin-sdk/plugins/storage/extension-points

- `STORAGE_SLOTS.cards` = `storage.page.cards`　存储页上、占用总览下面的设置卡片（与腾空间有关的设置，例如临时会话的清理天数，L65）。用 SettingsCard。context: void

### @vantaloom/plugin-sdk/plugins/tabs/extension-points

- `TABS_SEAMS.pane` = `tabs.pane`　窗格整块（标签条 + 内容）。props: TabsPaneProps
- `TABS_SEAMS.strip` = `tabs.strip`　标签条。props: TabsPaneProps
- `TABS_SEAMS.tab` = `tabs.tab`　单个标签。props: TabItemProps（自己画标签时记得调 registerRef，滑块与拖动排序靠它量位置）
- `TABS_SEAMS.newTabPage` = `tabs.new-tab-page`　标签目录（不是标签：点「+」/ Alt+T、或组里没有标签时显示在内容区）。props: NewTabPageProps
- `TABS_SLOTS.stripActions` = `tabs.strip.actions`　标签条右侧的按钮（铺满 / 收起…）。用 PaneIconButton。context: TabsPaneProps
- `TABS_SLOTS.tabMenu` = `tabs.tab.menu`　标签右键菜单里的附加项。context: TabMenuContext
- `TABS_SLOTS.newTabSections` = `tabs.new-tab.sections`　标签目录里的分区（搜索框之下、工具列表之上）。context: NewTabSectionContext
- `NEW_TAB_ITEM_ATTR` = `data-ntp-item`　新标签页里可选的一项：带上这个属性，上下键能在各分区之间走，搜索也据此判断「有没有结果」。
- `TABS_DROP_ATTR` = `data-vtl-drop-tabs`
- `TABS_DROP_TARGET_ID` = `tabs`

### @vantaloom/plugin-sdk/plugins/terminal-station/extension-points

- `TERMINAL_STATION_SEAMS.panel` = `terminal-station.panel`　左轨「终端」的内侧栏面板。props: 无
- `TERMINAL_STATION_SEAMS.stage` = `terminal-station.stage`　主画布的终端页（一个终端，或一组分屏）。props: { route: string }
- `TERMINAL_STATION_SEAMS.newMenu` = `terminal-station.new-menu`　「新建终端」下拉菜单（左栏标题行的加号、分屏里的「新终端」子菜单）的内容：一项项 DropdownMenuItem（可以有子菜单）， 选了调 open(…) 开一个。props: NewTerminalMenuProps

### @vantaloom/plugin-sdk/plugins/terminal/extension-points

- `TERMINAL_HOST_DROP_ATTR` = `data-vtl-drop-terminal-host`
- `TERMINAL_PANE_DROP_ATTR` = `data-vtl-drop-terminal-pane`
- `TERMINAL_SPLIT_DROP_TARGET_ID` = `terminal-split`
- `TERMINAL_EVENTS.splitInto` = `terminal/split-into`

### @vantaloom/plugin-sdk/plugins/workspace-files/extension-points

- `FILE_CHANGE_SOURCES` = `workspace.change-sources`
- `FILE_VERSION_SOURCES` = `workspace.version-sources`　贡献列表 FILE_VERSION_SOURCES：文件标签的版本下拉里，除了工作区与 Git 提交以外的版本从哪来（比如会话文件夹插件的文件历史： 智能体每次改这个文件之前 / 之后的样子）。版本 kind 为 "history"、sourceId 为来源 id。

## 服务

`ctx.<名字>`；依赖它就写进 `export const inject = ["名字"]`，它没到位时插件等着，它停了插件跟着停。只是顺带用用的，用 `ctx.get("名字")`。

- `account`：`AccountClientService`
- `agentRuntimes`：`AgentRuntimesService`
- `backend`：`BackendService`
- `browserSessions`：`BrowserSessionsService`
- `conversations`：`ConversationService`
- `coreSettings`：`CoreSettingsService`
- `downloads`：`DownloadsFrontendService`
- `drag`：`DragService`
- `filePicker`：`FilePickerService`
- `gitRepos`：`GitReposService`
- `loomnet`：`LoomnetService`
- `machineFiles`：`MachineFilesService`
- `modelGateway`：`ModelGatewayFrontendService`
- `networkProxy`：`NetworkProxyFrontendService`
- `pluginMarket`：`PluginMarketService`
- `plugins`：`PluginManagerService`
- `projects`：`ProjectsService`
- `pullRequests`：`PullRequestsService`
- `sessionFiles`：`SessionFilesService`
- `shell`：`ShellService`
- `shellLayout`：`ShellLayoutService`
- `syntaxHighlight`：`SyntaxHighlightService`
- `tabs`：`TabsService`
- `terminalSessions`：`TerminalSessionsService`
- `ui`：`UIService`
- `uiState`：`UiStateService`
- `workspaceFiles`：`WorkspaceFilesService`

## 事件

`ctx.on(名字, 处理)`、`ctx.emit(名字, …)`。

- `backend/account-switched`：`(nextAccountKey: string, previousAccountKey: string) => void`
- `browser/page-closed`：`(pageId: string, page?: BrowserPage) => void`　一个网页被后端关掉了（agent 调用 vantaloom_browser_close、网页 JS window.close()、或快照对账发现已销毁）： 界面同步关掉所有指向它的浏览器侧边标签（含当前不活跃会话组里的标签），绝不退化成空白起始页。
- `browser/page-opened`：`(page: BrowserPage, options: { activate: boolean; restore?: boolean }) => void`　一个网页被开出来了（agent 开的，或网页里 target=_blank / window.open 开的）：界面给它开一个标签。 restore = 这个窗口刚连上时补开已经开着的网页（新开的窗口、刷新）：只补标签，不激活、不展开右侧栏。
- `companion-files/reveal`：`(path: string) => void`
- `companion-trace/reveal`：`(conversationId: string, eventId: string) => void`
- `conversation-settings/close`：`() => void`
- `conversation-settings/open`：`(conversationId: string, section?: string) => void`
- `conversation/insert-into-composer`：`(groupId: string, text: string) => void`
- `conversation/open-artifact`：`(groupId: string, artifact: OpenArtifactRequest) => void`
- `conversation/open-command`：`(request: OpenCommandRequest) => void`
- `conversation/open-diff`：`(groupId: string, file: AgentConversationFlowFile) => void`
- `conversation/open-file`：`(groupId: string, file: AgentConversationFlowFile) => void`
- `conversation/open-file-ref`：`(groupId: string, ref: FileRefRequest) => void`
- `conversation/open-folder`：`(groupId: string, path: string) => void`
- `conversation/open-pull-request`：`(groupId: string, number: number) => void`
- `conversation/reveal-file-ref`：`(groupId: string, ref: FileRefRequest) => void`
- `file-viewer/open-diff-tab`：`(groupId: string, request: OpenDiffTabRequest) => void`
- `plugins/error`：`(pluginId: string, error: unknown) => void`
- `settings/close`：`() => void`
- `settings/open`：`(dialogId: string, pageId?: string, targetNodeId?: string) => void`
- `settings/visibility-changed`：`(open: boolean, dialogId: string | null) => void`
- `tabs/close-blocked`：`(groupId: string, tab: TabInstance, block: TabCloseBlock) => void`　试图关一个关不得的标签（界面据此提示、给出「先放开它」的按钮）。
- `tabs/focus-launcher`：`(groupId: string) => void`　显示标签目录（「+」/ Alt+T）时请求对应 groupId 的搜索框聚焦。
- `terminal/split-into`：`(event: TerminalSplitIntoEvent) => void`

## 模块

### @vantaloom/plugin-sdk

`ACP_AGENT_KINDS` `Hint` `LobeBrandIcons` `MENU_CONTENT_CLASS` `MODEL_GATEWAY_SERVICE` `PluginCrashCard` `PluginViewErrorBoundary` `SETTINGS_DIALOG_IDS` `SETTINGS_EVENTS` `SETTINGS_PAGE_GROUPS` `Seam` `Slot` `createAcpAgentPlugin` `createLobeAgentBrandIcon` `getLocale` `pickAcpAgentKind` `registerAcpAgentKindAndSettings` `registerMessages` `resolveAcpBaseRuntimeId` `settingsPagesList` `t` `useContributions` `useKernelPlugins` `useLocale` `useManagedPlugins` `useOptionalWorkbench` `useT` `useWorkbench`

类型：`DynamicPluginRuntime` `SettingsPageContribution` `VantaloomPluginApply`

### @vantaloom/plugin-sdk/plugins/account/api

`ACCOUNT_SERVICE` `ACCOUNT_SETTINGS_PAGES` `useAccountService` `useAccountState`

类型：`AccountAuthStatus` `AccountClientService` `AccountLoginPrefill` `AccountUserView` `AccountViewState` `ActionResult` `KnownAccountView` `QuotaWindowView` `SendCodeResult` `SignInResult` `SubscriptionView`

### @vantaloom/plugin-sdk/plugins/acp/api

`AGENT_RUNTIMES_SERVICE` `AcpAdapterSettingsPage` `AvailableModelsDialog` `BRAND_ICON_PRESET_KEYS` `RuntimeBrandIcon` `buildConversationLaunchSnapshot` `computeConnectionPoolKey` `conversationRuntimeId` `createAcpAgentPlugin` `createLobeAgentBrandIcon` `getAcpRuntimeIconComponent` `getComposerVisibleRuntimePoolModels` `getEnabledRuntimePoolModels` `parseConversationLaunchSnapshot` `registerAcpAgentKindAndSettings` `resolveInitialConversationPool` `resolveRuntimeDefaultTrackMode` `serializeConversationLaunchSnapshot` `useAcpRuntimeOverrides` `useAgentRuntimeList` `useAgentRuntimes` `useBrandIconPresetKeys` `useConversationTrackMode` `useRuntimeName`

类型：`AcpAgentPluginInit` `AcpOfficialModel` `AcpQuotaWindow` `AcpRuntimeOverride` `AcpRuntimeQuotaSnapshot` `AcpTrackMode` `AgentInstallSourceInfo` `AgentRuntime` `AgentRuntimesService` `AvailableModelsPatch` `AvailableModelsValue` `ConversationLaunchSnapshot` `LobeBrandIconComp` `RuntimeDownloadOptions` `RuntimeDownloadResolution` `RuntimeInstallBlocker` `RuntimeInstallCheck` `RuntimeInstallOptions` `RuntimeInstallResult`

### @vantaloom/plugin-sdk/plugins/acp/contract

`computeConnectionPoolKey` `conversationRuntimeId` `parseConversationLaunchSnapshot` `resolveRuntimeDefaultTrackMode` `serializeConversationLaunchSnapshot`

类型：`AcpRuntimeOverride` `AcpTrackMode` `AgentRuntime` `ConversationLaunchSnapshot`

### @vantaloom/plugin-sdk/plugins/acp/extension-points

`ACP_AGENT_KINDS` `pickAcpAgentKind` `resolveAcpBaseRuntimeId`

类型：`AcpAgentKindEntry` `AcpPoolEffortSpec` `AcpSubagentModelCapability`

### @vantaloom/plugin-sdk/plugins/appearance/extension-points

`APPEARANCE_SLOTS`

### @vantaloom/plugin-sdk/plugins/auto-approval/api

`AUTO_APPROVAL_PLUGIN_ID`

### @vantaloom/plugin-sdk/plugins/brand-loader/api

`BrandLiquidLoadingState` `BrandLiquidLogo`

### @vantaloom/plugin-sdk/plugins/browser-sessions/api

`BROWSER_SESSIONS_SERVICE` `BUILTIN_SEARCH_ENGINES` `MODIFIER` `currentSearchEngine` `displayUrl` `hostOf` `pageTitle` `searchEnginesOf` `searchUrl` `siteOf` `useBrowserPage` `useBrowserSessions` `useBrowserSettings` `useBrowserValue` `useSearchEngine` `useShareFor`

类型：`BrowserAgentAction` `BrowserControl` `BrowserDownload` `BrowserFrame` `BrowserInput` `BrowserKernel` `BrowserNode` `BrowserOpenOptions` `BrowserPage` `BrowserPageEvent` `BrowserPointInfo` `BrowserPopup` `BrowserPopupAnswer` `BrowserProfile` `BrowserSecurity` `BrowserSessionsService` `BrowserSettings` `BrowserShare` `BrowserSuggestion` `BrowserTransportStats` `SearchEngine`

### @vantaloom/plugin-sdk/plugins/companion-chat/extension-points

`CHAT_PANEL_SEAM`

### @vantaloom/plugin-sdk/plugins/companion-files/extension-points

`FILES_EVENTS` `FILES_PANEL_SEAM` `FILES_SLOTS` `FILE_NODE_ACTIONS`

类型：`FileNodeActionContext` `FileNodeActionEntry` `FilesToolbarContext`

### @vantaloom/plugin-sdk/plugins/companion-git/extension-points

`GIT_PANEL_SEAM`

### @vantaloom/plugin-sdk/plugins/companion-trace/api

`CopyButton` `TraceCodeBlock` `TraceDetailSection` `TraceDiffBlock` `TraceEmpty` `TraceFileList` `TraceGenericDetail` `TraceKeyValues` `firstLine` `formatDuration` `traceStatus`

类型：`TraceStatus`

### @vantaloom/plugin-sdk/plugins/companion-trace/extension-points

`TRACE_EVENTS` `TRACE_KINDS` `TRACE_KIND_ANY` `TRACE_PANEL_SEAM` `TRACE_SLOTS` `pickTraceKind`

类型：`TraceDetailProps` `TraceKindEntry` `TraceToolbarContext`

### @vantaloom/plugin-sdk/plugins/companion/api

`CompanionChatGlyph` `CompanionFileGlyph` `CompanionGitGlyph` `CompanionPanel` `CompanionTraceGlyph`

类型：`CompanionPanelHeaderProps`

### @vantaloom/plugin-sdk/plugins/companion/extension-points

`COMPANION_SEAMS` `COMPANION_SLOTS` `companionHeaderActions`

### @vantaloom/plugin-sdk/plugins/composer-context-chips/api

`CONTEXT_CHIP_CLASS`

### @vantaloom/plugin-sdk/plugins/composer/api

`useComposerMenu`

类型：`AgentInputAttachment` `AgentInputComposerProps` `AgentInputComposerSubmitPayload` `AgentInputContextSegment` `AgentInputContextUsage` `AgentInputOption` `AgentInputPendingSettings` `AgentInputQuota` `PromptCommandItem` `PromptCommandProviders`

### @vantaloom/plugin-sdk/plugins/composer/extension-points

`COMPOSER_DROP_ATTR` `COMPOSER_DROP_TARGET_ID` `isComposerDropHit`

类型：`ComposerDropData`

### @vantaloom/plugin-sdk/plugins/conversation-data/api

`CONVERSATIONS_SERVICE` `forkAndOpen` `useArtifactContent` `useConversation` `useConversationArtifacts` `useConversationArtifactsReady` `useConversationEvents` `useConversationFolders` `useConversationList` `useConversationListStatus` `useConversationTags` `useConversationTimeline` `useConversations` `useHomeConversationId`

类型：`ArtifactContentState` `ConversationArtifact` `ConversationCreateOptions` `ConversationFolder` `ConversationForkStatus` `ConversationLoadPhase` `ConversationRecord` `ConversationRecoveryAction` `ConversationSendOptions` `ConversationService` `ConversationSnapshot` `ConversationTimelineTick` `ConversationTrackMode` `ForkConversationOptions` `ForkHandoffDepth` `ForkRequest` `InboxItemKind` `QueuedMessage` `RemoteWorkspaceMount` `RollbackInput` `SendAttachment` `SendTrigger` `SubagentStatus` `UpsertFolderOptions`

### @vantaloom/plugin-sdk/plugins/conversation-data/extension-points

`CONVERSATION_DELETE_GUARDS`

类型：`ConversationDeleteGuard` `ConversationDeletePlan`

### @vantaloom/plugin-sdk/plugins/conversation-flow/api

`AgentMarkdown` `COLLAPSED_CHANGE_FILES_THRESHOLD` `ChangeFilesDialog` `DeliverableImage` `EXPANDED_TOOL_DETAIL_CLASS` `ExpandableEventLine` `FadeText` `FlowIdentityContext` `FlowLineButton` `FlowLocationContext` `FlowNestedContext` `FlowRowActionItems` `FlowRowActionsContext` `FlowRowLeadPrefix` `FlowRunningContext` `FlowSideActionsContext` `LazyRoundLoaderContext` `MermaidDiagram` `NotePeekRow` `ShellCommandText` `ShellOutputView` `ThoughtScrollBox` `ToolResultView` `ToolRunElapsed` `UserAttachmentChip` `browserCategoryAction` `changeTotals` `foldPlans` `getFileDisplayName` `isRunningToolEvent` `loadKatex` `orchestrationHint` `planCategoryAction` `stripPlanGlyph` `useHighlightedCode` `useRowOpen`

类型：`AgentConversationFlowApprovalRequest` `AgentConversationFlowContextEdit` `AgentConversationFlowEvent` `AgentConversationFlowEventKind` `AgentConversationFlowFile` `AgentConversationFlowGoal` `AgentConversationFlowHandle` `AgentConversationFlowItemMenuEntry` `AgentConversationFlowProps` `AgentConversationFlowRowActions` `AgentConversationFlowShellMeta` `AgentConversationFlowSubagent` `AgentConversationFlowToolDiagnostics` `AgentDeliverableContext` `AgentSessionLinks` `ConversationEventProps` `FlowIdentity` `FlowLocation` `FlowRollbackAction` `FlowSideActions` `SessionLink` `ShellOutputReader`

### @vantaloom/plugin-sdk/plugins/conversation-flow/extension-points

`FLOW_EVENT_FILTERS` `FLOW_ROUND_LAYOUTS` `FLOW_ROWS` `FLOW_ROW_ACTIONS` `FLOW_ROW_ANY` `FLOW_SLOTS` `pickFlowRow`

类型：`ConversationEventProps` `FlowEventFilterEntry` `FlowRoundBlock` `FlowRoundInfo` `FlowRoundLayoutEntry` `FlowRowActionContext` `FlowRowActionEntry` `FlowRowEntry` `RoundHeadContext`

### @vantaloom/plugin-sdk/plugins/conversation-list/api

`ConversationAgentGlyph` `NewConversationButton` `NewConversationContextSubMenu` `openConversation` `useNewConversationMenuPrimitives`

类型：`NewConversationMenuPrimitives` `OpenableConversation`

### @vantaloom/plugin-sdk/plugins/conversation-list/contract

`EMPTY_PROJECTS` `conversationNeedsInput` `projectStats`

类型：`SidebarConversation` `SidebarFolder` `SidebarProject`

### @vantaloom/plugin-sdk/plugins/conversation-list/extension-points

`CONVERSATIONS_RAIL_ID` `CONVERSATION_CATEGORIES` `CONVERSATION_LIST_SEAMS` `CONVERSATION_LIST_SLOTS` `DEFAULT_ROW_APPEARANCE` `pickRowAppearance`

类型：`AgentRuntimeItemMenuContext` `AgentRuntimeItemsProps` `ConversationCategoryEntry` `ConversationMenuContext` `ConversationRowActions` `ConversationRowAppearance` `ConversationRowProps` `ConversationTitleAfterContext` `MenuItemComponent` `NewConversationMenuProps` `NewConversationTarget` `ProjectContext` `ProjectMenuContext` `ProjectsPanelMenuContext` `SidebarConversation` `SidebarProject`

### @vantaloom/plugin-sdk/plugins/conversation-settings/api

`ConversationSettingsCard` `ConversationSettingsRow` `formatConversationSettingsTime`

类型：`ConversationSettingsSectionId`

### @vantaloom/plugin-sdk/plugins/conversation-settings/extension-points

`CONVERSATION_SETTINGS_EVENTS` `CONVERSATION_SETTINGS_PAGES`

类型：`ConversationSettingsPageEntry`

### @vantaloom/plugin-sdk/plugins/conversation-timeline/api

`ROUND_JUMP_WAIT_MS` `requestRoundJump`

### @vantaloom/plugin-sdk/plugins/conversation/api

`CONVERSATION_TAB_KIND` `conversationIdFromRoute` `useCurrentConversationId` `useCurrentMachineName`

类型：`ConversationTabParams`

### @vantaloom/plugin-sdk/plugins/conversation/extension-points

`CONVERSATION_EVENTS` `CONVERSATION_LISTS` `CONVERSATION_SEAMS` `CONVERSATION_SLOTS` `SESSION_SECTIONS`

类型：`ComposerCommandSource` `ComposerLockEntry` `ComposerOptionEntry` `ComposerSlotContext` `ConversationEventProps` `ConversationHeaderContext` `ConversationIdentityEntry` `ConversationPaneProps` `ConversationTitleProps` `ConversationViewProps` `FileRefRequest` `FlowFooterContext` `FlowNavigator` `FlowOverlayContext` `LocalImageLoaderEntry` `OpenArtifactRequest` `OpenCommandRequest` `PermissionModeEntry` `RollbackActionContext` `RollbackActionEntry` `SessionActionContext` `SessionActionEntry` `SessionMenuBadgeEntry` `SessionMenuSectionEntry` `SessionStatEntry`

### @vantaloom/plugin-sdk/plugins/downloads/api

`DOWNLOADS_SERVICE` `useArtifactDownloadState` `useDownloadsSnapshot` `useOptionalDownloads`

类型：`DownloadCallbackHandler` `DownloadsFrontendService` `PluginDownloadDraft` `StartDownloadInput` `StartPeerDownloadInput` `StartPeerUploadInput`

### @vantaloom/plugin-sdk/plugins/downloads/extension-points

`DOWNLOAD_PEERS`

类型：`DownloadPeer` `DownloadPeersEntry`

### @vantaloom/plugin-sdk/plugins/drag-drop/api

`DRAG_SERVICE` `DROP_TARGETS` `FOLDER_TREE_DRAG_ATTRS` `IDLE_DRAG_SNAPSHOT` `IDLE_DROP_HIT` `asFolderTreeDrop` `folderTreeDropTarget` `folderTreeHitKey` `folderTreeTargetId` `useDragClickGuard` `useDragService` `useLongPressDrag` `useWorkbenchDragSnapshot`

类型：`DragService` `DragSidebarScope` `DropBadge` `DropGhostEffect` `DropHitResult` `DropTargetEntry` `FolderTreeDropData` `SidebarDropTarget` `WorkbenchDragPayload` `WorkbenchDragSnapshot` `WorkbenchDropHit`

### @vantaloom/plugin-sdk/plugins/drag-drop/extension-points

`DRAG_SERVICE` `DROP_TARGETS` `FOLDER_TREE_DRAG_ATTRS` `IDLE_DRAG_SNAPSHOT` `IDLE_DROP_HIT` `asFolderTreeDrop` `evaluateDropTargets` `folderTreeHitKey` `folderTreeTargetId`

类型：`AnyDropTargetEntry` `DragService` `DragSidebarScope` `DropBadge` `DropGhostEffect` `DropHitResult` `DropTargetEntry` `FolderTreeDropData` `SidebarDropTarget` `WorkbenchDragPayload` `WorkbenchDragSnapshot` `WorkbenchDropHit` `WorkbenchGhostMoveListener`

### @vantaloom/plugin-sdk/plugins/file-viewer/api

`DiffBlock` `DiffStat` `FilePreview`

类型：`DiffView`

### @vantaloom/plugin-sdk/plugins/file-viewer/extension-points

`FILE_PREVIEWERS` `FILE_QUICK_LISTS` `FILE_VIEWER_EVENTS` `FILE_VIEWER_SLOTS`

类型：`FilePreviewProps` `FilePreviewerEntry` `FileQuickListArgs` `FileQuickListEntry` `FileTabContext` `OpenDiffTabRequest`

### @vantaloom/plugin-sdk/plugins/flow-rows-plan/api

`GoalBadge` `PlanStepList` `PlanStepsBadge` `ProgressRing` `goalRingModel` `planProgress`

类型：`GoalRingModel` `GoalRingMotion` `GoalRingTone` `PlanStep`

### @vantaloom/plugin-sdk/plugins/flow-rows-plan/extension-points

`PLAN_VIEWERS`

类型：`PlanViewKind` `PlanViewRequest` `PlanViewerEntry`

### @vantaloom/plugin-sdk/plugins/git-repos/api

`GIT_OPERATION_LABEL` `GIT_REPOS_SERVICE` `GIT_STATUS_LETTER` `useGitRepos` `useGitValue`

类型：`GitBranch` `GitCommit` `GitCommitDetail` `GitFileChange` `GitFileStatus` `GitLogProgress` `GitOperation` `GitPerson` `GitRef` `GitRemote` `GitRepo` `GitReposService` `GitScan` `GitStatus`

### @vantaloom/plugin-sdk/plugins/inbox/extension-points

`INBOX_LISTS`

类型：`InboxItem` `InboxSource`

### @vantaloom/plugin-sdk/plugins/input-requests/extension-points

`INPUT_REQUEST_LISTS`

类型：`InputRequest` `InputRequestBodyProps` `InputRequestDecision` `InputRequestDescription` `InputRequestSource` `PendingEvent` `PendingEventFeed`

### @vantaloom/plugin-sdk/plugins/loomnet/api

`LOOMNET_OVERLAY_PAGE` `LOOMNET_SERVICE` `LOOMNET_SETTINGS_PAGE` `MachineTabs` `SELF_ONLY` `machineDotClass` `machineIcon` `machineNameOf` `mapProtoTransport` `useLoomnet` `useLoomnetValue` `useMachines`

类型：`LoomHubLink` `LoomMachine` `LoomTransport` `LoomnetService`

### @vantaloom/plugin-sdk/plugins/loomnet/extension-points

`LOOMNET_TRANSPORT_PANELS` `SettingsCard`

类型：`LoomnetTransportPanelEntry` `LoomnetTransportPanelProps`

### @vantaloom/plugin-sdk/plugins/machine-files/api

`MACHINE_FILES_SERVICE` `baseNameOf` `formatModified` `formatSize` `joinPath` `parentPath` `pathSegments` `useDirectory` `useDirectoryError` `useDirectoryLoading` `useMachineFiles`

类型：`FsEntry` `FsPlace` `MachineFileContent` `MachineFilesService` `MachineRef`

### @vantaloom/plugin-sdk/plugins/model-gateway/api

`MODEL_GATEWAY_SERVICE` `useModelGateway` `useModelGatewayValue`

类型：`FlatGatewayUsableModel` `GatewayRetrySettings` `ModelGatewayFrontendService` `RetryPolicyDraft` `RetryPolicyOverrideView` `RetryRuleDraft` `TestChannelModelInput` `UpsertChannelPatch`

### @vantaloom/plugin-sdk/plugins/network-proxy/api

`NETWORK_PROXY_SERVICE` `NetworkProxySelect` `normalizeProxyBinding` `useNetworkProxySnapshot` `useOptionalNetworkProxy` `useProxyOptionLabels`

类型：`NetworkProxyFrontendService` `SubscriptionPreview` `SubscriptionSourceInput` `UpsertClashSubscriptionInput` `UpsertSingleProxyInput`

### @vantaloom/plugin-sdk/plugins/plugin-market/api

`MARKET_CATEGORIES` `MARKET_CATEGORY_LABEL` `MARKET_PERMISSION_LABEL` `PLUGIN_MARKET_SERVICE` `PluginTaskStatus` `SYSTEM_PACK_NAMES` `formatDaysAgo` `formatInstalls` `formatSize` `isGitUrl` `isGithubUrl` `isSystemPackId` `isWorkbenchPluginId` `packClaims` `repoNameOf` `shortGitUrl` `systemPackDisplay` `usePluginMarket` `usePluginMarketValue`

类型：`InstalledMarketPlugin` `MarketCategory` `MarketInstallState` `MarketPermission` `MarketPlugin` `MarketPluginKind` `MarketSource` `MarketSourceDraft` `PackCompletion` `PackMemberResult` `PluginMarketService` `PluginTask` `SuitePlugin` `SystemPackDisplay`

### @vantaloom/plugin-sdk/plugins/projects/api

`EMPTY_TEMPLATE` `PROJECTS_SERVICE` `useLiveProjectIds` `useProjectList` `useProjectsService`

类型：`ProjectPatch` `ProjectRecord` `ProjectSessionsChoice` `ProjectTemplate` `ProjectsService`

### @vantaloom/plugin-sdk/plugins/projects/contract

`EMPTY_TEMPLATE` `formatMachineWorkspaceUri` `parseMachineWorkspaceUri`

类型：`ProjectMachineRootMeta` `ProjectPatch` `ProjectRecord` `ProjectSessionsChoice` `ProjectTemplate`

### @vantaloom/plugin-sdk/plugins/pull-request/api

`PrDocument` `PrOverview` `PrSidePanel`

类型：`PrDocumentHandle`

### @vantaloom/plugin-sdk/plugins/pull-requests/api

`MERGE_METHOD_LABEL` `PR_STATUS_LABEL` `PULL_REQUESTS_SERVICE` `REVIEW_STATE_LABEL` `reviewRoute` `usePullRequest` `usePullRequests` `usePullRequestsValue`

类型：`PrAutoFix` `PrBug` `PrCheck` `PrComment` `PrCommit` `PrFile` `PrFileStatus` `PrMergeMethod` `PrPart` `PrPerson` `PrReview` `PrReviewKind` `PrReviewState` `PrStatus` `PullRequest` `PullRequestsService`

### @vantaloom/plugin-sdk/plugins/review/api

`openReviewSettings`

### @vantaloom/plugin-sdk/plugins/session-files/api

`SESSION_FILES_SERVICE` `useComposerDraft` `useSessionFiles`

类型：`ComposerDraft` `ComposerOptions` `SessionFilesService`

### @vantaloom/plugin-sdk/plugins/settings/api

`CORE_SETTINGS_SERVICE` `SETTINGS_REVISIONS_TOPIC` `SettingsWindow` `UI_STATE_SERVICE` `decodeBoolean` `decodeStringList` `definedEntries` `parseLegacyJson` `toggleListItem` `useCoreSettingsService` `useCoreSettingsState` `useSettingsPinnedPlugins` `useToggleSettingsPinned` `useUiState` `useUiStateHandle` `useUiStateService`

类型：`AppearancePrefs` `CoreSettingsService` `CoreSettingsState` `DiagnosticRecord` `DiagnosticsPolicyPrefs` `DiagnosticsView` `GeneralPrefs` `RuntimeMemoryView` `SendKeyPreference` `SettingsWindowGroup` `SettingsWindowPage` `ShortcutItem` `StorageBucketItem` `StorageTierKey` `StorageUsageView` `UiStateBinding` `UiStateEntries` `UiStateHandle` `UiStateLegacy` `UiStateService`

### @vantaloom/plugin-sdk/plugins/settings/contract

`SETTINGS_REVISIONS_TOPIC` `UI_STATE_SERVICE` `createUiStateHandleForTests` `decodeBoolean` `decodeStringList` `definedEntries` `parseLegacyJson` `toggleListItem`

类型：`SettingsRevisionsPayload` `UiStateBinding` `UiStateEntries` `UiStateHandle` `UiStateLegacy` `UiStateService`

### @vantaloom/plugin-sdk/plugins/settings/extension-points

`SETTINGS_DIALOGS` `SETTINGS_DIALOG_IDS` `SETTINGS_EVENTS` `SETTINGS_PAGE_GROUPS` `SETTINGS_SEAMS` `settingsPagesList`

类型：`SettingsDialogEntry` `SettingsMachineBarProps` `SettingsPageEntry`

### @vantaloom/plugin-sdk/plugins/shell/api

`INNER_SIDEBAR_WIDTH` `SHELL_LAYOUT_SERVICE` `STAGE_GAP` `STAGE_MIN_WIDTH` `computeShellLayout` `innerSidebarShownPanel` `isInnerSidebarDocked` `isInnerSidebarFlyout` `isInnerSidebarPinnedShown` `matchesKeys` `stageFits` `useShellLayout` `useShellLayoutValue`

类型：`ShellLayoutPlan`

### @vantaloom/plugin-sdk/plugins/shell/extension-points

`KEYBINDINGS` `SEARCH_PROVIDERS` `SHELL_SEAMS` `SHELL_SLOTS` `STAGE_VIEWS`

类型：`KeybindingEntry` `SearchHit` `SearchProviderEntry` `StageViewEntry`

### @vantaloom/plugin-sdk/plugins/sidebar-panels/extension-points

`REVIEW_PANEL_SEAM`

### @vantaloom/plugin-sdk/plugins/sidebar/api

`ActionRow` `CollapsibleRegion` `FOLDER_ANCHOR_X` `FolderRow` `GuideIndent` `HeaderIconButton` `ListRow` `PanelHeaderSeam` `RowHoverButton` `Section` `StateDot` `TREE_DOT_X` `TreeList` `ViewMenu` `folderTreeNode` `useFlyoutRetain` `useSavedView`

类型：`FilterCategory` `TreeNode` `ViewConfig` `ViewState`

### @vantaloom/plugin-sdk/plugins/sidebar/extension-points

`SIDEBAR_SEAMS` `SIDEBAR_SLOTS`

类型：`PanelHeaderProps`

### @vantaloom/plugin-sdk/plugins/storage/extension-points

`STORAGE_SLOTS`

### @vantaloom/plugin-sdk/plugins/syntax-highlight/api

`SYNTAX_HIGHLIGHT_SERVICE` `SYNTAX_HIGHLIGHT_SETTINGS_PAGE` `useSyntaxHighlightService` `useSyntaxHighlightState`

类型：`SyntaxHighlightService` `SyntaxHighlightState` `SyntaxThemeId` `SyntaxThemePair` `SyntaxTokenPalette`

### @vantaloom/plugin-sdk/plugins/tabs/api

`MoreToggle` `NewTabRow` `NewTabSectionTitle`

### @vantaloom/plugin-sdk/plugins/tabs/extension-points

`NEW_TAB_ITEM_ATTR` `TABS_DROP_ATTR` `TABS_DROP_TARGET_ID` `TABS_SEAMS` `TABS_SLOTS` `isTabsDropHit`

类型：`NewTabPageProps` `NewTabSectionContext` `TabItemProps` `TabMenuContext` `TabsDropData` `TabsPaneProps`

### @vantaloom/plugin-sdk/plugins/terminal-sessions/api

`TERMINAL_SESSIONS_SERVICE` `applyConversationChange` `isAgentTerminal` `isLive` `statusLabel` `terminalBelongsTo` `terminalName` `useMachineShells` `useTerminalSession` `useTerminalSessions`

类型：`TerminalConversationChange` `TerminalCreateOptions` `TerminalSession` `TerminalSessionsService` `TerminalShell` `TerminalStatus`

### @vantaloom/plugin-sdk/plugins/terminal-sessions/contract

`applyConversationChange` `isAgentTerminal` `isLive` `terminalBelongsTo` `terminalName`

类型：`TerminalConversationChange`

### @vantaloom/plugin-sdk/plugins/terminal-station/extension-points

`TERMINAL_STATION_SEAMS`

类型：`NewTerminalMenuProps`

### @vantaloom/plugin-sdk/plugins/terminal/api

`TerminalPane`

类型：`TerminalPaneProps`

### @vantaloom/plugin-sdk/plugins/terminal/extension-points

`TERMINAL_EVENTS` `TERMINAL_HOST_DROP_ATTR` `TERMINAL_PANE_DROP_ATTR` `TERMINAL_SPLIT_DROP_TARGET_ID`

类型：`TerminalSplitIntoEvent`

### @vantaloom/plugin-sdk/plugins/updater/api

`EMPTY_UPDATE` `UPDATE_PAGE` `marketWritesBlocked` `updateBusy` `updateFailed` `useMarketWritesBlocked`

### @vantaloom/plugin-sdk/plugins/workspace-files/api

`FileTypeIcon` `FolderTypeIcon` `WORKING_VERSION` `WORKSPACE_FILES_SERVICE` `fileTypeIcon` `useWorkspaceFiles` `useWorkspaceFilesValue`

类型：`FileChange` `FileChangeStatus` `FileContent` `FileContentKind` `FileDiff` `FileDiffOptions` `FileEntry` `FileVersion` `GitChangeScope` `WorkspaceFilesService` `WorkspaceLoadStatus` `WorkspaceRoot`

### @vantaloom/plugin-sdk/plugins/workspace-files/extension-points

`FILE_CHANGE_SOURCES` `FILE_VERSION_SOURCES`

类型：`FileChangeSourceArgs` `FileChangeSourceEntry` `FileDiffArgs` `FileVersionArgs` `FileVersionSourceEntry`

### @vantaloom/plugin-sdk/shared/chunked-rows

`ChunkedRows`

### @vantaloom/plugin-sdk/shared/collate

`compareText`

### @vantaloom/plugin-sdk/shared/context-menu-host

`GlobalContextMenuHost` `SelectionContextItems` `readSelectedText` `useSelectionQuoteTarget`

### @vantaloom/plugin-sdk/shared/dock-overlay

`useAnimateOnChange` `useJustTurnedOn` `useLaggedOverlay` `usePeekDismiss`

### @vantaloom/plugin-sdk/shared/empty-state

`DefaultEmptyState` `EMPTY_SEAMS` `EmptyState`

类型：`EmptyRegionProps`

### @vantaloom/plugin-sdk/shared/file-icons

`FileTypeIcon` `FolderTypeIcon` `fileTypeIcon`

### @vantaloom/plugin-sdk/shared/file-picker

`FILE_PICKER_SERVICE` `useFilePicker`

类型：`FilePickerFilter` `FilePickerOptions` `FilePickerResult` `FilePickerService`

### @vantaloom/plugin-sdk/shared/gallery

`CategoryChips` `GalleryCard` `GalleryGrid` `PluginGlyph` `RowIconButton` `SearchField` `ToolbarButton` `matchesQuery`

类型：`GalleryCardProps`

### @vantaloom/plugin-sdk/shared/hint

`AnchoredHint` `Hint`

类型：`HintAlign` `HintProps` `HintSide`

### @vantaloom/plugin-sdk/shared/hold-confirm-controller

`HOLD_MS` `createHoldConfirmController` `isHoldTriggerKey` `resolveInlineRollbackMode` `shouldStartHoldOnPointerDown`

类型：`HoldConfirmController` `HoldConfirmControllerOptions`

### @vantaloom/plugin-sdk/shared/hold-confirm-item

`HOLD_MS` `HoldConfirmButton` `HoldConfirmItem` `resolveInlineRollbackMode` `useHoldConfirm`

### @vantaloom/plugin-sdk/shared/i18n

`getLocale` `registerMessages` `setLocale` `t` `tLabel` `tPluginMeta` `useLocale` `usePluginMeta` `useT` `useTranslateLabel`

类型：`Locale` `MessageBundle` `MessageParams` `TFunction`

### @vantaloom/plugin-sdk/shared/line-diff

`diffLines` `lineDiffStats` `toUnifiedDiff`

类型：`LineDiffLine` `LineDiffOptions` `LineDiffType`

### @vantaloom/plugin-sdk/shared/loading-state

`CodeDiffSkeleton` `DefaultPanelLoadingState` `LOADING_SEAMS` `LoadingProgressBar` `OverlayLoadingBar` `PanelLoadingState` `useDelayedReveal`

类型：`RegionLoadingProps`

### @vantaloom/plugin-sdk/shared/media/fading-image

`FadingImage`

### @vantaloom/plugin-sdk/shared/media/image-lightbox

`ImageLightbox`

类型：`ImageLightboxProps`

### @vantaloom/plugin-sdk/shared/media/image-view

`INITIAL_VIEW` `MAX_SCALE` `PAN_STEP` `ZOOM_STEPS` `anchorInFrame` `canZoomIn` `canZoomOut` `clampOffset` `clampScale` `displayScale` `doubleClickScale` `fitScale` `frameOf` `imageRect` `isPannable` `originTransform` `panBy` `quarterTurns` `rectContains` `rotateView` `rotatedSize` `stepScale` `stepZoom` `toggleZoomAt` `viewCursor` `wheelZoomFactor` `zoomTo`

类型：`Frame` `ImageView` `Insets` `Point` `Rect` `Size` `ViewGeometry`

### @vantaloom/plugin-sdk/shared/media/image-viewer

`ImageViewer` `TAB_INSETS`

类型：`ImageViewerAction` `ImageViewerHandle` `ImageViewerProps`

### @vantaloom/plugin-sdk/shared/media/media-chrome

`MEDIA_TEXT_BUTTON_CLASS` `MediaBadge` `MediaButton` `MediaDivider` `MediaFailure` `MediaSpinner` `MediaToolbar` `SPINNER_DELAY_MS` `STOP_REACT_BUBBLING` `controlOf` `downloadMedia`

类型：`MediaTone`

### @vantaloom/plugin-sdk/shared/media/media-format

`SIZELESS_SVG_WIDTH` `formatBytes` `mediaFormatLabel` `svgIntrinsicSize`

### @vantaloom/plugin-sdk/shared/media/media-keys

`SEEK_STEP_SECONDS` `VOLUME_STEP` `imageKeyAction` `keyBelongsToControl` `videoKeyAction`

类型：`ImageKeyAction` `KeyLike` `VideoKeyAction`

### @vantaloom/plugin-sdk/shared/media/use-video-playback

`useVideoPlayback`

类型：`Playback`

### @vantaloom/plugin-sdk/shared/media/video-playback

`CONTROLS_IDLE_MS` `PLAYBACK_RATES` `bufferedEnd` `clampTime` `formatMediaTime` `formatRate` `mediaErrorKind` `nextVolume` `pointerRatio` `volumeLevel`

类型：`MediaErrorKind` `TimeRangesLike` `VolumeLevel`

### @vantaloom/plugin-sdk/shared/media/video-player

`VideoPlayer`

类型：`VideoPlayerProps`

### @vantaloom/plugin-sdk/shared/media/video-sliders

`VideoSeekBar` `VideoVolumeSlider`

### @vantaloom/plugin-sdk/shared/menu

`ContextMenuKit` `MENU_CONTENT_CLASS` `Menu` `MenuCheckBox` `MenuSwitch` `MenuValue`

类型：`MenuChoiceOption`

### @vantaloom/plugin-sdk/shared/model-icon

`RecognizedModelIcon` `isModelIconRecognized`

类型：`ModelIconComponent`

### @vantaloom/plugin-sdk/shared/pane-icon-button

`PaneIconButton`

### @vantaloom/plugin-sdk/shared/plugin-crash-card

`PluginCrashCard`

类型：`PluginCrashCardProps`

### @vantaloom/plugin-sdk/shared/pr-status

`PR_STATUS_META` `PrStatusIcon`

类型：`PrStatus`

### @vantaloom/plugin-sdk/shared/prompt-token-parse

`BARE_AT_REGEX` `CANVAS_COMMAND_REGEX` `CHAT_REF_PREFIX` `COMMAND_TOKEN_REGEX` `HEAD_COMMAND_REGEX` `MODEL_COMMAND_REGEX` `QUOTED_FILE_REGEX` `SKILL_COMMAND_REGEX` `absorbTokenDelimiters` `chatIdTail` `chatTokenRaw` `fileTokenRaw` `gitTokenRaw` `insertNeedsTrailingDelimiter` `isBareAtChipBody` `isFolderPath` `parsePromptSegments` `pathDisplayName` `tokenNeedsLeadingBoundary` `tokenNeedsTrailingDelimiter` `tokenSegmentMark` `tokenSegmentNamespaceLabel` `tokenSegmentTone`

类型：`PromptSegment` `PromptTokenAttachmentMeta` `PromptTokenKind` `PromptTokenQuoteMeta` `PromptTokenSegment`

### @vantaloom/plugin-sdk/shared/prompt-tokens

`BARE_AT_REGEX` `CANVAS_COMMAND_REGEX` `COMMAND_TOKEN_REGEX` `HEAD_COMMAND_REGEX` `PROMPT_TOKEN_CLASS` `PROMPT_TOKEN_ICON_CLASS` `PROMPT_TOKEN_MARK_CLASS` `PROMPT_TOKEN_NAME_CLASS` `PromptTokenChips` `QUOTED_FILE_REGEX` `SKILL_COMMAND_REGEX` `TokenImagePreview` `TokenPreviewPopover` `TokenQuotePreview` `absorbTokenDelimiters` `attachTokenIsImage` `chatIdTail` `chatTokenRaw` `fileTokenRaw` `insertNeedsTrailingDelimiter` `isBareAtChipBody` `isFolderPath` `parsePromptSegments` `pathDisplayName` `tokenNeedsLeadingBoundary` `tokenNeedsTrailingDelimiter` `tokenSegmentDisplayName` `tokenSegmentMark` `tokenSegmentNamespaceLabel` `tokenSegmentTone`

类型：`PromptSegment` `PromptTokenAttachmentMeta` `PromptTokenKind` `PromptTokenQuoteMeta` `PromptTokenSegment`

### @vantaloom/plugin-sdk/shared/reveal

`Reveal`

### @vantaloom/plugin-sdk/shared/round-cut

`isRoundCutUserEvent`

### @vantaloom/plugin-sdk/shared/row-open-state

`FlowRowOpenContext` `createFlowRowOpenStore` `useRowOpen`

类型：`FlowRowOpenStore`

### @vantaloom/plugin-sdk/shared/sidebar-icons

`AgentsGlyph` `RailExtensionsGlyph` `RailHelpGlyph` `RailHomeGlyph` `RailProjectFolderGlyph` `RailReviewGlyph` `RailSettingsGlyph` `RailTerminalGlyph`

类型：`StatefulGlyphProps`

### @vantaloom/plugin-sdk/shared/tab-header

`TabHeader` `TabHeaderButton` `TabHeaderLead` `TabHeaderSpacer` `TabHeaderTitle`

### @vantaloom/plugin-sdk/shared/tab-strip

`TAB_MAX_WIDTH` `TAB_MIN_WIDTH` `TabStrip` `TabStripDivider` `TabStripItem`

类型：`TabStripItemProps` `TabStripProps`

### @vantaloom/plugin-sdk/shared/terminal-split-tree

`buildRowSplitTree` `listSplitSessionIds` `pruneSplitTree` `removeSessionsFromTree` `splitTreeAtLeaf` `swapAdjacentSplitLeaves` `updateSplitBranchRatio`

类型：`SplitDirection` `SplitSide` `SplitTreeNode`

### @vantaloom/plugin-sdk/shared/time-ago

`dateBucket` `formatAgo`

### @vantaloom/plugin-sdk/shared/use-settled-hidden

`useSettledHidden`

### @vantaloom/plugin-sdk/shared/workbench-drag

`LONG_PRESS_MOVE_TOLERANCE_PX` `LONG_PRESS_MS` `collectFolderSubtreeIds` `computeMatchedCornerRadiiFromBoxes` `computeQuadrantSplitSide` `computeReorderedSortOrders` `computeSplitPreviewRect` `isPointInRect` `measureMatchedStageRadii` `toRectBox` `useStageMatchedRadius`

类型：`RectBox` `SplitSide`

### @vantaloom/ui

`Badge` `Button` `Dialog` `DialogClose` `DialogContent` `DialogDescription` `DialogFooter` `DialogHeader` `DialogTitle` `DialogTrigger` `DropdownMenu` `DropdownMenuContent` `DropdownMenuItem` `DropdownMenuLabel` `DropdownMenuSeparator` `DropdownMenuTrigger` `Input` `OptionSelect` `Popover` `PopoverContent` `PopoverTrigger` `Select` `SelectContent` `SelectItem` `SelectTrigger` `SelectValue` `SettingsCard` `SettingsRow` `SettingsRowLabel` `Spinner` `Switch` `Textarea` `cn` `toast`

### @vantaloom/ui/components/agent-message

`AgentMessageAction` `AgentMessageActions`

### @vantaloom/ui/components/alert-dialog

`AlertDialog` `AlertDialogAction` `AlertDialogCancel` `AlertDialogContent` `AlertDialogDescription` `AlertDialogFooter` `AlertDialogHeader` `AlertDialogMedia` `AlertDialogOverlay` `AlertDialogPortal` `AlertDialogTitle` `AlertDialogTrigger`

### @vantaloom/ui/components/badge

`Badge` `badgeVariants`

### @vantaloom/ui/components/brand-icon

`BRAND_ICON_GLYPH` `BRAND_ICON_VIEW_BOX` `BrandIcon`

### @vantaloom/ui/components/brand-mark

`BrandMark`

### @vantaloom/ui/components/button

`Button` `buttonVariants`

### @vantaloom/ui/components/code-editor

`CodeEditor`

类型：`CodeEditorHandle` `CodeEditorLanguage` `CodeEditorProps`

### @vantaloom/ui/components/context-menu

`ContextMenu` `ContextMenuContent` `ContextMenuGroup` `ContextMenuItem` `ContextMenuLabel` `ContextMenuPortal` `ContextMenuSeparator` `ContextMenuShortcut` `ContextMenuSub` `ContextMenuSubContent` `ContextMenuSubTrigger` `ContextMenuTrigger`

### @vantaloom/ui/components/dialog

`Dialog` `DialogBareContent` `DialogBody` `DialogClose` `DialogContent` `DialogDescription` `DialogFooter` `DialogHeader` `DialogOverlay` `DialogPortal` `DialogTitle` `DialogTrigger`

### @vantaloom/ui/components/dock-pop

`DockPop`

### @vantaloom/ui/components/dot-matrix-loader

`DotMatrixLoader` `dotMatrixLoaderVariants`

### @vantaloom/ui/components/dropdown-menu

`DropdownMenu` `DropdownMenuContent` `DropdownMenuGroup` `DropdownMenuItem` `DropdownMenuLabel` `DropdownMenuPortal` `DropdownMenuSeparator` `DropdownMenuShortcut` `DropdownMenuSub` `DropdownMenuSubContent` `DropdownMenuSubTrigger` `DropdownMenuTrigger`

### @vantaloom/ui/components/input

`Input`

### @vantaloom/ui/components/input-group

`InputGroup` `InputGroupAddon` `InputGroupButton` `InputGroupInput` `InputGroupText`

### @vantaloom/ui/components/kbd

`Kbd` `KbdCombo` `KbdGroup` `KbdText` `renderShortcutLabel`

### @vantaloom/ui/components/marquee-text

`MarqueeText`

### @vantaloom/ui/components/option-select

`OptionSelect`

类型：`OptionSelectOption`

### @vantaloom/ui/components/popover

`Popover` `PopoverAnchor` `PopoverContent` `PopoverDescription` `PopoverHeader` `PopoverTitle` `PopoverTrigger`

### @vantaloom/ui/components/portal-container

`PortalContainerProvider` `usePortalContainer`

### @vantaloom/ui/components/select

`Select` `SelectContent` `SelectGroup` `SelectItem` `SelectLabel` `SelectScrollDownButton` `SelectScrollUpButton` `SelectSeparator` `SelectTrigger` `SelectValue`

### @vantaloom/ui/components/settings-card

`SettingsCard` `SettingsRow` `SettingsRowLabel`

### @vantaloom/ui/components/sonner

`Toaster` `toast`

类型：`ToasterProps`

### @vantaloom/ui/components/spinner

`Spinner` `spinnerVariants`

### @vantaloom/ui/components/switch

`Switch`

### @vantaloom/ui/components/terminal-tab-group

`TerminalTabSurface` `createTerminalTheme`

类型：`TerminalTabSession` `TerminalTabStatus` `TerminalTabSurfaceApi` `TerminalTabSurfaceLabels` `TerminalTabSurfaceProps`

### @vantaloom/ui/components/textarea

`Textarea`

### @vantaloom/ui/components/tooltip

`Tooltip` `TooltipContent` `TooltipProvider` `TooltipTrigger`

### @vantaloom/ui/hooks/flip-plan

`planFlip` `translateY`

类型：`FlipMeasure`

### @vantaloom/ui/hooks/use-exit-transition

`useExitTransition` `useExitTransitionWithEnd`

类型：`ExitTransitionPhase`

### @vantaloom/ui/hooks/use-flip-list

`useFlipList`

类型：`FlipListOptions`

### @vantaloom/ui/hooks/use-mac-like

`useMacLike`

### @vantaloom/ui/lib/activatable

`activatableProps` `activatableRowProps`

### @vantaloom/ui/lib/ansi

`parseAnsi` `shellOutputAnchorOffset` `shellOutputText` `stripAnsi`

类型：`AnsiSegment` `AnsiStyle`

### @vantaloom/ui/lib/attachment-bytes

`decodeStrictText` `formatAttachmentBytes` `readFileAsStrictText`

### @vantaloom/ui/lib/clipboard

`copyTextToClipboard`

### @vantaloom/ui/lib/code-editor-languages

`codeEditorHighlighter` `languageIndentsWithTab` `loadCodeEditorLanguage` `readyCodeEditorLanguage`

类型：`CodeEditorLanguage`

### @vantaloom/ui/lib/code-editor-rows

`CODE_EDITOR_BORDER_PX` `CODE_EDITOR_PAD_Y_PX` `codeEditorHeight` `codeEditorRows` `logicalLineCount` `normalizeRowBounds` `visualLineCount`

类型：`CodeEditorRowsInput`

### @vantaloom/ui/lib/code-editor-view

`CodeEditorController`

类型：`CodeEditorCallbacks` `CodeEditorOptions`

### @vantaloom/ui/lib/composer-send-key

`COMPOSER_SEND_KEY_LABELS` `isComposerSubmitKey`

类型：`ComposerSendKeyMode`

### @vantaloom/ui/lib/json-syntax-error

`errorMarkRange` `jsonSyntaxErrorAt`

### @vantaloom/ui/lib/key-hint

`isKeyHint` `resolveKeyAlternatives` `segmentKeyHint` `shortcutLabelKind` `splitKeyCombo` `splitTooltipShortcut`

类型：`KeyHintSegment`

### @vantaloom/ui/lib/minimal-text-change

`minimalTextChange`

类型：`TextChange`

### @vantaloom/ui/lib/peer-surface

`PEER_SURFACE_ATTR` `isInsidePeerSurface` `keepOpenOnPeerSurface`

### @vantaloom/ui/lib/utils

`cn`

### @vantaloom/workbench-kernel

`BackendService` `COMPANION_DEFAULT_WIDTH` `COMPANION_MIN_WIDTH` `ConnectMuxClient` `Context` `KERNEL_TOPICS` `MUX_FLAG` `MUX_HEADER_LEN` `MUX_KIND` `MUX_MAGIC` `NODE_ID_HEADER` `PluginManagerService` `PluginViewErrorBoundary` `RemotePluginManagerView` `Seam` `Service` `ShellService` `Slot` `SlotItemErrorBoundary` `TABS_DEFAULT_RATIO` `TabsService` `UIService` `WorkbenchProvider` `WorkbenchTransport` `createWorkbenchKernel` `decodeMuxErrorPayload` `encodeMuxFrame` `encodeMuxOpenPayload` `extractRoutingHeaders` `latestById` `mapConnectCodeString` `normalizeKernelPluginState` `normalizeKernelPluginStates` `qosNumberToPriority` `qosTierToRawPriority` `useBackendState` `useBackendTopic` `useConnectionState` `useContributionOwners` `useContributions` `useKernelPlugins` `useManagedPlugins` `useOptionalWorkbench` `useShellState` `useSlotCount` `useTabGroup` `useTabKinds` `useTabsLayout` `useUIVersion` `useWorkbench`

类型：`BackendSnapshot` `BootstrapPayload` `CompanionItemOption` `ConnectMuxClientOptions` `ContributionEntry` `ExternalPluginDescriptor` `FleetMachine` `FleetSummary` `HubProblem` `KernelPluginState` `ManagedPluginSnapshot` `OpenTabOptions` `PluginDescriptor` `PluginViewErrorBoundaryProps` `PluginViewFallbackProps` `RailIconSource` `RailItemOption` `RailSection` `RemotePluginErrorReporter` `SeamWrapper` `SelfUpdateState` `ShellActivityEntry` `ShellSnapshot` `SlotItem` `TabCloseBlock` `TabGroupSnapshot` `TabInstance` `TabKindOption` `TabRenderProps` `TabsLayoutSnapshot` `TabsPersistedLayout` `TopicDeliveryEvent` `TransportClock` `TransportWireMode` `WebSocketLike` `WorkbenchConnectionPhase` `WorkbenchConnectionSnapshot` `WorkbenchTransportOptions`
