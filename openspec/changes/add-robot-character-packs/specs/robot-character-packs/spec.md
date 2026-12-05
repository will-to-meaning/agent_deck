## ADDED Requirements

### Requirement: Independent character packs
The application SHALL load independently ordered character directories and play their configured entrance and exit motions.

#### Scenario: Embedded roster
- **WHEN** the executable is distributed on its own
- **THEN** the full embedded roster and its animations are available alongside the user's custom design if present

#### Scenario: Animated character
- **WHEN** a character with an animation enters or leaves the stage
- **THEN** its configured motion plays in the corresponding direction
