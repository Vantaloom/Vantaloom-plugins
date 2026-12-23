import {
  Annotation,
  Compartment,
  EditorState,
  Prec,
  RangeSet,
  StateEffect,
  StateField,
  Transaction
} from "@codemirror/state";
import {
  Decoration,
  EditorView,
  GutterMarker,
  gutterLineClass,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
  placeholder as placeholderText
} from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { bracketMatching, indentOnInput, indentUnit, syntaxHighlighting } from "@codemirror/language";
import {
  codeEditorHighlighter,
  languageIndentsWithTab,
  loadCodeEditorLanguage,
  readyCodeEditorLanguage
} from "@vantaloom/ui/lib/code-editor-languages";
import { CODE_EDITOR_PAD_Y_PX, codeEditorRows, visualLineCount } from "@vantaloom/ui/lib/code-editor-rows";
import { errorMarkRange, jsonSyntaxErrorAt } from "@vantaloom/ui/lib/json-syntax-error";
import { minimalTextChange } from "@vantaloom/ui/lib/minimal-text-change";
const SYNTAX_SETTLE_MS = 600;
const codeEditorTheme = EditorView.theme({
  "&": {
    height: "100%",
    color: "var(--foreground)",
    backgroundColor: "transparent",
    fontSize: "var(--font-size-code, 0.75rem)"
  },
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": {
    fontFamily: "var(--font-mono)",
    lineHeight: "var(--line-height-code, 1.25rem)"
  },
  ".cm-content": {
    padding: `${CODE_EDITOR_PAD_Y_PX}px 0`,
    caretColor: "var(--foreground)"
  },
  ".cm-line": { padding: "0 10px 0 6px" },
  ".cm-gutters": {
    backgroundColor: "transparent",
    color: "var(--muted-foreground)",
    border: "none"
  },
  // 基础主题给行号栏右边加了一道 1px 线（选择器多一级），单独盖掉：和代码视图一样不画分隔线。
  ".cm-gutters.cm-gutters-before": { borderRightWidth: "0" },
  ".cm-gutters.cm-gutters-after": { borderLeftWidth: "0" },
  ".cm-lineNumbers .cm-gutterElement": {
    // 至少两位数宽（border-box，含左右内边距），一位数到两位数时文字不往右挪。
    minWidth: "calc(2ch + 14px)",
    padding: "0 4px 0 10px",
    fontVariantNumeric: "tabular-nums"
  },
  ".cm-activeLineGutter": { backgroundColor: "transparent" },
  "&.cm-focused .cm-activeLineGutter": { color: "var(--foreground)" },
  ".cm-placeholder": { color: "var(--muted-foreground)" },
  ".cm-specialChar": { color: "var(--destructive)" },
  "&.cm-focused .cm-matchingBracket": {
    backgroundColor: "color-mix(in oklch, var(--ring) 30%, transparent)"
  },
  "&.cm-focused .cm-nonmatchingBracket": {
    backgroundColor: "color-mix(in oklch, var(--destructive) 20%, transparent)"
  },
  ".cm-vtl-error-line": {
    backgroundColor: "color-mix(in oklch, var(--destructive) 8%, transparent)"
  },
  ".cm-vtl-error-mark": {
    textDecoration: "underline wavy var(--destructive)",
    textDecorationSkipInk: "none",
    textUnderlineOffset: "3px"
  },
  ".cm-gutterElement.cm-vtl-error-gutter": { color: "var(--destructive)" }
});
const setErrorAt = StateEffect.define();
class ErrorLineMarker extends GutterMarker {
  elementClass = "cm-vtl-error-gutter";
}
const errorLineMarker = new ErrorLineMarker();
const NO_ERROR = { pos: null, decorations: Decoration.none, gutter: RangeSet.empty };
function buildErrorMark(state, pos) {
  if (pos === null) return NO_ERROR;
  const range = errorMarkRange(state.doc.toString(), pos);
  if (!range) return { ...NO_ERROR, pos };
  const line = state.doc.lineAt(range.from);
  return {
    pos,
    decorations: Decoration.set(
      [
        Decoration.line({ class: "cm-vtl-error-line" }).range(line.from),
        Decoration.mark({ class: "cm-vtl-error-mark" }).range(range.from, range.to)
      ],
      true
    ),
    gutter: RangeSet.of([errorLineMarker.range(line.from)])
  };
}
const errorField = StateField.define({
  create: () => NO_ERROR,
  update(value, tr) {
    let pos = value.pos;
    let touched = false;
    if (pos !== null && tr.docChanged) {
      pos = tr.changes.mapPos(pos);
      touched = true;
    }
    for (const effect of tr.effects) {
      if (effect.is(setErrorAt)) {
        pos = effect.value;
        touched = true;
      }
    }
    return touched ? buildErrorMark(tr.state, pos) : value;
  },
  provide: (field) => [
    EditorView.decorations.from(field, (mark) => mark.decorations),
    gutterLineClass.from(field, (mark) => mark.gutter)
  ]
});
const externalSync = Annotation.define();
class CodeEditorController {
  view;
  languageSlot = new Compartment();
  behaviourSlot = new Compartment();
  editableSlot = new Compartment();
  attributesSlot = new Compartment();
  placeholderSlot = new Compartment();
  language;
  lastValue;
  rows;
  minRows;
  maxRows;
  /** 聚焦期间（以及「按下鼠标导致的失焦」到松开为止）高度只长不缩。 */
  held = false;
  pointerDown = false;
  releaseOnPointerUp = false;
  settleTimer;
  syntaxInvalid = false;
  destroyed = false;
  callbacks;
  constructor(parent, options, callbacks) {
    this.callbacks = callbacks;
    this.language = options.language;
    this.lastValue = options.value;
    this.rows = options.rows;
    this.minRows = options.minRows;
    this.maxRows = options.maxRows;
    this.view = new EditorView({
      parent,
      state: EditorState.create({
        doc: options.value,
        extensions: [
          codeEditorTheme,
          lineNumbers(),
          highlightActiveLineGutter(),
          highlightSpecialChars(),
          history(),
          indentOnInput(),
          bracketMatching(),
          syntaxHighlighting(codeEditorHighlighter),
          EditorView.lineWrapping,
          EditorState.tabSize.of(2),
          indentUnit.of("  "),
          errorField,
          Prec.highest(keymap.of([{ key: "Mod-Enter", run: () => this.callbacks.onSubmit() }])),
          this.behaviourSlot.of(this.behaviourFor(options.language)),
          this.languageSlot.of(readyCodeEditorLanguage(options.language) ?? []),
          this.editableSlot.of(this.editableFor(options.readOnly, options.disabled)),
          this.attributesSlot.of(this.attributesFor(options.ariaLabel, options.invalid, options.disabled)),
          this.placeholderSlot.of(options.placeholder ? placeholderText(options.placeholder) : []),
          EditorView.updateListener.of((update) => this.onUpdate(update))
        ]
      })
    });
    this.ensureLanguage(options.language);
    this.checkSyntax(true);
  }
  destroy() {
    this.destroyed = true;
    clearTimeout(this.settleTimer);
    this.detachPointerWatch();
    this.view.destroy();
  }
  /** 聚焦；at 给了就把光标放到开头 / 末尾（例如引用回复后接着往下写）。 */
  focus(at) {
    if (this.destroyed) return;
    if (at) {
      const pos = at === "end" ? this.view.state.doc.length : 0;
      this.view.dispatch({ selection: { anchor: pos }, scrollIntoView: true });
    }
    this.view.focus();
  }
  blur() {
    if (this.destroyed) return;
    this.view.contentDOM.blur();
  }
  /** 受控值：和自己最后发出 / 收到的一样就不动；不一样只替换真正变了的那一段（光标留在原处）。 */
  setValue(value) {
    if (value === this.lastValue) return;
    this.lastValue = value;
    const change = minimalTextChange(this.view.state.doc.toString(), value.replace(/\r\n?/g, "\n"));
    if (!change) return;
    this.view.dispatch({
      changes: change,
      annotations: [externalSync.of(true), Transaction.addToHistory.of(false)]
    });
  }
  setLanguage(language) {
    if (language === this.language) return;
    this.language = language;
    this.view.dispatch({
      effects: [
        this.behaviourSlot.reconfigure(this.behaviourFor(language)),
        this.languageSlot.reconfigure(readyCodeEditorLanguage(language) ?? [])
      ]
    });
    this.ensureLanguage(language);
    this.checkSyntax(true);
  }
  setEditable(readOnly, disabled) {
    this.view.dispatch({ effects: this.editableSlot.reconfigure(this.editableFor(readOnly, disabled)) });
  }
  setAttributes(ariaLabel, invalid, disabled) {
    this.view.dispatch({ effects: this.attributesSlot.reconfigure(this.attributesFor(ariaLabel, invalid, disabled)) });
  }
  setPlaceholder(text) {
    this.view.dispatch({ effects: this.placeholderSlot.reconfigure(text ? placeholderText(text) : []) });
  }
  setRowBounds(minRows, maxRows) {
    if (minRows === this.minRows && maxRows === this.maxRows) return;
    this.minRows = minRows;
    this.maxRows = maxRows;
    this.measureRows();
  }
  behaviourFor(language) {
    return keymap.of([...languageIndentsWithTab(language) ? [indentWithTab] : [], ...defaultKeymap, ...historyKeymap]);
  }
  editableFor(readOnly, disabled) {
    return [EditorState.readOnly.of(readOnly || disabled), EditorView.editable.of(!disabled)];
  }
  attributesFor(ariaLabel, invalid, disabled) {
    const attrs = {};
    if (ariaLabel) attrs["aria-label"] = ariaLabel;
    if (invalid) attrs["aria-invalid"] = "true";
    if (disabled) attrs["aria-disabled"] = "true";
    return EditorView.contentAttributes.of(attrs);
  }
  ensureLanguage(language) {
    if (readyCodeEditorLanguage(language)) return;
    const pending = loadCodeEditorLanguage(language);
    void pending?.then((extension) => {
      if (this.destroyed || this.language !== language) return;
      this.view.dispatch({ effects: this.languageSlot.reconfigure(extension) });
    });
  }
  onUpdate(update) {
    if (update.docChanged) {
      const external = update.transactions.some((tr) => tr.annotation(externalSync));
      const text = update.state.doc.toString();
      if (!external) {
        this.lastValue = text;
        this.callbacks.onChange(text);
      }
      this.checkSyntax(external || !update.view.hasFocus, text);
    }
    if (update.focusChanged) this.onFocusChanged(update.view.hasFocus);
    if (update.docChanged || update.heightChanged || update.geometryChanged || update.focusChanged) this.measureRows();
  }
  onFocusChanged(focused) {
    if (focused) {
      this.held = true;
      this.releaseOnPointerUp = false;
      this.attachPointerWatch();
      return;
    }
    this.callbacks.onBlur(this.view.state.doc.toString());
    this.checkSyntax(true);
    if (this.pointerDown) this.releaseOnPointerUp = true;
    else this.releaseHold();
  }
  onPointerDown = () => {
    this.pointerDown = true;
  };
  onPointerUp = () => {
    this.pointerDown = false;
    if (!this.releaseOnPointerUp) return;
    this.releaseOnPointerUp = false;
    setTimeout(() => this.releaseHold(), 0);
  };
  attachPointerWatch() {
    window.addEventListener("pointerdown", this.onPointerDown, true);
    window.addEventListener("pointerup", this.onPointerUp, true);
    window.addEventListener("pointercancel", this.onPointerUp, true);
  }
  detachPointerWatch() {
    window.removeEventListener("pointerdown", this.onPointerDown, true);
    window.removeEventListener("pointerup", this.onPointerUp, true);
    window.removeEventListener("pointercancel", this.onPointerUp, true);
  }
  releaseHold() {
    if (this.destroyed || this.view.hasFocus) return;
    this.held = false;
    this.pointerDown = false;
    this.detachPointerWatch();
    this.measureRows();
  }
  measureRows() {
    if (this.destroyed) return;
    const padding = this.view.documentPadding;
    const visualLines = visualLineCount({
      contentHeight: this.view.contentHeight,
      paddingTop: padding.top,
      paddingBottom: padding.bottom,
      lineHeight: this.view.defaultLineHeight
    });
    if (visualLines === null) return;
    const next = codeEditorRows({
      visualLines,
      minRows: this.minRows,
      maxRows: this.maxRows,
      heldRows: this.held ? this.rows : null
    });
    if (next === this.rows) return;
    this.rows = next;
    this.callbacks.onRows(next);
  }
  /** json：合法（或空）立刻消；不合法时，聚焦中停手一会儿再标，失焦 / 外部改写 / 刚挂上立刻标。 */
  checkSyntax(immediate, text) {
    clearTimeout(this.settleTimer);
    if (this.language !== "json") {
      this.showSyntaxError(null);
      return;
    }
    const at = jsonSyntaxErrorAt(text ?? this.view.state.doc.toString());
    if (at === null || immediate) {
      this.showSyntaxError(at);
      return;
    }
    this.settleTimer = setTimeout(() => this.showSyntaxError(at), SYNTAX_SETTLE_MS);
  }
  showSyntaxError(at) {
    const invalid = at !== null;
    if (invalid !== this.syntaxInvalid) {
      this.syntaxInvalid = invalid;
      this.callbacks.onSyntaxInvalid(invalid);
    }
    queueMicrotask(() => {
      if (this.destroyed || this.view.state.field(errorField).pos === at) return;
      this.view.dispatch({ effects: setErrorAt.of(at) });
    });
  }
}
export {
  CodeEditorController
};
