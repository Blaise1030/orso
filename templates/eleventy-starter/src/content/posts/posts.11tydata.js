// Every post uses the one layout and is shown at /posts/<file name>/.
export default {
  layout: "layout.njk",
  permalink: (data) => `/posts/${data.page.fileSlug}/`,
};
