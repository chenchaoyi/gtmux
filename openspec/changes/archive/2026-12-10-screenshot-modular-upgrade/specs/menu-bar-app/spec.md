## ADDED Requirements

### Requirement: Modular screenshot engine with low-latency Route-A Auto window and area capture
Core screenshot capture, annotation, scrolling stitch, and sensitive-text scanning SHALL live in an independent `GtmuxScreenshot` Swift library target. Interactive capture SHALL cache `SCShareableContent`, freeze displays in parallel, and default to Auto selection (hover highlights window, click captures window, drag enters area + loupe and opens editor on mouse-up) with Space pan, arrow nudge, Tab cycling, and D self-timer.

#### Scenario: Natural Auto click-for-window and drag-for-area selection
- **WHEN** the user triggers interactive screenshot capture and clicks a highlighted window without dragging
- **THEN** that window is captured cleanly and opened in the editor
- **WHEN** the user drags beyond the drag threshold on a display
- **THEN** selection transitions seamlessly to area mode with the pixel loupe and opens the editor immediately on mouse-up

### Requirement: Contextual annotation bar with editing, counters, highlighter, privacy redaction, crop, and vertical scrolling capture
The screenshot editor SHALL provide a contextual toolbar with `Select` (move, restyle, Delete), `Arrow`, `Line`, `Rect`, `Ellipse`, `Highlight`, `Text`, `Counter`, unified `Privacy` (`Redact` + `Mosaic` + on-demand secret scan), undoable `Crop`, six colors, and persisted defaults (without Spotlight or Magnifier). Users SHALL also launch vertical scrolling capture from the overlay with auto-scroll/manual takeover and direct editor handoff.

#### Scenario: Editing existing marks and running vertical scrolling capture
- **WHEN** the user draws annotations, switches to Select, moves a mark, and deletes another
- **THEN** the remaining mark moves cleanly, the deleted mark is removed with full Undo/Redo support, and exported pixels match the canvas
- **WHEN** the user completes a vertical scrolling capture
- **THEN** the stitched image opens directly in the existing screenshot editor ready for annotation and agent delivery
