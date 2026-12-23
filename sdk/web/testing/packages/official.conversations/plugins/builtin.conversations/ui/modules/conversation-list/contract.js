function conversationNeedsInput(c) {
  return Boolean(c.running && c.pendingApproval);
}
const EMPTY_PROJECTS = Object.freeze([]);
function projectStats(project) {
  const all = [];
  const walk = (list) => {
    for (const c of list) {
      all.push(c);
      if (c.children) walk(c.children);
    }
  };
  walk(project.conversations.filter((c) => !c.archived));
  return {
    minutesAgo: all.length ? Math.min(...all.map((c) => c.minutesAgo)) : Number.POSITIVE_INFINITY,
    running: all.some((c) => c.running),
    unread: all.some((c) => c.unread),
    approvals: project.approvalCount ?? 0
  };
}
export {
  EMPTY_PROJECTS,
  conversationNeedsInput,
  projectStats
};
