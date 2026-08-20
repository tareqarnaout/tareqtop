# Graph Report - task-manager-terminal  (2026-08-20)

## Corpus Check
- 17 files · ~22,625 words
- Verdict: corpus is large enough that graph structure adds value.

## Summary
- 180 nodes · 321 edges · 16 communities (11 shown, 5 thin omitted)
- Extraction: 91% EXTRACTED · 9% INFERRED · 0% AMBIGUOUS · INFERRED: 30 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `ded7aa4b`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- monitorApp
- testing.T
- ui.go
- system.go
- What You Must Do When Invoked
- TareqTop
- graphify reference: extra exports and benchmark
- graphify reference: query, path, explain
- graphify reference: add a URL and watch a folder
- graphify reference: commit hook and native CLAUDE.md integration
- tareqtop
- graphify reference: incremental update and cluster-only
- graphify
- graphify reference: GitHub clone and cross-repo merge
- graphify reference: transcribe video and audio
- extraction-spec.md

## God Nodes (most connected - your core abstractions)
1. `monitorApp` - 30 edges
2. `What You Must Do When Invoked` - 12 edges
3. `Process` - 10 edges
4. `/graphify` - 10 edges
5. `Sampler` - 9 edges
6. `writeFixture()` - 9 edges
7. `TareqTop` - 9 edges
8. `newMonitorApp()` - 8 edges
9. `graphify reference: extra exports and benchmark` - 8 edges
10. `Snapshot` - 7 edges

## Surprising Connections (you probably didn't know these)
- `main()` --calls--> `newMonitorApp()`  [INFERRED]
  main.go → ui.go
- `newMonitorApp()` --calls--> `NewSampler()`  [INFERRED]
  ui.go → system.go
- `TestReadDiskCounters()` --calls--> `readDiskCounters()`  [INFERRED]
  system_test.go → system.go
- `TestReadNetworkCounters()` --calls--> `readNetworkCounters()`  [INFERRED]
  system_test.go → system.go
- `TestReadCPU()` --calls--> `readCPU()`  [INFERRED]
  system_test.go → system.go

## Import Cycles
- None detected.

## Communities (16 total, 5 thin omitted)

### Community 0 - "monitorApp"
Cohesion: 0.17
Nodes (6): github.com/metaspartan/gotui/v5.Event, github.com/metaspartan/gotui/v5/widgets.Input, displayEntry, monitorApp, sortMode, entryIdentity()

### Community 1 - "testing.T"
Cohesion: 0.19
Nodes (21): testing.T, main(), TestApplicationName(), TestFormatting(), TestFreezeKeepsProcessOrderWhileMetricsChange(), TestGroupedEntries(), TestParseAppUnit(), TestReadCPU() (+13 more)

### Community 2 - "ui.go"
Cohesion: 0.14
Nodes (22): github.com/metaspartan/gotui/v5.Block, github.com/metaspartan/gotui/v5.Color, github.com/metaspartan/gotui/v5.Drawable, github.com/metaspartan/gotui/v5/widgets.SparklineGroup, github.com/metaspartan/gotui/v5/widgets.Table, formatBytes(), formatCPUTime(), TestRateFormattingAndHistory() (+14 more)

### Community 3 - "system.go"
Cohesion: 0.13
Nodes (25): time.Duration, time.Time, applicationIDName(), applicationName(), NewSampler(), parseAppUnit(), readCgroupAppID(), readCPU() (+17 more)

### Community 4 - "What You Must Do When Invoked"
Cohesion: 0.08
Nodes (24): For /graphify add and --watch, For /graphify query, For the commit hook and native CLAUDE.md integration, For --update and --cluster-only, /graphify, Honesty Rules, Interpreter guard for subcommands, Part A - Structural extraction for code files (+16 more)

### Community 5 - "TareqTop"
Cohesion: 0.20
Nodes (9): Controls, COPR, Demo, Install on Fedora, Install on Ubuntu or Debian, Production safety, Publishing the APT repository, Run (+1 more)

### Community 6 - "graphify reference: extra exports and benchmark"
Cohesion: 0.22
Nodes (8): graphify reference: extra exports and benchmark, Step 6b - Wiki (only if --wiki flag), Step 7 - Neo4j export (only if --neo4j or --neo4j-push flag), Step 7a - FalkorDB export (only if --falkordb or --falkordb-push flag), Step 7b - SVG export (only if --svg flag), Step 7c - GraphML export (only if --graphml flag), Step 7d - MCP server (only if --mcp flag), Step 8 - Token reduction benchmark (only if total_words > 5000)

### Community 7 - "graphify reference: query, path, explain"
Cohesion: 0.33
Nodes (5): For /graphify explain, For /graphify path, graphify reference: query, path, explain, Step 0 — Constrained query expansion (REQUIRED before traversal), Step 1 — Traversal

### Community 8 - "graphify reference: add a URL and watch a folder"
Cohesion: 0.50
Nodes (3): For /graphify add, For --watch, graphify reference: add a URL and watch a folder

### Community 9 - "graphify reference: commit hook and native CLAUDE.md integration"
Cohesion: 0.50
Nodes (3): For git commit hook, For native CLAUDE.md integration, graphify reference: commit hook and native CLAUDE.md integration

### Community 11 - "graphify reference: incremental update and cluster-only"
Cohesion: 0.50
Nodes (3): For --cluster-only, For --update (incremental re-extraction), graphify reference: incremental update and cluster-only

## Knowledge Gaps
- **51 isolated node(s):** `tareqtop`, `Usage`, `What graphify is for`, `Step 0 - GitHub repos and multi-path merge (only if a URL or several paths)`, `Step 1 - Ensure graphify is installed` (+46 more)
  These have ≤1 connection - possible missing edges or undocumented components.
- **5 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `monitorApp` connect `monitorApp` to `testing.T`, `ui.go`, `system.go`?**
  _High betweenness centrality (0.119) - this node is a cross-community bridge._
- **Why does `newMonitorApp()` connect `testing.T` to `monitorApp`, `ui.go`, `system.go`?**
  _High betweenness centrality (0.043) - this node is a cross-community bridge._
- **Why does `Sampler` connect `system.go` to `monitorApp`?**
  _High betweenness centrality (0.027) - this node is a cross-community bridge._
- **What connects `tareqtop`, `Usage`, `What graphify is for` to the rest of the system?**
  _51 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ui.go` be split into smaller, more focused modules?**
  _Cohesion score 0.1354679802955665 - nodes in this community are weakly interconnected._
- **Should `system.go` be split into smaller, more focused modules?**
  _Cohesion score 0.12701612903225806 - nodes in this community are weakly interconnected._
- **Should `What You Must Do When Invoked` be split into smaller, more focused modules?**
  _Cohesion score 0.08 - nodes in this community are weakly interconnected._