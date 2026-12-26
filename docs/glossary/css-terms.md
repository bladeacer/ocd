# ocd Technical Names: CSS parsing terms

The **CSS parsing** terms of the [ocd Technical Names](index.md) glossary.
These terms name the parts of a stylesheet that the scanner reads and that
the comparison reports describe.

## Technical Name: CSS Custom Property
- **Part of Speech:** Noun
- **Definition:** A CSS value whose name starts with two hyphens. A rule
  declares it, and `var()` reads it. ocd compares the CSS custom properties
  of the target version and the theme.
- **Approved Form:** CSS custom property (singular), CSS custom properties
  (plural)
- **Do Not Use:** Sass variable (a `$name` that the build injects and
  Obsidian never sees), setting
- **Correct Example:** *The report lists every **CSS custom property** that
  the theme lacks.*
- **Incorrect Example:** *The report lists every Sass variable that the
  theme lacks.*

## Technical Name: Selector
- **Part of Speech:** Noun
- **Definition:** The part of a rule that names the elements the rule
  styles. Obsidian's app.css uses long chains of them.
- **Approved Form:** selector (singular), selectors (plural)
- **Do Not Use:** Pattern, query, matcher
- **Correct Example:** *The theme reaches a target **selector** through a
  base class.*
- **Incorrect Example:** *The theme reaches a target query through a base
  class.*

## Technical Name: Compound Selector
- **Part of Speech:** Noun
- **Definition:** The part of a selector between two combinators, for
  example `.workspace-leaf.mod-active`. ocd precomputes one class and id
  signature per compound selector.
- **Approved Form:** compound selector (singular), compound selectors
  (plural)
- **Do Not Use:** Simple selector, selector chunk
- **Correct Example:** *The index stores one signature per **compound
  selector**.*
- **Incorrect Example:** *The index stores one signature per selector
  chunk.*

## Technical Name: Selector List
- **Part of Speech:** Noun
- **Definition:** A comma-separated group of selectors that one rule
  styles. Obsidian's app.css uses long lists, and ocd splits a list into
  its parts at parse time.
- **Approved Form:** selector list (singular), selector lists (plural)
- **Do Not Use:** Selector group, multi-selector
- **Correct Example:** *One **selector list** can name three unrelated
  elements.*
- **Incorrect Example:** *One selector group can name three unrelated
  elements.*

## Technical Name: Combinator
- **Part of Speech:** Noun
- **Definition:** The connector between two compound selectors. CSS has the
  descendant space, the child `>`, and the sibling `+` and `~`. A
  descendant combinator in a theme rule reaches a child or sibling
  combinator in the target. A child combinator does not.
- **Approved Form:** combinator (singular), combinators (plural)
- **Do Not Use:** Separator, operator, connector token
- **Correct Example:** *A descendant **combinator** reaches deeper into the
  chain than a child one.*
- **Incorrect Example:** *A descendant separator reaches deeper into the
  chain than a child one.*

## Technical Name: Declaration
- **Part of Speech:** Noun
- **Definition:** A property and value pair inside a rule, ended by a
  semicolon. The scanner records a CSS custom property only where a
  declaration can start.
- **Approved Form:** declaration (singular), declarations (plural)
- **Do Not Use:** Statement, property (when the pair is meant)
- **Correct Example:** *A quoted string can hide the **declarations** after
  it.*
- **Incorrect Example:** *A quoted string can hide the statements after it.*

## Technical Name: Rule
- **Part of Speech:** Noun
- **Definition:** A selector list plus the block of declarations that the
  braces hold. The scanner walks the bytes of app.css rule by rule.
- **Approved Form:** rule (singular), rules (plural)
- **Do Not Use:** Block (when the whole rule is meant), statement
- **Correct Example:** *Each **rule** styles the elements that its selectors
  name.*
- **Incorrect Example:** *Each block styles the elements that its selectors
  name.*

## Technical Name: Specificity
- **Part of Speech:** Noun
- **Definition:** A score for how specific a selector is. `ocd stat` and the
  TLDR report the mean, median, and mode of the specificity of the selectors
  in a version or a diff.
- **Approved Form:** specificity (singular, no plural)
- **Do Not Use:** strength, weight, selector complexity
- **Correct Example:** *The stat output reports a **specificity** mean of
  16.4.*
- **Incorrect Example:** *The stat output reports a selector strength of
  16.4.*

## Technical Name: Media Query
- **Part of Speech:** Noun
- **Definition:** A conditional block whose rules apply only when a device
  condition holds, for example a narrow window. Obsidian's app.css uses
  media queries for small screens.
- **Approved Form:** media query (singular), media queries (plural)
- **Do Not Use:** Responsive block, breakpoint (when the block is meant)
- **Correct Example:** *A **media query** groups the rules that apply on a
  narrow window.*
- **Incorrect Example:** *A breakpoint groups the rules that apply on a
  narrow window.*
