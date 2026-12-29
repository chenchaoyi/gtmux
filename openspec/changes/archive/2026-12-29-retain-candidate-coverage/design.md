## Decisions
Use immutable Git objects and the existing first-parent stable baseline. Ordinary PR classification stays unchanged. A missing baseline cannot reduce coverage. Only hosted captures get the longer total deadline. Existing element checks stay in place.
## Trade-offs
More main compute between stamping and tagging. Prepare versions late. Rollback restores the previous classifier but leaves the evidence requirements intact.
