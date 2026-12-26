/** The Reviews side: the inbox and a teammate's draft. */
import { pushPullHead } from "../fixtures/daemon";
import { clear, parts, shot, test } from "./stage";

test("reviewing a draft", async ({ stage: { page, env, open } }) => {
  const { part, done } = parts(page);
  const site = (headline: string) => `<!doctype html><meta charset="utf-8"><style>body{font:17px/1.6 "Avenir Next",system-ui;background:#f7f5ef;color:#24312b;margin:0;padding:48px}h1{font:500 40px/1.1 Georgia,serif}</style><b>Northway Walks</b><h1>${headline}</h1><p>Small groups, patient guides and a hot lunch halfway.</p>`;
  env.github.addSitePage("/", site("Winter walks start this week"));
  env.github.setPrStatus({ draft: false, deployment: { environment_url: `${env.github.baseUrl}/sites/` }, checkRuns: [{ status: "completed", conclusion: "success" }] });
  const add = (number: number, title: string, author: string, file: string, text: string, comments: { author: string; body: string }[] = []) =>
    env.github.addReviewPr({ number, title, author, labels: ["orso"], headSha: pushPullHead(env, number, file, text), body: "New headline and a note about winter boots.", comments });
  add(31, "Winter walks on the home page", "maya", "content/walks/cedar-pass.md", "\nIn winter we start an hour later, so the path has time to thaw.\n\nBoots with a good grip are a must.\n", [
    { author: "maya", body: "Ready for a look. The winter note is at the end of the Cedar Pass walk." },
  ]);
  add(32, "Add the spring timetable", "sam", "content/journal/spring-timetable.md", "\nMore dates soon.\n");
  add(33, "New photo for North Ridge", "ana", "content/walks/north-ridge.md", "\nPhoto by Ana.\n");
  await open("review");
  const item = page.getByTestId("review-item").filter({ hasText: "Winter walks" });
  await item.waitFor({ timeout: 90_000 });
  await clear(page);
  await part("inbox", () => shot(page, "review-a-change/reviews-inbox", { height: 340 }));
  await part("switch", () => shot(page, "tour-of-the-workspace/reviews-and-drafts", { of: page.getByTestId("place-review"), pad: 90, mark: page.getByTestId("place-review") }));
  await part("conversation", async () => {
    await item.click();
    await page.getByTestId("review-timeline-comment").first().waitFor();
    await shot(page, "review-a-change/conversation");
  });
  await part("comment", async () => {
    await page.getByTestId("review-comment-input").click();
    await page.keyboard.type("The new note is hard to spot on a phone. Could it go at the top?");
    await shot(page, "review-a-change/comment-with-screenshot", { of: page.getByTestId("review-comment-form"), mark: page.getByTestId("review-attach") });
  });
  await part("changed", async () => {
    await open("review/31/files");
    await page.getByText("What changed", { exact: true }).click();
    await page.getByText("cedar-pass.md").first().waitFor();
    await page.waitForTimeout(1000);
    await shot(page, "review-a-change/what-changed");
  });
  await part("decide", () => shot(page, "review-a-change/approve-or-send-back", { of: [page.getByTestId("review-greenlight"), page.getByTestId("review-send-back")], pad: 60 }));
  await part("send back", async () => {
    await page.getByTestId("review-send-back").click();
    await page.getByTestId("send-back-comment").fill("The winter note is hard to spot on a phone. Please move it to the top of the page.");
    await shot(page, "review-a-change/send-back", { of: page.getByRole("dialog") });
  });
  done();
});
