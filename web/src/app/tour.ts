import { ref } from "vue";
import type { CoachStep } from "./CoachMarks.vue";

/** The project page's tour, as the daemon knows it. */
export const PROJECT_TOUR_ID = "modes";
/** Where this browser keeps "done", the fast copy of the daemon's list. */
export const tourPref = (id: string) => `orso.tour.${id}`;

/** Goes up each time the tour is asked for again (the command palette's "Show me around"). */
export const tourRequests = ref(0);

/** The project page's tour, in the order you'd do the work. A step whose control isn't on screen is skipped. */
export const PROJECT_TOUR: CoachStep[] = [
  {
    anchors: ['[data-testid="rail-tabs"]'],
    title: "Choose what to work on",
    body: "Preview shows your site running. Open this menu to switch to Content for your posts, or to the other parts of your site.",
  },
  {
    anchors: ['[data-testid="preview-address"]'],
    title: "Go to a page",
    body: "Click around your site as a visitor would, or type a page's address here and press Enter.",
  },
  {
    anchors: ['[data-testid="task-picker-group"]'],
    title: "Your edits go on a draft",
    body: "Your edits are kept on a draft until you publish. Once your site is on GitHub, editing the live site starts one for you. Start another here, or switch between them.",
  },
  {
    anchors: ['[data-testid="chat-composer"]', '[data-testid="chat-toggle"]'],
    title: "Ask for a change",
    body: "Tell your assistant what you want in plain words, like “make the headline shorter”. The preview updates as it works.",
  },
  {
    anchors: ['[data-testid="element-picker"]'],
    title: "Point at what you mean",
    body: "Choose this, then click something on the page. It's added to your message, so your assistant knows exactly what to change.",
  },
  {
    anchors: ['[data-testid="task-status"]', '[data-testid="task-picker-group"]'],
    title: "Send it for review, then publish",
    body: "When the draft looks right, open its menu to send it for review. Once it's greenlit, publish it and it goes live.",
  },
  {
    anchors: ['[data-testid="mode-switch"]'],
    title: "Review other people's drafts",
    body: "Reviews, the clipboard, shows what is waiting for your review. Drafts, the wrench, brings you back to your own work.",
  },
  {
    anchors: ['[data-testid="feedback-button"]'],
    title: "That's the tour",
    body: "Something not working? Tell us here. To see the tour again, open the command palette and choose Show me around.",
  },
];
