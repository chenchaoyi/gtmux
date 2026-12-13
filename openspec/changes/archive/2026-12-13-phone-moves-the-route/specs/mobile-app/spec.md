# mobile-app (delta)

## ADDED Requirements

### Requirement: The phone can change which route its Mac uses

For a paired Mac, the app SHALL list its available Direct routes with THIS DEVICE's measured
round trip (marking silent routes as unreachable) and let the user move the Mac. Before moving,
it SHALL warn that other paired devices briefly drop and reconnect, never-connected devices must
re-scan, and prior guest links stop working. After moving, it SHALL follow the Mac via its saved
addresses and show the landed route. Guest connections SHALL NOT show routes.

#### Scenario: A slow route, from where the user is

- **WHEN** the user opens the routes for their paired Mac
- **THEN** each route shows the round trip this phone measured, and the one in use is marked

#### Scenario: Moving from the phone

- **WHEN** the user picks another route and confirms
- **THEN** the Mac moves, this phone follows it to the new route on its own, and says which
  one it is on

#### Scenario: A guest connection

- **WHEN** the connection is a guest link
- **THEN** no route section appears
