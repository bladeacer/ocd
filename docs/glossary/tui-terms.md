# ocd Technical Names: terminal UI terms

The **terminal UI** terms of the [ocd Technical Names](index.md) glossary.
These terms name the screens of the tool, the parts of a screen, and the
keys that drive them.

## Technical Name: TUI
- **Part of Speech:** Noun
- **Definition:** The terminal user interface that `ocd interact` and the
  diff viewer show. The TUI renders the screens, the overlays, and the key
  handling of the tool.
- **Approved Form:** TUI (exact capitals, singular)
- **Do Not Use:** terminal app, UI, console interface
- **Correct Example:** *The **TUI** shows a row per version.*
- **Incorrect Example:** *The console interface shows a row per version.*

## Technical Name: Version Browser
- **Part of Speech:** Noun
- **Definition:** The screen that `ocd interact` opens. It lists the
  versions in a table, with search, filters, and a CSS status column.
- **Approved Form:** version browser (singular), version browsers (plural)
- **Do Not Use:** version table, main screen, interactive table
- **Correct Example:** *The **version browser** shows the Docker column for
  every row.*
- **Incorrect Example:** *The version table shows the Docker column for
  every row.*

## Technical Name: Diff Viewer
- **Part of Speech:** Noun
- **Definition:** The screen that `ocd diff` opens. It shows the hunks
  between two versions, with search, a split or unified view, and a TLDR
  export.
- **Approved Form:** diff viewer (singular), diff viewers (plural)
- **Do Not Use:** pager, diff window
- **Correct Example:** *The **diff viewer** highlights the active hunk.*
- **Incorrect Example:** *The pager highlights the active hunk.*

## Technical Name: Version Picker
- **Part of Speech:** Noun
- **Definition:** The screen that selects a version or a pair of versions.
  `ocd diff --pick` opens the version picker before the diff.
- **Approved Form:** version picker (singular), version pickers (plural)
- **Do Not Use:** interactive picker, chooser
- **Correct Example:** *The **version picker** builds one row per entry in
  the version feed.*
- **Incorrect Example:** *The interactive picker builds one row per entry
  in the version feed.*

## Technical Name: Help Overlay
- **Part of Speech:** Noun
- **Definition:** The layer that the `?` key toggles over the version
  browser or the diff viewer. It lists the keybinds of the screen.
- **Approved Form:** help overlay (singular), help overlays (plural)
- **Do Not Use:** help page, help modal, help menu
- **Correct Example:** *The **help overlay** lists every keybind of the
  diff viewer.*
- **Incorrect Example:** *The help modal lists every keybind of the diff
  viewer.*

## Technical Name: Keybind
- **Part of Speech:** Noun
- **Definition:** A key or key pair that an ocd screen maps to one action.
  The `diff_keys` config section changes the keybinds of the diff viewer.
- **Approved Form:** keybind (singular), keybinds (plural)
- **Do Not Use:** hotkey, shortcut, key binding
- **Correct Example:** *The `y` **keybind** copies the hunk to the
  clipboard.*
- **Incorrect Example:** *The `y` hotkey copies the hunk to the clipboard.*

## Technical Name: Hunk
- **Part of Speech:** Noun
- **Definition:** One contiguous block of changed lines in the diff view.
  The `{` and `}` keys, or `h` and `l`, jump from hunk to hunk.
- **Approved Form:** hunk (singular), hunks (plural)
- **Do Not Use:** chunk, change block, delta (when the block is meant)
- **Correct Example:** *The **hunk** shows the lines that the update
  changed.*
- **Incorrect Example:** *The chunk shows the lines that the update
  changed.*
