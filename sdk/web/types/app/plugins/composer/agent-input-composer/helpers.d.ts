import { formatAttachmentBytes, readFileAsStrictText } from "@vantaloom/ui/lib/attachment-bytes";
import type { AgentInputAttachment, AgentInputOption } from "@vantaloom/plugin-sdk/plugins/composer/agent-input-composer/types";
declare function useControllableString({ value, defaultValue, onChange, }: {
    value?: string;
    defaultValue?: string;
    onChange?: (value: string) => void;
}): readonly [string, (nextValue: string) => void];
declare function optionText(option?: AgentInputOption): string | undefined;
/** 菜单项名字前的灰色前缀（渠道名）连同分隔点。 */
declare function optionPrefixText(prefix: string): string;
/** 带前缀的全名（「渠道 · 模型」），给触发按钮的提示气泡用；没有前缀就是名字本身。 */
declare function optionFullText(option?: AgentInputOption): string | undefined;
declare function formatTokens(value: number): string;
declare function readFileAsDataURL(file: File): Promise<string>;
/** 这条附件还发不出去吗（上传中 / 等待上传 / 上传失败）。 */
declare function attachmentBlocksSend(attachment: AgentInputAttachment): boolean;
declare function nextAttachmentLabel(prefix: "pic" | "file", existing: AgentInputAttachment[]): string;
/**
 * File[] → composer 附件。粘贴、拖入、以及宿主自己的「添加附件」按钮走的是
 * 同一条摄取：图片读成 data URL；其余文件在能上传的宿主里变成「等待上传」的
 * workspace 附件（原始字节由宿主传到属主机器，见 types 的 uploadId），不能上传
 * 的宿主只收严格可解码的文本（rejected 里是被拒的文件名）。label 按 existing 续号。
 *
 * 住在 helpers 里而不是 composer 组件内，是因为宿主也要用它（待发送消息的编辑
 * 弹窗要能加附件）——各写一份必然在编号规则/kind 判定上漂移，而漂移的后果是
 * 正文里的 `[pic_2]` 指向另一张图。
 */
declare function attachmentsFromFiles(files: File[], existing: AgentInputAttachment[], options?: {
    uploads?: boolean;
    rejected?: string[];
}): Promise<AgentInputAttachment[]>;
export { useControllableString, optionText, optionPrefixText, optionFullText, formatTokens, readFileAsDataURL, readFileAsStrictText, formatAttachmentBytes, attachmentBlocksSend, nextAttachmentLabel, attachmentsFromFiles, };
