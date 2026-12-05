import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("widget_signing", ROOT / "macapp/Widget/prepare_signing.py")
signing = importlib.util.module_from_spec(spec)
spec.loader.exec_module(signing)
sign_spec = importlib.util.spec_from_file_location("resolve_sign_id", ROOT / "macapp/resolve_sign_id.py")
resolve_sign = importlib.util.module_from_spec(sign_spec)
sign_spec.loader.exec_module(resolve_sign)


class MacWidgetTests(unittest.TestCase):
    def test_only_parent_retains_automation_and_only_extension_is_sandboxed(self):
        parent = {"com.apple.security.automation.apple-events": True}
        app, widget = signing.entitlements("SYNTH12345", parent)
        self.assertEqual(parent, {"com.apple.security.automation.apple-events": True})
        self.assertNotIn("com.apple.security.app-sandbox", app)
        self.assertEqual(widget, {"com.apple.security.app-sandbox": True,
                                 "com.apple.security.application-groups": ["SYNTH12345.com.gtmux.menubar.usage"]})
        self.assertEqual(app["com.apple.security.application-groups"], widget["com.apple.security.application-groups"])
        self.assertNotIn("com.apple.security.network.client", widget)

    def test_unsigned_build_cannot_claim_shared_access_and_invalid_team_is_rejected(self):
        app, widget = signing.entitlements("", {})
        self.assertEqual(app, {})
        self.assertEqual(widget, {"com.apple.security.app-sandbox": True})
        for team in ["../invalid", "group.com.gtmux.app.usage", "BAD", "SYNTH12345\n"]:
            with self.assertRaises(ValueError):
                signing.entitlements(team, {})

    def test_bundle_builder_signs_extension_before_parent_and_cli_has_no_group(self):
        text = (ROOT / "macapp/build.sh").read_text()
        self.assertNotIn("codesign --force --deep", text)
        self.assertIn('"$ENT" --timestamp --sign "$SIGN_ID" "$BUNDLE/Contents/MacOS/gtmux"', text)
        extension = text.index('"$WIDGET_ENT" --timestamp')
        parent = text.index('"$PARENT_ENT" --timestamp')
        self.assertLess(extension, parent)
        self.assertIn('Contents/PlugIns/GtmuxUsageWidget.appex', text)
        self.assertIn('Contents/Resources/GtmuxUsageWidgets_GtmuxUsageWidgets.bundle', text)

    def test_extension_has_no_cli_or_credentials_path(self):
        for path in (ROOT / "macapp/Widget").glob("*.swift"):
            text = path.read_text()
            for forbidden in ["GtmuxCLI", "URLSession", "Process(", "remotes.json", "serve-token", "UserDefaults.standard"]:
                self.assertNotIn(forbidden, text)

    def test_macs001_build_script_auto_detects_developer_id_outside_ci(self):
        sample_identities = "\n".join([
            '  1) 1111111111111111111111111111111111111111 "Apple Development: Test User (TEAMDEV001)"',
            '  2) 2222222222222222222222222222222222222222 "Developer ID Application: First Org (TEAMAAA111)"',
            '  3) 3333333333333333333333333333333333333333 "Developer ID Application: Second Org (TEAMBBB222)"',
        ])
        self.assertEqual(
            resolve_sign.resolve_sign_id({}, sample_identities),
            ("Developer ID Application: First Org (TEAMAAA111)", "auto"),
        )
        self.assertEqual(
            resolve_sign.resolve_sign_id({}, sample_identities, installed_team="TEAMBBB222"),
            ("Developer ID Application: Second Org (TEAMBBB222)", "auto"),
        )
        self.assertEqual(
            resolve_sign.resolve_sign_id({"CI": "true"}, sample_identities),
            ("", "ci-adhoc"),
        )
        self.assertEqual(
            resolve_sign.resolve_sign_id({"GTMUX_ALLOW_ADHOC": "1"}, sample_identities),
            ("", "adhoc-explicit"),
        )
        self.assertEqual(
            resolve_sign.resolve_sign_id({"GTMUX_SIGN_ID": "-"}, sample_identities),
            ("", "adhoc-explicit"),
        )
        self.assertEqual(
            resolve_sign.resolve_sign_id(
                {"CI": "true", "GTMUX_SIGN_ID": "Developer ID Application: CI Cert (TEAMCI9999)"},
                sample_identities,
            ),
            ("Developer ID Application: CI Cert (TEAMCI9999)", "env"),
        )
        self.assertEqual(resolve_sign.resolve_sign_id({}, "0 valid identities found"), ("", "none"))
        self.assertEqual(
            resolve_sign.parse_team_identifier("Identifier=com.gtmux.menubar\nTeamIdentifier=TEAMBBB222\n"),
            "TEAMBBB222",
        )
        text = (ROOT / "macapp/build.sh").read_text()
        resolver = text.index("resolve_sign_id.py --describe")
        widget_team = text.index('WIDGET_TEAM=""')
        bundle_sign = text.index('if [ -n "$SIGN_ID" ]; then', widget_team)
        self.assertLess(resolver, widget_team)
        self.assertLess(widget_team, bundle_sign)
