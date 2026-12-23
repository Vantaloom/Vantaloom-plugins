import * as React from "react";
import type { AgentDeliverableContext, AgentDeliverableOpenRequest, FileRef } from "../types";
export declare function DeliverableActionsMenu({ context, request, children, }: {
    context?: AgentDeliverableContext;
    request: AgentDeliverableOpenRequest;
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 回复里的图片（L70、L88）：加载完 250ms 淡入；本机 / 工作区 / 智能体原生目录里的图片经 loadImageSrc 异步读出；
 * 点了（或聚焦后回车 / 空格）开灯箱，图片从这里长出来、关的时候缩回来。
 * 加载失败退成交付物 token，前面是「图片坏了」的图标、提示里写明加载失败。
 */
export declare function DeliverableImage({ src, alt, target, context, }: {
    src: string;
    alt: string;
    target?: string;
    context?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 回复里的视频（L70）：先是 16:9 的占位卡（一个字节都不预取，理由见旧版：一屏十几个视频同时抢连接）；点了在**同一个框**里挂
 * 共用的播放器并直接开播——外框大小不变，控件和产物标签页的一样。放不了的照实显示在框里（旧版退成一个普通 chip）。
 * 框的尺寸和 row-layout/markdown-layout.ts 的 inlineVideoHeight 一一对应。
 */
export declare function DeliverableVideo({ src, label, target, context, }: {
    src: string;
    label: string;
    target?: string;
    context?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 图标和名字的第一个字粘成一个不换行的整体（12-16 用户报：图标留在行尾、名字掉到下一行）；名字其余部分照常可折行。
 * row-layout 也是按「首字带着图标宽度」量的，两边一致。
 */
export declare function IconGluedLabel({ icon, label, className }: {
    icon: React.ReactNode;
    label: string;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 文件引用 / 产物 token 的右键菜单：「在文件浏览器中定位」（有定位办法时）与「复制路径」（有完整路径时）。
 * hint：顺带包一层提示气泡（套在菜单触发器外面，两边的属性都落到同一个元素上）；子元素自己带提示的（DeliverableToken）不给。
 */
export declare function RevealMenu({ onReveal, copyPath, hint, children, }: {
    onReveal?: () => void;
    copyPath?: string;
    hint?: string;
    children: React.ReactElement;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 回复里的文件引用（L68 第 10–13 条）：彩色文件图标 + 文件名（完整路径在提示里）；点了新标签页打开（点的时候才找文件），右键定位 / 复制路径。
 */
export declare function FileRefToken({ text, fileRef, context }: {
    text?: string;
    fileRef: FileRef;
    context?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
/** 反引号里整段是文件路径：行内代码里只显示文件名（带行号），前面一枚彩色文件图标；提示里是完整路径，点了打开，右键定位 / 复制路径。 */
export declare function CodeFileRef({ fileRef, context }: {
    fileRef: FileRef;
    context?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
/** 产物标记 [[artifact:… artifact://<id>|名字]]（L68 第 12、13 条）：点了侧边打开产物标签页，右键定位交付时的源文件。 */
export declare function ArtifactToken({ artifactId, label, context }: {
    artifactId: string;
    label: string;
    context?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
export declare function DeliverableChip({ label, target, context, broken, }: {
    label: string;
    target: string;
    context?: AgentDeliverableContext;
    /** 本来要画成图片、加载失败了：坏图图标，提示里写明失败。 */
    broken?: boolean;
}): import("react/jsx-runtime").JSX.Element;
export declare function ServiceChip({ label, target, context, }: {
    label: string;
    target: string;
    context?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
