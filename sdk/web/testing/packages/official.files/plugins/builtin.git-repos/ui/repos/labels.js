import { t } from "@vantaloom/plugin-sdk/shared/i18n";
import { NS } from "./i18n";
const GIT_STATUS_LETTER = {
  added: {
    letter: "A",
    get label() {
      return t(NS, "status.added");
    }
  },
  modified: {
    letter: "M",
    get label() {
      return t(NS, "status.modified");
    }
  },
  deleted: {
    letter: "D",
    get label() {
      return t(NS, "status.deleted");
    }
  },
  renamed: {
    letter: "R",
    get label() {
      return t(NS, "status.renamed");
    }
  }
};
const GIT_OPERATION_LABEL = {
  get merge() {
    return t(NS, "op.merge");
  },
  get rebase() {
    return t(NS, "op.rebase");
  },
  get "cherry-pick"() {
    return t(NS, "op.cherryPick");
  },
  get revert() {
    return t(NS, "op.revert");
  }
};
export {
  GIT_OPERATION_LABEL,
  GIT_STATUS_LETTER
};
