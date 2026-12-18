## ADDED Requirements
### Requirement: Frozen historical replay
Storage changes SHALL preserve historical data and every verified report.
#### Scenario: Missing disk or stale data
- **WHEN** the assigned disk is missing or a historical input has changed
- **THEN** block startup for missing storage or recompute stale coverage from source
