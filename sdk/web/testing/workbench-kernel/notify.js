function report(what, error) {
  console.error(`[workbench] ${what} failed`, error);
}
function tell(listener, what, ...args) {
  try {
    listener(...args);
  } catch (error) {
    report(`a subscriber of ${what}`, error);
  }
}
function tellAll(listeners, what, ...args) {
  for (const listener of [...listeners]) {
    if (listeners.has(listener)) tell(listener, what, ...args);
  }
}
function announce(ctx, event, ...args) {
  void ctx.parallel(event, ...args).catch((error) => report(`a listener of "${String(event)}"`, error));
}
function ask(question, what, otherwise) {
  try {
    return question();
  } catch (error) {
    report(what, error);
    return otherwise;
  }
}
export {
  announce,
  ask,
  tell,
  tellAll
};
