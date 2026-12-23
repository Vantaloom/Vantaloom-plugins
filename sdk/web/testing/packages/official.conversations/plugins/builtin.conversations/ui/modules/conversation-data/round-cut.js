function isRoundCutUserEvent(event) {
  return event.kind === "user" && !event.inRound && !(event.askAnswers && event.askAnswers.length > 0);
}
export {
  isRoundCutUserEvent
};
