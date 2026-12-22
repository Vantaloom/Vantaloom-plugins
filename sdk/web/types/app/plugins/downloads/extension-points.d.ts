/**
 * 贡献列表：还有哪些设备（多机互联登记一条）。有它时能看到别的设备上的下载、能和它们互传文件；没有时只管本机，也不出互传的入口。
 * entry: DownloadPeersEntry
 */
export declare const DOWNLOAD_PEERS = "downloads.peers";
export interface DownloadPeer {
    id: string;
    /** 同一台设备的另一个写法（任务里记的可能是它）。 */
    canonicalId?: string;
    name: string;
    statusText: string;
    isSelf: boolean;
    online: boolean;
}
export interface DownloadPeersEntry {
    id: string;
    /** 全部设备，包括本机；没变时给回同一个数组。 */
    peers: () => readonly DownloadPeer[];
    subscribe: (listener: () => void) => () => void;
    /** 去哪一页连接设备（「定制与扩展」弹窗里的页 id）。 */
    settingsPage: string;
}
