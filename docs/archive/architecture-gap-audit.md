# Architecture gap audit

> 历史记录 · 反映当时的功能和限制。当前操作请查看[文档首页](../README.md)。

This audit compares the current single-repository workbench with the intended product center: projects, personalized agents, collaboration, and delivery. Provider remains a model supply for those agents. The native workbench should not be redesigned until the new design is available.

## Current runnable paths

- Headless scripted flow: `GOTOOLCHAIN=local /snap/bin/go run ./cmd/woody-headless run <repo> "<task>" --keep|--revert`, with `WOODY_FAKE_AGENT=happy|fail_test|fail_agent`.
- Native window: `DISPLAY=:0 GOTOOLCHAIN=local /snap/bin/go run ./cmd/woody-ui`. It opens one repository, lists discovered CLIs, runs one task, and shows provider settings.
- Real local CLI: `woody-headless run <repo> "<task>" --agent claude` uses `internal/runner`; the window can also launch another discovered CLI through `cliAgent`.
- Provider agent: the window stores a local agent configuration, calls the configured Anthropic-compatible endpoint through `provider.Complete`, and writes the answer to `WOODY_PROVIDER_REPLY.txt`. Credentials are read only from the environment and are not logged.
- Verification: `GOTOOLCHAIN=local /snap/bin/go test ./...`, `go vet ./...`, and `go build ./...`.

## Inventory

| Area | Present | Runnable now | Gap |
| --- | --- | --- | --- |
| Project center | One `OpenRepo` path, one baseline, one active task | Open and run against one Git repository | No multi-project registry, project workspace, or delivery/artifact history |
| Personalized agents | Discovered CLIs plus locally saved provider agents, system prompt, and model binding | Select one and run one task | No per-agent tools, capabilities, memory, or independent lifecycle beyond the current task |
| Collaboration | `Source` and `Handoff` data types; canvas/board constants | DM surface only | Handoff is never created, and canvas/board workflows are reserved but absent |
| Provider and modalities | models.dev catalog cache, text completion, custom endpoint detection | Text LLM call and catalog browsing | No VLM, Omni, image-generation, or video-generation workflow or endpoint adapter |

## Agent behavior corrections

Successful local CLI and Claude runs now execute `go test .` and return `TestCommand` and `TestExit`, so the session emits `test.finished` with both exit code and status. A review with no changed files emits `task.no_changes`. `Keep` and `Revert` return `ErrNoChanges` and stay in reviewing, emitting neither `changes.kept` nor `changes.reverted`. Returning to the description moves that review to task-draft and keeps the draft text unchanged. Failure and cancellation still restore the baseline. Identical step ID and status updates are recorded once per run. Test reruns emit another `test.finished` marked as a rerun rather than silently changing the review.

## Phased work

Phase 1 can proceed without the new workbench design: keep the event, recovery, and provider-agent behavior covered by tests; add project metadata and artifact records behind the current single-repository session; define agent capability data without changing the window structure.

Phase 2 depends on the new design: project navigation, agent management, and moving provider settings out of the primary workbench. The current UI layout should remain stable until those screens are specified.

Phase 3 adds collaboration and multimodal execution: handoff orchestration, canvas/board sources, and separate VLM, image, and video adapters. These need delivery semantics and provider contracts that do not exist yet.

## Limits

This audit records configuration presence only, never credential values, endpoint URLs, or provider response content. The current tests prove the scripted and bridged event behavior; they do not prove every installed third-party CLI follows the same output protocol.
