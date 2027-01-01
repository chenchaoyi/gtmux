## ADDED Requirements

### Requirement: Stage a video from the mobile library
The shared mobile composer SHALL offer a localized Video action after Photo Library. It SHALL select one video per invocation, show the 30 MB limit and a cloud processing notice, and stage a removable file without opening image markup. The composer SHALL upload only on explicit Send, preserving captions and attachment order, and SHALL never imply that an agent can decode a movie.

#### Scenario: Attach a clip with existing photos
- **WHEN** the user selects a valid local video with a caption and photos staged
- **THEN** the clip joins the draft without uploading, and sending includes the saved paths in selection order after the caption
- **AND** a failed upload keeps the draft for explicit retry

#### Scenario: Invalid or cancelled selection
- **WHEN** selection is cancelled, the provider fails, the result is malformed or a known size exceeds 30,000,000 bytes
- **THEN** no clip is staged or uploaded and previous content survives
- **AND** cancellation is silent and other failures give localized guidance

#### Scenario: Library read outlives its sheet
- **WHEN** native selection is pending
- **THEN** the composer blocks repeated library reads and sending until the read finishes
- **AND** responses after unmount or switching to a different draft are discarded

#### Scenario: Two videos have the same name
- **WHEN** iOS returns separate clips with the same display name
- **THEN** the system copies have distinct local paths and retain their names for upload
