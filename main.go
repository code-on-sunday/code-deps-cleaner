package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const maxDepth = 12

var targets = map[string]string{
	// JavaScript / Node
	"node_modules":     "Node.js",
	"bower_components": "Bower",
	".next":            "Next.js",
	".nuxt":            "Nuxt.js",
	".turbo":           "Turbo",
	// Python
	"__pycache__": "Python",
	".venv":       "Python",
	"venv":        "Python",
	// Go / PHP / Ruby
	"vendor":  "Go/PHP/Ruby",
	".bundle": "Ruby",
	// Rust / Java
	"target":  "Rust/Java",
	".gradle": "Gradle",
	".cargo":  "Rust (global cache)",
	// iOS / macOS
	"Pods":     "CocoaPods",
	"Carthage": "Carthage",
	// Dart / Flutter
	".dart_tool": "Dart/Flutter",
	".pub-cache": "Dart/Flutter (global cache)",
	// Misc build output
	".svelte-kit": "SvelteKit",
	".parcel-cache": "Parcel",
}

// macOS dirs that should never be scanned
var skipAlways = map[string]bool{
	"Library": true, "Applications": true, "System": true,
	"Volumes": true, "private": true, "cores": true,
	"dev": true, "etc": true, "tmp": true,
	"usr": true, "var": true, "bin": true, "sbin": true,
}

type Entry struct {
	path   string
	name   string
	lang   string
	parent string
	size   int64
}

func findTargets(root string) []string {
	var found []string

	var walk func(path string, depth int)
	walk = func(path string, depth int) {
		if depth > maxDepth {
			return
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			full := filepath.Join(path, name)

			if _, ok := targets[name]; ok {
				found = append(found, full)
				continue // don't recurse into dep dirs
			}
			if skipAlways[name] || strings.HasPrefix(name, ".") {
				continue
			}
			walk(full, depth+1)
		}
	}

	walk(root, 0)
	return found
}

func calcSize(path string) int64 {
	var size int64
	filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err == nil {
			size += info.Size()
		}
		return nil
	})
	return size
}

func humanSize(b int64) string {
	const u = 1024
	if b < u {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(u), 0
	for n := b / u; n >= u; n /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func printHelp() {
	fmt.Println(`deps-cleaner — find and delete dependency folders

Usage:
  deps-cleaner [path]    scan [path] (default: $HOME)
  deps-cleaner --help    show this help

Scans for: node_modules, .venv, venv, vendor, target, .gradle,
           Pods, Carthage, __pycache__, .next, .nuxt, .bundle,
           .dart_tool, .pub-cache, .cargo, .turbo, and more.

At the prompt:
  1 3 5     delete entries 1, 3, and 5
  a         delete all entries
  e 2 5     delete all EXCEPT entries 2 and 5
  q         quit without deleting`)
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
		printHelp()
		return
	}

	root := os.Getenv("HOME")
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	root, _ = filepath.Abs(root)

	fmt.Printf("Scanning %s ...\n", root)

	paths := findTargets(root)
	if len(paths) == 0 {
		fmt.Println("No dependency directories found.")
		return
	}

	fmt.Printf("Found %d directories. Calculating sizes...\n\n", len(paths))

	entries := make([]Entry, len(paths))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	var done atomic.Int64

	for i, p := range paths {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, path string) {
			defer wg.Done()
			defer func() { <-sem }()
			name := filepath.Base(path)
			sz := calcSize(path)
			entries[idx] = Entry{
				path:   path,
				name:   name,
				lang:   targets[name],
				parent: filepath.Base(filepath.Dir(path)),
				size:   sz,
			}
			n := done.Add(1)
			fmt.Printf("\r  %d / %d calculated...", n, len(paths))
		}(i, p)
	}
	wg.Wait()
	fmt.Print("\r" + strings.Repeat(" ", 40) + "\r")

	// sort by size descending
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].size > entries[j].size
	})

	// ── display table ──────────────────────────────────────────────────────────
	fmt.Printf("%-4s  %-10s  %-20s  %-25s  %s\n",
		"#", "Size", "Type", "Project", "Path")
	fmt.Println(strings.Repeat("─", 100))

	var grandTotal int64
	for i, e := range entries {
		grandTotal += e.size
		fmt.Printf("%-4d  %-10s  %-20s  %-25s  %s\n",
			i+1,
			humanSize(e.size),
			e.lang,
			e.parent,
			e.path,
		)
	}

	fmt.Println(strings.Repeat("─", 100))
	fmt.Printf("Total reclaimable: %s across %d directories\n", humanSize(grandTotal), len(entries))

	// ── selection prompt ───────────────────────────────────────────────────────
	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("\nSelect entries to delete (e.g. '1 3 5', 'a' for all, 'e 2 5' for all except, 'q' to quit): ")
		if !scanner.Scan() {
			return
		}
		input := strings.TrimSpace(scanner.Text())

		if input == "q" || input == "" {
			fmt.Println("Bye!")
			return
		}

		var toDelete []Entry

		if input == "a" {
			toDelete = entries
		} else if strings.HasPrefix(input, "e ") || input == "e" {
			// delete all except the listed numbers
			keepNums := map[int]bool{}
			tokens := strings.Fields(strings.TrimPrefix(input, "e"))
			valid := true
			for _, tok := range tokens {
				n, err := strconv.Atoi(tok)
				if err != nil || n < 1 || n > len(entries) {
					fmt.Printf("  Invalid: %q — enter numbers between 1 and %d\n", tok, len(entries))
					valid = false
					break
				}
				keepNums[n] = true
			}
			if !valid {
				continue
			}
			for i, e := range entries {
				if !keepNums[i+1] {
					toDelete = append(toDelete, e)
				}
			}
		} else {
			valid := true
			for _, tok := range strings.Fields(input) {
				n, err := strconv.Atoi(tok)
				if err != nil || n < 1 || n > len(entries) {
					fmt.Printf("  Invalid: %q — enter numbers between 1 and %d\n", tok, len(entries))
					valid = false
					break
				}
				toDelete = append(toDelete, entries[n-1])
			}
			if !valid {
				toDelete = nil
				continue
			}
		}

		if len(toDelete) == 0 {
			continue
		}

		// deduplicate
		seen := map[string]bool{}
		unique := toDelete[:0]
		for _, e := range toDelete {
			if !seen[e.path] {
				seen[e.path] = true
				unique = append(unique, e)
			}
		}
		toDelete = unique

		var total int64
		fmt.Println("\nWill delete:")
		for _, e := range toDelete {
			fmt.Printf("  [%s]  %s\n", humanSize(e.size), e.path)
			total += e.size
		}
		fmt.Printf("\nThis will free ~%s. Continue? [y/N]: ", humanSize(total))

		if !scanner.Scan() {
			return
		}
		if strings.ToLower(strings.TrimSpace(scanner.Text())) != "y" {
			fmt.Println("Cancelled.")
			continue
		}

		for _, e := range toDelete {
			fmt.Printf("  Deleting %-60s ", e.path+" ...")
			if err := os.RemoveAll(e.path); err != nil {
				fmt.Printf("FAILED: %v\n", err)
			} else {
				fmt.Printf("✓ (%s)\n", humanSize(e.size))
			}
		}

		fmt.Printf("\nDone. Freed ~%s.\n", humanSize(total))
		return
	}
}
