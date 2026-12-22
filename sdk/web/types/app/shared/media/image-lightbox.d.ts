import * as React from "react";
import { type ImageViewerAction } from "./image-viewer";
export interface ImageLightboxProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    src: string;
    name: string;
    byteSize?: number;
    /** 点开它的那个缩略图：图片从它那里长出来、关的时候缩回去。 */
    origin?: React.RefObject<HTMLElement | null>;
    actions?: readonly ImageViewerAction[];
}
export declare function ImageLightbox({ open, onOpenChange, src, name, byteSize, origin, actions }: ImageLightboxProps): React.JSX.Element;
