## Context

A refusal can follow a paste or an uncertain Enter. A refused state alone cannot distinguish these cases.

## Goals / Non-Goals

Recover observability even if the writer exits. Never infer permission to finish a draft.

## Decisions

Persist the possible mutation before each terminal operation. Store only evidence metadata. Keep the existing slow tick and a bounded timeout. Enqueue a keyed HQ wake after settlement stalls and separately surface new receipt or confirmed work. Require matching transcript evidence for success.

## Risks / Trade-offs

A crash between intent and mutation may over-report uncertainty. A legacy claim lacks the write boundary and cannot authorize retry. Concurrent observers never receive a terminal writer.
