## ADDED Requirements

### Requirement: Resizable environment report

Environment Check SHALL allow normal AppKit edge and corner resizing in both dimensions while maintaining a readable minimum and scrollable content.

#### Scenario: Changing the report window size

- **WHEN** a report is resized or refreshed
- **THEN** the hosting view follows the content bounds without imposing the report's ideal size on the window
