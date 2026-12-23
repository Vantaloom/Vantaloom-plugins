function activateOnKey(event) {
  if (event.target !== event.currentTarget) return;
  if (event.key !== "Enter" && event.key !== " ") return;
  event.preventDefault();
  event.currentTarget.click();
}
const activatableRowProps = {
  tabIndex: 0,
  onKeyDown: activateOnKey,
  "data-activatable": ""
};
const activatableProps = {
  role: "button",
  ...activatableRowProps
};
export {
  activatableProps,
  activatableRowProps
};
