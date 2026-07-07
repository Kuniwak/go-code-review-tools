// Package hint extracts diff-scoped "meaning units" from Go source: small,
// structured facts about a change that a reviewer following Kuniwak's design
// principles is likely to comment on. It performs no review itself; it emits
// rows (as TSV) or review prompts (as Markdown) that an LLM turns into review
// comments.
//
// Extraction is scoped by the set of symbols a change actually altered (see
// ChangedSymbols), computed from a file's before/after content, so a hint stays
// tied to what changed rather than to the whole repository.
package hint
