/** Assistants the floating bar can open, with the query parameter each one reads. */
export const askAiProviders = [
  { id: "chatgpt", name: "ChatGPT", icon: "i-simple-icons-openai", href: (prompt: string) => `https://chatgpt.com/?q=${encodeURIComponent(prompt)}` },
  { id: "claude", name: "Claude", icon: "i-simple-icons-claude", href: (prompt: string) => `https://claude.ai/new?q=${encodeURIComponent(prompt)}` },
  { id: "perplexity", name: "Perplexity", icon: "i-simple-icons-perplexity", href: (prompt: string) => `https://www.perplexity.ai/search?q=${encodeURIComponent(prompt)}` },
  { id: "grok", name: "Grok", icon: "i-hugeicons-grok", href: (prompt: string) => `https://grok.com/?q=${encodeURIComponent(prompt)}` },
  { id: "mistral", name: "Mistral", icon: "i-simple-icons-mistralai", href: (prompt: string) => `https://chat.mistral.ai/chat?q=${encodeURIComponent(prompt)}` },
] as const;

export type AskAiProvider = (typeof askAiProviders)[number];

/** The prompt an assistant receives: the visitor's question, then the live pages to read. */
export function askAiPrompt(question: string, fallback: string, pageUrl: string, sourcesUrl: string) {
  const asked = question.trim() || fallback;
  return `${asked}\n\nRead ${pageUrl} and ${sourcesUrl}, and answer from those pages.`;
}

export function askAiHref(provider: AskAiProvider, question: string, fallback: string, pageUrl: string, sourcesUrl: string) {
  return provider.href(askAiPrompt(question, fallback, pageUrl, sourcesUrl));
}
