# codex-terminal-identity Specification

## Purpose
Specifies how managed Codex terminal sessions verify process, stdin, pane incarnation, launch ancestry, and connection epochs before binding conversation ownership, routing agent tools, or recovering after transient proof loss.

## Requirements

### Requirement: Startup admission is bounded and diagnosable
The bridge SHALL wait for its controlled child launch to publish before checking a frontend connection. Transient missing process or stdin evidence MAY be checked again under one four-second admission deadline and at most four attempts. Explicit peer, launch, pane, process-incarnation, terminal or ambiguity conflicts SHALL refuse without retry or weaker fallback. All accepted clients SHALL satisfy the existing foreground, stdin, ancestry, peer and birth checks. Both direct and wrapped launches SHALL retain full-tree ancestry and ambiguity checks; a known child PID SHALL NOT bypass uniqueness. Missing required rows SHALL remain unavailable evidence and never grant authority. Process reads SHALL return to their caller at cancellation even if an underlying read settles later. Diagnostics SHALL record a fixed cause, attempt count and elapsed admission time without arguments, credentials or prompt content. Connection readiness SHALL NOT be presented as target conversation confirmation.

#### Scenario: A cold-start inspection is temporarily unreadable
- **WHEN** the verified controlled child is connecting and process or stdin evidence is temporarily unavailable
- **THEN** only read-only checks may repeat within the same deadline and attempt limit
- **AND** no new Codex process, alternative resume or input is sent

#### Scenario: A different client or terminal connects
- **WHEN** an explicit identity or terminal conflict is observed
- **THEN** admission refuses immediately with its specific diagnostic cause
- **AND** missing evidence at exhaustion is reported as unavailability rather than an account permission instruction

#### Scenario: A reconnect is rejected or completes out of order
- **WHEN** a new attempt is reserved but has not successfully upgraded
- **THEN** the existing verified connection retains its heartbeat and binding authority
- **AND** only a successful newer connection may activate; a late older success cannot reclaim authority

### Requirement: Codex terminal attachment is per frontend
The core SHALL associate an eligible shared-server Codex TUI with its own successful root thread start, resume or fork response after verifying local socket peer identity, frontend PID/birth, terminal, pane incarnation and Codex home. Backend PID, inherited environment, cwd, title, loaded threads and unsolicited notifications SHALL NOT establish ownership. Ephemeral helpers and subagent views SHALL NOT replace the root binding. Reordered responses and older connections SHALL NOT reclaim a newer attachment. Expired or exited attachments SHALL lose live authority while saved history remains restorable.

#### Scenario: Two ordinary clients share one backend and directory
- **WHEN** each verified frontend starts a different root thread
- **THEN** each pane retains its own thread without requiring the first message or a task nonce
- **AND** `/new` and explicit resume update only the frontend that requested them

#### Scenario: A frontend exits or a PID is reused
- **WHEN** its heartbeat expires, bridge exits or process/terminal incarnation changes
- **THEN** live input and role authority are withheld without deleting history or stopping the shared daemon

### Requirement: Codex binding publishers serialize ownership changes
Codex resume-index publishers SHALL share the frontend publication lease. Bootstrap and process fallback MAY prepare outside that lease, but SHALL compare the complete incumbent record again after acquiring it and hold it through publication and any bootstrap receipt/intent retirement. A changed record or contended lease SHALL defer without consuming the pending intent. Same-owner process publication SHALL preserve frontend and terminal-client identity. Existing eligibility, per-location legacy exclusion and retry semantics SHALL remain enforced. This contract applies to participating writers, not an older binary that ignores the lease or a different agent's legacy ownership policy.

#### Scenario: A root binding is published during old bootstrap preparation
- **WHEN** an old bootstrap has checked its incumbent and a verified root Bind successfully publishes before the bootstrap resumes
- **THEN** the old publication refuses, even when both refer to the same destination session
- **AND** the new primary index and frontend receipt remain unchanged and the new heartbeat stays valid

#### Scenario: Publication is contended or its receipt cannot be written
- **WHEN** another publisher holds the lease or a publication step fails
- **THEN** all acquired locks are released on return and a rejected publication keeps its pending intent
- **AND** an index already committed before receipt failure remains explicitly distinguishable from a complete success and may retry under the same ownership checks

### Requirement: Launch integration preserves native behavior
The system SHALL use capability admission rather than a version threshold. Managed ordinary tmux-shell integration SHALL be removable and preserve existing aliases/functions. Spawn, HQ and restore SHALL share the adapter. Older embedded clients, explicit no-daemon/remote/custom/profile/config/headless or unsupported launches SHALL retain original arguments, environment, stdin and native exit behavior. A missing supported local daemon MAY be started only as part of an explicit eligible interactive launch using the official start operation. Discovery SHALL NOT start or resume agents.

#### Scenario: Custom shell launcher or older Codex
- **WHEN** the user has a Codex alias/function or a launch lacks bridge capabilities
- **THEN** the custom launch remains unchanged or executes the original Codex command without adding remote flags

#### Scenario: Installed Codex introduces another management command
- **WHEN** the installed CLI advertises a native management command or alias unknown when the adapter was built
- **THEN** it runs with its original arguments without adding a frontend connection or starting a daemon
- **AND** unrecognized help layouts retain native behavior

### Requirement: Executing thread identity governs agent tools
The system SHALL use the executing Codex thread and canonical home instead of a shared backend's inherited pane. A pane or HQ role SHALL require a matching current binding. Invalid, ambiguous, subagent or unbound identities SHALL NOT borrow another pane or HQ authority. Reports MAY remain thread-only; replies SHALL target the saved exact conversation, or remain pull-readable when the original route is unavailable. Native reply attempts SHALL be claimed before mutation and SHALL NOT replay after uncertain acceptance. Independent legacy replies SHALL require matching original process birth and foreground binding. HQ event consumption and echo suppression SHALL use the same caller policy.

#### Scenario: Worker inherits HQ or another worker environment
- **WHEN** its runtime thread belongs to another verified pane
- **THEN** reports and audit records identify its own pane and it cannot claim HQ operations

#### Scenario: The source pane is reused before a reply
- **WHEN** HQ replies to a saved thread-scoped request
- **THEN** the new occupant receives nothing; exact native acceptance or a pull-readable uncertain/unavailable receipt is retained

### Requirement: Managed Codex HQ preserves native conversation naming
Codex SHALL own the persisted name of an HQ conversation. The gtmux bridge SHALL
forward native root replies and name notifications unchanged. A default name
requires a server operation that atomically sets the name only when empty.
Codex 0.171.0 provides an unconditional rename, so gtmux leaves new and resumed
threads to Codex's native naming. A shared radar conversation label SHALL follow
the name saved by Codex when the verified live binding belongs to a pane with a
matching HQ stamp.

#### Scenario: An unnamed reply is delayed while a user renames the thread
- **WHEN** another client confirms its explicit rename before the bridge handles the original root reply
- **THEN** the saved user name remains authoritative
- **AND** the bridge forwards native name notifications unchanged

#### Scenario: A response arrives after its connection is retired
- **WHEN** a root reply arrives during disconnect or after a replacement connection is active
- **THEN** the retired connection cannot bind the reply or write a title

#### Scenario: An ordinary pane shares HQ's working directory
- **WHEN** a live Codex pane has no matching HQ stamp
- **THEN** its shared task label retains its ordinary source

### Requirement: Managed Codex HQ wakes retain exact input identity
HQ wake delivery SHALL use the verified addressed route for managed Codex, retaining existing input leases and draft guards. Accepted queue receipts MAY close a batch without claiming execution. Uncertain native batch entries SHALL be retained for reconciliation and degradation reporting, never recoalesced into a new message ID or replayed through a terminal. Legacy agents SHALL retain their existing wake protocol.

#### Scenario: Native wake acceptance is lost
- **WHEN** a managed Codex wake may have been accepted but has no confirmed receipt
- **THEN** its entries remain separately retained, repeated drains do not resend them, and degradation reporting includes overdue entries

### Requirement: Root workspace and child hook identity stay distinct
The adapter SHALL preserve implicit launch cwd and explicit directory overrides. It SHALL record the successful root response's workspace separately from the physical terminal target. Verified backend hooks SHALL use exact thread/home/frontend identity even when those directories differ. Codex hooks carrying a subagent agent_id SHALL NOT modify the parent's profile, lifecycle, input binding or HQ wake state.

#### Scenario: Resume a workspace different from the terminal shell
- **WHEN** the root workspace differs from its supervising shell's cwd
- **THEN** the exact frontend retains its root hooks and restore workspace without becoming an external session

#### Scenario: A child hook carries its parent's session ID
- **WHEN** a Codex hook also carries agent_id
- **THEN** it does not complete the parent turn or overwrite its profile

### Requirement: Verified local worktree trust preserves existing decisions
A verified same-home frontend MAY mirror an existing effective trusted main repository into a transient exact-cwd projects entry only for a correlated config/read with includeLayers=true and a stable owned reciprocal worktree registration. It SHALL NOT persist trust, copy hooks, change sandbox/approval settings, authorize a conversation or automatically answer a folder consent screen. Existing exact checkout or untrusted ancestor decisions, project/disabled/unknown config layers, stale or ambiguous correlation and unavailable evidence SHALL preserve original response bytes. Metadata work SHALL be bounded and request-driven.

#### Scenario: Remote transport loses native main-worktree fallback
- **WHEN** an initialized local frontend requests trust for a genuinely registered worktree and its effective response already trusts the verified main root
- **THEN** only a transient exact-cwd trust alias is added
- **AND** a real folder access gate remains a startup blocker before native attachment readiness, without sending confirmation keys

#### Scenario: Caller supplies a copied Git pointer or an explicit untrusted checkout
- **WHEN** registration is not reciprocal or an existing applicable decision forbids trust
- **THEN** no inherited alias is supplied and Codex retains the original trust/permission behavior

#### Scenario: A different path spelling names an explicitly denied directory
- **WHEN** a project key resolves to the same owned directory or an ancestor through a symlink or other same-directory alias
- **THEN** its explicit refusal is preserved for a canonical-cwd request
- **AND** unknown ownership, unresolved or changing project identities keep the original response within the existing bounded proof worker

### Requirement: Authenticated frontend location follows layout changes
Only the current authenticated producer SHALL migrate a mutable tmux layout address.
It SHALL verify the unchanged complete terminal/process incarnation, its saved receipt
and the destination owner under the existing publication lease and connection epoch.
Readers SHALL retain exact location and five-second freshness. Historical metadata
SHALL NOT grant input authority or trigger reader-side repair. A displaced frontend's
recovery record SHALL be preserved before its index is replaced, and only that exact
producer MAY reuse its own checkpoint after strict verification. Cancellation, partial
IO, unknown ownership and late older connections SHALL NOT publish live authority.
Association refusal SHALL remain distinct from a real pending human decision.
Heartbeat failures SHALL have bounded value-free diagnostics without repeating input.

#### Scenario: A current frontend misses a renewal because the publication lease is busy
- **WHEN** its normal heartbeat encounters the busy lease while its own proof is still fresh
- **THEN** the same active connection MAY make one bounded, offset retry before its next tick
- **AND** a pending or uncertain root selection prevents the extra retry
- **AND** an ambiguous in-flight request ID grants neither root binding nor old-root retry eligibility
- **AND** an unparseable frame disables extra retry without revoking an independently verified home
- **AND** ordinary frames release their request IDs on uniquely correlated completion, including large replies
- **AND** root replies, including large histories, require the same unambiguous envelope and exact identity fields
- **AND** only an unambiguous rejection that proves the method could not be dispatched may restore the previous root's extra retry eligibility
- **AND** the retry uses a shared cancellable probe deadline and verifies the same process, terminal, index and still-fresh receipt before the atomic replacement
- **AND** a changed owner or epoch, connection cancellation from either forwarding direction, or expiry prevents an unpublished extra attempt from granting authority

#### Scenario: The same live pane moves or is renumbered
- **WHEN** only the current authenticated frontend's layout address changes
- **THEN** its producer publishes the same home/thread/instance at the new address
- **AND** the old address does not grant live input authority

#### Scenario: Two live panes exchange positions
- **WHEN** both producers reobserve their unchanged identities at their new positions
- **THEN** both converge to their own exact current owners and recovery checkpoints
- **AND** original historical metadata is preserved without authorizing another pane

### Requirement: Managed Codex resume indexes survive transient heartbeat loss
Every publisher of a resume location index SHALL hold the shared publication lease. A legacy Codex publisher SHALL preserve a different thread or home's managed index while its bridge incarnation is alive or its exit is uncertain. Receipt absence alone SHALL NOT retire the owner. Expiry or explicit retirement SHALL revoke live authority. A durable retirement marker, a positively ended exact incarnation, or a verified relocation committed at its destination permits normal legacy admission. The publisher MAY inspect the private incumbent receipt across Codex homes for process exit and competition, without granting cross-home live input authority.

#### Scenario: The same-thread index lacks the additive frontend field
- **WHEN** the existing producer observes an older same-thread index and proves its exact incarnation
- **THEN** it retains the lease from observation through publication and refuses an observed change of the incumbent bytes

#### Scenario: The verified publisher moves after startup observation retirement
- **WHEN** a frontend moves while its exact native binding receipt still exists
- **THEN** the committed move updates that receipt even after the provisional observation has retired, and an exact closed destination receipt permits reuse

#### Scenario: A moved or older frontend shuts down
- **WHEN** a known frontend retires
- **THEN** its exact layout aliases release, and a partial index update preserves a closed receipt or the available process evidence
- **WHEN** an older frontend's receipt is absent
- **THEN** only independent exact proof of the recorded native terminal client's absence can release the index

#### Scenario: A legacy publisher follows a missed heartbeat
- **WHEN** a legacy writer attempts to publish a different Codex thread while the incumbent managed frontend has missed heartbeats but its bridge still exists
- **THEN** the publication is refused without changing the managed index or consuming a pending intent

#### Scenario: The verified producer encounters an index from another pane
- **WHEN** the original connected publisher still proves its complete terminal incarnation and independent receipts place its thread in this pane and the conflicting legacy thread in a different pane, with no competing frontend owner
- **THEN** under the publication lease it durably preserves the exact conflicting bytes as private history, verifies them again before replacement, and restores its own index without restarting the session or replaying input

#### Scenario: Conflict evidence or preservation is unavailable
- **WHEN** the conflicting index has a managed owner, the evidence is ambiguous, the preserved version has changed, or archive durability cannot be confirmed
- **THEN** recovery leaves the conflicting index in place and reports a typed heartbeat failure

### Requirement: Bounded recovery of a verified connection root
The bridge SHALL retain the latest matching successful non-ephemeral root operation when publication encounters explicitly unavailable terminal proof or a held publication lease. Every retry SHALL use the existing strict identity and owner checks and SHALL NOT replay input or RPC frames.

#### Scenario: Initial publication proof is temporarily unavailable
- **WHEN** the first verified root publication fails without granting authority
- **AND** the same connection remains current and its proof becomes available within the retry budget
- **THEN** the same root can publish and resume its normal heartbeat

#### Scenario: Selection changes during retry
- **WHEN** the connection requests a newer root or a newer connection epoch succeeds
- **THEN** the old pending root cannot publish
- **AND** failure of a successful new root publication cannot refresh the old root as current

#### Scenario: A new connection arrives while publication is running
- **WHEN** an incumbent is publishing a verified root
- **THEN** publication and activation of a newer epoch share a serial permission boundary
- **AND** admission waiting for that permission keeps its original deadline and does not displace the incumbent on failure

#### Scenario: Connection stops while responses drain
- **WHEN** cancellation or disconnect is observed
- **THEN** the connection retires publication before transports close and forwarders drain
- **AND** already canceled work cannot start another binding attempt
