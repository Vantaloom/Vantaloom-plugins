# 插件公开面

接口版本 1.5。本文件由 `node apps/workbench/scripts/plugin-surface.mjs gen` 生成，别手改。

外部插件和内置插件用的是同一批模块、同一个实例。「扩展点」一节列出所有能登记、能包、能换的位置：
`ctx.ui.contribute(列表, 条目)` 往列表里加一条，`ctx.ui.contributeSlot(插槽, …)` 往插槽里放界面，
`ctx.ui.override(缝, 组件)` / `ctx.ui.wrap(缝, 组件)` 换掉或包住一整块，`ctx.ui.decorate(列表或插槽, 条目 id, …)` 改别人登记的一条。

## 扩展点

### @vantaloom/plugin-sdk/plugins/appearance/extension-points

- `APPEARANCE_SLOTS.menu` = `appearance.menu`

### @vantaloom/plugin-sdk/plugins/companion/extension-points

- `COMPANION_SEAMS.railItem` = `shell.rightRail.item`　右轨上的一个按钮。props: CompanionRailButtonProps
- `COMPANION_SEAMS.panelHeader` = `companion.panel.header`　面板顶部标题行。props: CompanionPanelHeaderProps
- `COMPANION_SLOTS.railFooter` = `rightRail.footer`　右轨底部（按钮列下方，贴底）。context: void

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
- `SHELL_SLOTS.contextMenu` = `workbench.context-menu`　工作台右键菜单。context: ContextMenuExtensionProps，按 target.kind 和 scope 选择目标。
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
- `KEYBINDINGS` = `shell.keybindings`　全局快捷键（外框只挂一个监听）。按键写法：修饰键 Ctrl / Alt / Shift / Meta / Mod（Ctrl 或 ⌘）加一个键，用 + 连起来， 键是字母、数字、\、[、] 之类，或键位名（Space、Enter、F5、ArrowUp、Delete……），按物理键位比，和输入法、大小写无关， 如 "Mod+K"、"Alt+Shift+\"。 修饰键要完全一致。同 id 后登记的取代先登记的。用户改过的键见 api.ts 的 useCustomKeys / useKeyLabel。
- `STAGE_VIEWS` = `stage.views`　主画布按路由挑一个视图（第一个 match 的）；都不认就显示路由占位。
- `MACHINE_SOURCES` = `shell.machine-sources`　能连到的机器从哪来（取第一条）：登记以后，选机器的地方都出现那些机器。读取一律用服务 `machines`。

### @vantaloom/plugin-sdk/plugins/sidebar/extension-points

- `SIDEBAR_SEAMS.panelHeader` = `sidebar.panel.header`　面板顶部标题行。props: PanelHeaderProps
- `SIDEBAR_SEAMS.accountFooter` = `sidebar.account.footer`　内侧栏底部账号栏。
- `SIDEBAR_SLOTS.accountMenu` = `sidebar.account.menu`　账号栏下拉菜单（主题项之前）。context: void，内容用 DropdownMenuItem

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

## 服务

`ctx.<名字>`；依赖它就写进 `export const inject = ["名字"]`，它没到位时插件等着，它停了插件跟着停。只是顺带用用的，用 `ctx.get("名字")`。

- `account`：`AccountClientService`
- `backend`：`BackendService`
- `coreSettings`：`CoreSettingsService`
- `downloads`：`DownloadsFrontendService`
- `drag`：`DragService`
- `filePicker`：`FilePickerService`
- `keybindings`：`KeybindingsService`
- `machines`：`MachinesService`
- `networkProxy`：`NetworkProxyFrontendService`
- `pluginMarket`：`PluginMarketService`
- `plugins`：`PluginManagerService`
- `shell`：`ShellService`
- `shellLayout`：`ShellLayoutService`
- `tabs`：`TabsService`
- `ui`：`UIService`
- `uiState`：`UiStateService`

## 事件

`ctx.on(名字, 处理)`、`ctx.emit(名字, …)`。

- `backend/account-switched`：`(nextAccountKey: string, previousAccountKey: string) => void`
- `plugins/error`：`(pluginId: string, error: unknown) => void`
- `settings/close`：`() => void`
- `settings/open`：`(dialogId: string, pageId?: string, targetNodeId?: string) => void`
- `settings/visibility-changed`：`(open: boolean, dialogId: string | null) => void`
- `tabs/close-blocked`：`(groupId: string, tab: TabInstance, block: TabCloseBlock) => void`　试图关一个关不得的标签（界面据此提示、给出「先放开它」的按钮）。
- `tabs/focus-launcher`：`(groupId: string) => void`　显示标签目录（「+」/ Alt+T）时请求对应 groupId 的搜索框聚焦。

## 模块

### @vantaloom/plugin-sdk

`ACP_AGENT_KINDS` `Hint` `LobeBrandIcons` `MENU_CONTENT_CLASS` `MODEL_GATEWAY_SERVICE` `PluginCrashCard` `PluginViewErrorBoundary` `SETTINGS_DIALOG_IDS` `SETTINGS_EVENTS` `SETTINGS_PAGE_GROUPS` `Seam` `Slot` `createAcpAgentPlugin` `createLobeAgentBrandIcon` `getLocale` `pickAcpAgentKind` `registerAcpAgentKindAndSettings` `registerMessages` `resolveAcpBaseRuntimeId` `settingsPagesList` `t` `useContributions` `useKernelPlugins` `useLocale` `useManagedPlugins` `useOptionalWorkbench` `useT` `useWorkbench`

类型：`DynamicPluginRuntime` `SettingsPageContribution` `VantaloomPluginApply`

### @vantaloom/plugin-sdk/plugins/account/api

`ACCOUNT_SERVICE` `ACCOUNT_SETTINGS_PAGES` `useAccountService` `useAccountState`

类型：`AccountAuthStatus` `AccountClientService` `AccountLoginPrefill` `AccountUserView` `AccountViewState` `ActionResult` `KnownAccountView` `QuotaWindowView` `SendCodeResult` `SignInResult` `SubscriptionView`

### @vantaloom/plugin-sdk/plugins/appearance/extension-points

`APPEARANCE_SLOTS`

### @vantaloom/plugin-sdk/plugins/brand-loader/api

`BrandLiquidLoadingState` `BrandLiquidLogo`

### @vantaloom/plugin-sdk/plugins/companion/api

`CompanionChatGlyph` `CompanionFileGlyph` `CompanionGitGlyph` `CompanionPanel` `CompanionTraceGlyph`

类型：`CompanionPanelHeaderProps`

### @vantaloom/plugin-sdk/plugins/companion/extension-points

`COMPANION_SEAMS` `COMPANION_SLOTS` `companionHeaderActions`

### @vantaloom/plugin-sdk/plugins/downloads/api

`DOWNLOADS_SERVICE` `useArtifactDownloadState` `useDownloadsSnapshot` `useOptionalDownloads`

类型：`DownloadCallbackHandler` `DownloadsFrontendService` `PluginDownloadDraft` `StartDownloadInput` `StartPeerDownloadInput` `StartPeerUploadInput`

### @vantaloom/plugin-sdk/plugins/drag-drop/api

`DRAG_SERVICE` `DROP_TARGETS` `FOLDER_TREE_DRAG_ATTRS` `IDLE_DRAG_SNAPSHOT` `IDLE_DROP_HIT` `asFolderTreeDrop` `collectFolderSubtreeIds` `computeReorderedSortOrders` `folderTreeDropTarget` `folderTreeHitKey` `folderTreeTargetId` `useDragClickGuard` `useDragService` `useLongPressDrag` `useWorkbenchDragSnapshot`

类型：`DragService` `DragSidebarScope` `DropBadge` `DropGhostEffect` `DropHitResult` `DropTargetEntry` `FolderTreeDropData` `SidebarDropTarget` `WorkbenchDragPayload` `WorkbenchDragSnapshot` `WorkbenchDropHit`

### @vantaloom/plugin-sdk/plugins/drag-drop/extension-points

`DRAG_SERVICE` `DROP_TARGETS` `FOLDER_TREE_DRAG_ATTRS` `IDLE_DRAG_SNAPSHOT` `IDLE_DROP_HIT` `asFolderTreeDrop` `evaluateDropTargets` `folderTreeHitKey` `folderTreeTargetId`

类型：`AnyDropTargetEntry` `DragService` `DragSidebarScope` `DropBadge` `DropGhostEffect` `DropHitResult` `DropTargetEntry` `FolderTreeDropData` `SidebarDropTarget` `WorkbenchDragPayload` `WorkbenchDragSnapshot` `WorkbenchDropHit` `WorkbenchGhostMoveListener`

### @vantaloom/plugin-sdk/plugins/network-proxy/api

`NETWORK_PROXY_SERVICE` `NetworkProxySelect` `normalizeProxyBinding` `useNetworkProxySnapshot` `useOptionalNetworkProxy` `useProxyOptionLabels`

类型：`NetworkProxyFrontendService` `SubscriptionPreview` `SubscriptionSourceInput` `UpsertClashSubscriptionInput` `UpsertSingleProxyInput`

### @vantaloom/plugin-sdk/plugins/plugin-market/api

`MARKET_CATEGORIES` `MARKET_CATEGORY_LABEL` `MARKET_PERMISSION_LABEL` `PLUGIN_MARKET_SERVICE` `PluginTaskStatus` `formatDaysAgo` `formatInstalls` `formatSize` `isGitUrl` `isGithubUrl` `repoNameOf` `shortGitUrl` `usePluginMarket` `usePluginMarketValue`

类型：`InstalledMarketPlugin` `MarketCategory` `MarketInstallState` `MarketPermission` `MarketPlugin` `MarketPluginKind` `MarketSource` `MarketSourceDraft` `PackCompletion` `PackMemberResult` `PluginMarketService` `PluginRequirement` `PluginTask` `SuitePlugin`

### @vantaloom/plugin-sdk/plugins/settings/api

`CORE_SETTINGS_SERVICE` `SETTINGS_REVISIONS_TOPIC` `SettingsWindow` `UI_STATE_SERVICE` `decodeBoolean` `decodeStringList` `definedEntries` `parseLegacyJson` `toggleListItem` `useCoreSettingsService` `useCoreSettingsState` `usePins` `useSettingsPins` `useUiState` `useUiStateHandle` `useUiStateService`

类型：`AppearancePrefs` `CoreSettingsService` `CoreSettingsState` `GeneralPrefs` `SendKeyPreference` `SettingsWindowGroup` `SettingsWindowPage` `UiStateBinding` `UiStateEntries` `UiStateHandle` `UiStateLegacy` `UiStateService`

### @vantaloom/plugin-sdk/plugins/settings/contract

`CORE_SETTINGS_SERVICE` `SETTINGS_REVISIONS_TOPIC` `UI_STATE_SERVICE` `createUiStateHandleForTests` `decodeBoolean` `decodeStringList` `definedEntries` `parseLegacyJson` `toggleListItem`

类型：`SettingsRevisionsPayload` `UiStateBinding` `UiStateEntries` `UiStateHandle` `UiStateLegacy` `UiStateService`

### @vantaloom/plugin-sdk/plugins/settings/extension-points

`SETTINGS_DIALOGS` `SETTINGS_DIALOG_IDS` `SETTINGS_EVENTS` `SETTINGS_PAGE_GROUPS` `SETTINGS_SEAMS` `settingsPagesList`

类型：`SettingsDialogEntry` `SettingsMachineBarProps` `SettingsPageEntry`

### @vantaloom/plugin-sdk/plugins/shell/api

`INNER_SIDEBAR_WIDTH` `KEYBINDINGS_SERVICE` `MACHINES_SERVICE` `MachineMenuLabel` `MachineTabs` `SHELL_LAYOUT_SERVICE` `STAGE_GAP` `STAGE_MIN_WIDTH` `computeShellLayout` `innerSidebarShownPanel` `isInnerSidebarDocked` `isInnerSidebarFlyout` `isInnerSidebarPinnedShown` `keysOf` `keysText` `machineNameOf` `matchesKeys` `stageFits` `useCustomKeys` `useKeyLabel` `useMachineConnectPage` `useMachines` `useShellLayout` `useShellLayoutValue`

类型：`KeybindingsService` `Machine` `MachinesService` `ShellLayoutPlan`

### @vantaloom/plugin-sdk/plugins/shell/extension-points

`KEYBINDINGS` `MACHINE_SOURCES` `SEARCH_PROVIDERS` `SHELL_SEAMS` `SHELL_SLOTS` `STAGE_VIEWS`

类型：`KeybindingEntry` `Machine` `MachineSourceEntry` `SearchHit` `SearchProviderEntry` `StageViewEntry`

### @vantaloom/plugin-sdk/plugins/sidebar/api

`ActionRow` `CollapsibleRegion` `FOLDER_ANCHOR_X` `FolderRow` `GuideIndent` `HeaderIconButton` `ListRow` `PanelHeaderSeam` `RowHoverButton` `Section` `StateDot` `TREE_DOT_X` `TreeList` `ViewMenu` `folderTreeNode` `useFlyoutRetain` `useSavedView`

类型：`FilterCategory` `TreeNode` `ViewConfig` `ViewState`

### @vantaloom/plugin-sdk/plugins/sidebar/extension-points

`SIDEBAR_SEAMS` `SIDEBAR_SLOTS` `isSidebarFolderTarget`

类型：`PanelHeaderProps` `SidebarFolderTarget`

### @vantaloom/plugin-sdk/plugins/tabs/api

`MoreToggle` `NewTabRow` `NewTabSectionTitle`

### @vantaloom/plugin-sdk/plugins/tabs/extension-points

`NEW_TAB_ITEM_ATTR` `TABS_DROP_ATTR` `TABS_DROP_TARGET_ID` `TABS_SEAMS` `TABS_SLOTS` `isTabsDropHit`

类型：`NewTabPageProps` `NewTabSectionContext` `TabItemProps` `TabMenuContext` `TabsDropData` `TabsPaneProps`

### @vantaloom/plugin-sdk/shared/chunked-rows

`ChunkedRows`

### @vantaloom/plugin-sdk/shared/collate

`compareText`

### @vantaloom/plugin-sdk/shared/context-menu-host

`GlobalContextMenuHost` `SelectionContextItems` `useContextDropdown` `useSelectionQuoteTarget`

### @vantaloom/plugin-sdk/shared/dock-overlay

`useAnimateOnChange` `useJustTurnedOn` `useLaggedOverlay` `usePeekDismiss`

### @vantaloom/plugin-sdk/shared/empty-state

`DefaultEmptyState` `EMPTY_SEAMS` `EmptyState`

类型：`EmptyRegionProps`

### @vantaloom/plugin-sdk/shared/error-detail

`errorDetail`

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

### @vantaloom/plugin-sdk/shared/hold-confirm-item

`HoldConfirmItem`

### @vantaloom/plugin-sdk/shared/i18n

`getLocale` `registerMessages` `setLocale` `subscribeLocale` `t` `tLabel` `useLocale` `useT` `useTranslateLabel`

类型：`Locale` `MessageBundle` `MessageParams` `TFunction`

### @vantaloom/plugin-sdk/shared/loading-state

`CodeDiffSkeleton` `DefaultPanelLoadingState` `LOADING_SEAMS` `OverlayLoadingBar` `PanelLoadingState` `useDelayedReveal`

类型：`RegionLoadingProps`

### @vantaloom/plugin-sdk/shared/media/fading-image

`FadingImage`

### @vantaloom/plugin-sdk/shared/media/image-lightbox

`ImageLightbox`

类型：`ImageLightboxProps`

### @vantaloom/plugin-sdk/shared/media/image-viewer

`ImageViewer` `TAB_INSETS`

类型：`ImageViewerAction` `ImageViewerHandle` `ImageViewerProps`

### @vantaloom/plugin-sdk/shared/media/media-format

`SIZELESS_SVG_WIDTH` `formatBytes` `mediaFormatLabel` `svgIntrinsicSize`

### @vantaloom/plugin-sdk/shared/media/video-player

`VideoPlayer`

类型：`VideoPlayerProps`

### @vantaloom/plugin-sdk/shared/menu

`ContextMenuKit` `MENU_CONTENT_CLASS` `Menu` `MenuCheckBox` `MenuValue`

类型：`MenuChoiceOption`

### @vantaloom/plugin-sdk/shared/pane-icon-button

`PaneIconButton`

### @vantaloom/plugin-sdk/shared/plugin-crash-card

`PluginCrashCard`

类型：`PluginCrashCardProps`

### @vantaloom/plugin-sdk/shared/pr-status

`PR_STATUS_META` `PrStatusIcon`

类型：`PrStatus`

### @vantaloom/plugin-sdk/shared/reveal

`Reveal`

### @vantaloom/plugin-sdk/shared/sidebar-icons

`RailExtensionsGlyph` `RailHelpGlyph` `RailSettingsGlyph`

类型：`StatefulGlyphProps`

### @vantaloom/plugin-sdk/shared/tab-header

`TabHeader` `TabHeaderButton` `TabHeaderLead` `TabHeaderSpacer` `TabHeaderTitle`

### @vantaloom/plugin-sdk/shared/tab-strip

`TAB_MAX_WIDTH` `TAB_MIN_WIDTH` `TabStrip` `TabStripDivider` `TabStripItem`

类型：`TabStripItemProps` `TabStripProps`

### @vantaloom/plugin-sdk/shared/time-ago

`dateBucket` `formatAgo`

### @vantaloom/plugin-sdk/shared/use-settled-hidden

`useSettledHidden`

### @vantaloom/plugin-sdk/shared/workbench-drag

`LONG_PRESS_MOVE_TOLERANCE_PX` `LONG_PRESS_MS` `computeMatchedCornerRadiiFromBoxes` `isPointInRect` `measureMatchedStageRadii` `toRectBox` `useStageMatchedRadius`

类型：`RectBox`

### @vantaloom/ui

`Badge` `Button` `Dialog` `DialogClose` `DialogContent` `DialogDescription` `DialogFooter` `DialogHeader` `DialogTitle` `DialogTrigger` `DropdownMenu` `DropdownMenuContent` `DropdownMenuItem` `DropdownMenuLabel` `DropdownMenuSeparator` `DropdownMenuTrigger` `Input` `OptionSelect` `Popover` `PopoverContent` `PopoverTrigger` `Select` `SelectContent` `SelectItem` `SelectTrigger` `SelectValue` `SettingsCard` `SettingsRow` `SettingsRowLabel` `Spinner` `Switch` `Textarea` `cn` `toast`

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

`ContextMenu` `ContextMenuContent` `ContextMenuExtensionProvider` `ContextMenuExtensions` `ContextMenuGroup` `ContextMenuItem` `ContextMenuLabel` `ContextMenuPortal` `ContextMenuSeparator` `ContextMenuShortcut` `ContextMenuSub` `ContextMenuSubContent` `ContextMenuSubTrigger` `ContextMenuTrigger`

类型：`ContextMenuExtensionProps` `ContextMenuTarget`

### @vantaloom/ui/components/dialog

`Dialog` `DialogBareContent` `DialogBody` `DialogClose` `DialogContent` `DialogDescription` `DialogFooter` `DialogHeader` `DialogOverlay` `DialogPortal` `DialogTitle` `DialogTrigger`

### @vantaloom/ui/components/diff-stat

`DiffStat`

### @vantaloom/ui/components/dock-pop

`DockPop`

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

### @vantaloom/ui/components/number-input

`NumberInput`

类型：`NumberInputProps`

### @vantaloom/ui/components/option-select

`OptionSelect`

类型：`OptionSelectOption`

### @vantaloom/ui/components/popover

`Popover` `PopoverAnchor` `PopoverContent` `PopoverDescription` `PopoverHeader` `PopoverTitle` `PopoverTrigger`

### @vantaloom/ui/components/portal-container

`PortalContainerProvider` `usePortalContainer`

### @vantaloom/ui/components/progress

`Progress`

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

### @vantaloom/ui/components/textarea

`Textarea`

### @vantaloom/ui/components/tooltip

`Tooltip` `TooltipContent` `TooltipProvider` `TooltipTrigger`

### @vantaloom/ui/hooks/use-exit-transition

`useExitTransition` `useExitTransitionWithEnd`

类型：`ExitTransitionPhase`

### @vantaloom/ui/hooks/use-mac-like

`useMacLike`

### @vantaloom/ui/lib/activatable

`activatableProps` `activatableRowProps`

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

### @vantaloom/ui/lib/json-syntax-error

`errorMarkRange` `jsonSyntaxErrorAt`

### @vantaloom/ui/lib/key-hint

`isKeyHint` `resolveKeyAlternatives` `segmentKeyHint` `shortcutLabelKind` `splitKeyCombo` `splitTooltipShortcut`

类型：`KeyHintSegment`

### @vantaloom/ui/lib/minimal-text-change

`minimalTextChange`

类型：`TextChange`

### @vantaloom/ui/lib/number-text

`formatNumberText` `parseNumberText` `stepNumber`

类型：`NumberRules`

### @vantaloom/ui/lib/peer-surface

`PEER_SURFACE_ATTR` `isInsidePeerSurface` `keepOpenOnPeerSurface`

### @vantaloom/ui/lib/utils

`cn`

### @vantaloom/workbench-kernel

`COMPANION_DEFAULT_WIDTH` `COMPANION_MIN_WIDTH` `Context` `KERNEL_TOPICS` `PluginViewErrorBoundary` `Seam` `Service` `Slot` `SlotItemErrorBoundary` `TABS_DEFAULT_RATIO` `WorkbenchProvider` `ask` `useBackendTopic` `useConnectionState` `useContributionOwners` `useContributions` `useKernelPlugins` `useManagedPlugins` `useOptionalWorkbench` `useShellState` `useSlotCount` `useTabGroup` `useTabKinds` `useTabsLayout` `useWorkbench`

类型：`BackendService` `CompanionItemOption` `ContributionEntry` `ExternalPluginDescriptor` `KernelPluginState` `LabelText` `ManagedPluginSnapshot` `OpenTabOptions` `PluginContribution` `PluginDescriptor` `PluginManagerService` `PluginViewErrorBoundaryProps` `PluginViewFallbackProps` `RailIconSource` `RailItemOption` `RailSection` `SeamWrapper` `ShellActivityEntry` `ShellService` `ShellSnapshot` `SlotItem` `TabCloseBlock` `TabGroupSnapshot` `TabInstance` `TabKindOption` `TabRenderProps` `TabsLayoutSnapshot` `TabsService` `TopicDeliveryEvent` `UIService` `WorkbenchConnectionPhase` `WorkbenchConnectionSnapshot` `WorkbenchTransport`
