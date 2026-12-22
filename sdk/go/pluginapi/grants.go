package pluginapi

// 插件比别人多出来的权限，在 plugin.json 的 grants 里声明。只对 Vantaloom 自己的插件生效：id 以 core. 或 builtin. 开头，
// 或者包有官方签名。别的插件写了也没有用。底座不按插件名放行，以后换插件不用更新底座。
const (
	// GrantPeerIngress：把互联设备发来的请求交给本机，来源设备和它的范围由这个插件写明。
	GrantPeerIngress = "peer-ingress"
	// GrantToolApproval：可以注明一次工具调用已经通过审批。
	GrantToolApproval = "tool-approval"
	// GrantConversationRollback：改写会话时间线，回滚会话改过的文件。
	GrantConversationRollback = "conversation-rollback"
	// GrantRunSnapshots：给一次运行改动的文件拍快照。
	GrantRunSnapshots = "run-snapshots"
	// GrantDaemon：启动在 Vantaloom 退出后继续运行的程序。
	GrantDaemon = "daemon"
	// GrantHubMachines：经账号访问 Hub 上的设备登记。
	GrantHubMachines = "hub-machines"
)
