## ADDED Requirements

### Requirement: Store capture script isolation
The planner SHALL retain policy, documentation and mobile validation for isolated edits of the two Store screenshot tests. Native build and Android jobs MAY be omitted only with verified Metro exclusion and modified-file status. Maintainers SHALL be able to verify one device against a validated release simulator build.

#### Scenario: Only the iPad capture changes
- **WHEN** the iPad Store test is modified alongside its test records
- **THEN** CI selects mobile checks and explains the iPad verification option

#### Scenario: Product or shared changes
- **WHEN** a capture changes alongside a driver, dependency, runtime source or unknown file
- **THEN** the normal combined plan applies and forced full runs retain every gate

#### Scenario: Targeted verification
- **WHEN** a maintainer selects phone or iPad verification
- **THEN** a matching existing build is required, both languages and appearances are freshly captured and no partial Store render or reusable checkpoint is produced
