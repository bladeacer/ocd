# ocd Technical Names glossary

ocd documentation follows Simplified Technical English (STE). Most concepts
use standard STE words. Some concepts have no accurate standard STE word,
so the project approves a **Technical Name (TN)** for them.

A Technical Name is a non-STE word that the project explicitly approves,
because no standard STE word describes the concept with the same precision.
A TN has one part of speech and a defined scope. The scope is the ocd
domain: Obsidian releases, CSS comparison, and the tool itself.

This glossary is the reader-facing home of the controlled list of Technical
Names for ocd. Writers of documentation, changelogs, and plan notes must
use these terms as defined here. If you need a term that is not in this
list, add it to the list first, then use it.

## How to link a term

Link the first mention of a distinctive Technical Name on a page to its
entry heading, for example [sweep](tooling-terms.md#technical-name-sweep).
A distinctive term is a proper name, an acronym, or a defined multi-word
concept. Use a plain Markdown link with the heading anchor. Link the first
mention only, and leave a term that is ordinary English as plain text.

## Categories

Group the Technical Names by their role in the domain. Each category has
its own lexicon page:

- **Obsidian and release terms**: the Obsidian artefacts and release
  channels that the ocd commands observe. For example, app.css, ASAR
  bundle, version feed, Early access. Lexicon: [Obsidian and release
  terms](obsidian-terms.md).
- **CSS parsing terms**: the parts of a stylesheet that the scanner reads
  and that the comparison reports describe. For example, CSS custom
  property, compound selector, specificity. Lexicon: [CSS parsing
  terms](css-terms.md).
- **Tooling and workflow terms**: the commands, artefacts, and quality
  gates of the tool. For example, sweep, cold run, cache, label, strict
  mode, seam. Lexicon: [tooling and workflow terms](tooling-terms.md).
- **Terminal UI terms**: the screens of the tool, their parts, and the
  keys that drive them. For example, TUI, version browser, diff viewer,
  version picker, keybind, hunk. Lexicon: [terminal UI
  terms](tui-terms.md).

## Required data fields for each entry

Every Technical Name in this dictionary has all five fields:

| Field | Description | Example |
| --- | --- | --- |
| **Approved Word (TN)** | The exact word or identifier. | **sweep** |
| **Part of Speech** | STE permits a word as only one part of speech (Noun, Verb, Modifier). | Noun |
| **Approved Meaning / Definition** | A clear definition, restricted to the ocd domain. | A download of app.css for every public desktop version. |
| **Non-Approved Alternatives** | Terms that writers must not use instead of this TN. | *Bulk download*, *prefetch* |
| **Example Sentence** | A compliant STE sentence that shows the usage. | *A **sweep** probes the pending versions before it downloads them.* |

## Key rules for ocd Technical Names

- **Nouns stay nouns.** Technical Names are almost always approved as Nouns
  or Modifiers. Never approve a code action as a verb when a standard STE
  verb exists. Use the verb download, not a TN verb.
- **Exact case matching.** Treat identifiers such as `app.css`, `theme.css`,
  and `TLDR` as literal Technical Names. Use the exact casing, because the
  casing distinguishes a concept from an ordinary word.
- **No synonyms.** If the project approves *sweep* for the full history
  download, do not use words such as *prefetch* or *cache warm-up* for that
  concept.
- **One part of speech per word.** A TN is a Noun or a Modifier, never
  both. When you need the action, use the standard STE verb that matches
  the noun form.

## Standard entry template

```markdown
## Technical Name: Sweep
- **Part of Speech:** Noun
- **Definition:** A download of app.css for every public desktop version.
- **Approved Form:** sweep (singular), sweeps (plural)
- **Do Not Use:** Bulk download, prefetch, cache warm-up
- **Correct Example:** *A **sweep** probes the pending versions before it
  downloads them.*
- **Incorrect Example:** *A prefetch probes the pending versions before it
  downloads them.*
```
