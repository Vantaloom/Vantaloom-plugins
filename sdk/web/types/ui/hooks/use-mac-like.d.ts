/**
 * 是不是 Mac/iOS（键帽据此显示 ⌘ ⌥ ⇧ ⌃）。服务端与水合那一帧恒为 false，
 * 挂载后取真值——不制造水合失配。
 */
export declare function useMacLike(): boolean;
