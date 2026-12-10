# workspace Specification

## Purpose
TBD - created by archiving change record-workspace-approvals. Update Purpose after archive.

## Requirements

### Requirement: Approval history
The workspace SHALL retain permission requests and decisions as collapsible detail rows.

#### Scenario: Reopen a session
- **WHEN** the user reopens a session and enables details
- **THEN** recorded approvals can be expanded individually.

### Requirement: Unified session navigation

Deck SHALL distinguish restoring historical sessions from starting a fresh session.

#### Scenario: Restore from history

- **WHEN** the user expands a project
- **THEN** the drawer shows a configurable number of sessions with model, open state and abbreviated prompt, scrolling within the drawer before advancing to the next project
- **AND** selections survive collapsing and expanding projects and may be restored together

#### Scenario: Start from workspace or history

- **WHEN** the user invokes the new session action
- **THEN** the originating screen is covered by a robot and radial blackout, followed by a hand-connected agent and directory picker
- **AND** Enter launches the chosen agent in the selected directory and Escape returns to the calling screen.
