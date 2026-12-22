/**
 * Lightweight ANSI escape sequence parser.
 *
 * Converts raw terminal output to an array of styled text segments that can
 * be rendered as `<span>` elements.  Handles SGR colour/attribute codes and
 * strips non-visual sequences (cursor movement, erase, mode switches, OSC
 * window titles, etc.) so the output is safe for static display.
 */
export type AnsiSegment = {
    text: string;
    style?: AnsiStyle;
};
export type AnsiStyle = {
    color?: string;
    backgroundColor?: string;
    fontWeight?: "bold";
    fontStyle?: "italic";
    textDecoration?: "underline" | "line-through";
    opacity?: string;
};
/**
 * Parse a raw string containing ANSI escape sequences into an array of
 * `{text, style}` segments suitable for rendering.
 *
 * Non-printable sequences (cursor movement, clear screen, DEC private modes,
 * OSC titles, etc.) are silently stripped.
 */
export declare function parseAnsi(raw: string): AnsiSegment[];
/**
 * Strip all ANSI escape sequences from a string, returning plain text.
 *
 * Handles:
 *  - CSI sequences: ESC[ ... letter  or  \x9b ... letter  (C1 single-byte CSI)
 *  - OSC sequences: ESC] ... BEL/ST
 *  - ESC + single character (SS2, SS3, RIS, etc.)
 *  - Carriage returns
 *  - Any remaining C0/C1 control characters except \n and \t
 */
export declare function stripAnsi(raw: string, { preserveCarriageReturns }?: {
    preserveCarriageReturns?: boolean | undefined;
}): string;
/** Render raw command pages together so CRLF and overwritten progress can span pages. */
export declare function shellOutputText(raw: string): string;
/** Map the retained page's start into the same displayed text used by the viewport. */
export declare function shellOutputAnchorOffset(prefix: string, retained: string): number;
