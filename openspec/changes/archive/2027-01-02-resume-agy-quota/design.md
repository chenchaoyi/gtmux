## Context

The quota sheet contains selectable paid and model actions. Its footer can be distinguished from a permission prompt. A replayed hook is insufficient proof of new input or progress.

## Goals / Non-Goals

Support the verified Gemini sheet on a followed tmux worker. Never infer task authority from quota, change models, pay, answer prompts or interrupt running work.

## Decisions

Reuse the slow tick and limits warning channel for reconciliation. HQ verifies consent, the instruction and open work in context before confirming a short-lived plan. Bind the plan to the actual conversation, process, transcript and sheet. Require fresh positive weekly and session headroom from the same pool after interruption. Take the ordinary action lease and yield on user activity. Only the strict sheet with its own visibly empty composer qualifies for one Escape. Persist the claim before input. Check the normal composer and delivery interlock again, send one fixed continuation, and distinguish submission from a new transcript step proving work.

## Risks / Trade-offs

Unknown layouts, stale readings, ambiguous input and missing receipts leave a manual alert. A crash after the claim can lose an attempt. This is safer than duplicate input. No live terminal is used in tests.

A landed continuation without immediate work evidence gets a read-only receipt check on the existing slow tick for at most five minutes. Scope or identity loss stops observation. No delayed writer is scheduled.
