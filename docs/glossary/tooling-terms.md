# ocd Technical Names: tooling and workflow terms

The **tooling and workflow** terms of the [ocd Technical Names](index.md)
glossary. These terms name the commands, artefacts, and quality gates of
the ocd tool.

## Technical Name: Sweep
- **Part of Speech:** Noun
- **Definition:** A download of app.css for every public desktop version.
  `ocd origin` and `ocd check --compat-sweep` start one, because their
  answers need the whole public history.
- **Approved Form:** sweep (singular), sweeps (plural)
- **Do Not Use:** Bulk download, prefetch, cache warm-up
- **Correct Example:** *A **sweep** probes the pending versions before it
  downloads them.*
- **Incorrect Example:** *A prefetch probes the pending versions before it
  downloads them.*

## Technical Name: Cold Run
- **Part of Speech:** Noun
- **Definition:** The first invocation of a command with an empty
  `.obsidian_cache`. A cold run pays the download cost that a later
  invocation skips.
- **Approved Form:** cold run (singular), cold runs (plural)
- **Do Not Use:** Cold search, first run (when the empty cache is meant)
- **Correct Example:** *A **cold run** of `ocd origin` once downloaded the
  whole public history.*
- **Incorrect Example:** *A cold search of `ocd origin` once downloaded the
  whole public history.*

## Technical Name: HEAD Probe
- **Part of Speech:** Noun
- **Definition:** A HEAD request that asks for file metadata only. ocd
  probes a version before a download, so a version with no release costs
  one small request and not a failed transfer.
- **Approved Form:** HEAD probe (singular), HEAD probes (plural)
- **Do Not Use:** Ping, preflight request, availability test
- **Correct Example:** *The sweep sends one **HEAD probe** per pending
  version.*
- **Incorrect Example:** *The sweep sends one ping per pending version.*

## Technical Name: Marker File
- **Part of Speech:** Noun
- **Definition:** The `unavailable.txt` file under the cache directory. It
  records the versions with no GitHub release, one version and timestamp
  pair per line, and an entry older than the cache age gets a probe again.
- **Approved Form:** marker file (singular), marker files (plural)
- **Do Not Use:** Blocklist, cache file (when the probe record is meant)
- **Correct Example:** *The **marker file** keeps a missing release from
  costing a download.*
- **Incorrect Example:** *The blocklist keeps a missing release from
  costing a download.*

## Technical Name: Origin
- **Part of Speech:** Noun
- **Definition:** The earliest public desktop version that contains a
  target selector or CSS custom property. `ocd origin` stops the search at
  the origin, so the remaining newer versions are never downloaded.
- **Approved Form:** origin (singular), origins (plural)
- **Do Not Use:** Introduction version, first appearance, birth version
- **Correct Example:** *The **origin** of the variable is v1.0.0.*
- **Incorrect Example:** *The introduction version of the variable is
  v1.0.0.*

## Technical Name: TLDR
- **Part of Speech:** Noun
- **Definition:** The short report that `ocd diff --tldr` prints and that
  `ocd stat` reuses for a single version. It counts variables, colours, and
  other composition facts.
- **Approved Form:** TLDR (exact capitals, singular)
- **Do Not Use:** Tldr, summary (when the report is meant)
- **Correct Example:** *The **TLDR** names the variables that the update
  changed.*
- **Incorrect Example:** *The summary names the variables that the update
  changed.*

## Technical Name: Cache Age
- **Part of Speech:** Noun
- **Definition:** The number of days a cached app.css stays fresh before
  ocd downloads it again. The `cache_days` configuration sets it, and the
  default is 14.
- **Approved Form:** cache age (singular), cache ages (plural)
- **Do Not Use:** TTL (in reader-facing text), expiry
- **Correct Example:** *A marker entry older than the **cache age** gets a
  probe again.*
- **Incorrect Example:** *A marker entry older than the TTL gets a probe
  again.*

## Technical Name: Compatibility Check
- **Part of Speech:** Noun
- **Definition:** The report that `ocd check --compat-mode` prints. It
  scores the theme CSS custom properties against the cached versions, in
  strict or relaxed mode, and strict mode turns an incompatible result into
  a non-zero exit code.
- **Approved Form:** compatibility check (singular), compatibility checks
  (plural)
- **Do Not Use:** Compat report, compatibility test
- **Correct Example:** *The **compatibility check** in strict mode fails
  the command on a gap.*
- **Incorrect Example:** *The compatibility test in strict mode fails the
  command on a gap.*

## Technical Name: Seam
- **Part of Speech:** Noun
- **Definition:** A package-level variable that a test replaces to stage a
  fault or a fake. ocd routes hard boundaries through seams such as
  `getwdFn`, `AsarReleaseURL`, and `osExit`.
- **Approved Form:** seam (singular), seams (plural)
- **Do Not Use:** Hook, mock (when the variable is meant), stub
- **Correct Example:** *The test stages the fault through the **seam**.*
- **Incorrect Example:** *The test stages the fault through the mock.*

## Technical Name: Cache
- **Part of Speech:** Noun
- **Definition:** The `.obsidian_cache` directory where ocd keeps the
  extracted app.css, one file per version. A cached file is fresh while its
  age is below the cache age.
- **Approved Form:** cache (singular), caches (plural)
- **Do Not Use:** store, storage, cache directory (when the concept is
  meant)
- **Correct Example:** *A **cache** that holds few versions gives a wrong
  origin.*
- **Incorrect Example:** *A store that holds few versions gives a wrong
  origin.*

## Technical Name: Label
- **Part of Speech:** Noun
- **Definition:** A name that identifies a cached stylesheet that came from
  a local file. `ocd extract --from-file` takes a label, and it derives the
  label from the file name when the command line gives none.
- **Approved Form:** label (singular), labels (plural)
- **Do Not Use:** alias, tag (when the name is meant), nickname
- **Correct Example:** *The command stores the file in the cache under the
  **label**.*
- **Incorrect Example:** *The command stores the file in the cache under
  the alias.*

## Technical Name: Strict Mode
- **Part of Speech:** Noun
- **Definition:** The compatibility check mode that gives a non-zero exit
  code for an incompatible result. An unknown target counts as incompatible
  in strict mode.
- **Approved Form:** strict mode (singular)
- **Do Not Use:** hard fail, gate, enforce mode
- **Correct Example:** *In **strict mode**, an incompatible theme fails the
  command.*
- **Incorrect Example:** *In gate mode, an incompatible theme fails the
  command.*

## Technical Name: Relaxed Mode
- **Part of Speech:** Noun
- **Definition:** The compatibility check mode that reports an incompatible
  result and exits with zero.
- **Approved Form:** relaxed mode (singular)
- **Do Not Use:** soft fail, warn-only mode
- **Correct Example:** *Use **relaxed mode** to see the gaps without a
  failed command.*
- **Incorrect Example:** *Use warn-only mode to see the gaps without a
  failed command.*
