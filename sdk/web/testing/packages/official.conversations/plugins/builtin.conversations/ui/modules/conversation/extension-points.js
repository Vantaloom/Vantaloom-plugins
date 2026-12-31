const CONVERSATION_SEAMS = {
  /** 整个主画布视图（对话 + 分隔线 + 标签页区）。props: ConversationViewProps */
  view: "conversation.view",
  /** 对话这半边的顶栏。props: ConversationPaneProps */
  header: "conversation.header",
  /** 顶栏左边的标题（默认：单击就地改名）。props: ConversationTitleProps */
  title: "conversation.header.title",
  /** 对话流 + 输入框（旧版拼装层）。props: ConversationPaneProps */
  panel: "conversation.panel",
  /** 对话流本身（默认 = 旧版 AgentConversationFlow）。props: 它自己的 props（含 ref） */
  flow: "conversation.flow",
  /** 对话流里的一行（默认 = 按登记表 FLOW_ROWS 挑行来画）。props: ConversationEventProps */
  row: "conversation.row",
  /** 输入框（默认 = 旧版 AgentInputComposer）。props: 它自己的 props */
  composer: "conversation.composer"
};
const CONVERSATION_SLOTS = {
  /** 文件引用、交付物和工具行的文件右键操作。context: ConversationFileMenuContext */
  fileMenu: "conversation.file.menu",
  /** 顶栏标题紧后面的小标（默认：「已完成」）。context: ConversationHeaderContext */
  headerBadges: "conversation.header.badges",
  /** 顶栏标题后面的小件（关联 PR、分支…）。context: ConversationPaneProps */
  headerMeta: "conversation.header.meta",
  /** 顶栏右侧的图标按钮（属性 / 「…」之前）。用 shared/pane-icon-button。context: ConversationPaneProps */
  headerActions: "conversation.header.actions",
  /** 「…」菜单「更多」里的附加项（DropdownMenuItem）。context: ConversationPaneProps */
  headerMenu: "conversation.header.menu",
  /** 属性菜单里的一行（DropdownMenuItem / DropdownMenuSub）。context: ConversationHeaderContext */
  headerProperties: "conversation.header.properties",
  /** 输入框上方的芯片条（默认：旧版的「本机 / workspace / 加文件夹」）。context: ComposerSlotContext */
  composerContextBar: "conversation.composer.context-bar",
  /** 输入框右上角的浮层（默认：旧版的桌宠）。context: ComposerSlotContext */
  composerCorner: "conversation.composer.corner",
  /**
   * 停靠在输入框正上方的卡片（需要用户回应的请求、后台命令面板……）：贴着输入框、宽度同输入框，多个时按 order 从上往下叠；
   * 卡片自己负责进出场（DockPop）。旁问的窄版输入框上方也有。context: ComposerSlotContext
   */
  composerDock: "conversation.composer.dock",
  /** 输入框工具栏的附加按钮（旧版是插件命令的位置）。context: ComposerSlotContext */
  composerToolbar: "conversation.composer.toolbar",
  /**
   * 盖在对话流上的浮层（默认：右侧的轮次时间轴）：贴着对话这一块、不随内容滚动，下边让开输入框；浮层本身不接
   * 指针事件，里面要点的部分自己打开 pointer-events。窄版（旁问）不画。context: FlowOverlayContext
   */
  flowOverlay: "conversation.flow.overlay",
  /**
   * 对话流最下面、跟着内容滚动的一块（默认：收件箱里还没交给智能体的插话、条件发送的消息、通知）。
   * context: FlowFooterContext
   */
  flowFooter: "conversation.flow.footer"
};
const CONVERSATION_LISTS = {
  /** 输入框能选的模型（第一项是新会话的默认）。entry: ComposerOptionEntry */
  models: "conversation.models",
  /** 输入框的思考强度档位。entry: ComposerOptionEntry */
  efforts: "conversation.efforts",
  /** 输入框的权限模式（审批 / 自动 / 危险……，由提供会话数据的插件登记）。entry: PermissionModeEntry */
  permissionModes: "conversation.permission-modes",
  /** 输入框里「/」「@」弹出的补全从哪来（技能、文件、会话……各插件一条）；一条都没有时不弹。entry: ComposerCommandSource */
  commandSources: "conversation.command-sources",
  /** 每条回复挂的头像与名字颜色（取第一个）。entry: ConversationIdentityEntry */
  identity: "conversation.identity",
  /** 「…」会话菜单的分区（平铺一段 / 一个二级菜单）。entry: SessionMenuSectionEntry */
  sessionSections: "conversation.session-sections",
  /** 「…」会话菜单的条目（按 section 归到分区里，能被菜单顶上的搜索搜到；同 id 后登记的取代先登记的）。entry: SessionActionEntry */
  sessionActions: "conversation.session-actions",
  /** 「…」会话菜单最底下的统计行。entry: SessionStatEntry */
  sessionStats: "conversation.session-stats",
  /**
   * 「…」按钮右上角的提醒红点（资源占用很高之类）：外部存储，哪个会话该亮、提示气泡里写什么；任何一条亮就画红点，
   * 各条的提示依次接在按钮名字后面。entry: SessionMenuBadgeEntry
   */
  sessionMenuBadges: "conversation.session-menu-badges",
  /**
   * 用户消息「回退」菜单里的动作（点回退按钮弹出、每项长按确认）。内置「回退上下文」；经 Git 回退、经快照引擎同时回退
   * 文件之类由各自的插件登记。entry: RollbackActionEntry
   */
  rollbackActions: "conversation.rollback-actions",
  /**
   * 谁能把输入框锁上（锁着时不能输入、不能发送、不能加附件；草稿原样留着）。智能体在等这个会话回答提问时由
   * 「需要你的输入」锁上（H3）。entry: ComposerLockEntry
   */
  composerLocks: "conversation.composer-locks",
  /**
   * 对话流行内图片（![alt](target) / 图片链接）指向本机或工作区 / 智能体目录路径时的异步读取器（L88）。
   * entry: LocalImageLoaderEntry
   */
  localImageLoaders: "conversation.local-image-loaders"
};
const SESSION_SECTIONS = {
  main: "main",
  openIn: "open-in",
  copy: "copy",
  more: "more",
  feedback: "feedback",
  insight: "insight"
};
const CONVERSATION_EVENTS = {
  /** 文件名 → 右侧「文件」标签。 */
  openFile: "conversation/open-file",
  /** 编辑行的「+N −M」→ 右侧「改动」标签，选中这份文件。 */
  openDiff: "conversation/open-diff",
  /** 命令卡片的「在侧边打开」→ 一条命令一个标签。 */
  openCommand: "conversation/open-command",
  /** 探索的文件夹 → 右外栏「文件」卡片。 */
  openFolder: "conversation/open-folder",
  /** 顶栏的关联 PR → 「拉取请求」标签。 */
  openPullRequest: "conversation/open-pull-request",
  /**
   * 往这一组（= 会话）的输入框里加一段文字（接在草稿后面、隔一个空格），再把光标放到末尾。
   * 文件标签的「在对话框内引用」发 `@"路径"`（输入框认得的文件引用写法）。
   */
  insertIntoComposer: "conversation/insert-into-composer",
  /** 回复里的文件引用（L68）：点的时候才去找（工作文件夹、草稿区），找到在标签页打开（带行号跳到那一行），找不到提示。 */
  openFileRef: "conversation/open-file-ref",
  /** 文件引用 / 产物的源文件：「文件」卡片里定位（展开上层文件夹、选中）；不在工作文件夹里或找不到时提示。 */
  revealFileRef: "conversation/reveal-file-ref",
  /** 产物标记 / 产物卡片（L68）：侧边打开这个产物的预览标签页。 */
  openArtifact: "conversation/open-artifact"
};
export {
  CONVERSATION_EVENTS,
  CONVERSATION_LISTS,
  CONVERSATION_SEAMS,
  CONVERSATION_SLOTS,
  SESSION_SECTIONS
};
