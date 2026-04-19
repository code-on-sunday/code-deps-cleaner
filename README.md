# deps-cleaner

A fast CLI tool that scans your filesystem for dependency and build artifact directories, shows their sizes, and lets you selectively delete them to reclaim disk space.

## Install

```sh
go install deps-cleaner@latest
```

Or build from source:

```sh
git clone <repo>
cd deps-cleaner
go build -o deps-cleaner .
```

## Usage

```
deps-cleaner [path]    scan [path] (default: $HOME)
deps-cleaner --help    show help
```

## What it scans for

| Directory | Ecosystem |
|-----------|-----------|
| `node_modules` | Node.js |
| `bower_components` | Bower |
| `.next` / `.nuxt` | Next.js / Nuxt.js |
| `.turbo` | Turbo |
| `__pycache__` / `.venv` / `venv` | Python |
| `vendor` | Go / PHP / Ruby |
| `.bundle` | Ruby |
| `target` | Rust / Java |
| `.gradle` | Gradle |
| `.cargo` | Rust (global cache) |
| `Pods` / `Carthage` | CocoaPods / Carthage |
| `.dart_tool` / `.pub-cache` | Dart / Flutter |
| `.svelte-kit` | SvelteKit |
| `.parcel-cache` | Parcel |

## Interactive prompt

After scanning, a table is displayed sorted by size. Enter a selection:

| Input | Action |
|-------|--------|
| `1 3 5` | Delete entries 1, 3, and 5 |
| `a` | Delete all entries |
| `e 2 5` | Delete all **except** entries 2 and 5 |
| `q` | Quit without deleting |

You'll be asked to confirm before anything is deleted.

## Example

```
Scanning /Users/alice ...
Found 12 directories. Calculating sizes...

#     Size        Type                  Project                    Path
────────────────────────────────────────────────────────────────────────────────────────────────────
1     1.2 GB      Node.js               my-app                     /Users/alice/projects/my-app/node_modules
2     340.5 MB    Rust/Java             api-server                 /Users/alice/projects/api-server/target
3     89.2 MB     Python                ml-scripts                 /Users/alice/projects/ml-scripts/.venv
...
────────────────────────────────────────────────────────────────────────────────────────────────────
Total reclaimable: 1.7 GB across 12 directories

Select entries to delete (e.g. '1 3 5', 'a' for all, 'e 2 5' for all except, 'q' to quit):
```
