# ocd Technical Names: Obsidian and release terms

The **Obsidian and release** terms of the [ocd Technical Names](index.md)
glossary. These terms name the Obsidian artefacts and release channels that
the ocd commands observe.

## Technical Name: app.css
- **Part of Speech:** Noun
- **Definition:** The stylesheet inside an Obsidian release. Every ocd
  command reads it from the cache after ocd extracts it from the ASAR
  bundle.
- **Approved Form:** app.css (exact lower case, singular)
- **Do Not Use:** Obsidian stylesheet, main.css, application CSS
- **Correct Example:** *The check command compares the theme with the
  **app.css** of the target version.*
- **Incorrect Example:** *The check command compares the theme with the
  Obsidian stylesheet of the target version.*

## Technical Name: ASAR Bundle
- **Part of Speech:** Noun
- **Definition:** The release archive that an Obsidian GitHub release
  attaches. It holds app.css, and ocd downloads the bundle and extracts the
  stylesheet from it.
- **Approved Form:** ASAR bundle (singular), ASAR bundles (plural)
- **Do Not Use:** Archive (when the ASAR file is meant), tarball, package
- **Correct Example:** *A sweep downloads one **ASAR bundle** per version.*
- **Incorrect Example:** *A sweep downloads one tarball per version.*

## Technical Name: Desktop Version
- **Part of Speech:** Noun
- **Definition:** A release of the Obsidian desktop app. The version feed
  lists these entries with the Desktop type, and only a desktop version
  carries an app.css that ocd can extract.
- **Approved Form:** desktop version (singular), desktop versions (plural)
- **Do Not Use:** Desktop build, desktop release (when the feed entry is
  meant)
- **Correct Example:** *The sweep covers every public **desktop version**.*
- **Incorrect Example:** *The sweep covers every public desktop build.*

## Technical Name: Mobile Version
- **Part of Speech:** Noun
- **Definition:** A release of the Obsidian mobile app. The version feed
  lists these entries with the Mobile type, and the ocd commands never
  extract a stylesheet for them.
- **Approved Form:** mobile version (singular), mobile versions (plural)
- **Do Not Use:** Mobile build, phone release
- **Correct Example:** *The version picker shows **mobile versions** with
  the Mobile type.*
- **Incorrect Example:** *The version picker shows mobile builds with the
  Mobile type.*

## Technical Name: Early access
- **Part of Speech:** Noun
- **Definition:** An Obsidian release that the maker publishes before the
  public release. The version feed flags these entries, and the version
  picker shows or hides them with the `e` key.
- **Approved Form:** Early access (exact casing, singular)
- **Do Not Use:** Beta, preview build, insider release
- **Correct Example:** *An **Early access** entry can share a version
  number with a public one.*
- **Incorrect Example:** *A beta entry can share a version number with a
  public one.*

## Technical Name: Theme
- **Part of Speech:** Noun
- **Definition:** A stylesheet, or a folder of stylesheets, that restyles
  Obsidian. ocd reads the CSS custom properties that the theme declares and
  compares them with a target version.
- **Approved Form:** theme (singular), themes (plural)
- **Do Not Use:** Skin, style (when the file set is meant)
- **Correct Example:** *The **theme** declares an accent colour that the
  target lacks.*
- **Incorrect Example:** *The skin declares an accent colour that the
  target lacks.*

## Technical Name: Version Feed
- **Part of Speech:** Noun
- **Definition:** The Obsidian RSS changelog that lists the released
  versions. ocd downloads it and reads the version list, the Early access
  flag, and the Desktop or Mobile type from it.
- **Approved Form:** version feed (singular), version feeds (plural)
- **Do Not Use:** RSS changelog (when the feed is meant), release list,
  version list (when the feed itself is meant)
- **Correct Example:** *The **version feed** flags an Early access entry
  with its type.*
- **Incorrect Example:** *The RSS changelog flags an Early access entry
  with its type.*

## Technical Name: theme.css
- **Part of Speech:** Noun
- **Definition:** The entry stylesheet of a theme folder. ocd reads it
  before the other CSS files in that folder.
- **Approved Form:** theme.css (exact lower case, singular)
- **Do Not Use:** Main file, entry point (when the stylesheet is meant)
- **Correct Example:** *A theme folder holds **theme.css** beside the
  partial stylesheets.*
- **Incorrect Example:** *A theme folder holds the main file beside the
  partial stylesheets.*
