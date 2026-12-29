## ADDED Requirements
### Requirement: Historical test registration review
Release acceptance SHALL show how historical test registrations relate to actual runner outcomes, source declarations, and checks outside the release matrix. It SHALL keep the frozen inventory boundary and exclude unconfirmed results from passing counts.

#### Scenario: A declaration changes or shares evidence
- **WHEN** a name changes, multiple registrations refer to one declaration or only parent evidence exists
- **THEN** show the relationship or unresolved reason without manufacturing another passing test

#### Scenario: Additional executed suites
- **WHEN** CI executes supplemental checks
- **THEN** identify each result and validate its source and producing attempt before reporting it
