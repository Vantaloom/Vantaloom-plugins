import { clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ["micro", "caption", "label", "body", "reading", "lead", "headline"],
      shadow: ["raised", "float", "overlay"],
      ease: ["standard", "emphasized", "smooth-out", "spring"]
    }
  }
});
function cn(...inputs) {
  return twMerge(clsx(inputs));
}
export {
  cn
};
